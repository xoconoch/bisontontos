package store

import (
	"database/sql"
	"errors"
	"strings"
)

var (
	ErrSubjectExists      = errors.New("la materia ya existe")
	ErrSubjectAliasExists = errors.New("un alias ya pertenece a otra materia")
)

func (s *Store) ListAdminSubjects() ([]AdminSubject, error) {
	rows, err := s.reader().Query(`SELECT s.id, s.name, s.normalized_name,
		(SELECT COUNT(*) FROM professor_subjects ps WHERE ps.subject_id=s.id)
		FROM subjects s ORDER BY s.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	out := []AdminSubject{}
	index := map[int64]int{}
	for rows.Next() {
		var item AdminSubject
		if err := rows.Scan(&item.ID, &item.Name, &item.NormalizedName, &item.ProfessorCount); err != nil {
			_ = rows.Close()
			return nil, err
		}
		item.Aliases = []string{}
		index[item.ID] = len(out)
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	aliasRows, err := s.reader().Query(`SELECT subject_id, alias_normalized FROM subject_aliases ORDER BY alias_normalized`)
	if err != nil {
		return nil, err
	}
	for aliasRows.Next() {
		var sid int64
		var alias string
		if err := aliasRows.Scan(&sid, &alias); err != nil {
			_ = aliasRows.Close()
			return nil, err
		}
		if idx, ok := index[sid]; ok {
			out[idx].Aliases = append(out[idx].Aliases, alias)
		}
	}
	if err := aliasRows.Err(); err != nil {
		_ = aliasRows.Close()
		return nil, err
	}
	_ = aliasRows.Close()

	// Los conteos de cursos se calculan resolviendo cada curso contra las
	// materias y alias vigentes, no solo por coincidencia textual.
	courseRows, err := s.reader().Query(`SELECT subject FROM courses`)
	if err != nil {
		return nil, err
	}
	rawCourses := []string{}
	for courseRows.Next() {
		var raw string
		if err := courseRows.Scan(&raw); err != nil {
			_ = courseRows.Close()
			return nil, err
		}
		rawCourses = append(rawCourses, raw)
	}
	if err := courseRows.Err(); err != nil {
		_ = courseRows.Close()
		return nil, err
	}
	_ = courseRows.Close()
	courseCounts := map[int64]int{}
	for _, raw := range rawCourses {
		if sid, err := s.ResolveSubjectID(raw); err == nil {
			courseCounts[sid]++
		}
	}
	for i := range out {
		out[i].CourseCount = courseCounts[out[i].ID]
	}
	return out, nil
}

// CreateSubject agrega una materia canónica manualmente y, opcionalmente,
// variantes que se resolverán a ella en futuras importaciones.
func (s *Store) CreateSubject(name string, aliases []string) (*Subject, error) {
	name = strings.TrimSpace(name)
	norm := NormalizeSubject(name)
	if name == "" || norm == "" {
		return nil, errors.New("nombre de materia inválido")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var existing int64
	err = tx.QueryRow(`SELECT id FROM subjects WHERE normalized_name=?`, norm).Scan(&existing)
	if err == nil {
		return nil, ErrSubjectExists
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err := tx.QueryRow(`SELECT subject_id FROM subject_aliases WHERE alias_normalized=?`, norm).Scan(&existing); err == nil {
		return nil, ErrSubjectExists
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	res, err := tx.Exec(`INSERT INTO subjects (name, normalized_name) VALUES (?,?)`, name, norm)
	if err != nil {
		if IsUniqueErr(err) {
			return nil, ErrSubjectExists
		}
		return nil, err
	}
	id, _ := res.LastInsertId()

	seen := map[string]bool{}
	for _, rawAlias := range aliases {
		rawAlias = strings.TrimSpace(rawAlias)
		aliasNorm := NormalizeSubject(rawAlias)
		if aliasNorm == "" || aliasNorm == norm || seen[aliasNorm] {
			continue
		}
		seen[aliasNorm] = true
		var otherID int64
		if err := tx.QueryRow(`SELECT id FROM subjects WHERE normalized_name=?`, aliasNorm).Scan(&otherID); err == nil {
			return nil, ErrSubjectAliasExists
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO subject_aliases (alias_normalized, subject_id) VALUES (?,?)`, aliasNorm, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &Subject{ID: id, Name: name, NormalizedName: norm}, nil
}

// MergeSubjects fusiona source en target, conserva las variantes existentes,
// agrega el nombre de source como alias y mueve conteos de profesores.
func (s *Store) MergeSubjects(sourceID, targetID int64) error {
	if sourceID == targetID {
		return errors.New("no puedes mezclar una materia consigo misma")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var sourceNorm, targetNorm string
	if err := tx.QueryRow(`SELECT normalized_name FROM subjects WHERE id=?`, sourceID).Scan(&sourceNorm); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return err
	}
	if err := tx.QueryRow(`SELECT normalized_name FROM subjects WHERE id=?`, targetID).Scan(&targetNorm); err != nil {
		return err
	}
	if NormalizeSubject(sourceNorm) == NormalizeSubject(targetNorm) {
		return nil
	}

	// Mover alias existentes del origen al destino.
	aliasRows, err := tx.Query(`SELECT alias_normalized FROM subject_aliases WHERE subject_id=?`, sourceID)
	if err != nil {
		return err
	}
	var aliases []string
	for aliasRows.Next() {
		var alias string
		if err := aliasRows.Scan(&alias); err != nil {
			_ = aliasRows.Close()
			return err
		}
		aliases = append(aliases, alias)
	}
	if err := aliasRows.Err(); err != nil {
		_ = aliasRows.Close()
		return err
	}
	_ = aliasRows.Close()
	for _, alias := range aliases {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO subject_aliases (alias_normalized, subject_id) VALUES (?,?)`, alias, targetID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM subject_aliases WHERE subject_id=?`, sourceID); err != nil {
		return err
	}

	// Sumar conteos de profesores y mover filas.
	profRows, err := tx.Query(`SELECT professor_id, official_count, review_count FROM professor_subjects WHERE subject_id=?`, sourceID)
	if err != nil {
		return err
	}
	type profCount struct {
		professorID           int64
		official, reviewCount int
	}
	var counts []profCount
	for profRows.Next() {
		var pc profCount
		if err := profRows.Scan(&pc.professorID, &pc.official, &pc.reviewCount); err != nil {
			_ = profRows.Close()
			return err
		}
		counts = append(counts, pc)
	}
	if err := profRows.Err(); err != nil {
		_ = profRows.Close()
		return err
	}
	_ = profRows.Close()
	for _, pc := range counts {
		if _, err := tx.Exec(`INSERT INTO professor_subjects (professor_id, subject_id, official_count, review_count)
			VALUES (?,?,?,?)
			ON CONFLICT(professor_id, subject_id) DO UPDATE SET
			official_count = official_count + excluded.official_count,
			review_count = review_count + excluded.review_count`,
			pc.professorID, targetID, pc.official, pc.reviewCount); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM professor_subjects WHERE subject_id=?`, sourceID); err != nil {
		return err
	}

	if _, err := tx.Exec(`INSERT OR REPLACE INTO subject_aliases (alias_normalized, subject_id) VALUES (?,?)`, sourceNorm, targetID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM subjects WHERE id=?`, sourceID); err != nil {
		return err
	}
	return tx.Commit()
}

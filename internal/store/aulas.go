package store

import (
	"database/sql"
	"errors"
	"sort"
	"strconv"
	"strings"
)

// ReplaceSemesterSchedule reemplaza de forma idempotente las sesiones y el
// catálogo de aulas de un semestre, y actualiza sus metadatos de importación.
func (s *Store) ReplaceSemesterSchedule(semester, sourceURL string, rooms []string, sessions []ClassSession, activate bool) error {
	semester = strings.TrimSpace(semester)
	if semester == "" {
		semester = "Actual"
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	importedAt := now()
	_, err = tx.Exec(`INSERT INTO semesters (name, source_url, imported_at, is_active) VALUES (?,?,?,0)
		ON CONFLICT(name) DO UPDATE SET source_url=excluded.source_url, imported_at=excluded.imported_at`,
		semester, sourceURL, importedAt)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM class_sessions WHERE semester=?`, semester); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM semester_rooms WHERE semester=?`, semester); err != nil {
		return err
	}

	seenRooms := map[string]bool{}
	for _, room := range rooms {
		room = strings.TrimSpace(room)
		if room == "" || seenRooms[room] {
			continue
		}
		seenRooms[room] = true
		if _, err := tx.Exec(`INSERT INTO semester_rooms (semester, room) VALUES (?,?)`, semester, room); err != nil {
			return err
		}
	}

	seenSessions := map[string]bool{}
	for _, c := range sessions {
		key := sessionKey(c)
		if seenSessions[key] {
			continue
		}
		seenSessions[key] = true
		if _, err := tx.Exec(`INSERT INTO class_sessions
			(semester, room, day, start_min, end_min, subject, group_name, teacher, modality)
			VALUES (?,?,?,?,?,?,?,?,?)`,
			semester, c.Room, c.Day, c.StartMin, c.EndMin, c.Subject, c.GroupName, c.Teacher, c.Modality); err != nil {
			return err
		}
	}

	var activeCount int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM semesters WHERE is_active=1`).Scan(&activeCount); err != nil {
		return err
	}
	if activate || activeCount == 0 {
		if _, err := tx.Exec(`UPDATE semesters SET is_active=0`); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE semesters SET is_active=1 WHERE name=?`, semester); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func sessionKey(c ClassSession) string {
	return strings.Join([]string{
		strings.ToUpper(strings.TrimSpace(c.Room)),
		strconv.Itoa(c.Day),
		strconv.Itoa(c.StartMin),
		strconv.Itoa(c.EndMin),
		strings.ToLower(strings.TrimSpace(c.Subject)),
		strings.ToLower(strings.TrimSpace(c.GroupName)),
		strings.ToLower(strings.TrimSpace(c.Teacher)),
	}, "|")
}

func (s *Store) ListSemesters() ([]Semester, error) {
	rows, err := s.reader().Query(`SELECT s.name, s.source_url, s.imported_at, s.is_active,
		(SELECT COUNT(*) FROM class_sessions c WHERE c.semester=s.name),
		(SELECT COUNT(*) FROM semester_rooms r WHERE r.semester=s.name)
		FROM semesters s ORDER BY s.imported_at DESC, s.name COLLATE NOCASE ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Semester{}
	for rows.Next() {
		var item Semester
		var active int
		if err := rows.Scan(&item.Name, &item.SourceURL, &item.ImportedAt, &active, &item.Sessions, &item.Rooms); err != nil {
			return nil, err
		}
		item.IsActive = active == 1
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) ActiveSemester() (*Semester, error) {
	var item Semester
	var active int
	err := s.reader().QueryRow(`SELECT s.name, s.source_url, s.imported_at, s.is_active,
		(SELECT COUNT(*) FROM class_sessions c WHERE c.semester=s.name),
		(SELECT COUNT(*) FROM semester_rooms r WHERE r.semester=s.name)
		FROM semesters s WHERE s.is_active=1 LIMIT 1`).
		Scan(&item.Name, &item.SourceURL, &item.ImportedAt, &active, &item.Sessions, &item.Rooms)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item.IsActive = active == 1
	return &item, nil
}

func (s *Store) SetActiveSemester(name string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM semesters WHERE name=?`, name).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.Exec(`UPDATE semesters SET is_active=0`); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE semesters SET is_active=1 WHERE name=?`, name); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetPublicAulas() (*AulasData, error) {
	out := &AulasData{
		Days:     []int{},
		Rooms:    []string{},
		Sessions: []ClassSession{},
	}
	sem, err := s.ActiveSemester()
	if err != nil {
		return nil, err
	}
	if sem == nil {
		out.Reason = "sin_horario"
		return out, nil
	}
	out.Semester = sem.Name
	out.SourceURL = sem.SourceURL
	out.ImportedAt = sem.ImportedAt

	meta, err := s.AulaScheduleMeta(sem.Name)
	if err != nil {
		return nil, err
	}
	if !meta.Available {
		out.Available = false
		out.Reason = "sin_horario"
		return out, nil
	}
	out.Days = meta.Days
	out.Rooms = meta.Rooms
	out.StartMin = meta.StartMin
	out.EndMin = meta.EndMin

	sessionRows, err := s.reader().Query(`SELECT room, day, start_min, end_min, subject, group_name, teacher, modality
		FROM class_sessions WHERE semester=? ORDER BY room COLLATE NOCASE ASC, day, start_min`, sem.Name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = sessionRows.Close() }()
	for sessionRows.Next() {
		var c ClassSession
		if err := sessionRows.Scan(&c.Room, &c.Day, &c.StartMin, &c.EndMin, &c.Subject, &c.GroupName, &c.Teacher, &c.Modality); err != nil {
			return nil, err
		}
		c.Kind = "pdf"
		out.Sessions = append(out.Sessions, c)
	}
	if err := sessionRows.Err(); err != nil {
		return nil, err
	}

	occRows, err := s.reader().Query(`SELECT room, day, start_min, end_min, note FROM aula_occupancies
		WHERE semester=? ORDER BY room COLLATE NOCASE ASC, day, start_min`, sem.Name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = occRows.Close() }()
	for occRows.Next() {
		var c ClassSession
		if err := occRows.Scan(&c.Room, &c.Day, &c.StartMin, &c.EndMin, &c.Note); err != nil {
			return nil, err
		}
		c.Subject = "Ocupación reportada"
		c.Modality = "MANUAL"
		c.Kind = "manual"
		out.Sessions = append(out.Sessions, c)
	}
	if err := occRows.Err(); err != nil {
		return nil, err
	}
	out.Available = true
	return out, nil
}

// AulaScheduleMeta devuelve el catálogo de aulas y el rango horario de un
// semestre sin incluir las sesiones completas.
func (s *Store) AulaScheduleMeta(semester string) (*AulaScheduleMeta, error) {
	out := &AulaScheduleMeta{Semester: semester, Rooms: []string{}, Days: []int{}}
	var exists int
	if err := s.reader().QueryRow(`SELECT COUNT(*) FROM semesters WHERE name=?`, semester).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return out, nil
	}
	roomRows, err := s.reader().Query(`SELECT room FROM semester_rooms WHERE semester=? ORDER BY room COLLATE NOCASE ASC`, semester)
	if err != nil {
		return nil, err
	}
	defer func() { _ = roomRows.Close() }()
	for roomRows.Next() {
		var room string
		if err := roomRows.Scan(&room); err != nil {
			return nil, err
		}
		out.Rooms = append(out.Rooms, room)
	}
	if err := roomRows.Err(); err != nil {
		return nil, err
	}

	rows, err := s.reader().Query(`SELECT DISTINCT day, start_min, end_min FROM class_sessions WHERE semester=?`, semester)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	daySet := map[int]bool{}
	minStart := 24 * 60
	maxEnd := 0
	count := 0
	for rows.Next() {
		var day, start, end int
		if err := rows.Scan(&day, &start, &end); err != nil {
			return nil, err
		}
		count++
		daySet[day] = true
		if start < minStart {
			minStart = start
		}
		if end > maxEnd {
			maxEnd = end
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if count == 0 || len(out.Rooms) == 0 {
		return out, nil
	}
	for d := range daySet {
		out.Days = append(out.Days, d)
	}
	sort.Ints(out.Days)
	out.StartMin = (minStart / 60) * 60
	out.EndMin = ((maxEnd + 59) / 60) * 60
	if out.EndMin <= out.StartMin {
		out.EndMin = out.StartMin + 60
	}
	out.Available = true
	return out, nil
}

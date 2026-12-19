package store

import (
	"database/sql"
	"strings"
	"unicode"
)

// syncExerciseFTS reindexa el índice léxico si quedó desincronizado (por
// ejemplo, en la primera migración o si se actualizó la tabla por fuera).
func (s *Store) syncExerciseFTS() error {
	var exercises, indexed int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM exercises`).Scan(&exercises); err != nil {
		return err
	}
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM exercise_fts`).Scan(&indexed); err != nil {
		return err
	}
	if exercises == indexed {
		return nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM exercise_fts`); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT rowid, katex, summary, pedagogical_json FROM exercises`)
	if err != nil {
		return err
	}
	type row struct {
		rowid   int64
		katex   string
		summary string
		ped     string
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.rowid, &r.katex, &r.summary, &r.ped); err != nil {
			_ = rows.Close()
			return err
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for _, r := range all {
		if err := insertFTS(tx, r.rowid, exerciseIndexText(r.katex, r.summary, r.ped)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertFTS(tx *sql.Tx, rowid int64, text string) error {
	_, err := tx.Exec(`INSERT INTO exercise_fts(rowid, text) VALUES (?, ?)`, rowid, text)
	return err
}

func refreshFTS(tx *sql.Tx, id, text string) error {
	var rowid int64
	if err := tx.QueryRow(`SELECT rowid FROM exercises WHERE id=?`, id).Scan(&rowid); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM exercise_fts WHERE rowid=?`, rowid); err != nil {
		return err
	}
	return insertFTS(tx, rowid, text)
}

func normalizeSearchToken(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer(
		"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n",
	).Replace(s)
	return s
}

var ftsStopwords = map[string]bool{
	"a": true, "al": true, "algo": true, "algun": true, "alguna": true, "algunas": true,
	"alguno": true, "algunos": true, "ante": true, "como": true, "con": true, "contra": true,
	"cual": true, "cuando": true, "de": true, "del": true, "desde": true, "donde": true,
	"dos": true, "el": true, "ella": true, "ellas": true, "ellos": true, "en": true,
	"entre": true, "era": true, "es": true, "esa": true, "ese": true, "eso": true,
	"esta": true, "este": true, "esto": true, "estos": true, "estas": true, "fue": true,
	"ha": true, "hasta": true, "hay": true, "la": true, "las": true, "le": true,
	"les": true, "lo": true, "los": true, "mas": true, "me": true, "mi": true,
	"muy": true, "no": true, "o": true, "para": true, "pero": true, "por": true,
	"que": true, "se": true, "sin": true, "sobre": true, "son": true, "su": true,
	"sus": true, "te": true, "tiene": true, "tu": true, "un": true, "una": true,
	"uno": true, "unos": true, "unas": true, "y": true, "ya": true,
	"ejercicio": true, "ejercicios": true, "problema": true, "problemas": true,
	"resuelve": true, "resolver": true, "calcula": true, "calcular": true,
	"encuentra": true, "encontrar": true, "halla": true, "hallar": true,
}

// stemSearchToken reduce ligeramente plurales y verbos para que prefijos
// cortos funcionen tanto al indexar la consulta como al medir cobertura.
func stemSearchToken(tok string) string {
	r := []rune(tok)
	if len(r) > 4 && strings.HasSuffix(tok, "es") {
		r = r[:len(r)-2]
	} else if len(r) > 3 && strings.HasSuffix(tok, "s") {
		r = r[:len(r)-1]
	}
	if len(r) > 5 {
		r = r[:5]
	}
	return string(r)
}

func queryStems(raw string) []string {
	seen := map[string]bool{}
	var stems []string
	for _, field := range strings.FieldsFunc(raw, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		tok := normalizeSearchToken(field)
		if tok == "" || ftsStopwords[tok] || len([]rune(tok)) > 64 {
			continue
		}
		stem := stemSearchToken(tok)
		if stem == "" || seen[stem] {
			continue
		}
		seen[stem] = true
		stems = append(stems, stem)
	}
	return stems
}

// buildFTSQuery convierte texto libre en una consulta FTS5 segura con OR de
// prefijos de los términos relevantes.
func buildFTSQuery(raw string) string {
	stems := queryStems(raw)
	terms := make([]string, len(stems))
	for i, st := range stems {
		terms[i] = st + "*"
	}
	return strings.Join(terms, " OR ")
}

type lexicalHit struct {
	ID       string
	Coverage float64
}

func tokenCoverage(text string, stems []string) float64 {
	if len(stems) == 0 {
		return 0
	}
	docTokens := []string{}
	for _, field := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		docTokens = append(docTokens, normalizeSearchToken(field))
	}
	matched := 0
	for _, st := range stems {
		for _, tok := range docTokens {
			if strings.HasPrefix(tok, st) {
				matched++
				break
			}
		}
	}
	return float64(matched) / float64(len(stems))
}

// searchLexicalHits devuelve ids y cobertura de términos ordenados por BM25.
func (s *Store) searchLexicalHits(raw string, limit int) ([]lexicalHit, error) {
	query := buildFTSQuery(raw)
	if query == "" {
		return nil, nil
	}
	stems := queryStems(raw)
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.reader().Query(`SELECT e.id, f.text FROM exercise_fts f
		JOIN exercises e ON e.rowid = f.rowid
		WHERE exercise_fts MATCH ?
		ORDER BY bm25(exercise_fts) ASC
		LIMIT ?`, query, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var hits []lexicalHit
	for rows.Next() {
		var id, text string
		if err := rows.Scan(&id, &text); err != nil {
			return nil, err
		}
		hits = append(hits, lexicalHit{ID: id, Coverage: tokenCoverage(text, stems)})
	}
	return hits, rows.Err()
}

// searchLexical devuelve solo los ids (mejor primero).
func (s *Store) searchLexical(raw string, limit int) ([]string, error) {
	hits, err := s.searchLexicalHits(raw, limit)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = h.ID
	}
	return ids, nil
}

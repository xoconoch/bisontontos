package store

import (
	"database/sql"
	"encoding/json"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ExerciseFilters contiene filtros estructurados sobre la metadata pedagógica
// y bibliográfica de los ejercicios. Cada campo admite varios valores unidos
// con OR; campos distintos se combinan con AND.
type ExerciseFilters struct {
	Dominio      []string
	Tema         []string
	Subtema      []string
	Nivel        []string
	Tipo         []string
	Competencia  []string
	PalabraClave []string
	Etiqueta     []string
	Autor        []string
	Titulo       []string
	Editorial    []string
	Licencia     []string
	Idioma       []string
	Anio         []string
	Ejercicio    []string
	Seccion      []string
	Capitulo     []string
}

func (f ExerciseFilters) hasAny() bool {
	for _, list := range [][]string{
		f.Dominio, f.Tema, f.Subtema, f.Nivel, f.Tipo, f.Competencia, f.PalabraClave, f.Etiqueta,
		f.Autor, f.Titulo, f.Editorial, f.Licencia, f.Idioma, f.Anio,
		f.Ejercicio, f.Seccion, f.Capitulo,
	} {
		if len(list) > 0 {
			return true
		}
	}
	return false
}

func (f ExerciseFilters) hasExercise() bool {
	return len(normalizeFilterList(f.Ejercicio)) > 0
}

func normalizeFilterValue(raw string) string {
	return strings.Join(strings.Fields(stripAccents(strings.ToLower(strings.TrimSpace(raw)))), " ")
}

func normalizeFilterList(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, raw := range values {
		v := normalizeFilterValue(raw)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func extractPedString(ped map[string]any, key string) string {
	v, ok := ped[key]
	if !ok {
		return ""
	}
	if s, ok := v.(string); ok {
		return normalizeFilterValue(s)
	}
	return ""
}

func extractPedLabel(ped map[string]any, key string) string {
	v, ok := ped[key]
	if !ok {
		return ""
	}
	if raw, ok := v.(string); ok {
		return strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	}
	return ""
}

func extractPedList(ped map[string]any, key string) string {
	v, ok := ped[key]
	if !ok {
		return ""
	}
	var values []string
	switch t := v.(type) {
	case []any:
		for _, item := range t {
			if s, ok := item.(string); ok {
				if n := normalizeFilterValue(s); n != "" {
					values = append(values, n)
				}
			}
		}
	case string:
		if n := normalizeFilterValue(t); n != "" {
			values = append(values, n)
		}
	}
	if len(values) == 0 {
		return ""
	}
	return "|" + strings.Join(values, "|") + "|"
}

type exerciseMeta struct {
	Dominio       string
	DominioLabel  string
	Tema          string
	TemaLabel     string
	Subtema       string
	Nivel         string
	NivelLabel    string
	Tipo          string
	TipoLabel     string
	Competencias  string
	PalabrasClave string
	Sinonimos     string
	Prerequisitos string
	Etiquetas     string
	Autores       string
	Titulo        string
	Editorial     string
	Licencia      string
	Idioma        string
	IdiomaLabel   string
	Anio          int
	Seccion       string
	Capitulo      string
	TipoEjercicio string
}

func buildExerciseMeta(pedJSON string, m ExerciseMetadata, ident ExerciseIdentification) exerciseMeta {
	var ped map[string]any
	_ = json.Unmarshal([]byte(pedJSON), &ped)
	if ped == nil {
		ped = map[string]any{}
	}
	return exerciseMeta{
		Dominio:       extractPedString(ped, "dominio"),
		DominioLabel:  extractPedLabel(ped, "dominio"),
		Tema:          extractPedString(ped, "tema"),
		TemaLabel:     extractPedLabel(ped, "tema"),
		Subtema:       extractPedString(ped, "subtema"),
		Nivel:         extractPedString(ped, "nivel"),
		NivelLabel:    extractPedLabel(ped, "nivel"),
		Tipo:          extractPedString(ped, "tipo"),
		TipoLabel:     extractPedLabel(ped, "tipo"),
		Competencias:  extractPedList(ped, "competencias"),
		PalabrasClave: extractPedList(ped, "palabras_clave"),
		Sinonimos:     extractPedList(ped, "sinonimos"),
		Prerequisitos: extractPedList(ped, "prerequisitos"),
		Etiquetas:     extractPedList(ped, "etiquetas"),
		Autores:       normalizeFilterValue(m.Authors),
		Titulo:        normalizeFilterValue(m.Title),
		Editorial:     normalizeFilterValue(m.Publisher),
		Licencia:      normalizeFilterValue(m.License),
		Idioma:        normalizeFilterValue(m.OriginalLanguage),
		IdiomaLabel:   strings.TrimSpace(m.OriginalLanguage),
		Anio:          m.Year,
		Seccion:       normalizeFilterValue(ident.Seccion),
		Capitulo:      normalizeFilterValue(ident.Capitulo),
		TipoEjercicio: normalizeFilterValue(ident.TipoEjercicio),
	}
}

func exerciseTrigramText(indexText string, m ExerciseMetadata) string {
	extra := strings.Join([]string{m.Authors, m.Title, m.Publisher, m.Locator, m.License, m.OriginalLanguage}, " ")
	return normalizeFilterValue(indexText + " " + extra)
}

func upsertExerciseQueryIndexTx(tx *sql.Tx, id string, rowid int64, indexText, pedJSON string, m ExerciseMetadata, ident ExerciseIdentification) error {
	meta := buildExerciseMeta(pedJSON, m, ident)
	if _, err := tx.Exec(`INSERT INTO exercise_meta (
		exercise_id, dominio, dominio_label, tema, tema_label, subtema,
		nivel, nivel_label, tipo, tipo_label, competencias, palabras_clave,
		sinonimos, prerequisitos, etiquetas, autores, titulo, editorial, licencia,
		idioma, idioma_label, anio,
		seccion, capitulo, tipo_ejercicio
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	ON CONFLICT(exercise_id) DO UPDATE SET
		dominio=excluded.dominio, dominio_label=excluded.dominio_label,
		tema=excluded.tema, tema_label=excluded.tema_label, subtema=excluded.subtema,
		nivel=excluded.nivel, nivel_label=excluded.nivel_label,
		tipo=excluded.tipo, tipo_label=excluded.tipo_label,
		competencias=excluded.competencias, palabras_clave=excluded.palabras_clave,
		sinonimos=excluded.sinonimos, prerequisitos=excluded.prerequisitos,
		etiquetas=excluded.etiquetas,
		autores=excluded.autores, titulo=excluded.titulo, editorial=excluded.editorial,
		licencia=excluded.licencia, idioma=excluded.idioma,
		idioma_label=excluded.idioma_label, anio=excluded.anio,
		seccion=excluded.seccion, capitulo=excluded.capitulo,
		tipo_ejercicio=excluded.tipo_ejercicio`,
		id, meta.Dominio, meta.DominioLabel, meta.Tema, meta.TemaLabel, meta.Subtema,
		meta.Nivel, meta.NivelLabel, meta.Tipo, meta.TipoLabel,
		meta.Competencias, meta.PalabrasClave, meta.Sinonimos, meta.Prerequisitos,
		meta.Etiquetas, meta.Autores, meta.Titulo, meta.Editorial, meta.Licencia,
		meta.Idioma, meta.IdiomaLabel, meta.Anio,
		meta.Seccion, meta.Capitulo, meta.TipoEjercicio); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM exercise_fts_trigram WHERE rowid=?`, rowid); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO exercise_fts_trigram(rowid, text) VALUES (?, ?)`, rowid, exerciseTrigramText(indexText, m))
	return err
}

// syncExerciseQueryIndexes reconstruye la tabla de filtros y el índice de
// trigramas si no están sincronizados con los ejercicios existentes.
func (s *Store) syncExerciseQueryIndexes() error {
	var exercises, metaCount, trigramCount int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM exercises`).Scan(&exercises); err != nil {
		return err
	}
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM exercise_meta`).Scan(&metaCount); err != nil {
		return err
	}
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM exercise_fts_trigram`).Scan(&trigramCount); err != nil {
		return err
	}
	if exercises == metaCount && exercises == trigramCount {
		return nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM exercise_meta`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM exercise_fts_trigram`); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT rowid, id, katex, summary, pedagogical_json, authors, title, edition, publisher,
		year, locator, url, license, license_url, original_language, attribution,
		seccion, capitulo, tipo_ejercicio FROM exercises`)
	if err != nil {
		return err
	}
	type row struct {
		rowid int64
		id    string
		katex string
		summ  string
		ped   string
		m     ExerciseMetadata
		ident ExerciseIdentification
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.rowid, &r.id, &r.katex, &r.summ, &r.ped,
			&r.m.Authors, &r.m.Title, &r.m.Edition, &r.m.Publisher, &r.m.Year,
			&r.m.Locator, &r.m.URL, &r.m.License, &r.m.LicenseURL,
			&r.m.OriginalLanguage, &r.m.Attribution,
			&r.ident.Seccion, &r.ident.Capitulo, &r.ident.TipoEjercicio); err != nil {
			rows.Close()
			return err
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, r := range all {
		nums, err := loadExerciseNumbers(tx, r.id)
		if err != nil {
			return err
		}
		r.ident.NumerosEjercicio = nums
		indexText := exerciseIndexText(r.katex, r.summ, r.ped)
		if err := upsertExerciseQueryIndexTx(tx, r.id, r.rowid, indexText, r.ped, r.m, r.ident); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func buildExerciseFilterWhere(f ExerciseFilters, exclude string) (string, []any) {
	var clauses []string
	var args []any
	addMultiExact := func(col string, key string, values []string) {
		if key == exclude {
			return
		}
		vals := normalizeFilterList(values)
		if len(vals) == 0 {
			return
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = col + " = ?"
			args = append(args, v)
		}
		clauses = append(clauses, "("+strings.Join(parts, " OR ")+")")
	}
	addLike := func(col string, key string, values []string) {
		if key == exclude {
			return
		}
		vals := normalizeFilterList(values)
		if len(vals) == 0 {
			return
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = col + " LIKE ?"
			args = append(args, "%"+v+"%")
		}
		clauses = append(clauses, "("+strings.Join(parts, " OR ")+")")
	}
	addListContains := func(col string, key string, values []string) {
		if key == exclude {
			return
		}
		vals := normalizeFilterList(values)
		if len(vals) == 0 {
			return
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = col + " LIKE ?"
			args = append(args, "%|"+v+"|%")
		}
		clauses = append(clauses, "("+strings.Join(parts, " OR ")+")")
	}
	addMultiExact("m.dominio", "dominio", f.Dominio)
	addMultiExact("m.tema", "tema", f.Tema)
	addMultiExact("m.subtema", "subtema", f.Subtema)
	addMultiExact("m.nivel", "nivel", f.Nivel)
	addMultiExact("m.tipo", "tipo", f.Tipo)
	addListContains("m.competencias", "competencia", f.Competencia)
	addListContains("m.palabras_clave || m.sinonimos", "palabra_clave", f.PalabraClave)
	addListContains("m.etiquetas", "etiqueta", f.Etiqueta)
	addLike("m.autores", "autor", f.Autor)
	addLike("m.titulo", "titulo", f.Titulo)
	addLike("m.editorial", "editorial", f.Editorial)
	addLike("m.licencia", "licencia", f.Licencia)
	addMultiExact("m.idioma", "idioma", f.Idioma)
	if exclude != "ejercicio" {
		if vals := normalizeFilterList(f.Ejercicio); len(vals) > 0 {
			parts := make([]string, len(vals))
			for i, v := range vals {
				parts[i] = "?"
				args = append(args, normalizeReferenceNumber(v))
			}
			clauses = append(clauses, "EXISTS (SELECT 1 FROM exercise_numbers en WHERE en.exercise_id = m.exercise_id AND en.numero_normalizado IN ("+strings.Join(parts, ",")+"))")
		}
	}
	addMultiExact("m.seccion", "seccion", f.Seccion)
	addMultiExact("m.capitulo", "capitulo", f.Capitulo)
	if exclude != "anio" {
		if vals := normalizeFilterList(f.Anio); len(vals) > 0 {
			parts := make([]string, len(vals))
			for i, v := range vals {
				parts[i] = "m.anio = ?"
				args = append(args, v)
			}
			clauses = append(clauses, "("+strings.Join(parts, " OR ")+")")
		}
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " AND " + strings.Join(clauses, " AND "), args
}

func (s *Store) matchingExerciseIDs(f ExerciseFilters) (map[string]bool, error) {
	where, args := buildExerciseFilterWhere(f, "")
	if where == "" {
		return nil, nil
	}
	rows, err := s.reader().Query(`SELECT m.exercise_id FROM exercise_meta m WHERE 1=1`+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}

func (s *Store) exercisesAllowedIDs(f ExerciseFilters) (map[string]bool, bool, error) {
	if !f.hasAny() {
		return nil, false, nil
	}
	ids, err := s.matchingExerciseIDs(f)
	if err != nil {
		return nil, false, err
	}
	return ids, true, nil
}

func idInSet(allowed map[string]bool, id string) bool {
	return allowed == nil || allowed[id]
}

// searchFuzzyHits usa el índice trigram para candidatos y luego compara tokens
// con distancia de edición para tolerar errores de escritura.
func (s *Store) searchFuzzyHits(raw string, limit int) ([]lexicalHit, error) {
	stems := queryStems(raw)
	if len(stems) == 0 {
		return nil, nil
	}
	type fuzzyTerm struct {
		text  string
		runes []rune
	}
	seenTerms := map[string]bool{}
	var terms []fuzzyTerm
	for _, field := range strings.FieldsFunc(raw, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		tok := normalizeSearchToken(field)
		if utf8.RuneCountInString(tok) >= 3 && !ftsStopwords[tok] && !seenTerms[tok] {
			seenTerms[tok] = true
			terms = append(terms, fuzzyTerm{text: tok, runes: []rune(tok)})
		}
	}
	if len(terms) == 0 {
		return nil, nil
	}
	seenTri := map[string]bool{}
	var tris []string
	for _, term := range terms {
		r := term.runes
		for i := 0; i+3 <= len(r); i++ {
			t := string(r[i : i+3])
			if !seenTri[t] {
				seenTri[t] = true
				tris = append(tris, t)
			}
		}
	}
	if len(tris) == 0 {
		return nil, nil
	}
	if len(tris) > 80 {
		tris = tris[:80]
	}
	quoted := make([]string, len(tris))
	for i, t := range tris {
		quoted[i] = `"` + strings.ReplaceAll(t, `"`, `""`) + `"`
	}
	if limit <= 0 || limit > 1000 {
		limit = 200
	} else if limit > 200 {
		limit = 200
	}
	rows, err := s.reader().Query(`SELECT e.id, f.text FROM exercise_fts_trigram f
		JOIN exercises e ON e.rowid = f.rowid
		WHERE exercise_fts_trigram MATCH ?
		ORDER BY bm25(exercise_fts_trigram)
		LIMIT ?`, strings.Join(quoted, " OR "), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type hit struct {
		id       string
		coverage float64
	}
	var hits []hit
	matchedTerms := make([]bool, len(terms))
	for rows.Next() {
		var id, text string
		if err := rows.Scan(&id, &text); err != nil {
			return nil, err
		}
		seenTokens := map[string]bool{}
		var docTokens []string
		for _, field := range strings.FieldsFunc(text, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}) {
			tok := normalizeSearchToken(field)
			if tok == "" || seenTokens[tok] {
				continue
			}
			seenTokens[tok] = true
			docTokens = append(docTokens, tok)
		}
		for i := range matchedTerms {
			matchedTerms[i] = false
		}
		remaining := len(terms)
		matched := 0
		for _, tok := range docTokens {
			tokLen := utf8.RuneCountInString(tok)
			var tokRunes []rune
			for ti := range terms {
				if matchedTerms[ti] {
					continue
				}
				term := &terms[ti]
				if strings.HasPrefix(tok, term.text) || strings.HasPrefix(term.text, tok) {
					matchedTerms[ti] = true
					matched++
					remaining--
					continue
				}
				if absInt(tokLen-len(term.runes)) > 2 {
					continue
				}
				if tokRunes == nil {
					tokRunes = []rune(tok)
				}
				maxLen := len(term.runes)
				if len(tokRunes) > maxLen {
					maxLen = len(tokRunes)
				}
				if maxLen == 0 {
					continue
				}
				sim := 1 - float64(levenshtein(term.runes, tokRunes))/float64(maxLen)
				if sim >= 0.72 {
					matchedTerms[ti] = true
					matched++
					remaining--
				}
			}
			if remaining == 0 {
				break
			}
		}
		if matched == 0 {
			continue
		}
		hits = append(hits, hit{id: id, coverage: float64(matched) / float64(len(terms))})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].coverage == hits[j].coverage {
			return hits[i].id < hits[j].id
		}
		return hits[i].coverage > hits[j].coverage
	})
	maxHits := len(stems)*40 + 40
	if maxHits > 200 {
		maxHits = 200
	}
	if len(hits) > maxHits {
		hits = hits[:maxHits]
	}
	out := make([]lexicalHit, len(hits))
	for i, h := range hits {
		out[i] = lexicalHit{ID: h.id, Coverage: h.coverage}
	}
	return out, nil
}

func tokenSimilarity(a, b string) float64 {
	if a == b {
		return 1
	}
	if strings.HasPrefix(a, b) || strings.HasPrefix(b, a) {
		return 0.95
	}
	ra, rb := []rune(a), []rune(b)
	maxLen := len(ra)
	if len(rb) > maxLen {
		maxLen = len(rb)
	}
	if maxLen == 0 {
		return 0
	}
	if absInt(len(ra)-len(rb)) > 2 {
		return 0
	}
	dist := levenshtein(ra, rb)
	sim := 1 - float64(dist)/float64(maxLen)
	if sim < 0 {
		return 0
	}
	return sim
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func levenshtein(a, b []rune) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := cur[j-1] + 1
			sub := prev[j-1] + cost
			m := del
			if ins < m {
				m = ins
			}
			if sub < m {
				m = sub
			}
			cur[j] = m
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func (s *Store) combinedLexicalHits(raw string, limit int) ([]lexicalHit, error) {
	if limit <= 0 || limit > 1000 {
		limit = 400
	}
	exact, err := s.searchLexicalHits(raw, limit)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]lexicalHit, 0, len(exact))
	allTermsCovered := false
	for _, h := range exact {
		if h.Coverage >= 0.999 {
			allTermsCovered = true
		}
		seen[h.ID] = true
		out = append(out, h)
	}
	// La búsqueda difusa solo aporta cuando el índice exacto no cubrió todos
	// los términos (errores de escritura u omisiones). Evita trigramas +
	// Levenshtein en cada consulta normal.
	if !allTermsCovered && len(out) < limit {
		fuzzyLimit := limit - len(out)
		if fuzzyLimit > 120 {
			fuzzyLimit = 120
		}
		fuzzy, err := s.searchFuzzyHits(raw, fuzzyLimit)
		if err != nil {
			return nil, err
		}
		for _, h := range fuzzy {
			if seen[h.ID] {
				continue
			}
			seen[h.ID] = true
			out = append(out, h)
			if len(out) >= limit {
				break
			}
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// TextExerciseIDs devuelve los ids que coinciden léxicamente (con fuzzy) con
// el texto, usado para facetas contextualizadas.
func (s *Store) TextExerciseIDs(raw string) (map[string]bool, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	hits, err := s.combinedLexicalHits(raw, 1000)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]bool, len(hits))
	for _, h := range hits {
		ids[h.ID] = true
	}
	return ids, nil
}

func randomOrderKey(seed, id string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(seed))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(id))
	return h.Sum64()
}

func normalizeExerciseOrder(order string) string {
	switch strings.ToLower(strings.TrimSpace(order)) {
	case "canonico":
		return "canonico"
	case "aleatorio":
		return "aleatorio"
	default:
		return "similitud"
	}
}

type canonicalExerciseKey struct {
	titulo   string
	capitulo string
	seccion  string
	numero   string
}

func (s *Store) loadCanonicalKeys(ids []string) (map[string]canonicalExerciseKey, error) {
	keys := make(map[string]canonicalExerciseKey, len(ids))
	for start := 0; start < len(ids); start += 400 {
		end := start + 400
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}
		rows, err := s.reader().Query(`SELECT e.id, m.titulo, m.capitulo, m.seccion,
			COALESCE((SELECT n.numero FROM exercise_numbers n
				WHERE n.exercise_id = e.id
				ORDER BY n.orden ASC, n.numero_normalizado ASC LIMIT 1), '')
			FROM exercises e JOIN exercise_meta m ON m.exercise_id = e.id
			WHERE e.id IN (`+strings.Join(placeholders, ",")+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			var key canonicalExerciseKey
			if err := rows.Scan(&id, &key.titulo, &key.capitulo, &key.seccion, &key.numero); err != nil {
				rows.Close()
				return nil, err
			}
			keys[id] = key
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return keys, nil
}

func naturalCompare(a, b string) int {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		ca, cb := a[i], b[j]
		if ca >= '0' && ca <= '9' && cb >= '0' && cb <= '9' {
			ie := i
			for ie < len(a) && a[ie] >= '0' && a[ie] <= '9' {
				ie++
			}
			je := j
			for je < len(b) && b[je] >= '0' && b[je] <= '9' {
				je++
			}
			na := strings.TrimLeft(a[i:ie], "0")
			if na == "" {
				na = "0"
			}
			nb := strings.TrimLeft(b[j:je], "0")
			if nb == "" {
				nb = "0"
			}
			if len(na) != len(nb) {
				if len(na) < len(nb) {
					return -1
				}
				return 1
			}
			if na != nb {
				if na < nb {
					return -1
				}
				return 1
			}
			i, j = ie, je
			continue
		}
		if ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
		i++
		j++
	}
	if i < len(a) {
		return 1
	}
	if j < len(b) {
		return -1
	}
	return 0
}

func compareCanonicalField(a, b string) int {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" && b == "" {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	return naturalCompare(a, b)
}

func compareCanonicalKeys(a, b canonicalExerciseKey) int {
	if c := compareCanonicalField(a.titulo, b.titulo); c != 0 {
		return c
	}
	if c := compareCanonicalField(a.capitulo, b.capitulo); c != 0 {
		return c
	}
	if c := compareCanonicalField(a.seccion, b.seccion); c != 0 {
		return c
	}
	return compareCanonicalField(a.numero, b.numero)
}

// orderExerciseIDs ordena una lista de ids según el orden solicitado. Para
// similitud devuelve una copia sin alterar el ranking de entrada.
func (s *Store) orderExerciseIDs(ids []string, order, seed string) ([]string, error) {
	ordered := append([]string(nil), ids...)
	switch normalizeExerciseOrder(order) {
	case "aleatorio":
		if seed == "" {
			seed = strconv.FormatInt(time.Now().UnixNano(), 10)
		}
		sort.SliceStable(ordered, func(i, j int) bool {
			ki := randomOrderKey(seed, ordered[i])
			kj := randomOrderKey(seed, ordered[j])
			if ki != kj {
				return ki < kj
			}
			return ordered[i] < ordered[j]
		})
	case "canonico":
		keys, err := s.loadCanonicalKeys(ordered)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(ordered, func(i, j int) bool {
			if c := compareCanonicalKeys(keys[ordered[i]], keys[ordered[j]]); c != 0 {
				return c < 0
			}
			return ordered[i] < ordered[j]
		})
	}
	return ordered, nil
}

func rankByOrderedIDs(ids []string) map[string]int {
	rank := make(map[string]int, len(ids))
	for i, id := range ids {
		rank[id] = i
	}
	return rank
}

// BrowseExercises lista ejercicios aplicando filtros y orden canónico
// (título, capítulo, sección y número) o aleatorio. Si hay filtro de
// ejercicio, muestra primero todas las coincidencias primarias y luego los
// ejercicios que enlazan a alguna.
func (s *Store) BrowseExercises(opts ExerciseSearchOptions) ([]ExerciseResult, bool, error) {
	items, total, err := s.BrowseExercisesPage(opts)
	if err != nil {
		return nil, false, err
	}
	return items, total > opts.Offset+opts.Limit, nil
}

func (s *Store) BrowseExercisesPage(opts ExerciseSearchOptions) ([]ExerciseResult, int, error) {
	if opts.Limit <= 0 {
		opts.Limit = 20
	}
	if opts.Limit > 100 {
		opts.Limit = 100
	}
	if opts.Offset < 0 {
		opts.Offset = 0
	}
	where, args := buildExerciseFilterWhere(opts.Filters, "")
	query := `SELECT e.id FROM exercises e JOIN exercise_meta m ON m.exercise_id = e.id WHERE 1=1` + where
	query += ` ORDER BY e.updated_at DESC, e.id ASC`
	rows, err := s.reader().Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	var rawIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, 0, err
		}
		rawIDs = append(rawIDs, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	rows.Close()

	// Sin texto de búsqueda, similitud cae a orden canónico.
	browseOrder := normalizeExerciseOrder(opts.Order)
	if browseOrder == "similitud" {
		browseOrder = "canonico"
	}
	rawIDs, err = s.orderExerciseIDs(rawIDs, browseOrder, opts.RandomSeed)
	if err != nil {
		return nil, 0, err
	}

	ids := rawIDs
	if opts.Filters.hasExercise() && len(rawIDs) > 0 {
		primarySet := make(map[string]bool, len(rawIDs))
		for _, id := range rawIDs {
			primarySet[id] = true
		}
		linkedSet := map[string]bool{}
		for start := 0; start < len(rawIDs); start += 500 {
			end := start + 500
			if end > len(rawIDs) {
				end = len(rawIDs)
			}
			chunk := rawIDs[start:end]
			placeholders := make([]string, len(chunk))
			refArgs := make([]any, len(chunk))
			for i, id := range chunk {
				placeholders[i] = "?"
				refArgs[i] = id
			}
			refRows, err := s.reader().Query(`SELECT DISTINCT e.id
				FROM exercise_references r JOIN exercises e ON e.id = r.source_id
				WHERE r.target_id IN (`+strings.Join(placeholders, ",")+`)`, refArgs...)
			if err != nil {
				return nil, 0, err
			}
			for refRows.Next() {
				var id string
				if err := refRows.Scan(&id); err != nil {
					refRows.Close()
					return nil, 0, err
				}
				if primarySet[id] {
					continue
				}
				linkedSet[id] = true
			}
			if err := refRows.Err(); err != nil {
				refRows.Close()
				return nil, 0, err
			}
			refRows.Close()
		}
		linkedIDs := make([]string, 0, len(linkedSet))
		for id := range linkedSet {
			linkedIDs = append(linkedIDs, id)
		}
		linkedIDs, err = s.orderExerciseIDs(linkedIDs, browseOrder, opts.RandomSeed)
		if err != nil {
			return nil, 0, err
		}
		ids = append(append([]string{}, rawIDs...), linkedIDs...)
	}
	total := len(ids)
	pageIDs := []string{}
	if opts.Offset < len(ids) {
		end := opts.Offset + opts.Limit
		if end > len(ids) {
			end = len(ids)
		}
		pageIDs = ids[opts.Offset:end]
	}
	results := make([]ExerciseResult, 0, len(pageIDs))
	for _, id := range pageIDs {
		ex, err := s.GetExercise(id)
		if err != nil {
			continue
		}
		results = append(results, ExerciseResult{Exercise: *ex})
	}
	return results, total, nil
}

// SearchExercisesLexical busca solo por léxico/fuzzy (sin servicio ML).
func (s *Store) SearchExercisesLexical(opts ExerciseSearchOptions) ([]ExerciseResult, bool, error) {
	items, total, err := s.SearchExercisesLexicalPage(opts)
	if err != nil {
		return nil, false, err
	}
	return items, total > opts.Offset+opts.Limit, nil
}

func (s *Store) SearchExercisesLexicalPage(opts ExerciseSearchOptions) ([]ExerciseResult, int, error) {
	if opts.Limit <= 0 {
		opts.Limit = 20
	}
	if opts.Limit > 100 {
		opts.Limit = 100
	}
	if opts.Offset < 0 {
		opts.Offset = 0
	}
	if strings.TrimSpace(opts.QueryText) == "" {
		items, total, err := s.BrowseExercisesPage(opts)
		return items, total, err
	}
	allowed, hasFilter, err := s.exercisesAllowedIDs(opts.Filters)
	if err != nil {
		return nil, 0, err
	}
	if hasFilter && len(allowed) == 0 {
		return []ExerciseResult{}, 0, nil
	}
	hits, err := s.combinedLexicalHits(opts.QueryText, 1000)
	if err != nil {
		return nil, 0, err
	}
	items := make([]ExerciseResult, 0, len(hits))
	for _, h := range hits {
		if opts.SeedID != "" && h.ID == opts.SeedID {
			continue
		}
		if !idInSet(allowed, h.ID) {
			continue
		}
		ex, err := s.GetExercise(h.ID)
		if err != nil {
			continue
		}
		sim := clamp01(h.Coverage)
		items = append(items, ExerciseResult{
			Exercise: *ex, Distance: 1 - sim, Similarity: sim,
		})
	}
	order := normalizeExerciseOrder(opts.Order)
	if order == "canonico" || order == "aleatorio" {
		ids := make([]string, len(items))
		for i := range items {
			ids[i] = items[i].ID
		}
		ordered, err := s.orderExerciseIDs(ids, order, opts.RandomSeed)
		if err != nil {
			return nil, 0, err
		}
		rank := rankByOrderedIDs(ordered)
		sort.SliceStable(items, func(i, j int) bool {
			return rank[items[i].ID] < rank[items[j].ID]
		})
	}
	total := len(items)
	end := opts.Offset + opts.Limit
	if end > len(items) {
		end = len(items)
	}
	page := []ExerciseResult{}
	if opts.Offset < len(items) {
		page = items[opts.Offset:end]
	}
	return page, total, nil
}

// ExerciseCounts devuelve el total de números de ejercicio (contando cada
// número dentro de tarjetas colapsadas) y el total de tarjetas.
func (s *Store) ExerciseCounts() (ejercicios, tarjetas int, err error) {
	err = s.reader().QueryRow(`SELECT
		(SELECT COUNT(*) FROM exercise_numbers),
		(SELECT COUNT(*) FROM exercises)`).Scan(&ejercicios, &tarjetas)
	return ejercicios, tarjetas, err
}

// ExerciseFacets calcula conteos disyuntivos por dominio, tema, nivel, tipo e
// idioma aplicando los demás filtros activos.
func (s *Store) ExerciseFacets(filters ExerciseFilters, texto string) (map[string]map[string]int, error) {
	var allowed map[string]bool
	if strings.TrimSpace(texto) != "" {
		var err error
		allowed, err = s.TextExerciseIDs(texto)
		if err != nil {
			return nil, err
		}
	}
	facets := map[string]map[string]int{
		"dominios": {}, "temas": {}, "niveles": {}, "tipos": {}, "idiomas": {},
	}
	type facetDef struct {
		key   string
		field string
		label string
		excl  string
	}
	defs := []facetDef{
		{"dominios", "dominio", "dominio_label", "dominio"},
		{"temas", "tema", "tema_label", "tema"},
		{"niveles", "nivel", "nivel_label", "nivel"},
		{"tipos", "tipo", "tipo_label", "tipo"},
		{"idiomas", "idioma", "idioma_label", "idioma"},
	}
	for _, def := range defs {
		where, args := buildExerciseFilterWhere(filters, def.excl)
		query := `SELECT CASE WHEN m.` + def.label + ` != '' THEN m.` + def.label + ` ELSE m.` + def.field + ` END, COUNT(*) FROM exercise_meta m WHERE m.` + def.field + ` != ''`
		if allowed != nil {
			if len(allowed) == 0 {
				continue
			}
			ids := make([]string, 0, len(allowed))
			for id := range allowed {
				ids = append(ids, id)
			}
			placeholders := make([]string, len(ids))
			for i, id := range ids {
				placeholders[i] = "?"
				args = append(args, id)
			}
			query += ` AND m.exercise_id IN (` + strings.Join(placeholders, ",") + `)`
		}
		query += where + ` GROUP BY m.` + def.field + ` ORDER BY COUNT(*) DESC, m.` + def.field + ` ASC`
		rows, err := s.reader().Query(query, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var value string
			var count int
			if err := rows.Scan(&value, &count); err != nil {
				rows.Close()
				return nil, err
			}
			facets[def.key][value] = count
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return facets, nil
}

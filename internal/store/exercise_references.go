package store

import (
	"database/sql"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type ExerciseIdentification struct {
	NumerosEjercicio []string `json:"numeros_ejercicio"`
	Seccion          string   `json:"seccion"`
	Capitulo         string   `json:"capitulo"`
	TipoEjercicio    string   `json:"tipo_ejercicio"`
}

type ExerciseReference struct {
	Texto                   string   `json:"texto"`
	Inicio                  int      `json:"inicio"`
	Fin                     int      `json:"fin"`
	Origen                  string   `json:"origen"`
	DestinoID               string   `json:"destino_id,omitempty"`
	DestinoIDExterno        string   `json:"destino_id_externo,omitempty"`
	DestinoTitulo           string   `json:"destino_titulo,omitempty"`
	DestinoNumerosEjercicio []string `json:"destino_numeros_ejercicio,omitempty"`
	DestinoSeccion          string   `json:"destino_seccion,omitempty"`
	DestinoCapitulo         string   `json:"destino_capitulo,omitempty"`
	DestinoTipoEjercicio    string   `json:"destino_tipo_ejercicio,omitempty"`
}

type ExerciseRelation struct {
	ID                      int64    `json:"id"`
	Origen                  string   `json:"origen"`
	Texto                   string   `json:"texto"`
	Inicio                  int      `json:"inicio"`
	Fin                     int      `json:"fin"`
	Resuelta                bool     `json:"resuelta"`
	DestinoID               string   `json:"destino_id,omitempty"`
	DestinoIDExterno        string   `json:"destino_id_externo,omitempty"`
	DestinoTitulo           string   `json:"destino_titulo,omitempty"`
	DestinoNumerosEjercicio []string `json:"destino_numeros_ejercicio,omitempty"`
	DestinoSeccion          string   `json:"destino_seccion,omitempty"`
	DestinoCapitulo         string   `json:"destino_capitulo,omitempty"`
	DestinoTipoEjercicio    string   `json:"destino_tipo_ejercicio,omitempty"`
}

type referenceKey struct {
	Titulo  string
	Seccion string
	Numero  string
}

func (k referenceKey) complete() bool {
	return k.Titulo != "" && k.Seccion != "" && k.Numero != ""
}

type sqlQueryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

func loadExerciseNumbers(q sqlQueryer, exerciseID string) ([]string, error) {
	rows, err := q.Query(`SELECT numero FROM exercise_numbers WHERE exercise_id=? ORDER BY orden ASC, numero ASC`, exerciseID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func loadExerciseNumbersByIDs(q sqlQueryer, ids []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	seen := map[string]bool{}
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	for start := 0; start < len(unique); start += 400 {
		end := start + 400
		if end > len(unique) {
			end = len(unique)
		}
		chunk := unique[start:end]
		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}
		rows, err := q.Query(`SELECT exercise_id, numero FROM exercise_numbers
			WHERE exercise_id IN (`+strings.Join(placeholders, ",")+`)
			ORDER BY exercise_id ASC, orden ASC, numero ASC`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, n string
			if err := rows.Scan(&id, &n); err != nil {
				_ = rows.Close()
				return nil, err
			}
			out[id] = append(out[id], n)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}
	return out, nil
}

type parsedReference struct {
	RawText         string
	Start           int
	End             int
	Kind            string
	ExpectedTitulo  string
	ExpectedSeccion string
	ExpectedNumero  string
	ExpectedNumeros []string
}

const (
	referenceNumberPattern = `\d+(?:\s*\(\s*[A-Za-z]\s*\))?`
	referenceRangeSep      = `(?:\s*(?:–|—|-)\s*|\s+(?:a|al)\s+)`
	referenceItemPattern   = `(?:` + referenceNumberPattern + referenceRangeSep + referenceNumberPattern + `|` + referenceNumberPattern + `)`
	referenceListSep       = `(?:\s*,\s*(?:(?:y|e|o|u)\s+)?|\s+(?:y|e|o|u)\s+)`
)

var (
	exerciseMathSpanRE    = regexp.MustCompile(`(?s)\\\(.*?\\\)|\\\[.*?\\\]`)
	previousReferenceRE   = regexp.MustCompile(`(?i)\b(?:ejercicio|expresi[oó]n|resultado|funci[oó]n|inciso|problema)\s+anterior\b`)
	explicitReferenceRE   = regexp.MustCompile(`(?i)\b(?:ejercicio|problema)\s+(` + referenceNumberPattern + `)`)
	listReferenceRE       = regexp.MustCompile(`(?i)\b(?:ejercicios|problemas)\s+(` + referenceItemPattern + `(?:` + referenceListSep + referenceItemPattern + `)*)`)
	listItemRE            = regexp.MustCompile(`(?i)` + referenceItemPattern)
	rangeItemRE           = regexp.MustCompile(`(?i)^\s*(\d+)\s*(?:–|—|-|\s+(?:a|al)\s+)\s*(\d+)\s*$`)
	exerciseNumberParenRE = regexp.MustCompile(`\s*\(\s*([a-z])\s*\)`)
)

func normalizeReferenceNumber(raw string) string {
	v := normalizeFilterValue(raw)
	v = exerciseNumberParenRE.ReplaceAllString(v, "($1)")
	return v
}

func plainTextByteSegments(s string) [][2]int {
	spans := exerciseMathSpanRE.FindAllStringIndex(s, -1)
	if len(spans) == 0 {
		return [][2]int{{0, len(s)}}
	}
	out := make([][2]int, 0, len(spans)+1)
	cursor := 0
	for _, span := range spans {
		if span[0] > cursor {
			out = append(out, [2]int{cursor, span[0]})
		}
		if span[1] > cursor {
			cursor = span[1]
		}
	}
	if cursor < len(s) {
		out = append(out, [2]int{cursor, len(s)})
	}
	return out
}

func parseListReferenceNumbers(expr string) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(raw string) {
		n := normalizeReferenceNumber(raw)
		if n == "" || seen[n] {
			return
		}
		seen[n] = true
		out = append(out, n)
	}
	for _, item := range listItemRE.FindAllString(expr, -1) {
		item = strings.TrimSpace(item)
		if m := rangeItemRE.FindStringSubmatch(item); len(m) == 3 {
			a, errA := strconv.Atoi(m[1])
			b, errB := strconv.Atoi(m[2])
			if errA == nil && errB == nil && a > 0 && b > 0 {
				if a <= b {
					for n := a; n <= b; n++ {
						add(strconv.Itoa(n))
					}
				} else {
					for n := a; n >= b; n-- {
						add(strconv.Itoa(n))
					}
				}
				continue
			}
		}
		add(item)
	}
	return out
}

func parseExerciseReferences(katex, title string, ident ExerciseIdentification) []parsedReference {
	expectedTitulo := normalizeFilterValue(title)
	expectedSeccion := normalizeFilterValue(ident.Seccion)
	var previousNumero string
	minNumero := 0
	for _, raw := range ident.NumerosEjercicio {
		n, err := strconv.Atoi(normalizeReferenceNumber(raw))
		if err == nil && n > 0 && (minNumero == 0 || n < minNumero) {
			minNumero = n
		}
	}
	if minNumero > 1 {
		previousNumero = strconv.Itoa(minNumero - 1)
	}
	if expectedTitulo == "" || expectedSeccion == "" {
		return nil
	}
	type candidate struct {
		start, end      int
		kind            string
		expectedNumero  string
		expectedNumeros []string
	}
	var candidates []candidate
	for _, seg := range plainTextByteSegments(katex) {
		segment := katex[seg[0]:seg[1]]
		for _, m := range previousReferenceRE.FindAllStringIndex(segment, -1) {
			if previousNumero == "" {
				continue
			}
			candidates = append(candidates, candidate{
				start: seg[0] + m[0], end: seg[0] + m[1],
				kind: "previous", expectedNumero: previousNumero,
			})
		}
		for _, m := range explicitReferenceRE.FindAllStringSubmatchIndex(segment, -1) {
			if len(m) < 4 || m[2] < 0 {
				continue
			}
			numero := normalizeReferenceNumber(segment[m[2]:m[3]])
			if numero == "" {
				continue
			}
			candidates = append(candidates, candidate{
				start: seg[0] + m[0], end: seg[0] + m[1],
				kind: "explicit", expectedNumero: numero,
			})
		}
		for _, m := range listReferenceRE.FindAllStringSubmatchIndex(segment, -1) {
			if len(m) < 4 || m[2] < 0 {
				continue
			}
			numeros := parseListReferenceNumbers(segment[m[2]:m[3]])
			if len(numeros) == 0 {
				continue
			}
			candidates = append(candidates, candidate{
				start: seg[0] + m[0], end: seg[0] + m[1],
				kind: "list", expectedNumero: strings.Join(numeros, ","),
				expectedNumeros: numeros,
			})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].start != candidates[j].start {
			return candidates[i].start < candidates[j].start
		}
		return candidates[i].end < candidates[j].end
	})
	var refs []parsedReference
	for _, c := range candidates {
		raw := katex[c.start:c.end]
		startRune := utf8.RuneCountInString(katex[:c.start])
		endRune := startRune + utf8.RuneCountInString(raw)
		refs = append(refs, parsedReference{
			RawText: raw, Start: startRune, End: endRune, Kind: c.kind,
			ExpectedTitulo: expectedTitulo, ExpectedSeccion: expectedSeccion,
			ExpectedNumero: c.expectedNumero, ExpectedNumeros: c.expectedNumeros,
		})
	}
	return refs
}

func replaceExerciseReferencesTx(tx *sql.Tx, exerciseID, katex, title string, ident ExerciseIdentification) (map[referenceKey]bool, error) {
	if _, err := tx.Exec(`DELETE FROM exercise_references WHERE source_id=? AND kind != 'manual'`, exerciseID); err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	keys := map[referenceKey]bool{}
	for _, ref := range parseExerciseReferences(katex, title, ident) {
		if _, err := tx.Exec(`INSERT INTO exercise_references (
			source_id, target_id, raw_text, start_pos, end_pos, kind,
			expected_titulo, expected_seccion, expected_numero, created_at
		) VALUES (?,NULL,?,?,?,?,?,?,?,?)`,
			exerciseID, ref.RawText, ref.Start, ref.End, ref.Kind,
			ref.ExpectedTitulo, ref.ExpectedSeccion, ref.ExpectedNumero, now); err != nil {
			return nil, err
		}
		if ref.Kind != "list" {
			keys[referenceKey{Titulo: ref.ExpectedTitulo, Seccion: ref.ExpectedSeccion, Numero: ref.ExpectedNumero}] = true
		}
	}
	return keys, nil
}

func (s *Store) resolvePendingReferenceKeyTx(tx *sql.Tx, key referenceKey) error {
	if !key.complete() {
		return nil
	}
	rows, err := tx.Query(`SELECT DISTINCT e.id FROM exercises e
		JOIN exercise_meta m ON m.exercise_id = e.id
		JOIN exercise_numbers en ON en.exercise_id = e.id
		WHERE m.titulo=? AND m.seccion=? AND en.numero_normalizado=?
		LIMIT 2`, key.Titulo, key.Seccion, key.Numero)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if len(ids) != 1 {
		return nil
	}
	targetID := ids[0]
	_, err = tx.Exec(`UPDATE exercise_references SET target_id=?
		WHERE target_id IS NULL AND expected_titulo=? AND expected_seccion=? AND expected_numero=?
		AND source_id != ?`, targetID, key.Titulo, key.Seccion, key.Numero, targetID)
	return err
}

func (s *Store) resolveReferenceKeysTx(tx *sql.Tx, keys map[referenceKey]bool) error {
	for key := range keys {
		if err := s.resolvePendingReferenceKeyTx(tx, key); err != nil {
			return err
		}
	}
	return nil
}

func identificationReferenceKeys(title string, ident ExerciseIdentification) []referenceKey {
	titulo := normalizeFilterValue(title)
	seccion := normalizeFilterValue(ident.Seccion)
	keys := make([]referenceKey, 0, len(ident.NumerosEjercicio))
	seen := map[string]bool{}
	for _, raw := range ident.NumerosEjercicio {
		numero := normalizeReferenceNumber(raw)
		if numero == "" || seen[numero] {
			continue
		}
		seen[numero] = true
		keys = append(keys, referenceKey{Titulo: titulo, Seccion: seccion, Numero: numero})
	}
	return keys
}

func clearMismatchedTargetReferencesTx(tx *sql.Tx, targetID string, keys []referenceKey) error {
	if len(keys) == 0 {
		_, err := tx.Exec(`UPDATE exercise_references SET target_id=NULL WHERE target_id=?`, targetID)
		return err
	}
	parts := make([]string, len(keys))
	args := make([]any, 0, len(keys)*3+1)
	args = append(args, targetID)
	for i, key := range keys {
		parts[i] = "(expected_titulo=? AND expected_seccion=? AND expected_numero=?)"
		args = append(args, key.Titulo, key.Seccion, key.Numero)
	}
	_, err := tx.Exec(`UPDATE exercise_references SET target_id=NULL
		WHERE target_id=? AND NOT (`+strings.Join(parts, " OR ")+`)`, args...)
	return err
}

type rawReferenceRow struct {
	ID                      int64
	Kind                    string
	Texto                   string
	Inicio                  int
	Fin                     int
	DestinoID               string
	DestinoIDExterno        string
	DestinoTitulo           string
	DestinoNumerosEjercicio []string
	DestinoSeccion          string
	DestinoCapitulo         string
	DestinoTipoEjercicio    string
	ExpectedTitulo          string
	ExpectedSeccion         string
	ExpectedNumero          string
}

func (s *Store) loadExerciseReferences(id string) ([]ExerciseReference, []RelatedExercise, error) {
	rows, err := s.reader().Query(`SELECT r.id, r.kind, r.raw_text, r.start_pos, r.end_pos,
		COALESCE(e.id,''), COALESCE(e.external_id,''), COALESCE(e.title,''),
		COALESCE(e.seccion,''), COALESCE(e.capitulo,''), COALESCE(e.tipo_ejercicio,''),
		r.expected_titulo, r.expected_seccion, r.expected_numero
		FROM exercise_references r
		LEFT JOIN exercises e ON e.id = r.target_id
		WHERE r.source_id=? AND (r.target_id IS NOT NULL OR r.kind='list')
		ORDER BY r.start_pos ASC, r.id ASC`, id)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	var all []rawReferenceRow
	for rows.Next() {
		var r rawReferenceRow
		if err := rows.Scan(&r.ID, &r.Kind, &r.Texto, &r.Inicio, &r.Fin,
			&r.DestinoID, &r.DestinoIDExterno, &r.DestinoTitulo,
			&r.DestinoSeccion, &r.DestinoCapitulo, &r.DestinoTipoEjercicio,
			&r.ExpectedTitulo, &r.ExpectedSeccion, &r.ExpectedNumero); err != nil {
			return nil, nil, err
		}
		if r.Kind == "list" {
			r.DestinoTitulo = r.ExpectedTitulo
			r.DestinoSeccion = r.ExpectedSeccion
			for _, numero := range strings.Split(r.ExpectedNumero, ",") {
				if numero = strings.TrimSpace(numero); numero != "" {
					r.DestinoNumerosEjercicio = append(r.DestinoNumerosEjercicio, numero)
				}
			}
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	_ = rows.Close()
	if len(all) > 0 {
		targetIDs := make([]string, 0, len(all))
		for _, r := range all {
			if r.DestinoID != "" {
				targetIDs = append(targetIDs, r.DestinoID)
			}
		}
		numMap, err := loadExerciseNumbersByIDs(s.reader(), targetIDs)
		if err != nil {
			return nil, nil, err
		}
		for i := range all {
			if all[i].Kind == "list" {
				continue
			}
			all[i].DestinoNumerosEjercicio = numMap[all[i].DestinoID]
		}
	}

	type span struct{ start, end int }
	var manualInline []span
	for _, r := range all {
		if r.Kind == "manual" && r.Fin > r.Inicio && r.Texto != "" {
			manualInline = append(manualInline, span{r.Inicio, r.Fin})
		}
	}
	overlapsManual := func(r rawReferenceRow) bool {
		if r.Kind == "manual" {
			return false
		}
		for _, m := range manualInline {
			if r.Inicio < m.end && m.start < r.Fin {
				return true
			}
		}
		return false
	}
	refs := []ExerciseReference{}
	related := []RelatedExercise{}
	inlineTargets := map[string]bool{}
	relatedSeen := map[string]bool{}
	for _, r := range all {
		inline := r.Texto != "" && r.Fin > r.Inicio
		if r.Kind == "manual" && inline {
			// La manual reemplaza cualquier automática solapada.
		} else if !inline || overlapsManual(r) {
			if r.Kind == "manual" && r.DestinoID != "" && !relatedSeen[r.DestinoID] {
				relatedSeen[r.DestinoID] = true
				related = append(related, RelatedExercise{
					ID: r.DestinoID, ExternalID: r.DestinoIDExterno, Title: r.DestinoTitulo,
					NumerosEjercicio: r.DestinoNumerosEjercicio, Seccion: r.DestinoSeccion,
					Capitulo: r.DestinoCapitulo, TipoEjercicio: r.DestinoTipoEjercicio,
				})
			}
			continue
		}
		origen := "automatica"
		if r.Kind == "manual" {
			origen = "manual"
		}
		refs = append(refs, ExerciseReference{
			Texto: r.Texto, Inicio: r.Inicio, Fin: r.Fin, Origen: origen,
			DestinoID: r.DestinoID, DestinoIDExterno: r.DestinoIDExterno, DestinoTitulo: r.DestinoTitulo,
			DestinoNumerosEjercicio: r.DestinoNumerosEjercicio, DestinoSeccion: r.DestinoSeccion,
			DestinoCapitulo: r.DestinoCapitulo, DestinoTipoEjercicio: r.DestinoTipoEjercicio,
		})
		inlineTargets[r.DestinoID] = true
	}
	filteredRelated := related[:0]
	for _, rel := range related {
		if inlineTargets[rel.ID] {
			continue
		}
		filteredRelated = append(filteredRelated, rel)
	}
	if filteredRelated == nil {
		filteredRelated = []RelatedExercise{}
	}
	return refs, filteredRelated, nil
}

type runeSpan struct {
	Start int
	End   int
}

func findTextOccurrencesInPlain(katex, needle string) []runeSpan {
	if needle == "" {
		return nil
	}
	var out []runeSpan
	for _, seg := range plainTextByteSegments(katex) {
		segment := katex[seg[0]:seg[1]]
		searchFrom := 0
		for searchFrom <= len(segment) {
			idx := strings.Index(segment[searchFrom:], needle)
			if idx < 0 {
				break
			}
			startByte := seg[0] + searchFrom + idx
			startRune := utf8.RuneCountInString(katex[:startByte])
			out = append(out, runeSpan{Start: startRune, End: startRune + utf8.RuneCountInString(needle)})
			searchFrom += idx + len(needle)
			if searchFrom > len(segment) {
				break
			}
		}
	}
	return out
}

func chooseOccurrence(spans []runeSpan, occurrence int, oldStart int) (runeSpan, bool) {
	if len(spans) == 0 {
		return runeSpan{}, false
	}
	if occurrence > 0 {
		if occurrence > len(spans) {
			return runeSpan{}, false
		}
		return spans[occurrence-1], true
	}
	best := spans[0]
	bestDist := absInt(best.Start - oldStart)
	for _, s := range spans[1:] {
		if d := absInt(s.Start - oldStart); d < bestDist {
			best = s
			bestDist = d
		}
	}
	return best, true
}

func (s *Store) reanchorManualReferencesTx(tx *sql.Tx, sourceID, katex string) error {
	rows, err := tx.Query(`SELECT id, raw_text, start_pos FROM exercise_references
		WHERE source_id=? AND kind='manual' AND raw_text != ''`, sourceID)
	if err != nil {
		return err
	}
	type manualRow struct {
		id       int64
		texto    string
		oldStart int
	}
	var manual []manualRow
	for rows.Next() {
		var r manualRow
		if err := rows.Scan(&r.id, &r.texto, &r.oldStart); err != nil {
			_ = rows.Close()
			return err
		}
		manual = append(manual, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for _, r := range manual {
		spans := findTextOccurrencesInPlain(katex, r.texto)
		if span, ok := chooseOccurrence(spans, 0, r.oldStart); ok {
			if _, err := tx.Exec(`UPDATE exercise_references SET start_pos=?, end_pos=? WHERE id=?`,
				span.Start, span.End, r.id); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(`UPDATE exercise_references SET start_pos=0, end_pos=0 WHERE id=?`, r.id); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) ListExerciseRelationsAdmin(sourceID string) ([]ExerciseRelation, error) {
	if _, err := s.GetExercise(sourceID); err != nil {
		return nil, err
	}
	rows, err := s.reader().Query(`SELECT r.id, r.kind, r.raw_text, r.start_pos, r.end_pos, r.target_id,
		COALESCE(e.external_id,''), COALESCE(e.title,''),
		COALESCE(e.seccion,''), COALESCE(e.capitulo,''), COALESCE(e.tipo_ejercicio,'')
		FROM exercise_references r
		LEFT JOIN exercises e ON e.id = r.target_id
		WHERE r.source_id=?
		ORDER BY CASE WHEN r.kind='manual' THEN 0 ELSE 1 END, r.start_pos ASC, r.id ASC`, sourceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []ExerciseRelation{}
	targetIDs := []string{}
	for rows.Next() {
		var r ExerciseRelation
		var targetID sql.NullString
		if err := rows.Scan(&r.ID, &r.Origen, &r.Texto, &r.Inicio, &r.Fin, &targetID,
			&r.DestinoIDExterno, &r.DestinoTitulo,
			&r.DestinoSeccion, &r.DestinoCapitulo, &r.DestinoTipoEjercicio); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if r.Origen != "manual" {
			r.Origen = "automatica"
		}
		if targetID.Valid {
			r.Resuelta = true
			r.DestinoID = targetID.String
			targetIDs = append(targetIDs, targetID.String)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	if len(targetIDs) > 0 {
		numMap, err := loadExerciseNumbersByIDs(s.reader(), targetIDs)
		if err != nil {
			return nil, err
		}
		for i := range out {
			if out[i].DestinoID != "" {
				out[i].DestinoNumerosEjercicio = numMap[out[i].DestinoID]
			}
		}
	}
	return out, nil
}

func (s *Store) AddManualExerciseRelation(sourceID, targetID, texto string, occurrence int) (int64, error) {
	source, err := s.GetExercise(sourceID)
	if err != nil {
		return 0, err
	}
	if _, err := s.GetExercise(targetID); err != nil {
		return 0, err
	}
	if sourceID == targetID {
		return 0, errors.New("un ejercicio no puede relacionarse consigo mismo")
	}
	texto = strings.TrimSpace(texto)
	start, end := 0, 0
	if texto != "" {
		if occurrence <= 0 {
			occurrence = 1
		}
		spans := findTextOccurrencesInPlain(source.Katex, texto)
		if occurrence > len(spans) {
			return 0, errors.New("el texto indicado no aparece en el enunciado")
		}
		start, end = spans[occurrence-1].Start, spans[occurrence-1].End
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.DB.Exec(`INSERT INTO exercise_references (
		source_id, target_id, raw_text, start_pos, end_pos, kind,
		expected_titulo, expected_seccion, expected_numero, created_at
	) VALUES (?,?,?,?,?,'manual','','','',?)`,
		sourceID, targetID, texto, start, end, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteManualExerciseRelation(sourceID string, relationID int64) error {
	res, err := s.DB.Exec(`DELETE FROM exercise_references WHERE id=? AND source_id=? AND kind='manual'`, relationID, sourceID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("relación manual no encontrada")
	}
	return nil
}

func validateExerciseIdentification(ident ExerciseIdentification) (ExerciseIdentification, error) {
	if len(ident.NumerosEjercicio) == 0 {
		return ident, &identificationError{field: "numeros_ejercicio"}
	}
	nums := make([]string, 0, len(ident.NumerosEjercicio))
	seen := map[string]bool{}
	for _, raw := range ident.NumerosEjercicio {
		n := strings.TrimSpace(raw)
		if n == "" {
			return ident, &identificationError{field: "numeros_ejercicio", detail: "contiene un valor vacío"}
		}
		if len([]rune(n)) > 128 {
			return ident, &identificationError{field: "numeros_ejercicio", detail: "excede el tamaño máximo"}
		}
		normalized := normalizeReferenceNumber(n)
		if seen[normalized] {
			return ident, &identificationError{field: "numeros_ejercicio", detail: "no debe repetir números"}
		}
		seen[normalized] = true
		nums = append(nums, n)
	}
	ident.NumerosEjercicio = nums
	ident.Seccion = strings.TrimSpace(ident.Seccion)
	ident.Capitulo = strings.TrimSpace(ident.Capitulo)
	ident.TipoEjercicio = strings.ToLower(strings.TrimSpace(ident.TipoEjercicio))
	required := [][2]string{
		{"seccion", ident.Seccion},
		{"capitulo", ident.Capitulo},
		{"tipo_ejercicio", ident.TipoEjercicio},
	}
	for _, pair := range required {
		if pair[1] == "" {
			return ident, &identificationError{field: pair[0]}
		}
	}
	switch ident.TipoEjercicio {
	case "regular", "adicional", "repaso":
	default:
		return ident, &identificationError{field: "tipo_ejercicio", detail: "debe ser regular, adicional o repaso"}
	}
	if len([]rune(ident.Seccion)) > 128 || len([]rune(ident.Capitulo)) > 128 {
		return ident, &identificationError{field: "identificacion", detail: "excede el tamaño máximo"}
	}
	return ident, nil
}

type identificationError struct {
	field  string
	detail string
}

func (e *identificationError) Error() string {
	if e.detail != "" {
		return "identificacion." + e.field + " " + e.detail
	}
	return "identificacion." + e.field + " es obligatorio"
}

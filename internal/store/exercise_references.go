package store

import (
	"database/sql"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type ExerciseIdentification struct {
	NumeroEjercicio string `json:"numero_ejercicio"`
	Seccion         string `json:"seccion"`
	Capitulo        string `json:"capitulo"`
	TipoEjercicio   string `json:"tipo_ejercicio"`
}

type ExerciseReference struct {
	Texto                  string `json:"texto"`
	Inicio                 int    `json:"inicio"`
	Fin                    int    `json:"fin"`
	DestinoID              string `json:"destino_id,omitempty"`
	DestinoIDExterno       string `json:"destino_id_externo,omitempty"`
	DestinoTitulo          string `json:"destino_titulo,omitempty"`
	DestinoNumeroEjercicio string `json:"destino_numero_ejercicio,omitempty"`
	DestinoSeccion         string `json:"destino_seccion,omitempty"`
	DestinoCapitulo        string `json:"destino_capitulo,omitempty"`
	DestinoTipoEjercicio   string `json:"destino_tipo_ejercicio,omitempty"`
}

type referenceKey struct {
	Titulo  string
	Seccion string
	Numero  string
}

func (k referenceKey) complete() bool {
	return k.Titulo != "" && k.Seccion != "" && k.Numero != ""
}

type parsedReference struct {
	RawText         string
	Start           int
	End             int
	Kind            string
	ExpectedTitulo  string
	ExpectedSeccion string
	ExpectedNumero  string
}

var (
	exerciseMathSpanRE    = regexp.MustCompile(`(?s)\\\(.*?\\\)|\\\[.*?\\\]`)
	exerciseReferenceRE   = regexp.MustCompile(`(?i)\bejercicio\s+(\d+(?:\s*\(\s*[A-Za-z]\s*\))?)|\b(?:ejercicio|expresi[oó]n|resultado|funci[oó]n|inciso)\s+anterior\b`)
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

func parseExerciseReferences(katex, title string, ident ExerciseIdentification) []parsedReference {
	expectedTitulo := normalizeFilterValue(title)
	expectedSeccion := normalizeFilterValue(ident.Seccion)
	sourceNumero := normalizeReferenceNumber(ident.NumeroEjercicio)
	var previousNumero string
	if n, err := strconv.Atoi(sourceNumero); err == nil && n > 1 {
		previousNumero = strconv.Itoa(n - 1)
	}
	if expectedTitulo == "" || expectedSeccion == "" {
		return nil
	}
	var refs []parsedReference
	for _, seg := range plainTextByteSegments(katex) {
		segment := katex[seg[0]:seg[1]]
		matches := exerciseReferenceRE.FindAllStringSubmatchIndex(segment, -1)
		for _, m := range matches {
			startByte := seg[0] + m[0]
			endByte := seg[0] + m[1]
			expectedNumero := ""
			kind := "previous"
			if len(m) > 3 && m[2] >= 0 {
				kind = "explicit"
				expectedNumero = normalizeReferenceNumber(segment[m[2]:m[3]])
			} else {
				expectedNumero = previousNumero
			}
			if expectedNumero == "" {
				continue
			}
			raw := katex[startByte:endByte]
			startRune := utf8.RuneCountInString(katex[:startByte])
			endRune := startRune + utf8.RuneCountInString(raw)
			refs = append(refs, parsedReference{
				RawText: raw, Start: startRune, End: endRune, Kind: kind,
				ExpectedTitulo: expectedTitulo, ExpectedSeccion: expectedSeccion,
				ExpectedNumero: expectedNumero,
			})
		}
	}
	return refs
}

func replaceExerciseReferencesTx(tx *sql.Tx, exerciseID, katex, title string, ident ExerciseIdentification) (map[referenceKey]bool, error) {
	if _, err := tx.Exec(`DELETE FROM exercise_references WHERE source_id=?`, exerciseID); err != nil {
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
		keys[referenceKey{Titulo: ref.ExpectedTitulo, Seccion: ref.ExpectedSeccion, Numero: ref.ExpectedNumero}] = true
	}
	return keys, nil
}

func (s *Store) resolvePendingReferenceKeyTx(tx *sql.Tx, key referenceKey) error {
	if !key.complete() {
		return nil
	}
	rows, err := tx.Query(`SELECT e.id FROM exercises e
		JOIN exercise_meta m ON m.exercise_id = e.id
		WHERE m.titulo=? AND m.seccion=? AND m.numero_ejercicio=?
		LIMIT 2`, key.Titulo, key.Seccion, key.Numero)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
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

func identificationReferenceKey(title string, ident ExerciseIdentification) referenceKey {
	return referenceKey{
		Titulo:  normalizeFilterValue(title),
		Seccion: normalizeFilterValue(ident.Seccion),
		Numero:  normalizeReferenceNumber(ident.NumeroEjercicio),
	}
}

func clearMismatchedTargetReferencesTx(tx *sql.Tx, targetID string, key referenceKey) error {
	_, err := tx.Exec(`UPDATE exercise_references SET target_id=NULL
		WHERE target_id=? AND NOT (expected_titulo=? AND expected_seccion=? AND expected_numero=?)`,
		targetID, key.Titulo, key.Seccion, key.Numero)
	return err
}

func (s *Store) loadExerciseReferences(id string) ([]ExerciseReference, error) {
	rows, err := s.DB.Query(`SELECT r.raw_text, r.start_pos, r.end_pos,
		e.id, COALESCE(e.external_id,''), e.title,
		e.numero_ejercicio, e.seccion, e.capitulo, e.tipo_ejercicio
		FROM exercise_references r
		JOIN exercises e ON e.id = r.target_id
		WHERE r.source_id=? AND r.target_id IS NOT NULL
		ORDER BY r.start_pos ASC, r.id ASC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ExerciseReference{}
	for rows.Next() {
		var r ExerciseReference
		if err := rows.Scan(&r.Texto, &r.Inicio, &r.Fin,
			&r.DestinoID, &r.DestinoIDExterno, &r.DestinoTitulo,
			&r.DestinoNumeroEjercicio, &r.DestinoSeccion, &r.DestinoCapitulo, &r.DestinoTipoEjercicio); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func validateExerciseIdentification(ident ExerciseIdentification) (ExerciseIdentification, error) {
	ident.NumeroEjercicio = strings.TrimSpace(ident.NumeroEjercicio)
	ident.Seccion = strings.TrimSpace(ident.Seccion)
	ident.Capitulo = strings.TrimSpace(ident.Capitulo)
	ident.TipoEjercicio = strings.ToLower(strings.TrimSpace(ident.TipoEjercicio))
	required := [][2]string{
		{"numero_ejercicio", ident.NumeroEjercicio},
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
	if len([]rune(ident.NumeroEjercicio)) > 128 || len([]rune(ident.Seccion)) > 128 || len([]rune(ident.Capitulo)) > 128 {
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

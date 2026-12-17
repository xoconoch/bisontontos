package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"bisontontos/internal/store"
)

const scopeExercisesWrite = "ejercicios:escribir"

func validateManualExercise(in store.ExerciseInput) error {
	ident := in.Identification
	if len(ident.NumerosEjercicio) == 0 {
		return errors.New("identificacion.numeros_ejercicio es obligatorio")
	}
	for _, n := range ident.NumerosEjercicio {
		if strings.TrimSpace(n) == "" {
			return errors.New("identificacion.numeros_ejercicio contiene un valor vacío")
		}
	}
	for _, field := range [][2]string{
		{"seccion", ident.Seccion},
		{"capitulo", ident.Capitulo},
		{"tipo_ejercicio", ident.TipoEjercicio},
	} {
		if strings.TrimSpace(field[1]) == "" {
			return errors.New("identificacion." + field[0] + " es obligatorio")
		}
	}
	if strings.TrimSpace(in.Summary) == "" {
		return errors.New("resumen es obligatorio")
	}
	if strings.TrimSpace(in.Metadata.Edition) == "" ||
		strings.TrimSpace(in.Metadata.Publisher) == "" ||
		strings.TrimSpace(in.Metadata.URL) == "" {
		return errors.New("metadatos.edicion, metadatos.editorial y metadatos.url son obligatorios")
	}
	trimmed := strings.TrimSpace(string(in.Pedagogical))
	if trimmed == "" || trimmed == "null" {
		return errors.New("pedagogico es obligatorio")
	}
	var ped map[string]any
	if err := json.Unmarshal([]byte(trimmed), &ped); err != nil || ped == nil {
		return errors.New("pedagogico debe ser un objeto JSON")
	}
	for _, key := range []string{"dominio", "tema", "subtema", "nivel", "tipo"} {
		val, ok := ped[key].(string)
		if !ok || strings.TrimSpace(val) == "" {
			return errors.New("pedagogico." + key + " es obligatorio")
		}
	}
	nivel := ped["nivel"].(string)
	if nivel != "introductorio" && nivel != "intermedio" && nivel != "avanzado" {
		return errors.New("pedagogico.nivel debe ser introductorio, intermedio o avanzado")
	}
	tipo := ped["tipo"].(string)
	if tipo != "cálculo" && tipo != "demostración" && tipo != "problema verbal" && tipo != "conceptual" {
		return errors.New("pedagogico.tipo debe ser cálculo, demostración, problema verbal o conceptual")
	}
	for _, key := range []string{"competencias", "prerequisitos", "palabras_clave", "sinonimos"} {
		raw, ok := ped[key]
		if !ok {
			return errors.New("pedagogico." + key + " es obligatorio")
		}
		arr, ok := raw.([]any)
		if !ok || len(arr) == 0 {
			return errors.New("pedagogico." + key + " debe ser una lista con al menos un elemento")
		}
		for _, item := range arr {
			if s, ok := item.(string); !ok || strings.TrimSpace(s) == "" {
				return errors.New("pedagogico." + key + " contiene elementos vacíos o inválidos")
			}
		}
	}
	if raw, ok := ped["etiquetas"]; ok {
		arr, ok := raw.([]any)
		if !ok {
			return errors.New("pedagogico.etiquetas debe ser una lista")
		}
		for _, item := range arr {
			if s, ok := item.(string); !ok || strings.TrimSpace(s) == "" {
				return errors.New("pedagogico.etiquetas contiene elementos vacíos o inválidos")
			}
		}
	}
	return nil
}

func parseExerciseBatchES(raw []byte) ([]exerciseInputES, error) {
	trimmed := strings.TrimSpace(string(raw))
	var wrapper struct {
		Ejercicios *[]exerciseInputES `json:"ejercicios"`
	}
	if !strings.HasPrefix(trimmed, "{") || !strings.Contains(trimmed, `"ejercicios"`) {
		return nil, errors.New("se espera un objeto con la clave ejercicios")
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return nil, errors.New("JSON inválido")
	}
	if wrapper.Ejercicios == nil {
		return nil, errors.New("se espera un objeto con la clave ejercicios")
	}
	return *wrapper.Ejercicios, nil
}

func (s *Server) handleAdminCreateExercise(w http.ResponseWriter, r *http.Request) {
	raw, err := decodeBodyLimited(r, 16<<20)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "solicitud inválida")
		return
	}
	if len(raw) > 16<<20 {
		writeErrCode(w, http.StatusRequestEntityTooLarge, "payload_grande", "el lote es demasiado grande")
		return
	}
	items, err := parseExerciseBatchES(raw)
	if err != nil {
		writeValidation(w, http.StatusUnprocessableEntity, nil, err.Error())
		return
	}
	if len(items) == 0 {
		writeValidation(w, http.StatusUnprocessableEntity, nil, "no se recibieron ejercicios")
		return
	}
	if len(items) > 500 {
		writeValidation(w, http.StatusUnprocessableEntity, nil, "máximo 500 ejercicios por lote")
		return
	}
	type itemResult struct {
		ID        string `json:"id"`
		IDExterno string `json:"id_externo,omitempty"`
		Creado    bool   `json:"creado"`
	}
	results := make([]itemResult, 0, len(items))
	created, updated := 0, 0
	for i, item := range items {
		in := exerciseInputFromES(item)
		if err := validateManualExercise(in); err != nil {
			writeValidation(w, http.StatusUnprocessableEntity, nil, "ejercicio "+strconv.Itoa(i+1)+": "+err.Error())
			return
		}
		ex, wasCreated, err := s.Store.UpsertByExternalID(in)
		if err != nil {
			status := http.StatusUnprocessableEntity
			code := "validacion"
			if errors.Is(err, store.ErrExternalIDConflict) {
				status = http.StatusConflict
				code = "conflicto"
			}
			writeErrCode(w, status, code, "ejercicio "+strconv.Itoa(i+1)+": "+err.Error())
			return
		}
		results = append(results, itemResult{ID: ex.ID, IDExterno: ex.ExternalID, Creado: wasCreated})
		if wasCreated {
			created++
		} else {
			updated++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"elementos": results, "creados": created, "actualizados": updated,
	})
}

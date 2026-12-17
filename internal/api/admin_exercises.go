package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"bisontontos/internal/store"
)

var allowedTokenScopes = map[string]bool{
	"exercises:write": true,
}

func normalizeTokenScopes(raw string) (string, error) {
	raw = strings.NewReplacer(",", " ", ";", " ").Replace(strings.TrimSpace(raw))
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return "exercises:write", nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(fields))
	for _, scope := range fields {
		if !allowedTokenScopes[scope] {
			return "", errors.New("scope de token no permitido: " + scope)
		}
		if !seen[scope] {
			seen[scope] = true
			out = append(out, scope)
		}
	}
	return strings.Join(out, " "), nil
}

func (s *Server) handleAdminListTokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := s.Store.ListAPITokens()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "no se pudieron listar los tokens")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": tokens})
}

func (s *Server) handleAdminCreateToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string `json:"name"`
		Scopes string `json:"scopes"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "solicitud inválida")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len([]rune(name)) > 120 {
		writeErr(w, http.StatusUnprocessableEntity, "el nombre del token es obligatorio (máximo 120 caracteres)")
		return
	}
	scopes, err := normalizeTokenScopes(body.Scopes)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	plain, item, err := s.Store.CreateAPIToken(name, scopes)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": plain, "item": item})
}

func (s *Server) handleAdminRevokeToken(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "id de token inválido")
		return
	}
	if err := s.Store.RevokeAPIToken(id); err != nil {
		if errors.Is(err, store.ErrTokenNotFound) {
			writeErr(w, http.StatusNotFound, "token no encontrado")
			return
		}
		writeErr(w, http.StatusInternalServerError, "no se pudo revocar el token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true, "id": id})
}

func validateManualExercise(in store.ExerciseInput) error {
	ident := in.Identification
	for _, field := range [][2]string{
		{"numero_ejercicio", ident.NumeroEjercicio},
		{"seccion", ident.Seccion},
		{"capitulo", ident.Capitulo},
		{"tipo_ejercicio", ident.TipoEjercicio},
	} {
		if strings.TrimSpace(field[1]) == "" {
			return errors.New("identificacion." + field[0] + " es obligatorio en la carga manual")
		}
	}
	if strings.TrimSpace(in.Summary) == "" {
		return errors.New("summary es obligatorio en la carga manual")
	}
	if strings.TrimSpace(in.Metadata.Edition) == "" ||
		strings.TrimSpace(in.Metadata.Publisher) == "" ||
		strings.TrimSpace(in.Metadata.URL) == "" {
		return errors.New("edition, publisher y url son obligatorios en la carga manual")
	}
	trimmed := strings.TrimSpace(string(in.Pedagogical))
	if trimmed == "" || trimmed == "null" {
		return errors.New("pedagogical es obligatorio en la carga manual")
	}
	var ped map[string]any
	if err := json.Unmarshal([]byte(trimmed), &ped); err != nil || ped == nil {
		return errors.New("pedagogical debe ser un objeto JSON")
	}
	for _, key := range []string{"dominio", "tema", "subtema", "nivel", "tipo"} {
		val, ok := ped[key].(string)
		if !ok || strings.TrimSpace(val) == "" {
			return errors.New("pedagogical." + key + " es obligatorio")
		}
	}
	nivel := ped["nivel"].(string)
	if nivel != "introductorio" && nivel != "intermedio" && nivel != "avanzado" {
		return errors.New("pedagogical.nivel debe ser introductorio, intermedio o avanzado")
	}
	tipo := ped["tipo"].(string)
	if tipo != "cálculo" && tipo != "demostración" && tipo != "problema verbal" && tipo != "conceptual" {
		return errors.New("pedagogical.tipo debe ser cálculo, demostración, problema verbal o conceptual")
	}
	for _, key := range []string{"competencias", "prerequisitos", "palabras_clave", "sinonimos"} {
		raw, ok := ped[key]
		if !ok {
			return errors.New("pedagogical." + key + " es obligatorio")
		}
		arr, ok := raw.([]any)
		if !ok || len(arr) == 0 {
			return errors.New("pedagogical." + key + " debe ser una lista con al menos un elemento")
		}
		for _, item := range arr {
			if s, ok := item.(string); !ok || strings.TrimSpace(s) == "" {
				return errors.New("pedagogical." + key + " contiene elementos vacíos o inválidos")
			}
		}
	}
	return nil
}

func (s *Server) handleAdminCreateExercise(w http.ResponseWriter, r *http.Request) {
	raw, err := decodeBodyLimited(r, 4<<20)
	if err != nil || len(raw) > 4<<20 {
		writeErr(w, http.StatusRequestEntityTooLarge, "el ejercicio excede el tamaño máximo")
		return
	}
	var in store.ExerciseInput
	if err := json.Unmarshal(raw, &in); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "JSON inválido")
		return
	}
	if err := validateManualExercise(in); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	ex, err := s.Store.CreateExercise(in)
	if err != nil {
		if errors.Is(err, store.ErrExternalIDConflict) {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": ex.ID, "exercise": ex})
}

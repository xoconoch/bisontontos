package api

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bisontontos/internal/store"
)

func (s *Server) requireScope(scope string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok, err := s.authenticateAPI(r, scope)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "no se pudo validar el token")
			return
		}
		if !ok {
			if token != nil {
				writeErr(w, http.StatusForbidden, "el token no tiene el scope requerido")
			} else {
				writeErr(w, http.StatusUnauthorized, "token de API inválido o ausente")
			}
			return
		}
		next(w, r)
	}
}

func bearerToken(r *http.Request) string {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(header, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
}

func (s *Server) authenticateAPI(r *http.Request, scope string) (*store.APIToken, bool, error) {
	return s.Store.ValidateAPIToken(bearerToken(r), scope)
}

func parsePaging(r *http.Request) (limit, offset int, mode string) {
	q := r.URL.Query()
	limit = 20
	offset = 0
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 {
		limit = v
	}
	if limit > 100 {
		limit = 100
	}
	if v, err := strconv.Atoi(q.Get("offset")); err == nil && v >= 0 {
		offset = v
	}
	if offset > 1000 {
		offset = 1000
	}
	mode = q.Get("mode")
	if mode != "raw" && mode != "centered" && mode != "hybrid" {
		mode = "raw"
	}
	return limit, offset, mode
}

func (s *Server) handleSearchExercises(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeErr(w, http.StatusBadRequest, "la consulta q es obligatoria")
		return
	}
	if len([]rune(q)) > 500 {
		writeErr(w, http.StatusBadRequest, "la consulta es demasiado larga")
		return
	}
	if !s.allow(s.clientIP(r), "exercises-search", 60, time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "demasiadas búsquedas, espera un momento")
		return
	}
	if s.ML == nil || s.ML.BaseURL == "" {
		writeErr(w, http.StatusServiceUnavailable, "el servicio de búsqueda semántica no está configurado")
		return
	}
	limit, offset, mode := parsePaging(r)
	queryVec, err := s.ML.EmbedQuery(r.Context(), q)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "el servicio de búsqueda semántica no está disponible")
		return
	}
	items, hasMore, err := s.Store.SearchExercises(store.ExerciseSearchOptions{
		Query:     queryVec,
		QueryText: q,
		Mode:      mode,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		log.Printf("búsqueda de ejercicios falló: %v", err)
		writeErr(w, http.StatusInternalServerError, "no se pudo realizar la búsqueda")
		return
	}
	if items == nil {
		items = []store.ExerciseResult{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":    items,
		"limit":    limit,
		"offset":   offset,
		"has_more": hasMore,
		"mode":     mode,
	})
}

func (s *Server) handleGetExercise(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	ex, err := s.Store.GetExercise(id)
	if err != nil {
		if errors.Is(err, store.ErrExerciseNotFound) {
			writeErr(w, http.StatusNotFound, "ejercicio no encontrado")
			return
		}
		writeErr(w, http.StatusInternalServerError, "no se pudo consultar el ejercicio")
		return
	}
	writeJSON(w, http.StatusOK, ex)
}

func (s *Server) handleSimilarExercises(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	if !s.allow(s.clientIP(r), "exercises-similar", 120, time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "demasiadas consultas, espera un momento")
		return
	}
	if _, err := s.Store.GetExercise(id); err != nil {
		if errors.Is(err, store.ErrExerciseNotFound) {
			writeErr(w, http.StatusNotFound, "ejercicio no encontrado")
			return
		}
		writeErr(w, http.StatusInternalServerError, "no se pudo consultar el ejercicio")
		return
	}
	limit, offset, mode := parsePaging(r)
	vec, err := s.Store.GetExerciseVector(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "no se pudo consultar el vector del ejercicio")
		return
	}
	if vec == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"items": []store.ExerciseResult{}, "limit": limit, "offset": offset,
			"has_more": false, "mode": mode, "embedded": false,
		})
		return
	}
	items, hasMore, err := s.Store.SearchExercises(store.ExerciseSearchOptions{
		Query: vec, Mode: mode, Limit: limit, Offset: offset, SeedID: id,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "no se pudieron buscar ejercicios similares")
		return
	}
	if items == nil {
		items = []store.ExerciseResult{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "limit": limit, "offset": offset,
		"has_more": hasMore, "mode": mode, "embedded": true,
	})
}

func decodeBodyLimited(r *http.Request, maxBytes int64) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
}

func (s *Server) handleCreateExercises(w http.ResponseWriter, r *http.Request) {
	raw, err := decodeBodyLimited(r, 16<<20)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "solicitud inválida")
		return
	}
	if len(raw) > 16<<20 {
		writeErr(w, http.StatusRequestEntityTooLarge, "el lote es demasiado grande")
		return
	}
	trimmed := strings.TrimSpace(string(raw))
	var inputs []store.ExerciseInput
	if strings.HasPrefix(trimmed, "[") {
		var arr []store.ExerciseInput
		if err := json.Unmarshal(raw, &arr); err != nil {
			writeErr(w, http.StatusUnprocessableEntity, "JSON inválido")
			return
		}
		inputs = arr
	} else {
		var wrapper struct {
			Exercises *[]store.ExerciseInput `json:"exercises"`
		}
		if strings.HasPrefix(trimmed, "{") && strings.Contains(trimmed, `"exercises"`) {
			if err := json.Unmarshal(raw, &wrapper); err == nil && wrapper.Exercises != nil {
				inputs = *wrapper.Exercises
			}
		}
		if inputs == nil {
			var one store.ExerciseInput
			if err := json.Unmarshal(raw, &one); err != nil {
				writeErr(w, http.StatusUnprocessableEntity, "JSON inválido")
				return
			}
			inputs = []store.ExerciseInput{one}
		}
	}
	if len(inputs) == 0 {
		writeErr(w, http.StatusUnprocessableEntity, "no se recibieron ejercicios")
		return
	}
	if len(inputs) > 500 {
		writeErr(w, http.StatusUnprocessableEntity, "máximo 500 ejercicios por lote")
		return
	}
	type itemResult struct {
		ID         string `json:"id"`
		ExternalID string `json:"external_id,omitempty"`
		Created    bool   `json:"created"`
	}
	results := make([]itemResult, 0, len(inputs))
	created, updated := 0, 0
	for i, in := range inputs {
		ex, wasCreated, err := s.Store.UpsertByExternalID(in)
		if err != nil {
			status := http.StatusUnprocessableEntity
			if errors.Is(err, store.ErrExternalIDConflict) {
				status = http.StatusConflict
			}
			writeErr(w, status, "ejercicio "+strconv.Itoa(i+1)+": "+err.Error())
			return
		}
		results = append(results, itemResult{ID: ex.ID, ExternalID: ex.ExternalID, Created: wasCreated})
		if wasCreated {
			created++
		} else {
			updated++
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"items": results, "created": created, "updated": updated,
	})
}

func (s *Server) handleUpdateExercise(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	var in store.ExerciseInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "JSON inválido")
		return
	}
	ex, err := s.Store.UpdateExercise(id, in)
	if err != nil {
		if errors.Is(err, store.ErrExerciseNotFound) {
			writeErr(w, http.StatusNotFound, "ejercicio no encontrado")
			return
		}
		if errors.Is(err, store.ErrExternalIDConflict) {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ex)
}

func (s *Server) handleDeleteExercise(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	if err := s.Store.DeleteExercise(id); err != nil {
		if errors.Is(err, store.ErrExerciseNotFound) {
			writeErr(w, http.StatusNotFound, "ejercicio no encontrado")
			return
		}
		writeErr(w, http.StatusInternalServerError, "no se pudo eliminar el ejercicio")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

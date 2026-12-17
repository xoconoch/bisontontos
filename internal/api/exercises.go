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

func parseExercisePaging(r *http.Request) (limit, offset int, modeStore, modeES string) {
	q := r.URL.Query()
	limit = 20
	offset = 0
	if v, err := strconv.Atoi(q.Get("limite")); err == nil && v > 0 {
		limit = v
	}
	if limit > 100 {
		limit = 100
	}
	if v, err := strconv.Atoi(q.Get("desplazamiento")); err == nil && v >= 0 {
		offset = v
	}
	if offset > 1000 {
		offset = 1000
	}
	switch q.Get("modo") {
	case "centrado":
		modeStore, modeES = "centered", "centrado"
	case "hibrido":
		modeStore, modeES = "hybrid", "hibrido"
	default:
		modeStore, modeES = "raw", "crudo"
	}
	return limit, offset, modeStore, modeES
}

func parseExerciseFilters(r *http.Request) store.ExerciseFilters {
	q := r.URL.Query()
	return store.ExerciseFilters{
		Dominio:      parseListParam(q["dominio"]),
		Tema:         parseListParam(q["tema"]),
		Subtema:      parseListParam(q["subtema"]),
		Nivel:        parseListParam(q["nivel"]),
		Tipo:         parseListParam(q["tipo"]),
		Competencia:  parseListParam(q["competencia"]),
		PalabraClave: parseListParam(q["palabra_clave"]),
		Autor:        parseListParam(q["autor"]),
		Titulo:       parseListParam(q["titulo"]),
		Editorial:    parseListParam(q["editorial"]),
		Licencia:     parseListParam(q["licencia"]),
		Idioma:       parseListParam(q["idioma"]),
		Anio:         parseListParam(q["anio"]),
		Ejercicio:    parseListParam(q["ejercicio"]),
		Seccion:      parseListParam(q["seccion"]),
		Capitulo:     parseListParam(q["capitulo"]),
	}
}

func (s *Server) handleListExercises(w http.ResponseWriter, r *http.Request) {
	texto := strings.TrimSpace(r.URL.Query().Get("texto"))
	if len([]rune(texto)) > 500 {
		writeErr(w, http.StatusBadRequest, "el texto de búsqueda es demasiado largo")
		return
	}
	if !s.allow(s.clientIP(r), "ejercicios-consulta", 180, time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "demasiadas consultas, espera un momento")
		return
	}
	limit, offset, modeStore, modeES := parseExercisePaging(r)
	filters := parseExerciseFilters(r)
	opts := store.ExerciseSearchOptions{
		QueryText: texto, Mode: modeStore, Limit: limit, Offset: offset, Filters: filters,
	}
	degraded := false
	var items []store.ExerciseResult
	var hasMore bool
	var err error
	if texto == "" {
		items, hasMore, err = s.Store.BrowseExercises(opts)
	} else {
		usedVector := false
		if s.ML != nil && s.ML.BaseURL != "" {
			if queryVec, embedErr := s.ML.EmbedQuery(r.Context(), texto); embedErr == nil {
				opts.Query = queryVec
				items, hasMore, err = s.Store.SearchExercises(opts)
				if err != nil {
					log.Printf("búsqueda vectorial de ejercicios falló: %v", err)
					err = nil
					opts.Query = nil
				} else {
					usedVector = true
				}
			}
		}
		if !usedVector {
			degraded = true
			items, hasMore, err = s.Store.SearchExercisesLexical(opts)
		}
	}
	if err != nil {
		log.Printf("consulta de ejercicios falló: %v", err)
		writeErr(w, http.StatusInternalServerError, "no se pudo realizar la consulta")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"elementos":      exerciseResultsToES(items),
		"limite":         limit,
		"desplazamiento": offset,
		"hay_mas":        hasMore,
		"modo":           modeES,
		"degradado":      degraded,
	})
}

func (s *Server) handleExerciseFacets(w http.ResponseWriter, r *http.Request) {
	texto := strings.TrimSpace(r.URL.Query().Get("texto"))
	if len([]rune(texto)) > 500 {
		writeErr(w, http.StatusBadRequest, "el texto de búsqueda es demasiado largo")
		return
	}
	if !s.allow(s.clientIP(r), "ejercicios-consulta", 180, time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "demasiadas consultas, espera un momento")
		return
	}
	filters := parseExerciseFilters(r)
	facets, err := s.Store.ExerciseFacets(filters, texto)
	if err != nil {
		log.Printf("facetas de ejercicios fallaron: %v", err)
		writeErr(w, http.StatusInternalServerError, "no se pudieron consultar las facetas")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"facetas": facets})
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
	writeJSON(w, http.StatusOK, exerciseToES(*ex))
}

func (s *Server) handleSimilarExercises(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	if !s.allow(s.clientIP(r), "ejercicios-consulta", 180, time.Minute) {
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
	limit, offset, modeStore, modeES := parseExercisePaging(r)
	vec, err := s.Store.GetExerciseVector(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "no se pudo consultar el vector del ejercicio")
		return
	}
	if vec == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"elementos": []exerciseResultES{}, "limite": limit, "desplazamiento": offset,
			"hay_mas": false, "modo": modeES, "embebido": false,
		})
		return
	}
	items, hasMore, err := s.Store.SearchExercises(store.ExerciseSearchOptions{
		Query: vec, Mode: modeStore, Limit: limit, Offset: offset, SeedID: id,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "no se pudieron buscar ejercicios similares")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"elementos": exerciseResultsToES(items), "limite": limit, "desplazamiento": offset,
		"hay_mas": hasMore, "modo": modeES, "embebido": true,
	})
}

func decodeBodyLimited(r *http.Request, maxBytes int64) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
}

func parseExerciseInputsES(raw []byte, trimmed string) ([]store.ExerciseInput, error) {
	var inputs []store.ExerciseInput
	if strings.HasPrefix(trimmed, "[") {
		var arr []exerciseInputES
		if err := json.Unmarshal(raw, &arr); err != nil {
			return nil, errors.New("JSON inválido")
		}
		for _, item := range arr {
			inputs = append(inputs, exerciseInputFromES(item))
		}
		return inputs, nil
	}
	var wrapper struct {
		Ejercicios *[]exerciseInputES `json:"ejercicios"`
	}
	if strings.HasPrefix(trimmed, "{") && strings.Contains(trimmed, `"ejercicios"`) {
		if err := json.Unmarshal(raw, &wrapper); err == nil && wrapper.Ejercicios != nil {
			for _, item := range *wrapper.Ejercicios {
				inputs = append(inputs, exerciseInputFromES(item))
			}
			return inputs, nil
		}
	}
	var one exerciseInputES
	if err := json.Unmarshal(raw, &one); err != nil {
		return nil, errors.New("JSON inválido")
	}
	return []store.ExerciseInput{exerciseInputFromES(one)}, nil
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
	inputs, err := parseExerciseInputsES(raw, trimmed)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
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
		ID        string `json:"id"`
		IDExterno string `json:"id_externo,omitempty"`
		Creado    bool   `json:"creado"`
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
		results = append(results, itemResult{ID: ex.ID, IDExterno: ex.ExternalID, Creado: wasCreated})
		if wasCreated {
			created++
		} else {
			updated++
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"elementos": results, "creados": created, "actualizados": updated,
	})
}

func (s *Server) handleUpdateExercise(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	var inES exerciseInputES
	if err := decodeJSON(r, &inES); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "JSON inválido")
		return
	}
	in := exerciseInputFromES(inES)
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
	writeJSON(w, http.StatusOK, exerciseToES(*ex))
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
	writeJSON(w, http.StatusOK, map[string]any{"eliminado": true, "id": id})
}

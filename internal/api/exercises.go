package api

import (
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"bisontontos/internal/store"
)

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

func parseExercisePaging(r *http.Request) (page, limit, offset int, modeStore, modeES string) {
	page, limit, offset = parsePagination(r, 20, 100)
	if offset > 1000 {
		offset = 1000
	}
	switch r.URL.Query().Get("modo") {
	case "centrado":
		modeStore, modeES = "centered", "centrado"
	case "hibrido":
		modeStore, modeES = "hybrid", "hibrido"
	default:
		modeStore, modeES = "raw", "crudo"
	}
	return page, limit, offset, modeStore, modeES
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
		Etiqueta:     append(parseListParam(q["etiqueta"]), parseListParam(q["etiquetas"])...),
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
	texto := searchParam(r)
	if len([]rune(texto)) > 500 {
		writeValidation(w, http.StatusBadRequest, map[string]string{"buscar": "máximo 500 caracteres"}, "el texto de búsqueda es demasiado largo")
		return
	}
	q := r.URL.Query()
	order := strings.ToLower(strings.TrimSpace(q.Get("orden")))
	if order == "" {
		order = "similitud"
	}
	switch order {
	case "canonico", "similitud", "aleatorio":
	default:
		writeValidation(w, http.StatusBadRequest, map[string]string{"orden": "debe ser canonico, similitud o aleatorio"}, "orden inválido")
		return
	}
	if !s.allow(s.clientIP(r), "ejercicios-consulta", 180, time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "demasiadas consultas, espera un momento")
		return
	}
	page, limit, offset, modeStore, modeES := parseExercisePaging(r)
	filters := parseExerciseFilters(r)
	opts := store.ExerciseSearchOptions{
		QueryText: texto, Mode: modeStore, Limit: limit, Offset: offset, Filters: filters,
		Order: order, RandomSeed: strings.TrimSpace(q.Get("semilla")),
	}
	degraded := false
	var items []store.ExerciseResult
	var total int
	var err error
	if texto == "" {
		items, total, err = s.Store.BrowseExercisesPage(opts)
	} else {
		usedVector := false
		if s.ML != nil && s.ML.BaseURL != "" {
			if queryVec, embedErr := s.ML.EmbedQuery(r.Context(), texto); embedErr == nil {
				opts.Query = queryVec
				items, total, err = s.Store.SearchExercisesPage(opts)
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
			items, total, err = s.Store.SearchExercisesLexicalPage(opts)
		}
	}
	if err != nil {
		log.Printf("consulta de ejercicios falló: %v", err)
		writeErr(w, http.StatusInternalServerError, "no se pudo realizar la consulta")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"elementos": exerciseResultsToES(items),
		"total":     total,
		"pagina":    page,
		"limite":    limit,
		"modo":      modeES,
		"degradado": degraded,
	})
}

func (s *Server) handleExerciseStats(w http.ResponseWriter, r *http.Request) {
	if !s.allow(s.clientIP(r), "ejercicios-consulta", 180, time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "demasiadas consultas, espera un momento")
		return
	}
	ejercicios, tarjetas, err := s.Store.ExerciseCounts()
	if err != nil {
		log.Printf("conteo de ejercicios falló: %v", err)
		writeErr(w, http.StatusInternalServerError, "no se pudo contar los ejercicios")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ejercicios": ejercicios,
		"tarjetas":   tarjetas,
	})
}

func (s *Server) handleExerciseFacets(w http.ResponseWriter, r *http.Request) {
	texto := searchParam(r)
	if len([]rune(texto)) > 500 {
		writeValidation(w, http.StatusBadRequest, map[string]string{"buscar": "máximo 500 caracteres"}, "el texto de búsqueda es demasiado largo")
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
	page, limit, offset, modeStore, modeES := parseExercisePaging(r)
	vec, err := s.Store.GetExerciseVector(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "no se pudo consultar el vector del ejercicio")
		return
	}
	if vec == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"elementos": []exerciseResultES{}, "total": 0, "pagina": page,
			"limite": limit, "modo": modeES, "embebido": false,
		})
		return
	}
	items, total, err := s.Store.SearchExercisesPage(store.ExerciseSearchOptions{
		Query: vec, Mode: modeStore, Limit: limit, Offset: offset, SeedID: id,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "no se pudieron buscar ejercicios similares")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"elementos": exerciseResultsToES(items), "total": total, "pagina": page,
		"limite": limit, "modo": modeES, "embebido": true,
	})
}

func decodeBodyLimited(r *http.Request, maxBytes int64) ([]byte, error) {
	defer func() { _ = r.Body.Close() }()
	return io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
}

func (s *Server) handleUpdateExercise(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	var inES exerciseInputES
	if err := decodeJSON(r, &inES); err != nil {
		writeValidation(w, http.StatusUnprocessableEntity, nil, "JSON inválido")
		return
	}
	in := exerciseInputFromES(inES)
	if err := validateManualExercise(in); err != nil {
		writeValidation(w, http.StatusUnprocessableEntity, nil, err.Error())
		return
	}
	ex, err := s.Store.UpdateExercise(id, in)
	if err != nil {
		if errors.Is(err, store.ErrExerciseNotFound) {
			writeErr(w, http.StatusNotFound, "ejercicio no encontrado")
			return
		}
		if errors.Is(err, store.ErrExternalIDConflict) {
			writeErrCode(w, http.StatusConflict, "conflicto", err.Error())
			return
		}
		writeValidation(w, http.StatusUnprocessableEntity, nil, err.Error())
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
	w.WriteHeader(http.StatusNoContent)
}

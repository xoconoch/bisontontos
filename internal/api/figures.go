package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bisontontos/internal/store"
)

type uploadedFigureES struct {
	ID             string `json:"id"`
	URL            string `json:"url"`
	Ancho          int    `json:"ancho"`
	Alto           int    `json:"alto"`
	Mime           string `json:"mime"`
	Bytes          int    `json:"bytes"`
	NombreOriginal string `json:"nombre_original,omitempty"`
}

func figureToES(f store.Figure) uploadedFigureES {
	return uploadedFigureES{
		ID: f.ID, URL: f.URL(), Ancho: f.Width, Alto: f.Height,
		Mime: f.Mime, Bytes: f.Bytes, NombreOriginal: f.OriginalName,
	}
}

func (s *Server) handleUploadFigure(w http.ResponseWriter, r *http.Request) {
	maxBody := int64(store.MaxFigureBytes) + (1 << 20)
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := r.ParseMultipartForm(maxBody); err != nil {
		writeErr(w, http.StatusBadRequest, "solicitud multipart inválida o demasiado grande")
		return
	}
	file, header, err := r.FormFile("archivo")
	if err != nil {
		writeValidation(w, http.StatusBadRequest, map[string]string{"archivo": "falta la imagen"}, "falta el archivo de figura en el campo 'archivo'")
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, store.MaxFigureBytes+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "no se pudo leer el archivo")
		return
	}
	if len(data) > store.MaxFigureBytes {
		writeErrCode(w, http.StatusRequestEntityTooLarge, "payload_grande", "la imagen excede el tamaño máximo de 10 MB")
		return
	}
	fig, err := s.Store.SaveFigure(data, header.Filename)
	if err != nil {
		writeValidation(w, http.StatusUnprocessableEntity, map[string]string{"archivo": err.Error()}, err.Error())
		return
	}
	w.Header().Set("Location", fig.URL())
	writeJSON(w, http.StatusCreated, figureToES(*fig))
}

func (s *Server) handleGetFigure(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	fig, err := s.Store.GetFigure(id)
	if err != nil {
		if errors.Is(err, store.ErrFigureNotFound) {
			writeErr(w, http.StatusNotFound, "figura no encontrada")
			return
		}
		writeErr(w, http.StatusInternalServerError, "no se pudo consultar la figura")
		return
	}
	f, err := s.Store.OpenFigureFile(fig)
	if err != nil {
		writeErr(w, http.StatusNotFound, "figura no encontrada")
		return
	}
	defer func() { _ = f.Close() }()
	modTime, _ := time.Parse(time.RFC3339, fig.CreatedAt)
	w.Header().Set("Content-Type", fig.Mime)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", `"`+fig.ID+`"`)
	http.ServeContent(w, r, fig.FileName, modTime, f)
}

type relationInputES struct {
	DestinoID  string `json:"destino_id"`
	Texto      string `json:"texto"`
	Ocurrencia int    `json:"ocurrencia"`
}

func (s *Server) handleAdminListExerciseRelations(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	if _, err := s.Store.GetExercise(id); err != nil {
		if errors.Is(err, store.ErrExerciseNotFound) {
			writeErr(w, http.StatusNotFound, "ejercicio no encontrado")
			return
		}
		writeErr(w, http.StatusInternalServerError, "no se pudo consultar el ejercicio")
		return
	}
	items, err := s.Store.ListExerciseRelationsAdmin(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "no se pudieron listar las relaciones")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"elementos": items})
}

func (s *Server) handleAdminAddExerciseRelation(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	var in relationInputES
	if err := decodeJSON(r, &in); err != nil {
		writeValidation(w, http.StatusUnprocessableEntity, nil, "JSON inválido")
		return
	}
	target := strings.TrimSpace(in.DestinoID)
	if target == "" {
		writeValidation(w, http.StatusUnprocessableEntity, map[string]string{"destino_id": "es obligatorio"}, "destino_id es obligatorio")
		return
	}
	relationID, err := s.Store.AddManualExerciseRelation(id, target, in.Texto, in.Ocurrencia)
	if err != nil {
		if errors.Is(err, store.ErrExerciseNotFound) {
			writeErr(w, http.StatusNotFound, "ejercicio no encontrado")
			return
		}
		writeValidation(w, http.StatusUnprocessableEntity, nil, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": relationID, "origen": "manual", "destino_id": target})
}

func (s *Server) handleAdminDeleteExerciseRelation(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	relationID, err := strconv.ParseInt(chiURLParam(r, "relationId"), 10, 64)
	if err != nil || relationID <= 0 {
		writeValidation(w, http.StatusBadRequest, map[string]string{"relationId": "inválido"}, "id de relación inválido")
		return
	}
	if err := s.Store.DeleteManualExerciseRelation(id, relationID); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminAddExerciseFigure(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	var in exerciseFigureES
	if err := decodeJSON(r, &in); err != nil {
		writeValidation(w, http.StatusUnprocessableEntity, nil, "JSON inválido")
		return
	}
	ex, err := s.Store.AddExerciseFigure(id, store.ExerciseFigure{
		ID: in.ID, FigureID: in.FiguraID, URL: in.URL, Alt: in.Alt, Caption: in.Leyenda,
	})
	if err != nil {
		if errors.Is(err, store.ErrExerciseNotFound) {
			writeErr(w, http.StatusNotFound, "ejercicio no encontrado")
			return
		}
		writeValidation(w, http.StatusUnprocessableEntity, nil, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, exerciseToES(*ex))
}

func (s *Server) handleAdminRemoveExerciseFigure(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	figureID := chiURLParam(r, "figureId")
	ex, err := s.Store.RemoveExerciseFigure(id, figureID)
	if err != nil {
		if errors.Is(err, store.ErrExerciseNotFound) {
			writeErr(w, http.StatusNotFound, "ejercicio no encontrado")
			return
		}
		writeValidation(w, http.StatusUnprocessableEntity, nil, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, exerciseToES(*ex))
}

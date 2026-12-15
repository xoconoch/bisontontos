package api

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"bisontontos/internal/importer"
	"bisontontos/internal/store"
)

func semesterFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	base := u.Path
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	base = strings.TrimSuffix(base, ".pdf")
	base = strings.TrimPrefix(base, "horarios-fcfm-")
	return base
}

func (s *Server) handleImportHorarios(w http.ResponseWriter, r *http.Request) {
	ct := r.Header.Get("Content-Type")
	var pdfData []byte
	semester := ""
	apply := false
	activate := false
	sourceURL := ""
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(30 << 20); err != nil {
			writeErr(w, 400, "formulario inválido")
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			writeErr(w, 400, "falta el archivo PDF")
			return
		}
		defer file.Close()
		pdfData, err = io.ReadAll(io.LimitReader(file, 25<<20))
		if err != nil {
			writeErr(w, 400, "no se pudo leer el archivo")
			return
		}
		semester = strings.TrimSpace(r.FormValue("semester"))
		apply = r.FormValue("apply") == "1" || r.FormValue("apply") == "true"
		activate = r.FormValue("activate") == "1" || r.FormValue("activate") == "true"
		sourceURL = strings.TrimSpace(r.FormValue("source_url"))
		if sourceURL != "" {
			clean := sanitizeSourceURL(sourceURL)
			if clean == "" {
				writeErr(w, 400, "url fuente inválida")
				return
			}
			sourceURL = clean
		}
	} else {
		var body struct {
			URL      string `json:"url"`
			Semester string `json:"semester"`
			Apply    bool   `json:"apply"`
			Activate bool   `json:"activate"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, 400, "solicitud inválida")
			return
		}
		if strings.TrimSpace(body.URL) == "" {
			writeErr(w, 400, "indica la URL del PDF de horarios")
			return
		}
		data, err := importer.FetchHorariosPDF(r.Context(), s.HTTPClient, body.URL, s.ImportHosts)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		pdfData = data
		semester = strings.TrimSpace(body.Semester)
		if semester == "" {
			semester = semesterFromURL(body.URL)
		}
		apply = body.Apply
		activate = body.Activate
		sourceURL = sanitizeSourceURL(body.URL)
	}
	if !bytes.HasPrefix(pdfData, []byte("%PDF")) {
		writeErr(w, 400, "el archivo no parece ser un PDF")
		return
	}
	rows, err := importer.ParseHorariosPDF(pdfData)
	if err != nil {
		writeErr(w, 400, "no se pudo leer el PDF: "+err.Error())
		return
	}
	if len(rows) == 0 {
		writeErr(w, 400, "no se encontraron clases en el PDF, revisa el formato")
		return
	}
	res, err := importer.ImportHorarios(s.Store, rows, importer.ImportOptions{
		Semester: semester, Apply: apply, SourceURL: sourceURL, Activate: activate,
	})
	if err != nil {
		writeErr(w, 500, "error al importar: "+err.Error())
		return
	}
	if apply {
		summary := fmt.Sprintf("semestre %s: %d clases, %d profesores, %d nuevos, %d vinculados, %d sesiones de aula, %d aulas, %d advertencias",
			res.Semester, res.Rows, len(res.Teachers), len(res.NewTeachers), len(res.LinkedTeachers), res.Sessions, len(res.Rooms), len(res.Warnings))
		s.Store.LogImport("horarios", summary)
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleImportMisProfesores(w http.ResponseWriter, r *http.Request) {
	s.jobMu.Lock()
	running := s.job.Running
	s.jobMu.Unlock()
	if running {
		writeErr(w, 409, "ya hay una importacion en curso")
		return
	}
	var body struct {
		Limit        int  `json:"limit"`
		OnlyVerified bool `json:"only_verified"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	if body.Limit < 0 {
		writeErr(w, 400, "límite inválido")
		return
	}
	if body.Limit > 5000 {
		body.Limit = 5000
	}
	s.setJob(JobStatus{Running: true, Message: "iniciando importacion"})
	go func() {
		ctx := context.Background()
		sum, err := importer.ImportMisProfesores(ctx, s.HTTPClient, s.Store, body.Limit, body.OnlyVerified, func(done, total int, msg string) {
			s.setJob(JobStatus{Running: true, Done: done, Total: total, Message: msg})
		})
		if err != nil {
			s.setJob(JobStatus{Running: false, Error: err.Error(), Message: "error en la importacion"})
			return
		}
		summary := fmt.Sprintf("profesores %d, reseñas nuevas %d, omitidas %d, profesores nuevos %d, vinculados %d, pendientes %d, no verificados omitidos %d, errores %d",
			sum.Processed, sum.ReviewsImported, sum.ReviewsSkipped, sum.NewProfessors, sum.LinkedOfficial, sum.PendingLinks, sum.SkippedUnverified, sum.Errors)
		s.Store.LogImport("misprofesores", summary)
		s.setJob(JobStatus{Running: false, Done: sum.Processed, Total: sum.TotalTeachers, Message: summary})
	}()
	writeJSON(w, 202, map[string]any{"started": true})
}

func (s *Server) handleImportStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.getJob())
}

var _ = time.Now
var _ = store.Professor{}

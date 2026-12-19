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

type horariosResultES struct {
	Semestre             string   `json:"semestre"`
	Filas                int      `json:"filas"`
	Profesores           []string `json:"profesores"`
	ProfesoresNuevos     []string `json:"profesores_nuevos"`
	ProfesoresVinculados []string `json:"profesores_vinculados"`
	Cursos               int      `json:"cursos"`
	Sesiones             int      `json:"sesiones"`
	Aulas                []string `json:"aulas"`
	Advertencias         []string `json:"advertencias"`
	Aplicado             bool     `json:"aplicado"`
	Activado             bool     `json:"activado"`
}

func horariosResultToES(r importer.HorariosResult) horariosResultES {
	nonNil := func(v []string) []string {
		if v == nil {
			return []string{}
		}
		return v
	}
	return horariosResultES{
		Semestre: r.Semester, Filas: r.Rows, Profesores: nonNil(r.Teachers),
		ProfesoresNuevos: nonNil(r.NewTeachers), ProfesoresVinculados: nonNil(r.LinkedTeachers),
		Cursos: r.Courses, Sesiones: r.Sessions, Aulas: nonNil(r.Rooms),
		Advertencias: nonNil(r.Warnings), Aplicado: r.Applied, Activado: r.Activated,
	}
}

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
		file, _, err := r.FormFile("archivo")
		if err != nil {
			writeValidation(w, 400, map[string]string{"archivo": "falta el PDF"}, "falta el archivo PDF")
			return
		}
		defer func() { _ = file.Close() }()
		pdfData, err = io.ReadAll(io.LimitReader(file, 25<<20))
		if err != nil {
			writeErr(w, 400, "no se pudo leer el archivo")
			return
		}
		semester = strings.TrimSpace(r.FormValue("semestre"))
		apply = r.FormValue("aplicar") == "1" || r.FormValue("aplicar") == "true"
		activate = r.FormValue("activar") == "1" || r.FormValue("activar") == "true"
		sourceURL = strings.TrimSpace(r.FormValue("url_fuente"))
		if sourceURL != "" {
			clean := sanitizeSourceURL(sourceURL)
			if clean == "" {
				writeValidation(w, 400, map[string]string{"url_fuente": "inválida"}, "url fuente inválida")
				return
			}
			sourceURL = clean
		}
	} else {
		var body struct {
			URL      string `json:"url"`
			Semester string `json:"semestre"`
			Apply    bool   `json:"aplicar"`
			Activate bool   `json:"activar"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, 400, "solicitud inválida")
			return
		}
		if strings.TrimSpace(body.URL) == "" {
			writeValidation(w, 400, map[string]string{"url": "indica la URL del PDF de horarios"}, "indica la URL del PDF de horarios")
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
		writeValidation(w, 400, map[string]string{"archivo": "no parece ser un PDF"}, "el archivo no parece ser un PDF")
		return
	}
	rows, err := importer.ParseHorariosPDF(pdfData)
	if err != nil {
		writeValidation(w, 400, map[string]string{"archivo": "no se pudo leer"}, "no se pudo leer el PDF: "+err.Error())
		return
	}
	if len(rows) == 0 {
		writeValidation(w, 400, map[string]string{"archivo": "sin clases"}, "no se encontraron clases en el PDF, revisa el formato")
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
	writeJSON(w, 200, horariosResultToES(*res))
}

func (s *Server) handleImportMisProfesores(w http.ResponseWriter, r *http.Request) {
	s.jobMu.Lock()
	running := s.job.Running
	s.jobMu.Unlock()
	if running {
		writeErr(w, 409, "ya hay una importación en curso")
		return
	}
	var body struct {
		Limite          int  `json:"limite"`
		SoloVerificados bool `json:"solo_verificados"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	if body.Limite < 0 {
		writeValidation(w, 400, map[string]string{"limite": "inválido"}, "límite inválido")
		return
	}
	if body.Limite > 5000 {
		body.Limite = 5000
	}
	s.setJob(JobStatus{Running: true, Message: "iniciando importación"})
	go func() {
		ctx := context.Background()
		sum, err := importer.ImportMisProfesores(ctx, s.HTTPClient, s.Store, body.Limite, body.SoloVerificados, func(done, total int, msg string) {
			s.setJob(JobStatus{Running: true, Done: done, Total: total, Message: msg})
		})
		if err != nil {
			s.setJob(JobStatus{Running: false, Error: err.Error(), Message: "error en la importación"})
			return
		}
		summary := fmt.Sprintf("profesores %d, reseñas nuevas %d, omitidas %d, profesores nuevos %d, vinculados %d, pendientes %d, no verificados omitidos %d, errores %d",
			sum.Processed, sum.ReviewsImported, sum.ReviewsSkipped, sum.NewProfessors, sum.LinkedOfficial, sum.PendingLinks, sum.SkippedUnverified, sum.Errors)
		s.Store.LogImport("misprofesores", summary)
		s.setJob(JobStatus{Running: false, Done: sum.Processed, Total: sum.TotalTeachers, Message: summary})
	}()
	writeJSON(w, 202, s.getJob())
}

func (s *Server) handleImportStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.getJob())
}

var _ = time.Now
var _ = store.Professor{}

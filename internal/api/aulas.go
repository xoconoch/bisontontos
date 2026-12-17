package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"bisontontos/internal/store"
)

func (s *Server) handleAulas(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.GetPublicAulas()
	if err != nil {
		writeErr(w, 500, "no se pudo consultar el horario de aulas")
		return
	}
	data.SourceURL = sanitizeSourceURL(data.SourceURL)
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, 200, aulasDataToES(*data))
}

func normalizeAulaRoom(raw string) string {
	return strings.Join(strings.Fields(strings.ToUpper(strings.TrimSpace(raw))), " ")
}

func normalizeAulaNote(raw string) (string, error) {
	note := cleanText(raw)
	if len([]rune(note)) > 300 {
		return "", errors.New("el motivo no puede superar 300 caracteres")
	}
	return note, nil
}

func containsInt(list []int, value int) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

func validateAulaSlot(meta *store.AulaScheduleMeta, room string, day, startMin, endMin int) (string, error) {
	if meta == nil || !meta.Available {
		return "", errors.New("el semestre no tiene un horario de aulas disponible")
	}
	room = normalizeAulaRoom(room)
	if room == "" {
		return "", errors.New("indica el aula")
	}
	roomOK := false
	for _, candidate := range meta.Rooms {
		if candidate == room {
			roomOK = true
			break
		}
	}
	if !roomOK {
		return "", errors.New("el aula no pertenece al catálogo presencial del semestre")
	}
	if !containsInt(meta.Days, day) {
		return "", errors.New("el día no tiene clases registradas en el semestre")
	}
	if startMin%60 != 0 || endMin%60 != 0 {
		return "", errors.New("el horario debe usar bloques completos de una hora")
	}
	if startMin >= endMin {
		return "", errors.New("la hora de inicio debe ser menor que la hora de fin")
	}
	if startMin < meta.StartMin || endMin > meta.EndMin {
		return "", errors.New("el horario está fuera del rango disponible del semestre")
	}
	return room, nil
}

func (s *Server) handleCreateAulaReport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Room           string `json:"aula"`
		Day            int    `json:"dia"`
		StartMin       int    `json:"inicio_min"`
		EndMin         int    `json:"fin_min"`
		Note           string `json:"nota"`
		Website        string `json:"sitio_web"`
		TurnstileToken string `json:"token_turnstile"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	if body.Website != "" {
		writeJSON(w, 200, map[string]any{"duplicado": false, "mensaje": "Reporte enviado. Quedará pendiente de revisión."})
		return
	}
	ip := s.hashIP(r)
	if !s.allow(ip, "aula-report", 10, time.Hour) {
		writeErr(w, 429, "demasiados reportes de aula, espera un poco")
		return
	}
	if !s.verifyTurnstile(body.TurnstileToken) {
		writeErrCode(w, 400, "captcha_fallido", "verificación captcha fallida")
		return
	}
	sem, err := s.Store.ActiveSemester()
	if err != nil {
		writeErr(w, 500, "no se pudo consultar el semestre activo")
		return
	}
	if sem == nil {
		writeErr(w, 422, "no hay un semestre activo con horario de aulas")
		return
	}
	meta, err := s.Store.AulaScheduleMeta(sem.Name)
	if err != nil {
		writeErr(w, 500, "no se pudo consultar el horario de aulas")
		return
	}
	room, err := validateAulaSlot(meta, body.Room, body.Day, body.StartMin, body.EndMin)
	if err != nil {
		writeValidation(w, 400, map[string]string{"aula": err.Error()}, err.Error())
		return
	}
	note, err := normalizeAulaNote(body.Note)
	if err != nil {
		writeValidation(w, 400, map[string]string{"nota": err.Error()}, err.Error())
		return
	}
	duplicate, err := s.Store.CreateAulaReport(sem.Name, room, body.Day, body.StartMin, body.EndMin, note, ip)
	if err != nil {
		writeErr(w, 500, "no se pudo enviar el reporte")
		return
	}
	if duplicate {
		writeJSON(w, 200, map[string]any{"duplicado": true, "mensaje": "Este reporte ya está en revisión."})
		return
	}
	writeJSON(w, 201, map[string]any{"duplicado": false, "mensaje": "Reporte enviado. Quedará pendiente de revisión."})
}

func (s *Server) handleAdminSemesters(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListSemesters()
	if err != nil {
		writeErr(w, 500, "error al listar semestres")
		return
	}
	writeJSON(w, 200, map[string]any{"elementos": semestersToES(items)})
}

func (s *Server) handleAdminUpdateSemester(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(chiURLParam(r, "nombre"))
	if name == "" {
		writeValidation(w, 400, map[string]string{"nombre": "inválido"}, "semestre inválido")
		return
	}
	var body struct {
		Activo *bool `json:"activo"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Activo == nil {
		writeValidation(w, 400, map[string]string{"activo": "es obligatorio"}, "solicitud inválida")
		return
	}
	if !*body.Activo {
		writeErr(w, 422, "no se puede desactivar el semestre activo; activa otro semestre")
		return
	}
	if err := s.Store.SetActiveSemester(name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "semestre no encontrado")
			return
		}
		writeErr(w, 500, "no se pudo activar el semestre")
		return
	}
	s.Store.LogImport("semestre activo", "semestre activo: "+name)
	items, err := s.Store.ListSemesters()
	if err != nil {
		writeErr(w, 500, "error al listar semestres")
		return
	}
	for _, it := range items {
		if it.Name == name {
			writeJSON(w, 200, semesterToES(it))
			return
		}
	}
	writeErr(w, 404, "semestre no encontrado")
}

func (s *Server) handleAdminAulasMeta(w http.ResponseWriter, r *http.Request) {
	sems, err := s.Store.ListSemesters()
	if err != nil {
		writeErr(w, 500, "error al listar semestres")
		return
	}
	items := make([]aulaScheduleMetaES, 0, len(sems))
	for _, sem := range sems {
		meta, err := s.Store.AulaScheduleMeta(sem.Name)
		if err != nil {
			writeErr(w, 500, "error al consultar horarios de aulas")
			return
		}
		items = append(items, aulaScheduleMetaToES(*meta))
	}
	writeJSON(w, 200, map[string]any{"elementos": items})
}

func (s *Server) handleAdminListAulaReports(w http.ResponseWriter, r *http.Request) {
	estado := strings.TrimSpace(r.URL.Query().Get("estado"))
	items, err := s.Store.ListAulaReports("", 100)
	if err != nil {
		writeErr(w, 500, "error al listar reportes de aula")
		return
	}
	out := make([]aulaReportES, 0, len(items))
	wanted := ""
	if estado != "" && estado != "todos" {
		var ok bool
		wanted, ok = estadoAulaReporteStore(estado)
		if !ok {
			writeValidation(w, 400, map[string]string{"estado": "debe ser pendiente, aprobado, rechazado o todos"}, "estado inválido")
			return
		}
	}
	for _, it := range items {
		if wanted != "" && it.Status != wanted {
			continue
		}
		out = append(out, aulaReportToES(it))
	}
	writeJSON(w, 200, map[string]any{"elementos": out})
}

func (s *Server) handleAdminUpdateAulaReport(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	report, err := s.Store.GetAulaReport(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "reporte no encontrado")
			return
		}
		writeErr(w, 500, "no se pudo consultar el reporte")
		return
	}
	var body struct {
		Estado    string  `json:"estado"`
		Aula      *string `json:"aula"`
		Dia       *int    `json:"dia"`
		InicioMin *int    `json:"inicio_min"`
		FinMin    *int    `json:"fin_min"`
		Nota      *string `json:"nota"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	switch body.Estado {
	case "aprobado":
		room := report.Room
		if body.Aula != nil {
			room = *body.Aula
		}
		day := report.Day
		if body.Dia != nil {
			day = *body.Dia
		}
		start := report.StartMin
		if body.InicioMin != nil {
			start = *body.InicioMin
		}
		end := report.EndMin
		if body.FinMin != nil {
			end = *body.FinMin
		}
		noteRaw := report.Note
		if body.Nota != nil {
			noteRaw = *body.Nota
		}
		meta, err := s.Store.AulaScheduleMeta(report.Semester)
		if err != nil {
			writeErr(w, 500, "no se pudo consultar el horario del semestre")
			return
		}
		normalizedRoom, err := validateAulaSlot(meta, room, day, start, end)
		if err != nil {
			writeValidation(w, 400, map[string]string{"aula": err.Error()}, err.Error())
			return
		}
		note, err := normalizeAulaNote(noteRaw)
		if err != nil {
			writeValidation(w, 400, map[string]string{"nota": err.Error()}, err.Error())
			return
		}
		occ, err := s.Store.ApproveAulaReport(id, normalizedRoom, day, start, end, note)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeErr(w, 404, "reporte no encontrado")
				return
			}
			if errors.Is(err, store.ErrAulaReportNotPending) {
				writeErr(w, 409, "el reporte ya fue revisado")
				return
			}
			writeErr(w, 500, "no se pudo aprobar el reporte")
			return
		}
		s.Store.LogImport("aula ocupada", "ocupación manual aprobada: "+normalizedRoom)
		updated, err := s.Store.GetAulaReport(id)
		if err != nil {
			writeErr(w, 500, "no se pudo consultar el reporte actualizado")
			return
		}
		_ = occ
		writeJSON(w, 200, aulaReportToES(*updated))
	case "rechazado":
		if err := s.Store.RejectAulaReport(id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeErr(w, 404, "reporte no encontrado")
				return
			}
			if errors.Is(err, store.ErrAulaReportNotPending) {
				writeErr(w, 409, "el reporte ya fue revisado")
				return
			}
			writeErr(w, 500, "no se pudo rechazar el reporte")
			return
		}
		updated, err := s.Store.GetAulaReport(id)
		if err != nil {
			writeErr(w, 500, "no se pudo consultar el reporte actualizado")
			return
		}
		writeJSON(w, 200, aulaReportToES(*updated))
	default:
		writeValidation(w, 400, map[string]string{"estado": "debe ser aprobado o rechazado"}, "estado inválido")
	}
}

func (s *Server) handleAdminListAulaOccupancies(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListAulaOccupancies()
	if err != nil {
		writeErr(w, 500, "error al listar ocupaciones manuales")
		return
	}
	out := make([]aulaOccupancyES, 0, len(items))
	for _, it := range items {
		out = append(out, aulaOccupancyToES(it))
	}
	writeJSON(w, 200, map[string]any{"elementos": out})
}

func (s *Server) handleAdminCreateAulaOccupancy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Semester string `json:"semestre"`
		Room     string `json:"aula"`
		Day      int    `json:"dia"`
		StartMin int    `json:"inicio_min"`
		EndMin   int    `json:"fin_min"`
		Note     string `json:"nota"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	semester := strings.TrimSpace(body.Semester)
	if semester == "" {
		sem, err := s.Store.ActiveSemester()
		if err != nil {
			writeErr(w, 500, "no se pudo consultar el semestre activo")
			return
		}
		if sem == nil {
			writeErr(w, 422, "no hay semestre activo")
			return
		}
		semester = sem.Name
	}
	meta, err := s.Store.AulaScheduleMeta(semester)
	if err != nil {
		writeErr(w, 500, "no se pudo consultar el horario del semestre")
		return
	}
	if !meta.Available {
		writeValidation(w, 400, map[string]string{"semestre": "no tiene horario de aulas disponible"}, "el semestre no tiene un horario de aulas disponible")
		return
	}
	room, err := validateAulaSlot(meta, body.Room, body.Day, body.StartMin, body.EndMin)
	if err != nil {
		writeValidation(w, 400, map[string]string{"aula": err.Error()}, err.Error())
		return
	}
	note, err := normalizeAulaNote(body.Note)
	if err != nil {
		writeValidation(w, 400, map[string]string{"nota": err.Error()}, err.Error())
		return
	}
	occ, err := s.Store.CreateAulaOccupancy(store.AulaOccupancy{
		Semester: semester, Room: room, Day: body.Day, StartMin: body.StartMin, EndMin: body.EndMin, Note: note,
	})
	if err != nil {
		writeErr(w, 500, "no se pudo crear la ocupación manual")
		return
	}
	s.Store.LogImport("aula ocupada", "ocupación manual creada: "+room)
	writeJSON(w, 201, aulaOccupancyToES(*occ))
}

func (s *Server) handleAdminUpdateAulaOccupancy(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	existing, err := s.Store.GetAulaOccupancy(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "ocupación no encontrada")
			return
		}
		writeErr(w, 500, "no se pudo consultar la ocupación")
		return
	}
	var body struct {
		Room     string `json:"aula"`
		Day      int    `json:"dia"`
		StartMin int    `json:"inicio_min"`
		EndMin   int    `json:"fin_min"`
		Note     string `json:"nota"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	meta, err := s.Store.AulaScheduleMeta(existing.Semester)
	if err != nil {
		writeErr(w, 500, "no se pudo consultar el horario del semestre")
		return
	}
	room, err := validateAulaSlot(meta, body.Room, body.Day, body.StartMin, body.EndMin)
	if err != nil {
		writeValidation(w, 400, map[string]string{"aula": err.Error()}, err.Error())
		return
	}
	note, err := normalizeAulaNote(body.Note)
	if err != nil {
		writeValidation(w, 400, map[string]string{"nota": err.Error()}, err.Error())
		return
	}
	occ, err := s.Store.UpdateAulaOccupancy(id, room, body.Day, body.StartMin, body.EndMin, note)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "ocupación no encontrada")
			return
		}
		writeErr(w, 500, "no se pudo actualizar la ocupación")
		return
	}
	writeJSON(w, 200, aulaOccupancyToES(*occ))
}

func (s *Server) handleAdminDeleteAulaOccupancy(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	if err := s.Store.DeleteAulaOccupancy(id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "ocupación no encontrada")
			return
		}
		writeErr(w, 500, "no se pudo eliminar la ocupación")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

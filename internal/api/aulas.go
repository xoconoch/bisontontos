package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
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
		writeJSON(w, 200, map[string]any{"correcto": true, "duplicado": false, "mensaje": "Reporte enviado. Quedará pendiente de revisión."})
		return
	}
	ip := s.hashIP(r)
	if !s.allow(ip, "aula-report", 10, time.Hour) {
		writeErr(w, 429, "demasiados reportes de aula, espera un poco")
		return
	}
	if !s.verifyTurnstile(body.TurnstileToken) {
		writeErr(w, 400, "verificación captcha fallida")
		return
	}
	sem, err := s.Store.ActiveSemester()
	if err != nil {
		writeErr(w, 500, "no se pudo consultar el semestre activo")
		return
	}
	if sem == nil {
		writeErr(w, 400, "no hay un semestre activo con horario de aulas")
		return
	}
	meta, err := s.Store.AulaScheduleMeta(sem.Name)
	if err != nil {
		writeErr(w, 500, "no se pudo consultar el horario de aulas")
		return
	}
	room, err := validateAulaSlot(meta, body.Room, body.Day, body.StartMin, body.EndMin)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	note, err := normalizeAulaNote(body.Note)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	duplicate, err := s.Store.CreateAulaReport(sem.Name, room, body.Day, body.StartMin, body.EndMin, note, ip)
	if err != nil {
		writeErr(w, 500, "no se pudo enviar el reporte")
		return
	}
	if duplicate {
		writeJSON(w, 200, map[string]any{"correcto": true, "duplicado": true, "mensaje": "Este reporte ya está en revisión."})
		return
	}
	writeJSON(w, 201, map[string]any{"correcto": true, "duplicado": false, "mensaje": "Reporte enviado. Quedará pendiente de revisión."})
}

func (s *Server) handleAdminSemesters(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListSemesters()
	if err != nil {
		writeErr(w, 500, "error al listar semestres")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAdminSetActiveSemester(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Semester string `json:"semester"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Semester) == "" {
		writeErr(w, 400, "semestre inválido")
		return
	}
	name := strings.TrimSpace(body.Semester)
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
	writeJSON(w, 200, map[string]any{"ok": true, "items": items})
}

func (s *Server) handleAdminAulasMeta(w http.ResponseWriter, r *http.Request) {
	sems, err := s.Store.ListSemesters()
	if err != nil {
		writeErr(w, 500, "error al listar semestres")
		return
	}
	items := make([]store.AulaScheduleMeta, 0, len(sems))
	for _, sem := range sems {
		meta, err := s.Store.AulaScheduleMeta(sem.Name)
		if err != nil {
			writeErr(w, 500, "error al consultar horarios de aulas")
			return
		}
		items = append(items, *meta)
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAdminListAulaReports(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status == "" {
		status = "pending"
	}
	items, err := s.Store.ListAulaReports(status, 100)
	if err != nil {
		writeErr(w, 500, "error al listar reportes de aula")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAdminApproveAulaReport(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "id inválido")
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
		Room     string `json:"room"`
		Day      int    `json:"day"`
		StartMin int    `json:"start_min"`
		EndMin   int    `json:"end_min"`
		Note     string `json:"note"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	meta, err := s.Store.AulaScheduleMeta(report.Semester)
	if err != nil {
		writeErr(w, 500, "no se pudo consultar el horario del semestre")
		return
	}
	room, err := validateAulaSlot(meta, body.Room, body.Day, body.StartMin, body.EndMin)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	note, err := normalizeAulaNote(body.Note)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	occ, err := s.Store.ApproveAulaReport(id, room, body.Day, body.StartMin, body.EndMin, note)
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
	s.Store.LogImport("aula ocupada", "ocupación manual aprobada: "+room)
	writeJSON(w, 200, map[string]any{"ok": true, "occupancy": occ})
}

func (s *Server) handleAdminRejectAulaReport(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "id inválido")
		return
	}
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
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminListAulaOccupancies(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListAulaOccupancies()
	if err != nil {
		writeErr(w, 500, "error al listar ocupaciones manuales")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAdminCreateAulaOccupancy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Semester string `json:"semester"`
		Room     string `json:"room"`
		Day      int    `json:"day"`
		StartMin int    `json:"start_min"`
		EndMin   int    `json:"end_min"`
		Note     string `json:"note"`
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
			writeErr(w, 400, "no hay semestre activo")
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
		writeErr(w, 400, "el semestre no tiene un horario de aulas disponible")
		return
	}
	room, err := validateAulaSlot(meta, body.Room, body.Day, body.StartMin, body.EndMin)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	note, err := normalizeAulaNote(body.Note)
	if err != nil {
		writeErr(w, 400, err.Error())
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
	writeJSON(w, 201, map[string]any{"ok": true, "occupancy": occ})
}

func (s *Server) handleAdminUpdateAulaOccupancy(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "id inválido")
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
		Room     string `json:"room"`
		Day      int    `json:"day"`
		StartMin int    `json:"start_min"`
		EndMin   int    `json:"end_min"`
		Note     string `json:"note"`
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
		writeErr(w, 400, err.Error())
		return
	}
	note, err := normalizeAulaNote(body.Note)
	if err != nil {
		writeErr(w, 400, err.Error())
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
	writeJSON(w, 200, map[string]any{"ok": true, "occupancy": occ})
}

func (s *Server) handleAdminDeleteAulaOccupancy(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "id inválido")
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
	writeJSON(w, 200, map[string]any{"ok": true})
}

package api

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bisontontos/internal/store"
)

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	subjects, _ := s.Store.ListSubjects()
	if subjects == nil {
		subjects = []store.Subject{}
	}
	writeJSON(w, 200, map[string]any{
		"version":               s.Version,
		"clave_sitio_turnstile": s.TurnstileKey,
		"materias":              subjectsToES(subjects),
	})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.Stats()
	if err != nil {
		writeErr(w, 500, "no se pudieron obtener estadísticas")
		return
	}
	writeJSON(w, 200, map[string]any{
		"profesores":          st["professors"],
		"verificados":         st["verified"],
		"resenas":             st["reviews"],
		"resenas_importadas":  st["imported_reviews"],
		"vinculos_pendientes": st["pending_links"],
		"reportes_abiertos":   st["open_reports"],
	})
}

func professorSortStore(orden string) string {
	switch strings.TrimPrefix(orden, "-") {
	case "nombre":
		return "name"
	case "promedio":
		return "rating"
	case "recientes", "creado_en":
		return "recent"
	case "resenas":
		return "reviews"
	default:
		return ""
	}
}

func verifiedFilterStore(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "si", "true", "1", "verificado", "verificados":
		return "verified"
	case "no", "false", "0", "no_verificado", "no_verificados":
		return "unverified"
	default:
		return ""
	}
}

func (s *Server) handleListProfessors(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, limit, offset := parsePagination(r, 24, 100)
	f := store.ProfessorFilter{
		Query:      searchParam(r),
		Verified:   verifiedFilterStore(q.Get("verificado")),
		Department: strings.TrimSpace(q.Get("departamento")),
		Sort:       professorSortStore(q.Get("orden")),
		Limit:      limit,
		Offset:     offset,
	}
	items, total, err := s.Store.ListProfessors(f)
	if err != nil {
		writeErr(w, 500, "no se pudo listar profesores")
		return
	}
	out := make([]professorES, 0, len(items))
	for i := range items {
		out = append(out, professorToES(&items[i]))
	}
	writeJSON(w, 200, map[string]any{
		"elementos": out, "total": total, "pagina": page, "limite": limit,
	})
}

func (s *Server) handleGetProfessor(w http.ResponseWriter, r *http.Request) {
	slug := chiURLParam(r, "slug")
	p, err := s.Store.GetProfessorBySlug(slug)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "profesor no encontrado")
			return
		}
		writeErr(w, 500, "error al consultar profesor")
		return
	}
	writeJSON(w, 200, professorToES(p))
}

func (s *Server) handleListReviews(w http.ResponseWriter, r *http.Request) {
	slug := chiURLParam(r, "slug")
	p, err := s.Store.GetProfessorBySlug(slug)
	if err != nil {
		writeErr(w, 404, "profesor no encontrado")
		return
	}
	reviews, err := s.Store.ListReviews(p.ID, false)
	if err != nil {
		writeErr(w, 500, "no se pudieron cargar reseñas")
		return
	}
	writeJSON(w, 200, map[string]any{"elementos": reviewsToES(reviews)})
}

func (s *Server) handleCreateProfessor(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name           string `json:"nombre"`
		TurnstileToken string `json:"token_turnstile"`
		Honeypot       string `json:"sitio_web"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	if body.Honeypot != "" {
		writeErr(w, 400, "solicitud rechazada")
		return
	}
	name := cleanText(body.Name)
	if len([]rune(name)) < 5 || len([]rune(name)) > 120 {
		writeValidation(w, 400, map[string]string{"nombre": "debe tener entre 5 y 120 caracteres"}, "nombre inválido")
		return
	}
	ip := s.hashIP(r)
	if !s.allow(ip, "professor", 4, time.Hour) {
		writeErr(w, 429, "demasiados intentos, espera un momento")
		return
	}
	if !s.verifyTurnstile(body.TurnstileToken) {
		writeErrCode(w, 400, "captcha_fallido", "verificación captcha fallida")
		return
	}
	norm := store.NormalizeName(name)
	existing, _ := s.Store.ProfessorByNormalized(norm)
	if len(existing) > 0 {
		writeErr(w, 409, "ya existe un profesor con ese nombre")
		return
	}
	slug := store.Slugify(name)
	if _, err := s.Store.GetProfessorBySlug(slug); err == nil {
		slug = fmt.Sprintf("%s-%d", slug, time.Now().Unix()%100000)
	}
	p, err := s.Store.CreateProfessor(name, "", "user", "", slug, false)
	if err != nil {
		writeErr(w, 500, "no se pudo crear el profesor")
		return
	}
	writeJSON(w, 201, professorToES(p))
}

func (s *Server) handleCreateReview(w http.ResponseWriter, r *http.Request) {
	slug := chiURLParam(r, "slug")
	p, err := s.Store.GetProfessorBySlug(slug)
	if err != nil {
		writeErr(w, 404, "profesor no encontrado")
		return
	}
	var body struct {
		Rating         *int     `json:"calificacion"`
		Difficulty     *int     `json:"dificultad"`
		WouldTakeAgain *int     `json:"volveria_a_tomar"`
		Comment        string   `json:"comentario"`
		Subject        string   `json:"materia"`
		Period         string   `json:"periodo"`
		Tags           []string `json:"etiquetas"`
		Alias          string   `json:"alias"`
		TurnstileToken string   `json:"token_turnstile"`
		Honeypot       string   `json:"sitio_web"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	if body.Honeypot != "" {
		writeErr(w, 400, "solicitud rechazada")
		return
	}
	fields := map[string]string{}
	if body.Rating == nil || *body.Rating < 1 || *body.Rating > 10 {
		fields["calificacion"] = "debe estar entre 1 y 10"
	}
	if body.Difficulty == nil || *body.Difficulty < 1 || *body.Difficulty > 5 {
		fields["dificultad"] = "debe estar entre 1 y 5"
	}
	if body.WouldTakeAgain == nil || (*body.WouldTakeAgain != 0 && *body.WouldTakeAgain != 1) {
		fields["volveria_a_tomar"] = "indica si recomiendas al profesor"
	}
	comment := cleanText(body.Comment)
	n := len([]rune(comment))
	if n < 20 || n > 2000 {
		fields["comentario"] = "debe tener entre 20 y 2000 caracteres"
	}
	if len(fields) > 0 {
		writeValidation(w, 400, fields, "reseña inválida")
		return
	}
	if msg := moderateComment(comment); msg != "" {
		writeErr(w, 422, msg)
		return
	}
	subject := cleanText(body.Subject)
	if len([]rune(subject)) > 120 {
		writeValidation(w, 400, map[string]string{"materia": "es demasiado larga"}, "reseña inválida")
		return
	}
	period := cleanText(body.Period)
	if len([]rune(period)) > 60 {
		writeValidation(w, 400, map[string]string{"periodo": "es demasiado largo"}, "reseña inválida")
		return
	}
	alias := cleanText(body.Alias)
	if len([]rune(alias)) > 40 {
		writeValidation(w, 400, map[string]string{"alias": "es demasiado largo"}, "reseña inválida")
		return
	}
	if alias == "" {
		alias = "Anónimo"
	}
	ip := s.hashIP(r)
	if !s.allow(ip, "review", 5, time.Hour) {
		writeErr(w, 429, "demasiadas reseñas seguidas, intenta más tarde")
		return
	}
	if !s.verifyTurnstile(body.TurnstileToken) {
		writeErrCode(w, 400, "captcha_fallido", "verificación captcha fallida")
		return
	}
	id, err := s.Store.CreateReview(store.NewReview{
		ProfessorID:    p.ID,
		Source:         "local",
		Rating:         body.Rating,
		Difficulty:     body.Difficulty,
		WouldTakeAgain: body.WouldTakeAgain,
		Comment:        comment,
		Subject:        subject,
		Period:         period,
		Tags:           cleanTags(body.Tags),
		Alias:          alias,
		Status:         "visible",
		IPHash:         ip,
	})
	if err != nil {
		writeErr(w, 500, "no se pudo guardar la reseña")
		return
	}
	writeJSON(w, 201, map[string]any{"id": id})
}

func (s *Server) handleReportReview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	var body struct {
		Reason         string `json:"motivo"`
		Details        string `json:"detalles"`
		TurnstileToken string `json:"token_turnstile"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	reason := cleanText(body.Reason)
	details := cleanText(body.Details)
	if reason == "" || len([]rune(reason)) > 80 || len([]rune(details)) > 500 {
		writeValidation(w, 400, map[string]string{"motivo": "inválido"}, "motivo inválido")
		return
	}
	ip := s.hashIP(r)
	if !s.allow(ip, "report", 15, time.Hour) {
		writeErr(w, 429, "demasiados reportes, espera un poco")
		return
	}
	if !s.verifyTurnstile(body.TurnstileToken) {
		writeErrCode(w, 400, "captcha_fallido", "verificación captcha fallida")
		return
	}
	exists, err := s.Store.ReviewExistsByID(id)
	if err != nil {
		writeErr(w, 500, "no se pudo enviar el reporte")
		return
	}
	if !exists {
		writeErr(w, 404, "reseña no encontrada")
		return
	}
	reportID, err := s.Store.CreateReport(id, reason, details)
	if err != nil {
		writeErr(w, 500, "no se pudo enviar el reporte")
		return
	}
	writeJSON(w, 201, map[string]any{"id": reportID, "id_resena": id, "estado": "abierto"})
}

func (s *Server) handleCreateRequest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProfessorID    *int64 `json:"id_profesor"`
		Name           string `json:"nombre"`
		Email          string `json:"correo"`
		Message        string `json:"mensaje"`
		Website        string `json:"sitio_web"`
		TurnstileToken string `json:"token_turnstile"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	if body.Website != "" {
		writeErr(w, 400, "solicitud rechazada")
		return
	}
	name := cleanText(body.Name)
	email := cleanText(body.Email)
	message := cleanText(body.Message)
	fields := map[string]string{}
	if len([]rune(name)) < 3 || len([]rune(name)) > 100 {
		fields["nombre"] = "inválido"
	}
	if !validEmail(email) {
		fields["correo"] = "inválido"
	}
	if len([]rune(message)) < 10 || len([]rune(message)) > 1500 {
		fields["mensaje"] = "debe tener entre 10 y 1500 caracteres"
	}
	if len(fields) > 0 {
		writeValidation(w, 400, fields, "solicitud inválida")
		return
	}
	ip := s.hashIP(r)
	if !s.allow(ip, "request", 5, time.Hour) {
		writeErr(w, 429, "demasiadas solicitudes, intenta más tarde")
		return
	}
	if !s.verifyTurnstile(body.TurnstileToken) {
		writeErrCode(w, 400, "captcha_fallido", "verificación captcha fallida")
		return
	}
	id, err := s.Store.CreateRequest(body.ProfessorID, name, email, message)
	if err != nil {
		writeErr(w, 500, "no se pudo guardar la solicitud")
		return
	}
	writeJSON(w, 201, map[string]any{"id": id, "estado": "abierta"})
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func (s *Server) handleRecentReviews(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.RecentReviews(8)
	if err != nil {
		writeErr(w, 500, "no se pudieron cargar reseñas recientes")
		return
	}
	if items == nil {
		items = []store.Review{}
	}
	writeJSON(w, 200, map[string]any{"elementos": reviewsToES(items)})
}

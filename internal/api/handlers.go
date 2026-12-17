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

func (s *Server) handleListProfessors(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("pagina"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(q.Get("limite"))
	if limit <= 0 || limit > 100 {
		limit = 24
	}
	verified := ""
	switch q.Get("verificado") {
	case "si":
		verified = "verified"
	case "no":
		verified = "unverified"
	}
	sortParam := ""
	switch q.Get("orden") {
	case "nombre":
		sortParam = "name"
	case "promedio":
		sortParam = "rating"
	case "recientes":
		sortParam = "recent"
	case "resenas":
		sortParam = "reviews"
	}
	f := store.ProfessorFilter{
		Query:      strings.TrimSpace(q.Get("texto")),
		Verified:   verified,
		Department: strings.TrimSpace(q.Get("departamento")),
		Sort:       sortParam,
		Limit:      limit,
		Offset:     (page - 1) * limit,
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
		"elementos": out,
		"total":     total,
		"pagina":    page,
		"limite":    limit,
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
		writeErr(w, 400, "el nombre debe tener entre 5 y 120 caracteres")
		return
	}
	ip := s.hashIP(r)
	if !s.allow(ip, "professor", 4, time.Hour) {
		writeErr(w, 429, "demasiados intentos, espera un momento")
		return
	}
	if !s.verifyTurnstile(body.TurnstileToken) {
		writeErr(w, 400, "verificación captcha fallida")
		return
	}
	norm := store.NormalizeName(name)
	existing, _ := s.Store.ProfessorByNormalized(norm)
	if len(existing) > 0 {
		writeJSON(w, 409, map[string]any{
			"error":     "ya existe un profesor con ese nombre",
			"existente": professorToES(&existing[0]),
		})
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

func ptrInt(v int) *int { return &v }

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
	if body.Rating == nil || *body.Rating < 1 || *body.Rating > 10 {
		writeErr(w, 400, "la calificación general debe estar entre 1 y 10")
		return
	}
	if body.Difficulty == nil || *body.Difficulty < 1 || *body.Difficulty > 5 {
		writeErr(w, 400, "la dificultad debe estar entre 1 y 5")
		return
	}
	if body.WouldTakeAgain == nil || (*body.WouldTakeAgain != 0 && *body.WouldTakeAgain != 1) {
		writeErr(w, 400, "indica si recomiendas al profesor")
		return
	}
	comment := cleanText(body.Comment)
	n := len([]rune(comment))
	if n < 20 || n > 2000 {
		writeErr(w, 400, "el comentario debe tener entre 20 y 2000 caracteres")
		return
	}
	if msg := moderateComment(comment); msg != "" {
		writeErr(w, 400, msg)
		return
	}
	subject := cleanText(body.Subject)
	if len([]rune(subject)) > 120 {
		writeErr(w, 400, "la materia es demasiado larga")
		return
	}
	period := cleanText(body.Period)
	if len([]rune(period)) > 60 {
		writeErr(w, 400, "el periodo es demasiado largo")
		return
	}
	alias := cleanText(body.Alias)
	if len([]rune(alias)) > 40 {
		writeErr(w, 400, "el alias es demasiado largo")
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
		writeErr(w, 400, "verificación captcha fallida")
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
		writeErr(w, 400, "id inválido")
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
		writeErr(w, 400, "motivo inválido")
		return
	}
	ip := s.hashIP(r)
	if !s.allow(ip, "report", 15, time.Hour) {
		writeErr(w, 429, "demasiados reportes, espera un poco")
		return
	}
	if !s.verifyTurnstile(body.TurnstileToken) {
		writeErr(w, 400, "verificación captcha fallida")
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
	if err := s.Store.CreateReport(id, reason, details); err != nil {
		writeErr(w, 500, "no se pudo enviar el reporte")
		return
	}
	writeJSON(w, 201, map[string]any{"correcto": true})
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
	if len([]rune(name)) < 3 || len([]rune(name)) > 100 {
		writeErr(w, 400, "nombre inválido")
		return
	}
	if !validEmail(email) {
		writeErr(w, 400, "correo inválido")
		return
	}
	if len([]rune(message)) < 10 || len([]rune(message)) > 1500 {
		writeErr(w, 400, "el mensaje debe tener entre 10 y 1500 caracteres")
		return
	}
	ip := s.hashIP(r)
	if !s.allow(ip, "request", 5, time.Hour) {
		writeErr(w, 429, "demasiadas solicitudes, intenta más tarde")
		return
	}
	if !s.verifyTurnstile(body.TurnstileToken) {
		writeErr(w, 400, "verificación captcha fallida")
		return
	}
	if err := s.Store.CreateRequest(body.ProfessorID, name, email, message); err != nil {
		writeErr(w, 500, "no se pudo guardar la solicitud")
		return
	}
	writeJSON(w, 201, map[string]any{"correcto": true})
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

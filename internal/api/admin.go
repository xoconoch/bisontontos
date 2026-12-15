package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bisontontos/internal/store"
	"bisontontos/internal/totp"

	"github.com/go-chi/chi/v5"
)

func chiURLParam(r *http.Request, key string) string {
	return chi.URLParam(r, key)
}

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
		Totp     string `json:"totp"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	ip := s.clientIP(r)
	if !s.allow(ip, "admin-login", 5, 15*time.Minute) ||
		!s.allow("global", "admin-login-global", 20, 15*time.Minute) {
		writeErr(w, 429, "demasiados intentos de inicio de sesión, espera un momento")
		return
	}
	ipHash := s.hashIP(r)
	gotPass := sha256.Sum256([]byte(body.Password))
	wantPass := sha256.Sum256([]byte(s.AdminPassword))
	if subtle.ConstantTimeCompare(gotPass[:], wantPass[:]) != 1 {
		s.Store.LogSecurityEvent("admin_login_failed", "admin", ipHash, "contraseña incorrecta")
		writeErr(w, 401, "contraseña o código incorrectos")
		return
	}
	step, ok := totp.ValidateCode(s.TOTPSecret, body.Totp, s.now())
	if !ok {
		s.Store.LogSecurityEvent("admin_login_failed", "admin", ipHash, "código TOTP incorrecto")
		writeErr(w, 401, "contraseña o código incorrectos")
		return
	}
	used, err := s.Store.ConsumeTOTPStep(step)
	if err != nil {
		writeErr(w, 500, "no se pudo iniciar sesión")
		return
	}
	if !used {
		s.Store.LogSecurityEvent("admin_login_failed", "admin", ipHash, "código TOTP reutilizado")
		writeErr(w, 401, "el código de verificación ya fue utilizado; espera al siguiente")
		return
	}
	rawToken := make([]byte, 32)
	if _, err := rand.Read(rawToken); err != nil {
		writeErr(w, 500, "no se pudo iniciar sesión")
		return
	}
	token := base64.RawURLEncoding.EncodeToString(rawToken)
	exp := time.Now().Add(s.sessionTTL).UTC()
	if err := s.Store.CreateAdminSession(hashSessionToken(token), s.passwordTag(), exp.Format(time.RFC3339)); err != nil {
		writeErr(w, 500, "no se pudo iniciar sesión")
		return
	}
	s.Store.LogSecurityEvent("admin_login", "admin", ipHash, "inicio de sesión exitoso")
	http.SetCookie(w, &http.Cookie{
		Name:     "admin_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   sessionCookieSecure(r),
		Expires:  exp,
		MaxAge:   int(s.sessionTTL.Seconds()),
	})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("admin_session"); err == nil && c.Value != "" {
		_ = s.Store.DeleteAdminSession(hashSessionToken(c.Value))
		s.Store.LogSecurityEvent("admin_logout", "admin", s.hashIP(r), "cierre de sesión")
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "admin_session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   sessionCookieSecure(r),
	})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminSecurityEvents(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.Store.ListSecurityEvents(limit)
	if err != nil {
		writeErr(w, 500, "no se pudieron cargar los eventos de seguridad")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.Stats()
	if err != nil {
		writeErr(w, 500, "error")
		return
	}
	if st == nil {
		st = map[string]any{}
	}
	job := s.getJob()
	writeJSON(w, 200, map[string]any{"stats": st, "job": job})
}

func (s *Server) handleAdminImports(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.RecentImports(30)
	if err != nil {
		writeErr(w, 500, "error")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAdminListProfessors(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	limit := 50
	items, total, err := s.Store.ListProfessors(store.ProfessorFilter{
		Query:    strings.TrimSpace(q.Get("q")),
		Verified: q.Get("verified"),
		Sort:     q.Get("sort"),
		Limit:    limit,
		Offset:   (page - 1) * limit,
	})
	if err != nil {
		writeErr(w, 500, "error")
		return
	}
	if items == nil {
		items = []store.Professor{}
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total, "page": page, "limit": limit})
}

func (s *Server) handleAdminUpdateProfessor(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "id inválido")
		return
	}
	p, err := s.Store.GetProfessorByID(id)
	if err != nil {
		writeErr(w, 404, "profesor no encontrado")
		return
	}
	var body struct {
		Name       *string `json:"name"`
		Department *string `json:"department"`
		Verified   *bool   `json:"verified"`
		Slug       *string `json:"slug"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	name := p.Name
	if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
		name = cleanText(*body.Name)
	}
	dept := p.Department
	if body.Department != nil {
		dept = cleanText(*body.Department)
	}
	slug := p.Slug
	if body.Slug != nil && strings.TrimSpace(*body.Slug) != "" {
		slug = store.Slugify(*body.Slug)
	}
	verified := p.Verified
	if body.Verified != nil {
		verified = *body.Verified
	}
	if err := s.Store.UpdateProfessor(id, name, dept, slug, verified); err != nil {
		if store.IsUniqueErr(err) {
			writeErr(w, 409, "slug duplicado")
			return
		}
		writeErr(w, 500, "no se pudo actualizar")
		return
	}
	updated, _ := s.Store.GetProfessorByID(id)
	writeJSON(w, 200, updated)
}

func (s *Server) handleAdminMergeProfessors(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TargetID int64 `json:"target_id"`
		SourceID int64 `json:"source_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	if body.TargetID == body.SourceID || body.TargetID <= 0 || body.SourceID <= 0 {
		writeErr(w, 400, "ids inválidos")
		return
	}
	if err := s.Store.MergeProfessors(body.TargetID, body.SourceID); err != nil {
		writeErr(w, 500, "no se pudo fusionar")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminDeleteProfessor(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "id inválido")
		return
	}
	if err := s.Store.DeleteProfessor(id); err != nil {
		writeErr(w, 500, "no se pudo eliminar")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminListReviews(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListAllReviews(r.URL.Query().Get("status"), 200)
	if err != nil {
		writeErr(w, 500, "error")
		return
	}
	if items == nil {
		items = []store.Review{}
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAdminReviewStatus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "id inválido")
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(r, &body); err != nil || (body.Status != "visible" && body.Status != "hidden") {
		writeErr(w, 400, "estado inválido")
		return
	}
	if err := s.Store.SetReviewStatus(id, body.Status); err != nil {
		writeErr(w, 500, "no se pudo actualizar")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminDeleteReview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "id inválido")
		return
	}
	if err := s.Store.DeleteReview(id); err != nil {
		writeErr(w, 500, "no se pudo eliminar")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminListReports(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListReports(r.URL.Query().Get("status"))
	if err != nil {
		writeErr(w, 500, "error")
		return
	}
	if items == nil {
		items = []store.Report{}
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAdminResolveReport(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "id inválido")
		return
	}
	_ = s.Store.ResolveReport(id, "resolved")
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminListRequests(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListRequests()
	if err != nil {
		writeErr(w, 500, "error")
		return
	}
	if items == nil {
		items = []store.Request{}
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAdminResolveRequest(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "id inválido")
		return
	}
	_ = s.Store.ResolveRequest(id, "resolved")
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminPendingLinks(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListPendingLinks()
	if err != nil {
		writeErr(w, 500, "error")
		return
	}
	if items == nil {
		items = []store.PendingLink{}
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAdminResolvePending(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "id inválido")
		return
	}
	var body struct {
		ProfessorID int64 `json:"professor_id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.ProfessorID <= 0 {
		writeErr(w, 400, "profesor inválido")
		return
	}
	if err := s.Store.ResolvePendingLink(id, body.ProfessorID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "pendiente no encontrado")
			return
		}
		writeErr(w, 500, "no se pudo resolver")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminDismissPending(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "id inválido")
		return
	}
	_ = s.Store.DismissPendingLink(id)
	writeJSON(w, 200, map[string]any{"ok": true})
}

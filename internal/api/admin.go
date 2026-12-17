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

func parseIDParam(r *http.Request, key string) (int64, bool) {
	id, err := strconv.ParseInt(chiURLParam(r, key), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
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
	writeJSON(w, 201, map[string]any{"autenticado": true})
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
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"autenticado": true})
}

func (s *Server) handleAdminSecurityEvents(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limite"))
	items, err := s.Store.ListSecurityEvents(limit)
	if err != nil {
		writeErr(w, 500, "no se pudieron cargar los eventos de seguridad")
		return
	}
	out := make([]securityEventES, 0, len(items))
	for _, it := range items {
		out = append(out, securityEventToES(it))
	}
	writeJSON(w, 200, map[string]any{"elementos": out})
}

func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) handleAdminImports(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.RecentImportsByKinds([]string{"horarios", "misprofesores"}, 30)
	if err != nil {
		writeErr(w, 500, "no se pudo cargar el historial de importaciones")
		return
	}
	out := make([]bitacoraES, 0, len(items))
	for _, it := range items {
		out = append(out, bitacoraFromMap(it))
	}
	writeJSON(w, 200, map[string]any{"elementos": out})
}

func (s *Server) handleAdminBitacora(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.RecentImports(100)
	if err != nil {
		writeErr(w, 500, "no se pudo cargar la bitácora")
		return
	}
	out := make([]bitacoraES, 0, len(items))
	for _, it := range items {
		out = append(out, bitacoraFromMap(it))
	}
	writeJSON(w, 200, map[string]any{"elementos": out})
}

// --- Profesores ---

func (s *Server) handleAdminListProfessors(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, limit, offset := parsePagination(r, 50, 100)
	items, total, err := s.Store.ListProfessors(store.ProfessorFilter{
		Query:    searchParam(r),
		Verified: verifiedFilterStore(q.Get("verificado")),
		Sort:     professorSortStore(q.Get("orden")),
		Limit:    limit,
		Offset:   offset,
	})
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

func (s *Server) handleAdminUpdateProfessor(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	p, err := s.Store.GetProfessorByID(id)
	if err != nil {
		writeErr(w, 404, "profesor no encontrado")
		return
	}
	var body struct {
		Nombre       *string `json:"nombre"`
		Departamento *string `json:"departamento"`
		Verificado   *bool   `json:"verificado"`
		Slug         *string `json:"slug"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	name := p.Name
	if body.Nombre != nil && strings.TrimSpace(*body.Nombre) != "" {
		name = cleanText(*body.Nombre)
	}
	dept := p.Department
	if body.Departamento != nil {
		dept = cleanText(*body.Departamento)
	}
	slug := p.Slug
	if body.Slug != nil && strings.TrimSpace(*body.Slug) != "" {
		slug = store.Slugify(*body.Slug)
	}
	verified := p.Verified
	if body.Verificado != nil {
		verified = *body.Verificado
	}
	if err := s.Store.UpdateProfessor(id, name, dept, slug, verified); err != nil {
		if store.IsUniqueErr(err) {
			writeErr(w, 409, "slug duplicado")
			return
		}
		writeErr(w, 500, "no se pudo actualizar el profesor")
		return
	}
	updated, err := s.Store.GetProfessorByID(id)
	if err != nil {
		writeErr(w, 500, "no se pudo consultar el profesor actualizado")
		return
	}
	writeJSON(w, 200, professorToES(updated))
}

func (s *Server) handleAdminMergeProfessors(w http.ResponseWriter, r *http.Request) {
	sourceID, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	var body struct {
		HaciaID int64 `json:"hacia_id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.HaciaID <= 0 {
		writeValidation(w, 400, map[string]string{"hacia_id": "es obligatorio"}, "destino inválido")
		return
	}
	if body.HaciaID == sourceID {
		writeErr(w, 422, "no puedes fusionar un profesor consigo mismo")
		return
	}
	if _, err := s.Store.GetProfessorByID(sourceID); err != nil {
		writeErr(w, 404, "profesor de origen no encontrado")
		return
	}
	if _, err := s.Store.GetProfessorByID(body.HaciaID); err != nil {
		writeErr(w, 404, "profesor de destino no encontrado")
		return
	}
	if err := s.Store.MergeProfessors(body.HaciaID, sourceID); err != nil {
		writeErr(w, 500, "no se pudo fusionar")
		return
	}
	target, err := s.Store.GetProfessorByID(body.HaciaID)
	if err != nil {
		writeErr(w, 500, "no se pudo consultar el profesor resultante")
		return
	}
	writeJSON(w, 200, professorToES(target))
}

func (s *Server) handleAdminDeleteProfessor(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	if err := s.Store.DeleteProfessor(id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "profesor no encontrado")
			return
		}
		writeErr(w, 500, "no se pudo eliminar el profesor")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Reseñas ---

func (s *Server) handleAdminListReviews(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("estado"))
	switch status {
	case "oculta":
		status = "hidden"
	case "visible":
		status = "visible"
	case "", "todas":
		status = ""
	}
	items, err := s.Store.ListAllReviews(status, 200)
	if err != nil {
		writeErr(w, 500, "no se pudieron cargar reseñas")
		return
	}
	writeJSON(w, 200, map[string]any{"elementos": reviewsToES(items)})
}

func (s *Server) handleAdminUpdateReview(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	var body struct {
		Estado string `json:"estado"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	status, valid := estadoResenaStore(body.Estado)
	if !valid {
		writeValidation(w, 400, map[string]string{"estado": "debe ser visible u oculta"}, "estado inválido")
		return
	}
	if err := s.Store.SetReviewStatus(id, status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "reseña no encontrada")
			return
		}
		writeErr(w, 500, "no se pudo actualizar la reseña")
		return
	}
	review, err := s.Store.GetReviewByID(id)
	if err != nil {
		writeErr(w, 500, "no se pudo consultar la reseña actualizada")
		return
	}
	writeJSON(w, 200, reviewToES(*review))
}

func (s *Server) handleAdminDeleteReview(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	if err := s.Store.DeleteReview(id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "reseña no encontrada")
			return
		}
		writeErr(w, 500, "no se pudo eliminar la reseña")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Reportes ---

func (s *Server) handleAdminListReports(w http.ResponseWriter, r *http.Request) {
	estado := strings.TrimSpace(r.URL.Query().Get("estado"))
	status := ""
	switch estado {
	case "abierto":
		status = "open"
	case "resuelto":
		status = "resolved"
	}
	items, err := s.Store.ListReports(status)
	if err != nil {
		writeErr(w, 500, "no se pudieron cargar los reportes")
		return
	}
	out := make([]reportES, 0, len(items))
	for _, it := range items {
		out = append(out, reportToES(it))
	}
	writeJSON(w, 200, map[string]any{"elementos": out})
}

func (s *Server) handleAdminUpdateReport(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	var body struct {
		Estado string `json:"estado"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	status, valid := estadoReporteStore(body.Estado)
	if !valid {
		writeValidation(w, 400, map[string]string{"estado": "debe ser abierto o resuelto"}, "estado inválido")
		return
	}
	if err := s.Store.ResolveReport(id, status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "reporte no encontrado")
			return
		}
		writeErr(w, 500, "no se pudo actualizar el reporte")
		return
	}
	report, err := s.Store.GetReport(id)
	if err != nil {
		writeErr(w, 500, "no se pudo consultar el reporte actualizado")
		return
	}
	writeJSON(w, 200, reportToES(*report))
}

// --- Solicitudes ---

func (s *Server) handleAdminListRequests(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListRequests()
	if err != nil {
		writeErr(w, 500, "no se pudieron cargar las solicitudes")
		return
	}
	out := make([]requestES, 0, len(items))
	for _, it := range items {
		out = append(out, requestToES(it))
	}
	writeJSON(w, 200, map[string]any{"elementos": out})
}

func (s *Server) handleAdminUpdateRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	var body struct {
		Estado string `json:"estado"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	status, valid := estadoSolicitudStore(body.Estado)
	if !valid {
		writeValidation(w, 400, map[string]string{"estado": "debe ser abierta o resuelta"}, "estado inválido")
		return
	}
	if err := s.Store.ResolveRequest(id, status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "solicitud no encontrada")
			return
		}
		writeErr(w, 500, "no se pudo actualizar la solicitud")
		return
	}
	req, err := s.Store.GetRequest(id)
	if err != nil {
		writeErr(w, 500, "no se pudo consultar la solicitud actualizada")
		return
	}
	writeJSON(w, 200, requestToES(*req))
}

// --- Vinculaciones pendientes ---

func (s *Server) handleAdminPendingLinks(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListPendingLinks()
	if err != nil {
		writeErr(w, 500, "no se pudieron cargar las vinculaciones")
		return
	}
	out := make([]pendingLinkES, 0, len(items))
	for _, it := range items {
		out = append(out, pendingLinkToES(it))
	}
	writeJSON(w, 200, map[string]any{"elementos": out})
}

func (s *Server) handleAdminUpdatePendingLink(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	var body struct {
		Estado     string `json:"estado"`
		ProfesorID int64  `json:"profesor_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	switch body.Estado {
	case "aceptada":
		if body.ProfesorID <= 0 {
			writeValidation(w, 400, map[string]string{"profesor_id": "es obligatorio"}, "profesor inválido")
			return
		}
		if err := s.Store.ResolvePendingLink(id, body.ProfesorID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeErr(w, 404, "vinculación no encontrada")
				return
			}
			writeErr(w, 500, "no se pudo resolver la vinculación")
			return
		}
	case "descartada":
		if err := s.Store.DismissPendingLink(id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeErr(w, 404, "vinculación no encontrada")
				return
			}
			writeErr(w, 500, "no se pudo descartar la vinculación")
			return
		}
	default:
		writeValidation(w, 400, map[string]string{"estado": "debe ser aceptada o descartada"}, "estado inválido")
		return
	}
	link, err := s.Store.GetPendingLink(id)
	if err != nil {
		writeErr(w, 500, "no se pudo consultar la vinculación actualizada")
		return
	}
	writeJSON(w, 200, pendingLinkToES(*link))
}

// --- Tokens ---

var allowedTokenScopes = map[string]bool{
	scopeExercisesWrite: true,
}

func normalizeTokenScopes(raw string) (string, error) {
	raw = strings.NewReplacer(",", " ", ";", " ").Replace(strings.TrimSpace(raw))
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return scopeExercisesWrite, nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(fields))
	for _, scope := range fields {
		if !allowedTokenScopes[scope] {
			return "", errors.New("scope de token no permitido: " + scope)
		}
		if !seen[scope] {
			seen[scope] = true
			out = append(out, scope)
		}
	}
	return strings.Join(out, " "), nil
}

func (s *Server) handleAdminListTokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := s.Store.ListAPITokens()
	if err != nil {
		writeErr(w, 500, "no se pudieron listar los tokens")
		return
	}
	out := make([]apiTokenES, 0, len(tokens))
	for _, t := range tokens {
		out = append(out, apiTokenToES(t))
	}
	writeJSON(w, 200, map[string]any{"elementos": out})
}

func (s *Server) handleAdminCreateToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Nombre string `json:"nombre"`
		Scopes string `json:"scopes"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	name := strings.TrimSpace(body.Nombre)
	if name == "" || len([]rune(name)) > 120 {
		writeValidation(w, 400, map[string]string{"nombre": "es obligatorio (máximo 120 caracteres)"}, "nombre inválido")
		return
	}
	scopes, err := normalizeTokenScopes(body.Scopes)
	if err != nil {
		writeValidation(w, 400, map[string]string{"scopes": err.Error()}, "scope inválido")
		return
	}
	plain, item, err := s.Store.CreateAPIToken(name, scopes)
	if err != nil {
		writeErr(w, 422, err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{"token": plain, "elemento": apiTokenToES(*item)})
}

func (s *Server) handleAdminRevokeToken(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	if err := s.Store.RevokeAPIToken(id); err != nil {
		if errors.Is(err, store.ErrTokenNotFound) {
			writeErr(w, 404, "token no encontrado")
			return
		}
		writeErr(w, 500, "no se pudo revocar el token")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

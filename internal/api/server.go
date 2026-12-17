package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"bisontontos/internal/embedder"
	"bisontontos/internal/importer"
	"bisontontos/internal/store"
	"bisontontos/internal/totp"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

var (
	insecureAdminPasswords = map[string]bool{
		"admin":                   true,
		"cambia-esta-contrasena":  true,
		"change-me-in-production": true,
	}
	insecureSessionSecrets = map[string]bool{
		"change-me-in-production":                     true,
		"cambia-esta-cadena-en-produccion":            true,
		"cadena-larga-aleatoria-para-firmar-sesiones": true,
	}
)

const (
	defaultClientIPHeader   = "x-real-ip"
	defaultTrustedProxyCIDR = "127.0.0.0/8,::1/128,172.16.0.0/12"
	adminSessionTTL         = 24 * time.Hour
)

type Server struct {
	Store           *store.Store
	AdminPassword   string
	SessionSecret   string
	TurnstileKey    string
	TurnstileSecret string
	HTTPClient      *http.Client
	ImportHosts     []string
	TOTPSecret      string
	TOTPIssuer      string
	TOTPAccount     string
	ML              *embedder.Client

	clientIPHeader string
	trustedProxies []*net.IPNet
	limiter        *rateLimiter
	sessionTTL     time.Duration
	now            func() time.Time

	jobMu sync.Mutex
	job   JobStatus
}

type JobStatus struct {
	Running bool   `json:"running"`
	Message string `json:"message"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Error   string `json:"error"`
	Updated string `json:"updated"`
}

func validateAdminConfig(password, secret string) error {
	if strings.TrimSpace(password) == "" {
		return errors.New("ADMIN_PASSWORD es obligatoria")
	}
	if strings.TrimSpace(secret) == "" {
		return errors.New("SESSION_SECRET es obligatoria")
	}
	if insecureAdminPasswords[password] {
		return errors.New("ADMIN_PASSWORD usa un valor de ejemplo inseguro; cámbiala")
	}
	if insecureSessionSecrets[secret] {
		return errors.New("SESSION_SECRET usa un valor de ejemplo inseguro; cámbialo")
	}
	if len(password) < 16 {
		return errors.New("ADMIN_PASSWORD debe tener al menos 16 caracteres")
	}
	if len(secret) < 32 {
		return errors.New("SESSION_SECRET debe tener al menos 32 caracteres")
	}
	return nil
}

func parseTrustedProxies(raw string) ([]*net.IPNet, error) {
	var out []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if !strings.Contains(item, "/") {
			ip := net.ParseIP(item)
			if ip == nil {
				return nil, fmt.Errorf("TRUSTED_PROXY_CIDRS: IP inválida %q", item)
			}
			if ip.To4() != nil {
				item += "/32"
			} else {
				item += "/128"
			}
		}
		_, network, err := net.ParseCIDR(item)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXY_CIDRS: CIDR inválido %q", part)
		}
		out = append(out, network)
	}
	return out, nil
}

func normalizeClientIPHeader(raw string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(raw))
	if h == "" || h == "none" {
		return "none", nil
	}
	switch h {
	case "x-real-ip", "cf-connecting-ip", "x-forwarded-for":
		return h, nil
	default:
		return "", fmt.Errorf("CLIENT_IP_HEADER inválido: %q", raw)
	}
}

func NewServer(st *store.Store) (*Server, error) {
	password := os.Getenv("ADMIN_PASSWORD")
	secret := os.Getenv("SESSION_SECRET")
	if err := validateAdminConfig(password, secret); err != nil {
		return nil, err
	}
	header, err := normalizeClientIPHeader(envOr("CLIENT_IP_HEADER", defaultClientIPHeader))
	if err != nil {
		return nil, err
	}
	trusted, err := parseTrustedProxies(envOr("TRUSTED_PROXY_CIDRS", defaultTrustedProxyCIDR))
	if err != nil {
		return nil, err
	}
	totpSecret := totp.NormalizeSecret(os.Getenv("ADMIN_TOTP_SECRET"))
	if err := totp.ValidateSecret(totpSecret); err != nil {
		return nil, fmt.Errorf("ADMIN_TOTP_SECRET inválido: %w", err)
	}
	s := &Server{
		Store:           st,
		AdminPassword:   password,
		SessionSecret:   secret,
		TurnstileKey:    os.Getenv("TURNSTILE_SITE_KEY"),
		TurnstileSecret: os.Getenv("TURNSTILE_SECRET_KEY"),
		HTTPClient:      importer.NewSafeHTTPClient(45 * time.Second),
		ImportHosts:     importer.ImportAllowedHostsFromEnv(),
		TOTPSecret:      totpSecret,
		TOTPIssuer:      envOr("ADMIN_TOTP_ISSUER", "Bisontontos"),
		TOTPAccount:     envOr("ADMIN_TOTP_ACCOUNT", "admin"),
		ML:              embedder.NewClient(os.Getenv("ML_URL"), os.Getenv("ML_API_KEY")),
		clientIPHeader:  header,
		trustedProxies:  trusted,
		limiter:         newRateLimiter(10000),
		sessionTTL:      adminSessionTTL,
		now:             time.Now,
	}
	return s, nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(s.csrfMiddleware)
	r.Use(s.auditMiddleware)

	r.Route("/api", func(r chi.Router) {
		r.Get("/configuracion", s.handleConfig)
		r.Get("/estadisticas", s.handleStats)
		r.Get("/resenas-recientes", s.handleRecentReviews)
		r.Get("/profesores", s.handleListProfessors)
		r.Get("/profesores/{slug}", s.handleGetProfessor)
		r.Get("/profesores/{slug}/resenas", s.handleListReviews)
		r.Post("/profesores", s.handleCreateProfessor)
		r.Post("/profesores/{slug}/resenas", s.handleCreateReview)
		r.Post("/resenas/{id}/reportar", s.handleReportReview)
		r.Post("/solicitudes", s.handleCreateRequest)
		r.Get("/aulas", s.handleAulas)
		r.Post("/aulas/reportar", s.handleCreateAulaReport)

		r.Get("/ejercicios", s.handleListExercises)
		r.Get("/ejercicios/facetas", s.handleExerciseFacets)
		r.Get("/ejercicios/{id}", s.handleGetExercise)
		r.Get("/ejercicios/{id}/similares", s.handleSimilarExercises)
		r.Post("/ejercicios", s.requireScope("exercises:write", s.handleCreateExercises))
		r.Put("/ejercicios/{id}", s.requireScope("exercises:write", s.handleUpdateExercise))
		r.Delete("/ejercicios/{id}", s.requireScope("exercises:write", s.handleDeleteExercise))
		r.Get("/figuras/{id}", s.handleGetFigure)
		r.Post("/figuras", s.requireScope("exercises:write", s.handleUploadFigure))

		r.Post("/admin/login", s.handleAdminLogin)
		r.Post("/admin/logout", s.handleAdminLogout)
		r.Get("/admin/me", s.adminOnly(s.handleAdminMe))
		r.Get("/admin/stats", s.adminOnly(s.handleAdminStats))
		r.Get("/admin/imports", s.adminOnly(s.handleAdminImports))
		r.Get("/admin/professors", s.adminOnly(s.handleAdminListProfessors))
		r.Post("/admin/professors/{id}/update", s.adminOnly(s.handleAdminUpdateProfessor))
		r.Post("/admin/professors/merge", s.adminOnly(s.handleAdminMergeProfessors))
		r.Delete("/admin/professors/{id}", s.adminOnly(s.handleAdminDeleteProfessor))
		r.Get("/admin/reviews", s.adminOnly(s.handleAdminListReviews))
		r.Post("/admin/reviews/{id}/status", s.adminOnly(s.handleAdminReviewStatus))
		r.Delete("/admin/reviews/{id}", s.adminOnly(s.handleAdminDeleteReview))
		r.Get("/admin/reports", s.adminOnly(s.handleAdminListReports))
		r.Post("/admin/reports/{id}/resolve", s.adminOnly(s.handleAdminResolveReport))
		r.Get("/admin/requests", s.adminOnly(s.handleAdminListRequests))
		r.Post("/admin/requests/{id}/resolve", s.adminOnly(s.handleAdminResolveRequest))
		r.Get("/admin/pending-links", s.adminOnly(s.handleAdminPendingLinks))
		r.Post("/admin/pending-links/{id}/resolve", s.adminOnly(s.handleAdminResolvePending))
		r.Post("/admin/pending-links/{id}/dismiss", s.adminOnly(s.handleAdminDismissPending))
		r.Get("/admin/semesters", s.adminOnly(s.handleAdminSemesters))
		r.Post("/admin/semesters/active", s.adminOnly(s.handleAdminSetActiveSemester))
		r.Get("/admin/subjects", s.adminOnly(s.handleAdminSubjects))
		r.Post("/admin/subjects", s.adminOnly(s.handleAdminCreateSubject))
		r.Post("/admin/subjects/merge", s.adminOnly(s.handleAdminMergeSubjects))
		r.Get("/admin/aulas/meta", s.adminOnly(s.handleAdminAulasMeta))
		r.Get("/admin/aula-reports", s.adminOnly(s.handleAdminListAulaReports))
		r.Post("/admin/aula-reports/{id}/approve", s.adminOnly(s.handleAdminApproveAulaReport))
		r.Post("/admin/aula-reports/{id}/reject", s.adminOnly(s.handleAdminRejectAulaReport))
		r.Get("/admin/aula-occupancies", s.adminOnly(s.handleAdminListAulaOccupancies))
		r.Post("/admin/aula-occupancies", s.adminOnly(s.handleAdminCreateAulaOccupancy))
		r.Post("/admin/aula-occupancies/{id}/update", s.adminOnly(s.handleAdminUpdateAulaOccupancy))
		r.Delete("/admin/aula-occupancies/{id}", s.adminOnly(s.handleAdminDeleteAulaOccupancy))
		r.Post("/admin/import/horarios", s.adminOnly(s.handleImportHorarios))
		r.Post("/admin/import/misprofesores", s.adminOnly(s.handleImportMisProfesores))
		r.Get("/admin/import/status", s.adminOnly(s.handleImportStatus))
		r.Get("/admin/security-events", s.adminOnly(s.handleAdminSecurityEvents))
		r.Get("/admin/tokens", s.adminOnly(s.handleAdminListTokens))
		r.Post("/admin/tokens", s.adminOnly(s.handleAdminCreateToken))
		r.Delete("/admin/tokens/{id}", s.adminOnly(s.handleAdminRevokeToken))
		r.Post("/admin/exercises", s.adminOrScope("exercises:write", s.handleAdminCreateExercise))
		r.Get("/admin/exercises/{id}/relations", s.adminOrScope("exercises:write", s.handleAdminListExerciseRelations))
		r.Post("/admin/exercises/{id}/relations", s.adminOrScope("exercises:write", s.handleAdminAddExerciseRelation))
		r.Delete("/admin/exercises/{id}/relations/{relationId}", s.adminOrScope("exercises:write", s.handleAdminDeleteExerciseRelation))
		r.Post("/admin/exercises/{id}/figures", s.adminOrScope("exercises:write", s.handleAdminAddExerciseFigure))
		r.Delete("/admin/exercises/{id}/figures/{figureId}", s.adminOrScope("exercises:write", s.handleAdminRemoveExerciseFigure))
		r.Post("/admin/figuras", s.adminOrScope("exercises:write", s.handleUploadFigure))
	})
	return r
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	return dec.Decode(v)
}

func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return strings.Trim(r.RemoteAddr, "[]")
}

func (s *Server) isTrustedProxy(ip net.IP) bool {
	if ip == nil {
		return false
	}
	for _, network := range s.trustedProxies {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *Server) clientIP(r *http.Request) string {
	host := remoteHost(r)
	remoteIP := net.ParseIP(host)
	if remoteIP == nil {
		return host
	}
	if s.clientIPHeader != "none" && s.isTrustedProxy(remoteIP) {
		var candidate string
		switch s.clientIPHeader {
		case "x-real-ip":
			candidate = strings.TrimSpace(r.Header.Get("X-Real-IP"))
		case "cf-connecting-ip":
			candidate = strings.TrimSpace(r.Header.Get("CF-Connecting-IP"))
		case "x-forwarded-for":
			parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
			for i := len(parts) - 1; i >= 0; i-- {
				if v := strings.TrimSpace(parts[i]); v != "" {
					candidate = v
					break
				}
			}
		}
		if ip := net.ParseIP(candidate); ip != nil {
			return ip.String()
		}
	}
	return remoteIP.String()
}

func (s *Server) hashIP(r *http.Request) string {
	h := hmac.New(sha256.New, []byte(s.SessionSecret))
	h.Write([]byte(s.clientIP(r)))
	return hex.EncodeToString(h.Sum(nil))[:32]
}

func (s *Server) allow(ip, bucket string, limit int, window time.Duration) bool {
	return s.limiter.allow(bucket+":"+ip, limit, window)
}

func (s *Server) verifyTurnstile(token string) bool {
	if s.TurnstileSecret == "" {
		return true
	}
	if token == "" {
		return false
	}
	form := url.Values{}
	form.Set("secret", s.TurnstileSecret)
	form.Set("response", token)
	resp, err := s.HTTPClient.Post("https://challenges.cloudflare.com/turnstile/v0/siteverify", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	if err != nil {
		log.Printf("turnstile error: %v", err)
		return false
	}
	defer resp.Body.Close()
	var out struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return false
	}
	return out.Success
}

func (s *Server) passwordTag() string {
	mac := hmac.New(sha256.New, []byte(s.SessionSecret))
	mac.Write([]byte("admin-password:" + s.AdminPassword))
	return hex.EncodeToString(mac.Sum(nil))
}

func sessionCookieSecure(r *http.Request) bool {
	return r.TLS != nil ||
		strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") ||
		strings.EqualFold(r.Header.Get("X-Forwarded-Protocol"), "https")
}

func hashSessionToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Server) validSession(r *http.Request) bool {
	c, err := r.Cookie("admin_session")
	if err != nil || c.Value == "" {
		return false
	}
	tokenHash := hashSessionToken(c.Value)
	passwordTag, expiresAt, ok, err := s.Store.GetAdminSession(tokenHash)
	if err != nil || !ok {
		return false
	}
	exp, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil || time.Now().After(exp) {
		_ = s.Store.DeleteAdminSession(tokenHash)
		return false
	}
	expectedTag := s.passwordTag()
	if !subtleEqual(passwordTag, expectedTag) {
		_ = s.Store.DeleteAdminSession(tokenHash)
		return false
	}
	return true
}

func subtleEqual(a, b string) bool {
	return hmac.Equal([]byte(a), []byte(b))
}

func (s *Server) adminOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.validSession(r) {
			writeErr(w, http.StatusUnauthorized, "sesión requerida")
			return
		}
		next(w, r)
	}
}

// adminOrScope permite entrar con sesión admin o con un token de API del scope
// indicado, para que agentes y automatizaciones puedan gestionar ejercicios.
func (s *Server) adminOrScope(scope string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.validSession(r) {
			next(w, r)
			return
		}
		token, ok, err := s.authenticateAPI(r, scope)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "no se pudo validar el token")
			return
		}
		if !ok {
			if token != nil {
				writeErr(w, http.StatusForbidden, "el token no tiene el scope requerido")
			} else {
				writeErr(w, http.StatusUnauthorized, "sesión requerida o token de API inválido")
			}
			return
		}
		next(w, r)
	}
}

func (s *Server) setJob(j JobStatus) {
	j.Updated = time.Now().UTC().Format(time.RFC3339)
	s.jobMu.Lock()
	s.job = j
	s.jobMu.Unlock()
}

func (s *Server) getJob() JobStatus {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	return s.job
}

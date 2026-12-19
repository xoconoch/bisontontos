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

	"bisontontos/internal/dump"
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
	Version         string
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
	Dump            *dump.Service

	clientIPHeader string
	trustedProxies []*net.IPNet
	limiter        *rateLimiter
	sessionTTL     time.Duration
	now            func() time.Time

	jobMu sync.Mutex
	job   JobStatus
}

type JobStatus struct {
	Running bool   `json:"en_curso"`
	Message string `json:"mensaje"`
	Done    int    `json:"hechos"`
	Total   int    `json:"total"`
	Error   string `json:"error"`
	Updated string `json:"actualizado_en"`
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
	if dumpCfg := dump.ConfigFromEnv(); dumpCfg.Enabled() {
		s.Dump = dump.New(st, dumpCfg)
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
		r.Get("/resenas/recientes", s.handleRecentReviews)
		r.Get("/profesores", s.handleListProfessors)
		r.Get("/profesores/{slug}", s.handleGetProfessor)
		r.Get("/profesores/{slug}/resenas", s.handleListReviews)
		r.Post("/profesores", s.handleCreateProfessor)
		r.Post("/profesores/{slug}/resenas", s.handleCreateReview)
		r.Post("/resenas/{id}/reportes", s.handleReportReview)
		r.Post("/solicitudes", s.handleCreateRequest)
		r.Get("/aulas", s.handleAulas)
		r.Post("/reportes-aula", s.handleCreateAulaReport)

		r.Get("/ejercicios", s.handleListExercises)
		r.Get("/ejercicios/estadisticas", s.handleExerciseStats)
		r.Get("/ejercicios/facetas", s.handleExerciseFacets)
		r.Get("/ejercicios/{id}", s.handleGetExercise)
		r.Get("/ejercicios/{id}/similares", s.handleSimilarExercises)
		r.Get("/figuras/{id}", s.handleGetFigure)

		r.Route("/admin", func(r chi.Router) {
			r.Post("/sesion", s.handleAdminLogin)
			r.Delete("/sesion", s.handleAdminLogout)
			r.Get("/sesion", s.adminOnly(s.handleAdminMe))
			r.Get("/estadisticas", s.adminOnly(s.handleAdminStats))
			r.Get("/bitacora", s.adminOnly(s.handleAdminBitacora))
			r.Get("/eventos-seguridad", s.adminOnly(s.handleAdminSecurityEvents))
			r.Get("/tokens", s.adminOnly(s.handleAdminListTokens))
			r.Post("/tokens", s.adminOnly(s.handleAdminCreateToken))
			r.Delete("/tokens/{id}", s.adminOnly(s.handleAdminRevokeToken))

			r.Get("/profesores", s.adminOnly(s.handleAdminListProfessors))
			r.Patch("/profesores/{id}", s.adminOnly(s.handleAdminUpdateProfessor))
			r.Delete("/profesores/{id}", s.adminOnly(s.handleAdminDeleteProfessor))
			r.Post("/profesores/{id}/fusionar", s.adminOnly(s.handleAdminMergeProfessors))

			r.Get("/resenas", s.adminOnly(s.handleAdminListReviews))
			r.Patch("/resenas/{id}", s.adminOnly(s.handleAdminUpdateReview))
			r.Delete("/resenas/{id}", s.adminOnly(s.handleAdminDeleteReview))

			r.Get("/reportes", s.adminOnly(s.handleAdminListReports))
			r.Patch("/reportes/{id}", s.adminOnly(s.handleAdminUpdateReport))

			r.Get("/solicitudes", s.adminOnly(s.handleAdminListRequests))
			r.Patch("/solicitudes/{id}", s.adminOnly(s.handleAdminUpdateRequest))

			r.Get("/vinculaciones", s.adminOnly(s.handleAdminPendingLinks))
			r.Patch("/vinculaciones/{id}", s.adminOnly(s.handleAdminUpdatePendingLink))

			r.Get("/materias", s.adminOnly(s.handleAdminSubjects))
			r.Post("/materias", s.adminOnly(s.handleAdminCreateSubject))
			r.Post("/materias/{id}/fusionar", s.adminOnly(s.handleAdminMergeSubjects))

			r.Get("/semestres", s.adminOnly(s.handleAdminSemesters))
			r.Patch("/semestres/{nombre}", s.adminOnly(s.handleAdminUpdateSemester))

			r.Get("/aulas/meta", s.adminOnly(s.handleAdminAulasMeta))

			r.Get("/reportes-aula", s.adminOnly(s.handleAdminListAulaReports))
			r.Patch("/reportes-aula/{id}", s.adminOnly(s.handleAdminUpdateAulaReport))

			r.Get("/ocupaciones", s.adminOnly(s.handleAdminListAulaOccupancies))
			r.Post("/ocupaciones", s.adminOnly(s.handleAdminCreateAulaOccupancy))
			r.Patch("/ocupaciones/{id}", s.adminOnly(s.handleAdminUpdateAulaOccupancy))
			r.Delete("/ocupaciones/{id}", s.adminOnly(s.handleAdminDeleteAulaOccupancy))

			r.Get("/importaciones", s.adminOnly(s.handleAdminImports))
			r.Post("/dump", s.adminOnly(s.handleAdminDump))
			r.Post("/importaciones/horarios", s.adminOnly(s.handleImportHorarios))
			r.Post("/importaciones/misprofesores", s.adminOnly(s.handleImportMisProfesores))
			r.Get("/importaciones/misprofesores", s.adminOnly(s.handleImportStatus))

			r.Post("/ejercicios", s.adminOrScope(scopeExercisesWrite, s.handleAdminCreateExercise))
			r.Put("/ejercicios/{id}", s.adminOrScope(scopeExercisesWrite, s.handleUpdateExercise))
			r.Delete("/ejercicios/{id}", s.adminOrScope(scopeExercisesWrite, s.handleDeleteExercise))
			r.Get("/ejercicios/{id}/relaciones", s.adminOrScope(scopeExercisesWrite, s.handleAdminListExerciseRelations))
			r.Post("/ejercicios/{id}/relaciones", s.adminOrScope(scopeExercisesWrite, s.handleAdminAddExerciseRelation))
			r.Delete("/ejercicios/{id}/relaciones/{relationId}", s.adminOrScope(scopeExercisesWrite, s.handleAdminDeleteExerciseRelation))
			r.Post("/ejercicios/{id}/figuras", s.adminOrScope(scopeExercisesWrite, s.handleAdminAddExerciseFigure))
			r.Delete("/ejercicios/{id}/figuras/{figureId}", s.adminOrScope(scopeExercisesWrite, s.handleAdminRemoveExerciseFigure))
			r.Post("/figuras", s.adminOrScope(scopeExercisesWrite, s.handleUploadFigure))
		})
	})
	return r
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decodeJSON(r *http.Request, v any) error {
	defer func() { _ = r.Body.Close() }()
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
	defer func() { _ = resp.Body.Close() }()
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
			writeErrCode(w, http.StatusUnauthorized, "no_autenticado", "sesión requerida")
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
				writeErrCode(w, http.StatusForbidden, "sin_permiso", "el token no tiene el scope requerido")
			} else {
				writeErrCode(w, http.StatusUnauthorized, "no_autenticado", "sesión requerida o token de API inválido")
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

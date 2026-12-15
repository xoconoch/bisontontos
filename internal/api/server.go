package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"bisontontos/internal/store"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type Server struct {
	Store           *store.Store
	AdminPassword   string
	SessionSecret   string
	TurnstileKey    string
	TurnstileSecret string
	HTTPClient      *http.Client

	rateMu sync.Mutex
	rates  map[string][]time.Time
	jobMu  sync.Mutex
	job    JobStatus
}

type JobStatus struct {
	Running bool   `json:"running"`
	Message string `json:"message"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Error   string `json:"error"`
	Updated string `json:"updated"`
}

func NewServer(st *store.Store) *Server {
	s := &Server{
		Store:           st,
		AdminPassword:   envOr("ADMIN_PASSWORD", "admin"),
		SessionSecret:   envOr("SESSION_SECRET", "change-me-in-production"),
		TurnstileKey:    os.Getenv("TURNSTILE_SITE_KEY"),
		TurnstileSecret: os.Getenv("TURNSTILE_SECRET_KEY"),
		HTTPClient:      &http.Client{Timeout: 45 * time.Second},
		rates:           map[string][]time.Time{},
	}
	return s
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
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Route("/api", func(r chi.Router) {
		r.Get("/config", s.handleConfig)
		r.Get("/stats", s.handleStats)
		r.Get("/recent-reviews", s.handleRecentReviews)
		r.Get("/professors", s.handleListProfessors)
		r.Get("/professors/{slug}", s.handleGetProfessor)
		r.Get("/professors/{slug}/reviews", s.handleListReviews)
		r.Post("/professors", s.handleCreateProfessor)
		r.Post("/professors/{slug}/reviews", s.handleCreateReview)
		r.Post("/reviews/{id}/report", s.handleReportReview)
		r.Post("/requests", s.handleCreateRequest)
		r.Get("/aulas", s.handleAulas)
		r.Post("/aulas/report", s.handleCreateAulaReport)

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

func (s *Server) clientIP(r *http.Request) string {
	if ip := r.Header.Get("CF-Connecting-IP"); ip != "" {
		return ip
	}
	return r.RemoteAddr
}

func (s *Server) hashIP(r *http.Request) string {
	h := hmac.New(sha256.New, []byte(s.SessionSecret))
	h.Write([]byte(s.clientIP(r)))
	return hex.EncodeToString(h.Sum(nil))[:32]
}

func (s *Server) allow(ip, bucket string, limit int, window time.Duration) bool {
	key := bucket + ":" + ip
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	cutoff := time.Now().Add(-window)
	items := s.rates[key]
	kept := items[:0]
	for _, t := range items {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= limit {
		s.rates[key] = kept
		return false
	}
	s.rates[key] = append(kept, time.Now())
	return true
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

func (s *Server) signSession(exp int64) string {
	mac := hmac.New(sha256.New, []byte(s.SessionSecret))
	fmt.Fprintf(mac, "admin:%d", exp)
	return fmt.Sprintf("%d.%s", exp, hex.EncodeToString(mac.Sum(nil)))
}

func (s *Server) validSession(r *http.Request) bool {
	c, err := r.Cookie("admin_session")
	if err != nil {
		return false
	}
	parts := strings.SplitN(c.Value, ".", 2)
	if len(parts) != 2 {
		return false
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	expected := s.signSession(exp)
	return hmac.Equal([]byte(c.Value), []byte(expected))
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

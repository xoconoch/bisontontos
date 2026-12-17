package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
)

const csrfCookieName = "csrf_token"

func newCSRFToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func validCSRFCookie(v string) bool {
	return len(v) >= 16 && len(v) <= 128
}

func isUnsafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	default:
		return true
	}
}

func sameOriginRequest(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func (s *Server) csrfMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if c, err := r.Cookie(csrfCookieName); err == nil && validCSRFCookie(c.Value) {
			token = c.Value
		} else {
			generated, err := newCSRFToken()
			if err != nil {
				writeErr(w, http.StatusInternalServerError, "error interno")
				return
			}
			token = generated
			http.SetCookie(w, &http.Cookie{
				Name:     csrfCookieName,
				Value:    token,
				Path:     "/",
				SameSite: http.SameSiteLaxMode,
				Secure:   sessionCookieSecure(r),
				MaxAge:   12 * 60 * 60,
			})
		}
		if isUnsafeMethod(r.Method) {
			isMachineRoute := strings.HasPrefix(r.URL.Path, "/api/ejercicios")
			if s.Store.ValidAPIToken(bearerToken(r)) || (isMachineRoute && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")) {
				next.ServeHTTP(w, r)
				return
			}
			header := r.Header.Get("X-CSRF-Token")
			if !sameOriginRequest(r) || header == "" ||
				subtle.ConstantTimeCompare([]byte(header), []byte(token)) != 1 {
				s.Store.LogSecurityEvent("csrf_rejected", "", s.hashIP(r), r.Method+" "+r.URL.Path)
				writeErr(w, http.StatusForbidden, "solicitud rechazada (CSRF)")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) auditMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := newStatusWriter(w)
		next.ServeHTTP(ww, r)
		status := ww.status
		path := r.URL.Path
		if status == http.StatusTooManyRequests {
			s.Store.LogSecurityEvent("rate_limit", "", s.hashIP(r), r.Method+" "+path)
		}
		if strings.HasPrefix(path, "/api/admin/") &&
			r.Method != http.MethodGet && r.Method != http.MethodHead &&
			!strings.HasPrefix(path, "/api/admin/login") &&
			!strings.HasPrefix(path, "/api/admin/logout") &&
			status < 400 {
			s.Store.LogSecurityEvent("admin_action", "admin", s.hashIP(r), r.Method+" "+path)
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func newStatusWriter(w http.ResponseWriter) *statusWriter {
	return &statusWriter{ResponseWriter: w, status: http.StatusOK}
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

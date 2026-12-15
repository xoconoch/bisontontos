package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bisontontos/internal/store"
)

const (
	testAdminPassword = "contrasena-de-prueba-muy-larga-123"
	testSessionSecret = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

func newTestServer(t *testing.T, mutate func()) *Server {
	t.Helper()
	t.Setenv("ADMIN_PASSWORD", testAdminPassword)
	t.Setenv("SESSION_SECRET", testSessionSecret)
	t.Setenv("CLIENT_IP_HEADER", "x-real-ip")
	t.Setenv("TRUSTED_PROXY_CIDRS", "127.0.0.0/8,::1/128,172.16.0.0/12")
	t.Setenv("TURNSTILE_SITE_KEY", "")
	t.Setenv("TURNSTILE_SECRET_KEY", "")
	if mutate != nil {
		mutate()
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.DB.Close() })
	srv, err := NewServer(st)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return srv
}

func TestNewServerRejectsInsecureConfig(t *testing.T) {
	cases := []struct {
		name, password, secret string
	}{
		{"empty password", "", testSessionSecret},
		{"empty secret", testAdminPassword, ""},
		{"default password", "admin", testSessionSecret},
		{"example password", "cambia-esta-contrasena", testSessionSecret},
		{"short password", "corta", testSessionSecret},
		{"example secret", testAdminPassword, "change-me-in-production"},
		{"short secret", testAdminPassword, "corto"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ADMIN_PASSWORD", tc.password)
			t.Setenv("SESSION_SECRET", tc.secret)
			if _, err := NewServer(nil); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestClientIPOnlyTrustsConfiguredProxy(t *testing.T) {
	srv := newTestServer(t, nil)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	req.Header.Set("X-Real-IP", "203.0.113.7")
	req.Header.Set("CF-Connecting-IP", "1.1.1.1")
	req.Header.Set("X-Forwarded-For", "8.8.8.8")
	if got := srv.clientIP(req); got != "203.0.113.7" {
		t.Fatalf("trusted proxy: got %q, want 203.0.113.7", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "172.17.0.1:5555"
	req.Header.Set("X-Real-IP", "203.0.113.8")
	if got := srv.clientIP(req); got != "203.0.113.8" {
		t.Fatalf("docker bridge proxy: got %q, want 203.0.113.8", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "198.51.100.20:5555"
	req.Header.Set("X-Real-IP", "203.0.113.9")
	req.Header.Set("CF-Connecting-IP", "1.1.1.1")
	if got := srv.clientIP(req); got != "198.51.100.20" {
		t.Fatalf("untrusted origin: got %q, want 198.51.100.20", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	req.Header.Set("X-Real-IP", "not-an-ip")
	if got := srv.clientIP(req); got != "127.0.0.1" {
		t.Fatalf("invalid header fallback: got %q, want 127.0.0.1", got)
	}
}

func TestRateLimiterBoundedAndWindow(t *testing.T) {
	rl := newRateLimiter(3)
	if !rl.allow("a", 2, time.Hour) || !rl.allow("a", 2, time.Hour) {
		t.Fatal("expected first two attempts to pass")
	}
	if rl.allow("a", 2, time.Hour) {
		t.Fatal("expected third attempt within window to be denied")
	}
	for i := 0; i < 50; i++ {
		rl.allow(fmt.Sprintf("key-%d", i), 5, time.Hour)
	}
	if got := rl.size(); got > 3 {
		t.Fatalf("limiter exceeded max keys: %d", got)
	}
}

func TestAdminSessionLoginRevocationAndPasswordRotation(t *testing.T) {
	srv := newTestServer(t, nil)
	handler := srv.Routes()

	login := func(password string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"password": password})
		req := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "127.0.0.1:5555"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	rec := login(testAdminPassword)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "admin_session" {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value == "" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected session cookie: %+v", cookie)
	}
	if cookie.MaxAge != int(adminSessionTTL.Seconds()) {
		t.Fatalf("cookie MaxAge = %d, want %d", cookie.MaxAge, int(adminSessionTTL.Seconds()))
	}

	me := func(c *http.Cookie) int {
		req := httptest.NewRequest(http.MethodGet, "/api/admin/me", nil)
		req.RemoteAddr = "127.0.0.1:5555"
		if c != nil {
			req.AddCookie(c)
		}
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, req)
		return out.Code
	}
	if code := me(cookie); code != http.StatusOK {
		t.Fatalf("me status = %d, want 200", code)
	}

	// Rotating the admin password invalidates existing sessions.
	srv.AdminPassword = "otra-contrasena-muy-larga-456"
	if code := me(cookie); code != http.StatusUnauthorized {
		t.Fatalf("after password rotation me status = %d, want 401", code)
	}
	srv.AdminPassword = testAdminPassword

	// A fresh login can be revoked by logout even if the old cookie is replayed.
	cookie = nil
	for _, c := range login(testAdminPassword).Result().Cookies() {
		if c.Name == "admin_session" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("missing session cookie after second login")
	}
	req := httptest.NewRequest(http.MethodPost, "/api/admin/logout", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	req.AddCookie(cookie)
	out := httptest.NewRecorder()
	handler.ServeHTTP(out, req)
	if out.Code != http.StatusOK {
		t.Fatalf("logout status = %d", out.Code)
	}
	if code := me(cookie); code != http.StatusUnauthorized {
		t.Fatalf("replayed cookie after logout status = %d, want 401", code)
	}
}

func TestAdminLoginRateLimited(t *testing.T) {
	srv := newTestServer(t, nil)
	handler := srv.Routes()
	body := `{"password":"incorrecta"}`
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "127.0.0.1:5555"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, rec.Code)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:5555"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("attempt 6 status = %d, want 429", rec.Code)
	}
}

func TestPublicWriteEndpointsRequireTurnstile(t *testing.T) {
	srv := newTestServer(t, func() {
		t.Setenv("TURNSTILE_SECRET_KEY", "secret-de-prueba")
	})
	handler := srv.Routes()
	requests := []struct {
		name, path, body string
	}{
		{"review report", "/api/reviews/1/report", `{"reason":"Spam"}`},
		{"request", "/api/requests", `{"name":"Ana","email":"ana@example.com","message":"Hola, quiero reportar un error"}`},
		{"aula report", "/api/aulas/report", `{"room":"101","day":1,"start_min":420,"end_min":480}`},
	}
	for _, tc := range requests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.RemoteAddr = "127.0.0.1:5555"
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestReportReviewRequiresExistingReview(t *testing.T) {
	srv := newTestServer(t, nil)
	handler := srv.Routes()
	req := httptest.NewRequest(http.MethodPost, "/api/reviews/99999/report", strings.NewReader(`{"reason":"Spam"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:5555"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

func TestEmailAndSourceURLValidation(t *testing.T) {
	valid := []string{"ana@example.com", "a.b+tag@uanl.edu.mx"}
	invalid := []string{"", "ana", "ana@example.com extra", "Nombre <ana@example.com>", "ana@example.com\nBcc: x@y.com", strings.Repeat("a", 130) + "@example.com"}
	for _, e := range valid {
		if !validEmail(e) {
			t.Errorf("validEmail(%q) = false, want true", e)
		}
	}
	for _, e := range invalid {
		if validEmail(e) {
			t.Errorf("validEmail(%q) = true, want false", e)
		}
	}
	if got := sanitizeSourceURL("https://www.fcfm.uanl.mx/avisos/x/"); got == "" {
		t.Error("expected https url to be preserved")
	}
	for _, bad := range []string{"javascript:alert(1)", "data:text/html,hi", "//evil.com/x", "https://user:pass@example.com/x", ""} {
		if got := sanitizeSourceURL(bad); got != "" {
			t.Errorf("sanitizeSourceURL(%q) = %q, want empty", bad, got)
		}
	}
}

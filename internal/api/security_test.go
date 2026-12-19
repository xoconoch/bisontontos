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
	"bisontontos/internal/totp"
)

const (
	testAdminPassword = "contrasena-de-prueba-muy-larga-123"
	testSessionSecret = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testTOTPSecret    = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	testCSRFToken     = "csrf-test-token-1234567890abcdef"
)

func withCSRF(req *http.Request) {
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: testCSRFToken})
	req.Header.Set("X-CSRF-Token", testCSRFToken)
}

func currentTOTP(t *testing.T, srv *Server) string {
	t.Helper()
	key, err := totp.DecodeSecret(srv.TOTPSecret)
	if err != nil {
		t.Fatal(err)
	}
	return totp.CodeForStep(key, srv.now().Unix()/totp.Period)
}

func newTestServer(t *testing.T, mutate func()) *Server {
	t.Helper()
	t.Setenv("ADMIN_PASSWORD", testAdminPassword)
	t.Setenv("SESSION_SECRET", testSessionSecret)
	t.Setenv("CLIENT_IP_HEADER", "x-real-ip")
	t.Setenv("TRUSTED_PROXY_CIDRS", "127.0.0.0/8,::1/128,172.16.0.0/12")
	t.Setenv("TURNSTILE_SITE_KEY", "")
	t.Setenv("TURNSTILE_SECRET_KEY", "")
	t.Setenv("ADMIN_TOTP_SECRET", testTOTPSecret)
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
			t.Setenv("ADMIN_TOTP_SECRET", testTOTPSecret)
			if _, err := NewServer(nil); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
	t.Run("invalid totp secret", func(t *testing.T) {
		t.Setenv("ADMIN_PASSWORD", testAdminPassword)
		t.Setenv("SESSION_SECRET", testSessionSecret)
		t.Setenv("ADMIN_TOTP_SECRET", "")
		if _, err := NewServer(nil); err == nil {
			t.Fatal("expected error for missing TOTP secret")
		}
	})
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
	if !rl.allow("a", 2, time.Hour) {
		t.Fatal("expected first attempt to pass")
	}
	if !rl.allow("a", 2, time.Hour) {
		t.Fatal("expected second attempt to pass")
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
	current := time.Now()
	srv.now = func() time.Time { return current }

	login := func(password, code string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"password": password, "totp": code})
		req := httptest.NewRequest(http.MethodPost, "/api/admin/sesion", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "127.0.0.1:5555"
		withCSRF(req)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	rec := login(testAdminPassword, currentTOTP(t, srv))
	if rec.Code != http.StatusCreated {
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
		req := httptest.NewRequest(http.MethodGet, "/api/admin/sesion", nil)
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
	current = current.Add(30 * time.Second)
	cookie = nil
	for _, c := range login(testAdminPassword, currentTOTP(t, srv)).Result().Cookies() {
		if c.Name == "admin_session" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("missing session cookie after second login")
	}
	req := httptest.NewRequest(http.MethodDelete, "/api/admin/sesion", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	req.AddCookie(cookie)
	withCSRF(req)
	out := httptest.NewRecorder()
	handler.ServeHTTP(out, req)
	if out.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d", out.Code)
	}
	if code := me(cookie); code != http.StatusUnauthorized {
		t.Fatalf("replayed cookie after logout status = %d, want 401", code)
	}
}

func TestTOTPRequiredAndNoReplay(t *testing.T) {
	srv := newTestServer(t, nil)
	handler := srv.Routes()
	current := time.Now()
	srv.now = func() time.Time { return current }
	post := func(password, code string) int {
		body, _ := json.Marshal(map[string]string{"password": password, "totp": code})
		req := httptest.NewRequest(http.MethodPost, "/api/admin/sesion", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "127.0.0.1:5555"
		withCSRF(req)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := post(testAdminPassword, ""); code != http.StatusUnauthorized {
		t.Fatalf("missing TOTP status = %d, want 401", code)
	}
	if code := post(testAdminPassword, "000000"); code != http.StatusUnauthorized {
		t.Fatalf("wrong TOTP status = %d, want 401", code)
	}
	valid := currentTOTP(t, srv)
	if code := post(testAdminPassword, valid); code != http.StatusCreated {
		t.Fatalf("valid TOTP status = %d, want 200", code)
	}
	if code := post(testAdminPassword, valid); code != http.StatusUnauthorized {
		t.Fatalf("replayed TOTP status = %d, want 401", code)
	}
	// Rate limit allows 5 attempts; we already made 4, so advance time and try once more.
	current = current.Add(30 * time.Second)
	if code := post(testAdminPassword, currentTOTP(t, srv)); code != http.StatusCreated {
		t.Fatalf("next step TOTP status = %d, want 200", code)
	}
	events, err := srv.Store.ListSecurityEvents(50)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 {
		t.Fatal("expected security events to be recorded")
	}
}

func TestCSRFRejectsUnsafeRequestsWithoutToken(t *testing.T) {
	srv := newTestServer(t, nil)
	handler := srv.Routes()
	req := httptest.NewRequest(http.MethodPost, "/api/solicitudes", strings.NewReader(`{"nombre":"Ana","correo":"ana@example.com","mensaje":"Hola, quiero reportar un error"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:5555"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestAdminLoginRateLimited(t *testing.T) {
	srv := newTestServer(t, nil)
	handler := srv.Routes()
	body := `{"password":"incorrecta"}`
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/admin/sesion", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "127.0.0.1:5555"
		withCSRF(req)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, rec.Code)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/admin/sesion", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:5555"
	withCSRF(req)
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
		{"review report", "/api/resenas/1/reportes", `{"motivo":"Spam"}`},
		{"request", "/api/solicitudes", `{"nombre":"Ana","correo":"ana@example.com","mensaje":"Hola, quiero reportar un error"}`},
		{"aula report", "/api/reportes-aula", `{"aula":"101","dia":1,"inicio_min":420,"fin_min":480}`},
	}
	for _, tc := range requests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.RemoteAddr = "127.0.0.1:5555"
			withCSRF(req)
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
	req := httptest.NewRequest(http.MethodPost, "/api/resenas/99999/reportes", strings.NewReader(`{"motivo":"Spam"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:5555"
	withCSRF(req)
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

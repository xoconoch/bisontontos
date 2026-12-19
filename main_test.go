package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"bisontontos/internal/store"
)

func TestRetentionCleanupWaitsForInitialDelay(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if _, err := st.DB.Exec(`INSERT INTO admin_sessions (token_hash, password_tag, created_at, expires_at)
		VALUES ('h', 'p', '2000-01-01T00:00:00Z', '2000-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		retentionCleanupLoop(ctx, st, 180, 150*time.Millisecond, time.Hour)
	}()
	time.Sleep(50 * time.Millisecond)
	var count int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM admin_sessions WHERE token_hash='h'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("la limpieza no debe ejecutarse antes del retraso inicial; filas=%d", count)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		if err := st.DB.QueryRow(`SELECT COUNT(*) FROM admin_sessions WHERE token_hash='h'`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("la limpieza no se ejecutó tras el retraso inicial")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
}

func TestInjectNonceOnlyInlineScripts(t *testing.T) {
	in := `<html><head><script src="/app.js"></script></head><body><div><script>go()</script></div></body></html>`
	out := injectNonce(in, "abc123")
	if !strings.Contains(out, `<script src="/app.js"></script>`) {
		t.Fatalf("external script should not receive nonce: %s", out)
	}
	if !strings.Contains(out, `<script nonce="abc123">go()</script>`) {
		t.Fatalf("inline script should receive nonce: %s", out)
	}
	if got := injectNonce(in, ""); got != in {
		t.Fatalf("empty nonce should leave html unchanged")
	}
}

func TestSecurityHeadersAndNonceInjection(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html": {Data: []byte(`<!doctype html><html><body><div><script>boot()</script></div></body></html>`)},
	}
	h := securityHeaders(spaHandler(fsys, ""))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self' 'nonce-") {
		t.Fatalf("CSP missing nonce: %s", csp)
	}
	if strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Fatalf("script-src still allows unsafe-inline: %s", csp)
	}
	if rec.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" {
		t.Fatal("missing COOP header")
	}
	if rec.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
		t.Fatal("missing CORP header")
	}
	if rec.Header().Get("Strict-Transport-Security") == "" {
		t.Fatal("missing HSTS on https request")
	}
	var csrf string
	for _, c := range rec.Result().Cookies() {
		if c.Name == "csrf_token" {
			csrf = c.Value
		}
	}
	if csrf == "" {
		t.Fatal("expected csrf_token cookie")
	}
	body := rec.Body.String()
	if !strings.Contains(body, `nonce="`) || !strings.Contains(body, `>boot()</script>`) {
		t.Fatalf("inline script missing nonce in body: %s", body)
	}
}

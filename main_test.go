package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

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

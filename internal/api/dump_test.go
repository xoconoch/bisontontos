package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bisontontos/internal/dump"
)

func adminLogin(t *testing.T, h http.Handler, srv *Server) *http.Cookie {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"password": testAdminPassword, "totp": currentTOTP(t, srv)})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/sesion", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:5555"
	withCSRF(req)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "admin_session" {
			return c
		}
	}
	t.Fatal("missing session cookie")
	return nil
}

func TestAdminDumpEndpoint(t *testing.T) {
	srv := newTestServer(t, nil)
	h := srv.Routes()
	session := adminLogin(t, h, srv)

	do := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/admin/dump", nil)
		req.RemoteAddr = "127.0.0.1:5555"
		req.AddCookie(session)
		withCSRF(req)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	rec := do()
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "dump_deshabilitado") {
		t.Fatalf("sin config status=%d body=%s", rec.Code, rec.Body.String())
	}

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/repos/owner/repo/git/ref/"):
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/blobs"):
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": "blob1"})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/trees"):
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": "tree1"})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/commits"):
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": "commit1"})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/refs"):
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "commit1"}})
		default:
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
		}
	}))
	defer fake.Close()

	srv.Dump = dump.New(srv.Store, dump.Config{
		Repo: "owner/repo", Token: "token", APIBaseURL: fake.URL, RetryBaseDelay: time.Millisecond,
	})
	rec = do()
	if rec.Code != http.StatusOK {
		t.Fatalf("dump status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out dump.Result
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Repo != "owner/repo" || out.Commit != "commit1" || out.Files != 1 {
		t.Fatalf("resultado inesperado: %+v", out)
	}

	// Sin sesión admin no se puede disparar.
	req := httptest.NewRequest(http.MethodPost, "/api/admin/dump", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	withCSRF(req)
	unauth := httptest.NewRecorder()
	h.ServeHTTP(unauth, req)
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("sin sesión status=%d", unauth.Code)
	}
}

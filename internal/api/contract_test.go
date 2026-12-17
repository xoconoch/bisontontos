package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bisontontos/internal/store"
)

func TestStructuredErrorShape(t *testing.T) {
	srv := newTestServer(t, nil)
	h := srv.Routes()

	req := httptest.NewRequest(http.MethodGet, "/api/profesores/no-existe", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	var out struct {
		Error struct {
			Codigo  string            `json:"codigo"`
			Mensaje string            `json:"mensaje"`
			Campos  map[string]string `json:"campos"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("json inválido: %v (%s)", err, rec.Body.String())
	}
	if out.Error.Codigo != "no_encontrado" || out.Error.Mensaje == "" {
		t.Fatalf("error inesperado: %s", rec.Body.String())
	}

	// CSRF con código específico.
	req = httptest.NewRequest(http.MethodPost, "/api/solicitudes", strings.NewReader(`{}`))
	req.RemoteAddr = "127.0.0.1:5555"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("csrf status = %d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Error.Codigo != "csrf" {
		t.Fatalf("csrf codigo = %q", out.Error.Codigo)
	}
}

func TestAdminStateTransitionsAndSpanishDTOs(t *testing.T) {
	srv := newTestServer(t, nil)
	h := srv.Routes()
	current := time.Now()
	srv.now = func() time.Time { return current }

	prof, err := srv.Store.CreateProfessor("Profesor de Prueba Largo", "", "misprofesores", "", "profesor-de-prueba-largo", true)
	if err != nil {
		t.Fatal(err)
	}
	rating, diff, take := 8, 3, 1
	reviewID, err := srv.Store.CreateReview(store.NewReview{
		ProfessorID: prof.ID, Source: "local", Rating: &rating, Difficulty: &diff,
		WouldTakeAgain: &take, Comment: "Comentario de prueba suficientemente largo.", Status: "visible",
	})
	if err != nil {
		t.Fatal(err)
	}

	loginBody, _ := json.Marshal(map[string]string{"password": testAdminPassword, "totp": currentTOTP(t, srv)})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/sesion", bytes.NewReader(loginBody))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:5555"
	withCSRF(req)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
	}
	var session *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "admin_session" {
			session = c
		}
	}

	do := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		r := httptest.NewRequest(method, path, &buf)
		r.Header.Set("Content-Type", "application/json")
		r.RemoteAddr = "127.0.0.1:5555"
		r.AddCookie(session)
		withCSRF(r)
		out := httptest.NewRecorder()
		h.ServeHTTP(out, r)
		return out
	}

	// Listado paginado en español.
	rec = do(http.MethodGet, "/api/admin/profesores?pagina=1&limite=10", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"elementos"`) || !strings.Contains(rec.Body.String(), `"pagina"`) {
		t.Fatalf("listado sin sobre español: %s", rec.Body.String())
	}

	// Ocultar y mostrar reseña con enums en español.
	rec = do(http.MethodPatch, "/api/admin/resenas/"+jsonNumber(reviewID), map[string]any{"estado": "oculta"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"estado":"oculta"`) {
		t.Fatalf("patch reseña status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPatch, "/api/admin/resenas/"+jsonNumber(reviewID), map[string]any{"estado": "visible"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"estado":"visible"`) {
		t.Fatalf("patch reseña visible status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Toggle verificado con PATCH /profesores/{id}.
	rec = do(http.MethodPatch, "/api/admin/profesores/"+jsonNumber(prof.ID), map[string]any{"verificado": false})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"verificado":false`) {
		t.Fatalf("patch profesor status=%d body=%s", rec.Code, rec.Body.String())
	}

	// DELETE devuelve 204 sin cuerpo.
	rec = do(http.MethodDelete, "/api/admin/resenas/"+jsonNumber(reviewID), nil)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("delete reseña status=%d body=%q", rec.Code, rec.Body.String())
	}
}

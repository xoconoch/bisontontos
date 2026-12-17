package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAdminTokensAndManualExercise(t *testing.T) {
	srv := newTestServer(t, nil)
	handler := srv.Routes()
	current := time.Now()
	srv.now = func() time.Time { return current }

	loginBody, _ := json.Marshal(map[string]string{
		"password": testAdminPassword,
		"totp":     currentTOTP(t, srv),
	})
	loginReq := httptest.NewRequest(http.MethodPost, "/api/admin/sesion", bytes.NewReader(loginBody))
	loginReq.Header.Set("Content-Type", "application/json")
	loginReq.RemoteAddr = "127.0.0.1:5555"
	withCSRF(loginReq)
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusCreated {
		t.Fatalf("login status=%d body=%s", loginRec.Code, loginRec.Body.String())
	}
	var session *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "admin_session" {
			session = c
		}
	}
	if session == nil {
		t.Fatal("missing session cookie")
	}

	adminDo := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "127.0.0.1:5555"
		req.AddCookie(session)
		withCSRF(req)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Crear token desde el admin.
	rec := adminDo(http.MethodPost, "/api/admin/tokens", map[string]any{"nombre": "pusher admin", "scopes": "ejercicios:escribir"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("token create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var tokRes struct {
		Token string `json:"token"`
		Item  struct {
			ID int64 `json:"id"`
		} `json:"elemento"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tokRes)
	if tokRes.Token == "" || tokRes.Item.ID == 0 {
		t.Fatalf("token create inesperado: %s", rec.Body.String())
	}
	list := adminDo(http.MethodGet, "/api/admin/tokens", nil)
	if list.Code != http.StatusOK || !bytes.Contains(list.Body.Bytes(), []byte("pusher admin")) {
		t.Fatalf("token list status=%d body=%s", list.Code, list.Body.String())
	}

	// El token creado en admin sirve para el API de ejercicios con Bearer.
	req := httptest.NewRequest(http.MethodPost, "/api/admin/ejercicios", bytes.NewReader([]byte(`{"ejercicios":[]}`)))
	req.Header.Set("Authorization", "Bearer "+tokRes.Token)
	req.Header.Set("Content-Type", "application/json")
	tokenRec := httptest.NewRecorder()
	handler.ServeHTTP(tokenRec, req)
	if tokenRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("token de admin no autenticó: status=%d body=%s", tokenRec.Code, tokenRec.Body.String())
	}

	// Carga manual incompleta debe rechazarse.
	incomplete := map[string]any{
		"typst":      "Resuelve $x^2 = 9$.",
		"katex":      `Resuelve \(x^2 = 9\).`,
		"resumen":    "Problema de álgebra sobre ecuaciones cuadráticas.",
		"pedagogico": map[string]any{"dominio": "Álgebra"},
		"metadatos": map[string]any{
			"autores": "A", "titulo": "T", "anio": 2020, "ubicacion": "1",
			"licencia": "CC0", "url_licencia": "https://creativecommons.org/publicdomain/zero/1.0/",
			"idioma_original": "es", "atribucion": "Propia",
		},
	}
	rec = adminDo(http.MethodPost, "/api/admin/ejercicios", map[string]any{"ejercicios": []any{incomplete}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("incompleto status=%d body=%s", rec.Code, rec.Body.String())
	}

	full := map[string]any{
		"id_externo": "admin-test-1",
		"typst":      "Resuelve $x^2 = 9$.",
		"katex":      `Resuelve \(x^2 = 9\).`,
		"resumen":    "Problema de álgebra sobre ecuaciones cuadráticas: resolver una ecuación de segundo grado.",
		"identificacion": map[string]any{
			"numeros_ejercicio": []string{"1"}, "seccion": "1.1", "capitulo": "1", "tipo_ejercicio": "regular",
		},
		"pedagogico": map[string]any{
			"dominio": "Álgebra", "tema": "Ecuaciones cuadráticas", "subtema": "Raíces",
			"nivel": "introductorio", "tipo": "cálculo",
			"competencias":   []string{"resolver ecuaciones cuadráticas"},
			"prerequisitos":  []string{"factorización"},
			"palabras_clave": []string{"ecuación cuadrática", "raíces"},
			"sinonimos":      []string{"ecuación de segundo grado"},
		},
		"metadatos": map[string]any{
			"autores": "Equipo", "titulo": "Banco de prueba", "edicion": "1a",
			"editorial": "Prueba", "anio": 2026, "ubicacion": "Tema 1, ej. 1",
			"url":      "https://example.com/ej/1",
			"licencia": "CC0 1.0", "url_licencia": "https://creativecommons.org/publicdomain/zero/1.0/",
			"idioma_original": "es", "atribucion": "Elaboración propia",
		},
	}
	rec = adminDo(http.MethodPost, "/api/admin/ejercicios", map[string]any{"ejercicios": []any{full}})
	if rec.Code != http.StatusOK {
		t.Fatalf("create manual status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		Elementos []struct {
			ID string `json:"id"`
		} `json:"elementos"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	createdID := created.Elementos[0].ID
	_ = createdID
	if createdID == "" {
		t.Fatalf("sin id: %s", rec.Body.String())
	}
	getReq := httptest.NewRequest(http.MethodGet, "/api/ejercicios/"+createdID, nil)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get created status=%d body=%s", getRec.Code, getRec.Body.String())
	}

	// Revocar token.
	rec = adminDo(http.MethodDelete, "/api/admin/tokens/"+jsonNumber(tokRes.Item.ID), nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func jsonNumber(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

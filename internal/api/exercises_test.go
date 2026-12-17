package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func exercisePayload(katex string) map[string]any {
	return map[string]any{
		"typst": "Resuelve $x$",
		"katex": katex,
		"metadata": map[string]any{
			"authors":           "OpenStax",
			"title":             "Algebra",
			"year":              2020,
			"locator":           "§1.1 ej. 1",
			"license":           "CC BY 4.0",
			"license_url":       "https://creativecommons.org/licenses/by/4.0/",
			"original_language": "en",
			"attribution":       "Traducción propia",
		},
	}
}

func TestExercisesAPIFlow(t *testing.T) {
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embed" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Texts []string `json:"texts"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		embs := make([][]float32, len(body.Texts))
		for i := range embs {
			embs[i] = []float32{1, 0, 0, 0}
		}
		json.NewEncoder(w).Encode(map[string]any{"embeddings": embs})
	}))
	defer ml.Close()

	srv := newTestServer(t, func() {
		t.Setenv("EMBEDDING_DIM", "4")
		t.Setenv("EMBEDDING_MODEL", "test")
		t.Setenv("ML_URL", ml.URL)
	})
	h := srv.Routes()

	token, _, err := srv.Store.CreateAPIToken("pusher", "exercises:write")
	if err != nil {
		t.Fatal(err)
	}

	do := func(method, path string, body any, auth bool) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		if auth {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Sin token no se puede escribir.
	if rec := do(http.MethodPost, "/api/exercises", []any{exercisePayload("a")}, false); rec.Code != http.StatusForbidden && rec.Code != http.StatusUnauthorized {
		t.Fatalf("sin token status=%d body=%s", rec.Code, rec.Body.String())
	}

	batch := []map[string]any{
		func() map[string]any { p := exercisePayload("Problema uno"); p["external_id"] = "ext-1"; return p }(),
		func() map[string]any { p := exercisePayload("Problema dos"); p["external_id"] = "ext-2"; return p }(),
	}
	rec := do(http.MethodPost, "/api/exercises", batch, true)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		Items []struct {
			ID         string `json:"id"`
			ExternalID string `json:"external_id"`
			Created    bool   `json:"created"`
		} `json:"items"`
		Created int `json:"created"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if len(created.Items) != 2 || created.Created != 2 {
		t.Fatalf("creación inesperada: %+v", created)
	}
	id1, id2 := created.Items[0].ID, created.Items[1].ID

	// Upsert idempotente por external_id.
	rec = do(http.MethodPost, "/api/exercises", batch, true)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upsert status=%d body=%s", rec.Code, rec.Body.String())
	}
	var upserted struct {
		Created int `json:"created"`
		Updated int `json:"updated"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &upserted)
	if upserted.Created != 0 || upserted.Updated != 2 {
		t.Fatalf("upsert inesperado: %+v", upserted)
	}

	// Embeddings vía worker.
	w := srv.ML
	if w == nil {
		t.Fatal("ML client no configurado")
	}
	vectors, err := w.Embed(t.Context(), []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{id1, id2} {
		ex, err := srv.Store.GetExercise(id)
		if err != nil {
			t.Fatal(err)
		}
		if err := srv.Store.SetExerciseEmbedding(id, ex.ContentHash, vectors[i]); err != nil {
			t.Fatal(err)
		}
	}

	// GET ejercicio.
	if rec := do(http.MethodGet, "/api/exercises/"+id1, nil, false); rec.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", rec.Code, rec.Body.String())
	}
	// Búsqueda semántica pública.
	if rec := do(http.MethodGet, "/api/exercises/search?q=problema+uno", nil, false); rec.Code != http.StatusOK {
		t.Fatalf("search status=%d body=%s", rec.Code, rec.Body.String())
	} else {
		var out struct {
			Items []map[string]any `json:"items"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if len(out.Items) != 2 {
			t.Fatalf("resultados inesperados: %s", rec.Body.String())
		}
	}
	// Similares.
	if rec := do(http.MethodGet, "/api/exercises/"+id1+"/similar", nil, false); rec.Code != http.StatusOK {
		t.Fatalf("similar status=%d body=%s", rec.Code, rec.Body.String())
	} else {
		var out struct {
			Items []map[string]any `json:"items"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if len(out.Items) != 1 {
			t.Fatalf("similares deben excluir el propio: %s", rec.Body.String())
		}
	}
	// Actualizar.
	upd := exercisePayload("Problema uno actualizado")
	upd["external_id"] = "ext-1"
	if rec := do(http.MethodPut, "/api/exercises/"+id1, upd, true); rec.Code != http.StatusOK {
		t.Fatalf("put status=%d body=%s", rec.Code, rec.Body.String())
	}
	// Borrar.
	if rec := do(http.MethodDelete, "/api/exercises/"+id2, nil, true); rec.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodGet, "/api/exercises/"+id2, nil, false); rec.Code != http.StatusNotFound {
		t.Fatalf("tras borrar status=%d", rec.Code)
	}
}

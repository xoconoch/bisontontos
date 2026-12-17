package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bisontontos/internal/store"
)

func exercisePayload(katex string) map[string]any {
	return map[string]any{
		"typst":   "Resuelve $x$",
		"katex":   katex,
		"resumen": "Problema de álgebra sobre ecuaciones cuadráticas y factorización.",
		"pedagogico": map[string]any{
			"dominio": "Álgebra", "tema": "Ecuaciones cuadráticas", "subtema": "Factorización",
			"nivel": "introductorio", "tipo": "cálculo",
			"competencias":   []string{"resolver ecuaciones cuadráticas"},
			"palabras_clave": []string{"ecuación cuadrática", "factorización"},
			"sinonimos":      []string{"ecuación de segundo grado"},
		},
		"metadatos": map[string]any{
			"autores":         "OpenStax",
			"titulo":          "Algebra",
			"anio":            2020,
			"ubicacion":       "§1.1 ej. 1",
			"licencia":        "CC BY 4.0",
			"url_licencia":    "https://creativecommons.org/licenses/by/4.0/",
			"idioma_original": "en",
			"atribucion":      "Traducción propia",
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
	if rec := do(http.MethodPost, "/api/ejercicios", []any{exercisePayload("a")}, false); rec.Code != http.StatusForbidden && rec.Code != http.StatusUnauthorized {
		t.Fatalf("sin token status=%d body=%s", rec.Code, rec.Body.String())
	}

	batch := []map[string]any{
		func() map[string]any { p := exercisePayload("Problema uno"); p["id_externo"] = "ext-1"; return p }(),
		func() map[string]any { p := exercisePayload("Problema dos"); p["id_externo"] = "ext-2"; return p }(),
	}
	rec := do(http.MethodPost, "/api/ejercicios", batch, true)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		Elementos []struct {
			ID        string `json:"id"`
			IDExterno string `json:"id_externo"`
			Creado    bool   `json:"creado"`
		} `json:"elementos"`
		Creados int `json:"creados"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if len(created.Elementos) != 2 || created.Creados != 2 {
		t.Fatalf("creación inesperada: %+v", created)
	}
	id1, id2 := created.Elementos[0].ID, created.Elementos[1].ID

	// Upsert idempotente por external_id.
	rec = do(http.MethodPost, "/api/ejercicios", batch, true)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upsert status=%d body=%s", rec.Code, rec.Body.String())
	}
	var upserted struct {
		Creados      int `json:"creados"`
		Actualizados int `json:"actualizados"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &upserted)
	if upserted.Creados != 0 || upserted.Actualizados != 2 {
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
	if rec := do(http.MethodGet, "/api/ejercicios/"+id1, nil, false); rec.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", rec.Code, rec.Body.String())
	}
	// Búsqueda semántica pública.
	if rec := do(http.MethodGet, "/api/ejercicios?texto=problema+uno", nil, false); rec.Code != http.StatusOK {
		t.Fatalf("search status=%d body=%s", rec.Code, rec.Body.String())
	} else {
		var out struct {
			Elementos []map[string]any `json:"elementos"`
			Degradado bool             `json:"degradado"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if len(out.Elementos) != 2 || out.Degradado {
			t.Fatalf("resultados inesperados: %s", rec.Body.String())
		}
	}
	// Similares.
	if rec := do(http.MethodGet, "/api/ejercicios/"+id1+"/similares", nil, false); rec.Code != http.StatusOK {
		t.Fatalf("similar status=%d body=%s", rec.Code, rec.Body.String())
	} else {
		var out struct {
			Elementos []map[string]any `json:"elementos"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if len(out.Elementos) != 1 {
			t.Fatalf("similares deben excluir el propio: %s", rec.Body.String())
		}
	}
	// Actualizar.
	upd := exercisePayload("Problema uno actualizado")
	upd["id_externo"] = "ext-1"
	if rec := do(http.MethodPut, "/api/ejercicios/"+id1, upd, true); rec.Code != http.StatusOK {
		t.Fatalf("put status=%d body=%s", rec.Code, rec.Body.String())
	}
	// Borrar.
	if rec := do(http.MethodDelete, "/api/ejercicios/"+id2, nil, true); rec.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodGet, "/api/ejercicios/"+id2, nil, false); rec.Code != http.StatusNotFound {
		t.Fatalf("tras borrar status=%d", rec.Code)
	}
}

func TestExerciseFiltersFacetsAndFuzzy(t *testing.T) {
	srv := newTestServer(t, func() {
		t.Setenv("ML_URL", "")
	})
	handler := srv.Routes()

	base := store.ExerciseInput{
		Typst:   "Resuelve $x^2 = 9$.",
		Katex:   `Resuelve \(x^2 = 9\).`,
		Summary: "Problema de álgebra sobre ecuaciones cuadráticas y raíces.",
		Pedagogical: json.RawMessage(`{
			"dominio":"Álgebra","tema":"Ecuaciones cuadráticas","subtema":"Raíces",
			"nivel":"introductorio","tipo":"cálculo",
			"competencias":["resolver ecuaciones"],"palabras_clave":["ecuación cuadrática"],
			"sinonimos":["ecuación de segundo grado"]
		}`),
		Metadata: store.ExerciseMetadata{
			Authors: "OpenStax", Title: "Algebra", Year: 2020, Locator: "§1",
			License: "CC BY 4.0", LicenseURL: "https://creativecommons.org/licenses/by/4.0/",
			OriginalLanguage: "en", Attribution: "Traducción propia",
		},
	}
	ex1, err := srv.Store.CreateExercise(base)
	if err != nil {
		t.Fatal(err)
	}
	calc := base
	calc.Summary = "Problema de cálculo sobre inducción matemática y sucesiones."
	calc.Katex = `Demuestra por inducción que la suma es \(n(n+1)/2\).`
	calc.Typst = "Demuestra por inducción que la suma es $n(n+1)/2$."
	calc.Pedagogical = json.RawMessage(`{
		"dominio":"Razonamiento matemático","tema":"Inducción matemática","subtema":"Sucesiones",
		"nivel":"intermedio","tipo":"demostración",
		"competencias":["demostrar por inducción"],"palabras_clave":["inducción"],
		"sinonimos":["induccion matematica"]
	}`)
	calc.Metadata.Title = "Discrete Math"
	calc.Metadata.Authors = "Rosen"
	ex2, err := srv.Store.CreateExercise(calc)
	if err != nil {
		t.Fatal(err)
	}

	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Filtro por dominio normalizado (sin acentos ni mayúsculas).
	rec := get("/api/ejercicios?dominio=algebra")
	if rec.Code != http.StatusOK {
		t.Fatalf("filtro status=%d body=%s", rec.Code, rec.Body.String())
	}
	var filtered struct {
		Elementos []struct {
			ID        string `json:"id"`
			Metadatos struct {
				Titulo string `json:"titulo"`
			} `json:"metadatos"`
		} `json:"elementos"`
		Degradado bool `json:"degradado"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &filtered)
	if len(filtered.Elementos) != 1 || filtered.Elementos[0].ID != ex1.ID {
		t.Fatalf("filtro dominio inesperado: %s", rec.Body.String())
	}
	if filtered.Elementos[0].Metadatos.Titulo != "Algebra" {
		t.Fatalf("respuesta no está en español: %s", rec.Body.String())
	}

	// Filtro bibliográfico y por palabras clave.
	rec = get("/api/ejercicios?autor=rosen&palabra_clave=induccion")
	_ = json.Unmarshal(rec.Body.Bytes(), &filtered)
	if len(filtered.Elementos) != 1 || filtered.Elementos[0].ID != ex2.ID {
		t.Fatalf("filtro bibliográfico inesperado: %s", rec.Body.String())
	}

	// Sin servicio ML: búsqueda léxica/fuzzy degradada, tolera "inducion".
	rec = get("/api/ejercicios?texto=inducion")
	if rec.Code != http.StatusOK {
		t.Fatalf("fuzzy status=%d body=%s", rec.Code, rec.Body.String())
	}
	filtered.Elementos = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &filtered)
	if !filtered.Degradado {
		t.Fatalf("se esperaba degradado=true: %s", rec.Body.String())
	}
	if len(filtered.Elementos) == 0 || filtered.Elementos[0].ID != ex2.ID {
		t.Fatalf("fuzzy no encontró inducción: %s", rec.Body.String())
	}

	// Facetas disyuntivas.
	rec = get("/api/ejercicios/facetas")
	if rec.Code != http.StatusOK {
		t.Fatalf("facetas status=%d body=%s", rec.Code, rec.Body.String())
	}
	var facets struct {
		Facetas struct {
			Dominios map[string]int `json:"dominios"`
			Niveles  map[string]int `json:"niveles"`
		} `json:"facetas"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &facets)
	if facets.Facetas.Dominios["Álgebra"] != 1 || facets.Facetas.Niveles["intermedio"] != 1 {
		t.Fatalf("facetas inesperadas: %s", rec.Body.String())
	}
}

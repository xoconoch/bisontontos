package embedder

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"bisontontos/internal/store"
)

func TestWorkerEmbedsPendingExercises(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Texts []string `json:"texts"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		embs := make([][]float32, len(body.Texts))
		for i := range embs {
			embs[i] = []float32{1, 0, 0, 0}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"embeddings": embs})
	}))
	defer srv.Close()

	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()
	ex, err := st.CreateExercise(store.ExerciseInput{
		Typst: "Resuelve $x$",
		Katex: "Resuelve \\(x\\).",
		Identification: store.ExerciseIdentification{
			NumerosEjercicio: []string{"1"}, Seccion: "1.1", Capitulo: "1", TipoEjercicio: "regular",
		},
		Metadata: store.ExerciseMetadata{
			Authors: "A", Title: "T", Year: 2020, Locator: "1",
			License: "CC", LicenseURL: "https://example.com/l",
			OriginalLanguage: "en", Attribution: "Traducción propia",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	worker := NewWorker(st, NewClient(srv.URL, ""))
	n, err := worker.ProcessOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("procesados = %d, quiero 1", n)
	}
	got, err := st.GetExercise(ex.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Embedded {
		t.Fatal("el ejercicio debe quedar embebido")
	}
	pending, err := st.ListPendingEmbeddings(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("quedaron pendientes: %+v", pending)
	}
}

func TestEmbedQueryCache(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Texts []string `json:"texts"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		embs := make([][]float32, len(body.Texts))
		for i := range embs {
			embs[i] = []float32{0.5, 0.5, 0, 0}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"embeddings": embs})
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "")
	for i := 0; i < 3; i++ {
		vec, err := client.EmbedQuery(context.Background(), "  Límites   y continuidad ")
		if err != nil {
			t.Fatal(err)
		}
		if len(vec) != 4 || vec[0] != 0.5 {
			t.Fatalf("vector inesperado: %v", vec)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("llamadas al servicio = %d, quiero 1 (caché de consulta)", calls.Load())
	}
	if _, err := client.EmbedQuery(context.Background(), "derivadas"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("llamadas al servicio = %d, quiero 2", calls.Load())
	}
}

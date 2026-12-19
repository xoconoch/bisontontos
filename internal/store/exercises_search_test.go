package store

import (
	"path/filepath"
	"testing"
)

func newSearchTestStore(t *testing.T) *Store {
	t.Helper()
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test-search")
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DB.Close() })
	return st
}

func addSearchExercise(t *testing.T, st *Store, in ExerciseInput, vec []float32) *Exercise {
	t.Helper()
	ex, err := st.CreateExercise(in)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetExerciseEmbedding(ex.ID, ex.ContentHash, vec); err != nil {
		t.Fatal(err)
	}
	return ex
}

func TestFilteredVectorSearchScoresAllowedSet(t *testing.T) {
	st := newSearchTestStore(t)
	query := []float32{1, 0, 0, 0}

	// Muchos ejercicios de otro dominio dominan el top-k global.
	for i := 0; i < 140; i++ {
		in := testExerciseInput("Otro problema de tema general.")
		in.Summary = "Problema de otro dominio."
		in.Pedagogical = []byte(`{"dominio":"Otro","tema":"General"}`)
		addSearchExercise(t, st, in, query)
	}
	var want []string
	for i := 0; i < 3; i++ {
		in := testExerciseInput("Problema del dominio objetivo.")
		in.Summary = "Problema del dominio objetivo."
		in.Pedagogical = []byte(`{"dominio":"Objetivo","tema":"Filtrado"}`)
		ex := addSearchExercise(t, st, in, []float32{0, 1, 0, 0})
		want = append(want, ex.ID)
	}

	items, total, err := st.SearchExercisesPage(ExerciseSearchOptions{
		Query: query, Mode: "raw", Limit: 10,
		Filters: ExerciseFilters{Dominio: []string{"objetivo"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(items) != 3 {
		t.Fatalf("total=%d len=%d, quiero 3 resultados filtrados", total, len(items))
	}
	seen := map[string]bool{}
	for _, it := range items {
		seen[it.ID] = true
	}
	for _, id := range want {
		if !seen[id] {
			t.Fatalf("faltó el ejercicio filtrado %s", id)
		}
	}
}

func TestHybridSearchDoesNotTruncateRanking(t *testing.T) {
	st := newSearchTestStore(t)
	vec := []float32{1, 0, 0, 0}
	const n = 30
	for i := 0; i < n; i++ {
		in := testExerciseInput("Problema sobre el mismo tema.")
		in.Summary = "Problema sobre el mismo tema."
		addSearchExercise(t, st, in, vec)
	}
	items, total, err := st.SearchExercisesPage(ExerciseSearchOptions{
		Query: vec, QueryText: "mismo tema", Mode: "raw", Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if total != n || len(items) != n {
		t.Fatalf("total=%d len=%d, quiero %d (sin recorte agresivo por RRF)", total, len(items), n)
	}
}

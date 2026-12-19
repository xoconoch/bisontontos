package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestExerciseSearchTextIncludesPedagogicalFields(t *testing.T) {
	ped := `{"dominio":"Cálculo","tema":"Integración por sustitución","subtema":"Cambio de variable exponencial","palabras_clave":["integral exponencial","sustitución"],"sinonimos":["cambio de variable","u = -x^2"],"nivel":"intermedio"}`
	text := ExerciseSearchText(`Resuelve \(x e^{-x^2}\).`, "Problema de cálculo integral.", ped)
	for _, want := range []string{
		"Problema de cálculo integral.",
		"Tema: Integración por sustitución",
		"Subtema: Cambio de variable exponencial",
		"Palabras clave: integral exponencial, sustitución",
		"Sinónimos: cambio de variable, u = -x^2",
		"Resuelve",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ExerciseSearchText() = %q, falta %q", text, want)
		}
	}
	if strings.Contains(text, "Cálculo") || strings.Contains(text, "intermedio") {
		t.Fatalf("el embedding no debe incluir dominio/nivel: %q", text)
	}
	// Sin resumen ni pedagogico conserva exactamente el enunciado normalizado.
	if got, want := ExerciseSearchText(`Resuelve \(x\).`, "", "{}"), EmbeddingText(`Resuelve \(x\).`); got != want {
		t.Fatalf("texto vacío inesperado: %q != %q", got, want)
	}
}

func TestPedagogicalChangeInvalidatesEmbedding(t *testing.T) {
	st := newSearchTestStore(t)
	in := testExerciseInput("Resuelve la integral de x por e a la menos x al cuadrado.")
	in.Summary = "Integral que se resuelve por sustitución."
	in.Pedagogical = []byte(`{"tema":"Integración","subtema":"Sustitución","palabras_clave":["sustitución"],"sinonimos":["cambio de variable"]}`)
	ex := addSearchExercise(t, st, in, []float32{1, 0, 0, 0})

	updatedIn := in
	updatedIn.Pedagogical = []byte(`{"tema":"Integración por partes","subtema":"Sustitución","palabras_clave":["sustitución"],"sinonimos":["cambio de variable"]}`)
	updated, err := st.UpdateExercise(ex.ID, updatedIn)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Embedded {
		t.Fatal("cambiar pedagogico debe invalidar el vector")
	}
	pending, err := st.ListPendingEmbeddings(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || !strings.Contains(pending[0].Text, "Tema: Integración por partes") {
		t.Fatalf("pendiente sin pedagogico actualizado: %+v", pending)
	}
}

func TestEmbeddingTextVersionForcesReembed(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test-version")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	in := testExerciseInput("Problema de prueba con pedagogico.")
	in.Summary = "Resumen del problema."
	in.Pedagogical = []byte(`{"tema":"Tema curado","subtema":"Subtema curado","palabras_clave":["clave curada"],"sinonimos":["sinónimo curado"]}`)
	ex, err := st.CreateExercise(in)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetExerciseEmbedding(ex.ID, ex.ContentHash, []float32{1, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	// Simula una base anterior con versión de texto v1.
	if _, err := st.DB.Exec(`UPDATE embedding_settings SET text_version=1 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	_ = st.DB.Close()

	st2, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st2.DB.Close() }()
	got, err := st2.GetExercise(ex.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Embedded {
		t.Fatal("cambiar la versión del texto debe invalidar todos los vectores")
	}
	var version int
	if err := st2.DB.QueryRow(`SELECT text_version FROM embedding_settings WHERE id=1`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != exerciseEmbeddingVersion {
		t.Fatalf("text_version = %d, quiero %d", version, exerciseEmbeddingVersion)
	}
	wantHash := contentHashOf(ExerciseSearchText(in.Katex, strings.TrimSpace(in.Summary), string(in.Pedagogical)))
	if got.ContentHash != wantHash {
		t.Fatalf("content_hash no se recalculó: got %s want %s", got.ContentHash, wantHash)
	}
	pending, err := st2.ListPendingEmbeddings(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Fatalf("pendientes = %d, quiero 1", len(pending))
	}
	for _, want := range []string{"Tema: Tema curado", "Subtema: Subtema curado", "Palabras clave: clave curada", "Sinónimos: sinónimo curado"} {
		if !strings.Contains(pending[0].Text, want) {
			t.Fatalf("texto pendiente = %q, falta %q", pending[0].Text, want)
		}
	}
}

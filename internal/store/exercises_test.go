package store

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func testExerciseInput(katex string) ExerciseInput {
	return ExerciseInput{
		Typst: "Resuelve $x$",
		Katex: katex,
		Identification: ExerciseIdentification{
			NumerosEjercicio: []string{"1"}, Seccion: "1.1", Capitulo: "1", TipoEjercicio: "regular",
		},
		Metadata: ExerciseMetadata{
			Authors:          "OpenStax",
			Title:            "Algebra",
			Year:             2020,
			Locator:          "§1.1 ej. 1",
			URL:              "https://example.com/ej",
			License:          "CC BY 4.0",
			LicenseURL:       "https://creativecommons.org/licenses/by/4.0/",
			OriginalLanguage: "en",
			Attribution:      "Traducción propia",
		},
	}
}

func TestEmbeddingTextStripsMathMarkup(t *testing.T) {
	got := EmbeddingText(`Resuelve \(\frac{x^2}{2} = \sqrt{4}\) y explica.`)
	for _, want := range []string{"Resuelve", "x", "/", "2", "raíz de", "4", "explica"} {
		if !strings.Contains(got, want) {
			t.Fatalf("EmbeddingText() = %q, falta %q", got, want)
		}
	}
	if strings.Contains(got, "\\") || strings.Contains(got, "{") {
		t.Fatalf("EmbeddingText() dejó markup: %q", got)
	}
}

func TestExerciseLifecycleAndVectorSearch(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test-model")
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	vecs := [][]float32{
		{1, 0, 0, 0},
		{0.9, 0.1, 0, 0},
		{0, 1, 0, 0},
		{0, 0, 1, 0},
		{0, 0, 0, 1},
	}
	var ids []string
	for i, v := range vecs {
		in := testExerciseInput("Problema número " + string(rune('A'+i)))
		ex, err := st.CreateExercise(in)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetExerciseEmbedding(ex.ID, contentHashOf(EmbeddingText(in.Katex)), v); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, ex.ID)
	}

	got, err := st.GetExercise(ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if !got.Embedded {
		t.Fatal("expected exercise embedded")
	}

	items, _, err := st.SearchExercises(ExerciseSearchOptions{Query: []float32{1, 0, 0, 0}, Mode: "raw", Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[0].ID != ids[0] || items[1].ID != ids[1] {
		t.Fatalf("orden inesperado: %+v", items)
	}

	sim, _, err := st.SearchSimilar(ids[0], "raw", 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(sim) != 2 || sim[0].ID != ids[1] {
		t.Fatalf("similares inesperados: %+v", sim)
	}
	for _, it := range sim {
		if it.ID == ids[0] {
			t.Fatal("similares incluyó el propio ejercicio")
		}
	}

	// Cambiar contenido invalida el vector y deja el ejercicio pendiente.
	updated, err := st.UpdateExercise(ids[0], testExerciseInput("Otro problema distinto"))
	if err != nil {
		t.Fatal(err)
	}
	if updated.Embedded {
		t.Fatal("al cambiar el contenido el vector debe invalidarse")
	}
	pending, err := st.ListPendingEmbeddings(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].ExerciseID != ids[0] {
		t.Fatalf("pendientes inesperados: %+v", pending)
	}

	// Borrado duro elimina vector y estadísticas.
	if err := st.DeleteExercise(ids[2]); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetExercise(ids[2]); err != ErrExerciseNotFound {
		t.Fatalf("esperaba ErrExerciseNotFound, got %v", err)
	}
	var count int
	if err := st.DB.QueryRow(`SELECT count FROM embedding_stats WHERE id=1`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 { // 5 insertados - 1 invalidado - 1 borrado
		t.Fatalf("stats count = %d, quiero 3", count)
	}
}

func TestChangingModelInvalidatesVectors(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "model-a")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	in := testExerciseInput("Problema de prueba")
	ex, err := st.CreateExercise(in)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetExerciseEmbedding(ex.ID, contentHashOf(EmbeddingText(in.Katex)), []float32{1, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	_ = st.DB.Close()

	t.Setenv("EMBEDDING_MODEL", "model-b")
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
		t.Fatal("cambiar de modelo debe invalidar los vectores")
	}
	model, dim, err := st2.EmbeddingModel()
	if err != nil || model != "model-b" || dim != 4 {
		t.Fatalf("modelo/dim inesperados: %s %d %v", model, dim, err)
	}
}

func TestAPITokenLifecycle(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()
	plain, tok, err := st.CreateAPIToken("pusher", "ejercicios:escribir")
	if err != nil {
		t.Fatal(err)
	}
	if plain == "" || tok.ID == 0 {
		t.Fatal("token vacío")
	}
	if _, ok, err := st.ValidateAPIToken(plain, "ejercicios:escribir"); err != nil || !ok {
		t.Fatalf("token válido rechazado: %v", err)
	}
	if _, ok, _ := st.ValidateAPIToken(plain, "otro:scope"); ok {
		t.Fatal("scope incorrecto aceptado")
	}
	if err := st.RevokeAPIToken(tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := st.ValidateAPIToken(plain, "ejercicios:escribir"); ok {
		t.Fatal("token revocado aceptado")
	}
}

func TestHybridLexicalBoostsExactTopic(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test-hybrid")
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	inductionInput := testExerciseInput("Demuestra por inducción matemática que la suma es correcta.")
	otherInput := testExerciseInput("Se descarga grava formando un montículo cónico.")
	a, err := st.CreateExercise(inductionInput)
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.CreateExercise(otherInput)
	if err != nil {
		t.Fatal(err)
	}
	// El vector de la consulta se parece más al ejercicio de grava.
	if err := st.SetExerciseEmbedding(a.ID, contentHashOf(EmbeddingText(inductionInput.Katex)), []float32{0, 1, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetExerciseEmbedding(b.ID, contentHashOf(EmbeddingText(otherInput.Katex)), []float32{1, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	items, _, err := st.SearchExercises(ExerciseSearchOptions{
		Query: []float32{1, 0, 0, 0}, QueryText: "induccion", Mode: "raw", Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 || items[0].ID != a.ID {
		t.Fatalf("el ranking léxico debe poner primero inducción: %+v", items)
	}

	// Al actualizar el texto, el índice léxico debe refrescarse.
	updated := testExerciseInput("Ahora el ejercicio trata sobre polinomios y factorización.")
	if _, err := st.UpdateExercise(b.ID, updated); err != nil {
		t.Fatal(err)
	}
	if ids, err := st.searchLexical("polinomios", 10); err != nil || len(ids) != 1 || ids[0] != b.ID {
		t.Fatalf("FTS no se actualizó: %v %v", ids, err)
	}
	if ids, err := st.searchLexical("grava", 10); err != nil || len(ids) != 0 {
		t.Fatalf("FTS conserva texto viejo: %v %v", ids, err)
	}
}

func TestSummaryAndPedagogicalEnrichment(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test-enrich")
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	in := testExerciseInput("Calcula el valor de una expresión numérica.")
	in.Summary = "Ejercicio de inducción matemática para demostrar una suma."
	in.Pedagogical = []byte(`{"tema":"induccion","nivel":"universidad","competencias":["demostrar","generalizar"]}`)
	ex, err := st.CreateExercise(in)
	if err != nil {
		t.Fatal(err)
	}
	if ex.Summary != in.Summary {
		t.Fatalf("summary no guardado: %q", ex.Summary)
	}
	var ped map[string]any
	if err := json.Unmarshal(ex.Pedagogical, &ped); err != nil || ped["nivel"] != "universidad" {
		t.Fatalf("pedagogical no guardado: %s (%v)", ex.Pedagogical, err)
	}

	// El índice léxico debe encontrar por resumen y por metadata pedagógica.
	if ids, err := st.searchLexical("induccion", 10); err != nil || len(ids) != 1 || ids[0] != ex.ID {
		t.Fatalf("FTS por summary: %v %v", ids, err)
	}
	if ids, err := st.searchLexical("generalizar", 10); err != nil || len(ids) != 1 || ids[0] != ex.ID {
		t.Fatalf("FTS por pedagogical: %v %v", ids, err)
	}

	// El texto pendiente de embedding incluye el resumen.
	pending, err := st.ListPendingEmbeddings(10)
	if err != nil || len(pending) != 1 {
		t.Fatalf("pendientes: %+v %v", pending, err)
	}
	if !containsString(pending[0].Text, in.Summary) {
		t.Fatalf("el texto a embeber no incluye el resumen: %q", pending[0].Text)
	}

	// Cambiar el resumen cambia el hash y deja el vector pendiente.
	if err := st.SetExerciseEmbedding(ex.ID, ex.ContentHash, []float32{1, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	in.Summary = "Otro resumen sobre sucesiones aritméticas."
	in.Pedagogical = []byte(`{"tema":"sucesiones"}`)
	updated, err := st.UpdateExercise(ex.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ContentHash == ex.ContentHash || updated.Embedded {
		t.Fatal("cambiar summary debe invalidar el vector")
	}
	// JSON inválido para pedagogical se rechaza.
	bad := in
	bad.Pedagogical = []byte(`["no","objeto"]`)
	if _, err := st.UpdateExercise(ex.ID, bad); err == nil {
		t.Fatal("pedagogical no-objeto debió rechazarse")
	}
}

func containsString(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && strings.Contains(s, sub))
}

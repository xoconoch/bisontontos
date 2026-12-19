package store

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"
)

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFigureUploadOptimizationAndExerciseFigures(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	orig := testPNG(t, 240, 120)
	fig, err := st.SaveFigure(orig, "grafica.png")
	if err != nil {
		t.Fatal(err)
	}
	if fig.Mime != "image/webp" || fig.Width != 240 || fig.Height != 120 || fig.Bytes == 0 {
		t.Fatalf("figura optimizada inesperada: %+v", fig)
	}
	got, err := st.GetFigure(fig.ID)
	if err != nil || got.URL() != "/api/figuras/"+fig.ID {
		t.Fatalf("GetFigure: %+v %v", got, err)
	}
	f, err := st.OpenFigureFile(got)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	large, err := st.SaveFigure(testPNG(t, 2000, 1000), "grande.png")
	if err != nil {
		t.Fatal(err)
	}
	if large.Width != 1600 || large.Height != 800 {
		t.Fatalf("redimensionado inesperado: %dx%d", large.Width, large.Height)
	}
	if _, err := st.SaveFigure([]byte("no es imagen"), "x.txt"); err == nil {
		t.Fatal("formato inválido debió rechazarse")
	}

	in := testExerciseInput(`Resuelve \(x^2=1\) con la figura {{figura:fig-1}}.`)
	in.Figures = []ExerciseFigure{
		{ID: "fig-1", FigureID: fig.ID, Alt: "Gráfica de prueba", Caption: "Figura 1"},
		{ID: "fig-2", URL: "https://example.com/foto.png", Alt: "Foto externa"},
	}
	ex, err := st.CreateExercise(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Figures) != 2 || ex.Figures[0].URL != "/api/figuras/"+fig.ID ||
		ex.Figures[0].Caption != "Figura 1" || ex.Figures[1].URL != "https://example.com/foto.png" {
		t.Fatalf("figuras del ejercicio inesperadas: %+v", ex.Figures)
	}
	ex, err = st.AddExerciseFigure(ex.ID, ExerciseFigure{ID: "fig-3", FigureID: large.ID, Alt: "Grande"})
	if err != nil || len(ex.Figures) != 3 {
		t.Fatalf("AddExerciseFigure: %+v %v", ex, err)
	}
	ex, err = st.RemoveExerciseFigure(ex.ID, "fig-2")
	if err != nil || len(ex.Figures) != 2 {
		t.Fatalf("RemoveExerciseFigure: %+v %v", ex, err)
	}
	bad := in
	bad.Figures = []ExerciseFigure{{ID: "fig-x", FigureID: "fig_no_existe", Alt: "x"}}
	if _, err := st.CreateExercise(bad); err == nil {
		t.Fatal("figura_id inexistente debió rechazarse")
	}
	bad.Figures = []ExerciseFigure{{ID: "fig-x", Alt: "sin url"}}
	if _, err := st.CreateExercise(bad); err == nil {
		t.Fatal("figura sin url debió rechazarse")
	}
}

func TestManualRelationsAndReanchor(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	newEx := func(num, katex string) ExerciseInput {
		in := testExerciseInput(katex)
		in.Identification = ExerciseIdentification{NumerosEjercicio: []string{num}, Seccion: "6.9", Capitulo: "6", TipoEjercicio: "regular"}
		in.Metadata.Title = "Calculus Volume 1"
		return in
	}
	target1, err := st.CreateExercise(newEx("383", `Objetivo uno.`))
	if err != nil {
		t.Fatal(err)
	}
	target2, err := st.CreateExercise(newEx("382", `Objetivo dos.`))
	if err != nil {
		t.Fatal(err)
	}
	sourceIn := newEx("384", `Tome la derivada de la expresión anterior para hallar una expresión.`)
	source, err := st.CreateExercise(sourceIn)
	if err != nil {
		t.Fatal(err)
	}
	if len(source.References) != 1 || source.References[0].Origen != "automatica" || source.References[0].DestinoID != target1.ID {
		t.Fatalf("referencia automática inesperada: %+v", source.References)
	}

	// Manual sin texto aparece en relacionados y se deduplica.
	if _, err := st.AddManualExerciseRelation(source.ID, target2.ID, "", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddManualExerciseRelation(source.ID, target2.ID, "", 1); err != nil {
		t.Fatal(err)
	}
	ex, err := st.GetExercise(source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Related) != 1 || ex.Related[0].ID != target2.ID {
		t.Fatalf("relacionados inesperados: %+v", ex.Related)
	}

	// Manual con texto que coincide con la automática tiene prioridad.
	relID, err := st.AddManualExerciseRelation(source.ID, target2.ID, "expresión anterior", 1)
	if err != nil {
		t.Fatal(err)
	}
	ex, err = st.GetExercise(source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.References) != 1 || ex.References[0].Origen != "manual" || ex.References[0].DestinoID != target2.ID {
		t.Fatalf("la manual debe reemplazar a la automática: %+v", ex.References)
	}
	relations, err := st.ListExerciseRelationsAdmin(source.ID)
	if err != nil || len(relations) < 3 {
		t.Fatalf("ListExerciseRelationsAdmin: %+v %v", relations, err)
	}

	// Al desaparecer el texto, la relación manual se conserva sin enlace inline.
	updatedIn := newEx("384", `Tome la derivada para hallar una expresión.`)
	if _, err := st.UpdateExercise(source.ID, updatedIn); err != nil {
		t.Fatal(err)
	}
	ex, err = st.GetExercise(source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.References) != 0 {
		t.Fatalf("sin texto no debe haber enlace inline: %+v", ex.References)
	}
	foundRelated := false
	for _, r := range ex.Related {
		if r.ID == target2.ID {
			foundRelated = true
		}
	}
	if !foundRelated {
		t.Fatalf("la relación manual sin texto debe seguir en relacionados: %+v", ex.Related)
	}
	if err := st.DeleteManualExerciseRelation(source.ID, relID); err != nil {
		t.Fatal(err)
	}
}

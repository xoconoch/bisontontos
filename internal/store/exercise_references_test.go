package store

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseExerciseReferences(t *testing.T) {
	ident := ExerciseIdentification{NumerosEjercicio: []string{"384"}, Seccion: "6.9", Capitulo: "6", TipoEjercicio: "regular"}
	text := `Tome la derivada de la expresión anterior. Consulte el ejercicio 21(A), el problema anterior y \(\text{ejercicio 99}\).`
	refs := parseExerciseReferences(text, "Calculus Volume 1", ident)
	if len(refs) != 3 {
		t.Fatalf("referencias = %+v", refs)
	}
	if refs[0].RawText != "expresión anterior" || refs[0].Kind != "previous" || refs[0].ExpectedNumero != "383" {
		t.Fatalf("referencia anterior inesperada: %+v", refs[0])
	}
	if refs[1].RawText != "ejercicio 21(A)" || refs[1].Kind != "explicit" || refs[1].ExpectedNumero != "21(a)" {
		t.Fatalf("referencia explícita inesperada: %+v", refs[1])
	}
	if refs[2].RawText != "problema anterior" || refs[2].Kind != "previous" || refs[2].ExpectedNumero != "383" {
		t.Fatalf("referencia a problema anterior inesperada: %+v", refs[2])
	}
	runeText := []rune(text)
	if got := string(runeText[refs[0].Start:refs[0].End]); got != refs[0].RawText {
		t.Fatalf("posiciones rune incorrectas: %q != %q", got, refs[0].RawText)
	}
}

func TestParsePluralRangeAndProblemReferences(t *testing.T) {
	ident := ExerciseIdentification{NumerosEjercicio: []string{"1162"}, Seccion: "14", Capitulo: "3", TipoEjercicio: "regular"}
	text := `Usa los problemas 1148–1152, o bien los problemas 1154, 1156 y 1153. Consulta el problema 38 y los ejercicios 963 y 965; además, el problema anterior.`
	refs := parseExerciseReferences(text, "Álgebra lineal", ident)
	if len(refs) != 5 {
		t.Fatalf("referencias = %+v", refs)
	}
	want := []struct {
		raw  string
		kind string
		nums []string
	}{
		{"problemas 1148–1152", "list", []string{"1148", "1149", "1150", "1151", "1152"}},
		{"problemas 1154, 1156 y 1153", "list", []string{"1154", "1156", "1153"}},
		{"problema 38", "explicit", nil},
		{"ejercicios 963 y 965", "list", []string{"963", "965"}},
		{"problema anterior", "previous", nil},
	}
	for i, w := range want {
		if refs[i].RawText != w.raw || refs[i].Kind != w.kind {
			t.Fatalf("ref[%d] = %+v, quiero texto=%q kind=%q", i, refs[i], w.raw, w.kind)
		}
		if w.nums != nil && !reflect.DeepEqual(refs[i].ExpectedNumeros, w.nums) {
			t.Fatalf("ref[%d] números = %v, quiero %v", i, refs[i].ExpectedNumeros, w.nums)
		}
	}
	if refs[2].ExpectedNumero != "38" || refs[4].ExpectedNumero != "1161" {
		t.Fatalf("números singulares = %q, %q", refs[2].ExpectedNumero, refs[4].ExpectedNumero)
	}
	runeText := []rune(text)
	for _, r := range refs {
		if got := string(runeText[r.Start:r.End]); got != r.RawText {
			t.Fatalf("posiciones rune incorrectas: %q != %q", got, r.RawText)
		}
	}
}

func TestMultiNumberListReferences(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	in := testExerciseInput(`Usa los problemas 1148–1150 y el problema 38.`)
	in.Identification = ExerciseIdentification{NumerosEjercicio: []string{"1162"}, Seccion: "14", Capitulo: "3", TipoEjercicio: "regular"}
	in.Metadata.Title = "Álgebra lineal"
	ex, err := st.CreateExercise(in)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.GetExercise(ex.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.References) != 1 {
		t.Fatalf("referencias = %+v", got.References)
	}
	ref := got.References[0]
	if ref.Texto != "problemas 1148–1150" || ref.DestinoID != "" ||
		!reflect.DeepEqual(ref.DestinoNumerosEjercicio, []string{"1148", "1149", "1150"}) ||
		ref.DestinoTitulo != "algebra lineal" || ref.DestinoSeccion != "14" {
		t.Fatalf("referencia de lista inesperada: %+v", ref)
	}
}

func TestIdentificationReferencesAndGroupedFilters(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	newInput := func(num, katex string) ExerciseInput {
		in := testExerciseInput(katex)
		in.Identification = ExerciseIdentification{
			NumerosEjercicio: []string{num}, Seccion: "6.9", Capitulo: "6", TipoEjercicio: "regular",
		}
		in.Metadata.Title = "Calculus Volume 1"
		in.Metadata.Locator = "§6.9, ejercicio " + num
		return in
	}

	// Validación obligatoria de identificación.
	invalid := testExerciseInput("sin identificación")
	invalid.Identification = ExerciseIdentification{}
	if _, err := st.CreateExercise(invalid); err == nil {
		t.Fatal("se esperaba error por identificación vacía")
	}
	invalid.Identification = ExerciseIdentification{
		NumerosEjercicio: []string{"1"}, Seccion: "1", Capitulo: "1", TipoEjercicio: "otro",
	}
	if _, err := st.CreateExercise(invalid); err == nil {
		t.Fatal("se esperaba error por tipo_ejercicio inválido")
	}

	target, err := st.CreateExercise(newInput("383", `Pruebe que \(\sinh(x+y)=\sinh(x)\cosh(y)+\cosh(x)\sinh(y)\).`))
	if err != nil {
		t.Fatal(err)
	}
	prev, err := st.CreateExercise(newInput("384", `Tome la derivada de la expresión anterior para hallar una expresión para \(\cosh(x+y)\).`))
	if err != nil {
		t.Fatal(err)
	}
	explicit, err := st.CreateExercise(newInput("385", `Use el ejercicio 383 para responder.`))
	if err != nil {
		t.Fatal(err)
	}
	pendingSource, err := st.CreateExercise(newInput("386", `Consulte el ejercicio 400.`))
	if err != nil {
		t.Fatal(err)
	}
	if len(pendingSource.References) != 0 {
		t.Fatalf("la referencia pendiente no debe aparecer resuelta: %+v", pendingSource.References)
	}
	lateTarget, err := st.CreateExercise(newInput("400", `Ejercicio de prueba.`))
	if err != nil {
		t.Fatal(err)
	}

	gotPrev, err := st.GetExercise(prev.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotPrev.References) != 1 || gotPrev.References[0].DestinoID != target.ID ||
		gotPrev.References[0].Texto != "expresión anterior" ||
		len(gotPrev.References[0].DestinoNumerosEjercicio) != 1 || gotPrev.References[0].DestinoNumerosEjercicio[0] != "383" ||
		gotPrev.References[0].DestinoSeccion != "6.9" ||
		gotPrev.References[0].DestinoTitulo != "Calculus Volume 1" {
		t.Fatalf("referencia resuelta inesperada: %+v", gotPrev.References)
	}
	gotExplicit, err := st.GetExercise(explicit.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotExplicit.References) != 1 || gotExplicit.References[0].DestinoID != target.ID ||
		gotExplicit.References[0].Texto != "ejercicio 383" {
		t.Fatalf("referencia explícita inesperada: %+v", gotExplicit.References)
	}
	gotPending, err := st.GetExercise(pendingSource.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotPending.References) != 1 || gotPending.References[0].DestinoID != lateTarget.ID {
		t.Fatalf("la referencia pendiente debió resolverse al crear el destino: %+v", gotPending.References)
	}

	// Filtros de identificación exactos normalizados y agrupamiento.
	items, hasMore, err := st.BrowseExercises(ExerciseSearchOptions{
		Limit: 20,
		Filters: ExerciseFilters{
			Ejercicio: []string{"383"},
			Seccion:   []string{"6.9"},
			Capitulo:  []string{"6"},
			Titulo:    []string{"CALCULUS"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if hasMore {
		t.Fatal("no debía haber más resultados")
	}
	if len(items) != 3 {
		t.Fatalf("resultados agrupados = %d, quiero 3: %+v", len(items), items)
	}
	if items[0].ID != target.ID {
		t.Fatalf("la coincidencia primaria debe ir primero: %s != %s", items[0].ID, target.ID)
	}
	linked := map[string]bool{items[1].ID: true, items[2].ID: true}
	if !linked[prev.ID] || !linked[explicit.ID] {
		t.Fatalf("faltan ejercicios enlazados: %+v", items)
	}
	if linked[pendingSource.ID] || linked[lateTarget.ID] {
		t.Fatalf("no deben aparecer ejercicios de otro objetivo: %+v", items)
	}

	items, _, err = st.BrowseExercises(ExerciseSearchOptions{
		Limit:   20,
		Filters: ExerciseFilters{Ejercicio: []string{"400"}, Seccion: []string{"6.9"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != lateTarget.ID || items[1].ID != pendingSource.ID {
		t.Fatalf("agrupamiento del ejercicio 400 inesperado: %+v", items)
	}

	// Si no hay coincidencia primaria, no se muestran enlazados.
	empty, _, err := st.BrowseExercises(ExerciseSearchOptions{
		Limit: 20, Filters: ExerciseFilters{Ejercicio: []string{"99999"}},
	})
	if err != nil || len(empty) != 0 {
		t.Fatalf("sin primaria debe estar vacío: %+v %v", empty, err)
	}

	// Al quitar la referencia del origen, desaparece la arista.
	updatedPrev := newInput("384", `Tome la derivada de la expresión para \(\cosh(x+y)\).`)
	updatedPrev.ExternalID = gotPrev.ExternalID
	if _, err := st.UpdateExercise(prev.ID, updatedPrev); err != nil {
		t.Fatal(err)
	}
	gotPrev, err = st.GetExercise(prev.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotPrev.References) != 0 {
		t.Fatalf("la referencia debió eliminarse al actualizar: %+v", gotPrev.References)
	}
}

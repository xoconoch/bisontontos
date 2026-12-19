package store

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMultiNumberExerciseFiltersAndReferences(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	makeInput := func(nums []string, katex string) ExerciseInput {
		in := testExerciseInput(katex)
		in.Identification = ExerciseIdentification{
			NumerosEjercicio: nums, Seccion: "2.2", Capitulo: "2", TipoEjercicio: "regular",
		}
		in.Metadata.Title = "Calculus Volume 1"
		in.Metadata.Locator = "§2.2, ejercicios 46–49"
		return in
	}

	set, err := st.CreateExercise(makeInput([]string{"46", "47", "48", "49"}, `Ejercicio conjunto.`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(set.Identification.NumerosEjercicio, []string{"46", "47", "48", "49"}) {
		t.Fatalf("números guardados = %#v", set.Identification.NumerosEjercicio)
	}

	// Una referencia explícita a cualquier número del conjunto resuelve a la tarjeta.
	source, err := st.CreateExercise(makeInput([]string{"50"}, `Usa el ejercicio 47 y la expresión anterior para responder.`))
	if err != nil {
		t.Fatal(err)
	}
	if len(source.References) != 2 {
		t.Fatalf("referencias = %+v", source.References)
	}
	for _, ref := range source.References {
		if ref.DestinoID != set.ID {
			t.Fatalf("referencia no resuelta al conjunto: %+v", ref)
		}
		if !reflect.DeepEqual(ref.DestinoNumerosEjercicio, []string{"46", "47", "48", "49"}) {
			t.Fatalf("números destino = %#v", ref.DestinoNumerosEjercicio)
		}
	}
	if source.References[0].Texto != "ejercicio 47" {
		t.Fatalf("primera referencia = %q", source.References[0].Texto)
	}
	if source.References[1].Texto != "expresión anterior" || source.References[1].DestinoID != set.ID {
		t.Fatalf("referencia anterior desde 50 debe resolver a 49→46–49: %+v", source.References[1])
	}

	// Filtro por cualquier número del arreglo, sin duplicar tarjetas.
	for _, nums := range [][]string{{"46"}, {"47"}, {"49"}, {"46", "49"}} {
		items, _, err := st.BrowseExercises(ExerciseSearchOptions{
			Limit: 20,
			Filters: ExerciseFilters{
				Ejercicio: nums,
				Seccion:   []string{"2.2"},
				Titulo:    []string{"calculus"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, it := range items {
			if it.ID == set.ID {
				found++
			}
		}
		if found != 1 {
			t.Fatalf("filtro ejercicio=%v encontró %d veces la tarjeta: %+v", nums, found, items)
		}
	}

	// Un número fuera del conjunto no la encuentra.
	empty, _, err := st.BrowseExercises(ExerciseSearchOptions{
		Limit: 20, Filters: ExerciseFilters{Ejercicio: []string{"45"}},
	})
	if err != nil || len(empty) != 0 {
		t.Fatalf("filtro ejercicio=45 debe estar vacío: %+v %v", empty, err)
	}

	// Actualizar los números elimina los anteriores y desenlaza referencias que ya no coinciden.
	updated, err := st.UpdateExercise(set.ID, makeInput([]string{"46", "48"}, `Ejercicio conjunto actualizado.`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(updated.Identification.NumerosEjercicio, []string{"46", "48"}) {
		t.Fatalf("números actualizados = %#v", updated.Identification.NumerosEjercicio)
	}
	gotSource, err := st.GetExercise(source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotSource.References) != 0 {
		t.Fatalf("las referencias a 47 y 49 debieron quedar sin resolver: %+v", gotSource.References)
	}
}

func TestMigrateLegacyNumeroEjercicio(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	legacySchema := `
CREATE TABLE exercises (
	id TEXT PRIMARY KEY,
	external_id TEXT UNIQUE,
	typst TEXT NOT NULL,
	katex TEXT NOT NULL,
	summary TEXT NOT NULL DEFAULT '',
	pedagogical_json TEXT NOT NULL DEFAULT '{}',
	authors TEXT NOT NULL,
	title TEXT NOT NULL,
	edition TEXT NOT NULL DEFAULT '',
	publisher TEXT NOT NULL DEFAULT '',
	year INTEGER NOT NULL,
	locator TEXT NOT NULL,
	url TEXT NOT NULL DEFAULT '',
	license TEXT NOT NULL,
	license_url TEXT NOT NULL,
	original_language TEXT NOT NULL,
	attribution TEXT NOT NULL,
	numero_ejercicio TEXT NOT NULL DEFAULT '',
	seccion TEXT NOT NULL DEFAULT '',
	capitulo TEXT NOT NULL DEFAULT '',
	tipo_ejercicio TEXT NOT NULL DEFAULT '',
	figures_json TEXT NOT NULL DEFAULT '[]',
	content_hash TEXT NOT NULL,
	embedded_hash TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE exercise_meta (
	exercise_id TEXT PRIMARY KEY,
	dominio TEXT NOT NULL DEFAULT '',
	dominio_label TEXT NOT NULL DEFAULT '',
	tema TEXT NOT NULL DEFAULT '',
	tema_label TEXT NOT NULL DEFAULT '',
	subtema TEXT NOT NULL DEFAULT '',
	nivel TEXT NOT NULL DEFAULT '',
	nivel_label TEXT NOT NULL DEFAULT '',
	tipo TEXT NOT NULL DEFAULT '',
	tipo_label TEXT NOT NULL DEFAULT '',
	competencias TEXT NOT NULL DEFAULT '',
	palabras_clave TEXT NOT NULL DEFAULT '',
	sinonimos TEXT NOT NULL DEFAULT '',
	prerequisitos TEXT NOT NULL DEFAULT '',
	autores TEXT NOT NULL DEFAULT '',
	titulo TEXT NOT NULL DEFAULT '',
	editorial TEXT NOT NULL DEFAULT '',
	licencia TEXT NOT NULL DEFAULT '',
	idioma TEXT NOT NULL DEFAULT '',
	idioma_label TEXT NOT NULL DEFAULT '',
	anio INTEGER NOT NULL DEFAULT 0,
	numero_ejercicio TEXT NOT NULL DEFAULT '',
	seccion TEXT NOT NULL DEFAULT '',
	capitulo TEXT NOT NULL DEFAULT '',
	tipo_ejercicio TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_exercise_meta_numero ON exercise_meta(numero_ejercicio);
INSERT INTO exercises (
	id, external_id, typst, katex, summary, pedagogical_json,
	authors, title, edition, publisher, year, locator, url,
	license, license_url, original_language, attribution,
	numero_ejercicio, seccion, capitulo, tipo_ejercicio, figures_json,
	content_hash, embedded_hash, created_at, updated_at
) VALUES (
	'ex_legacy', 'legacy-1', 'Typst', 'KaTeX', 'Resumen', '{}',
	'Autor', 'Libro', '1', 'Editorial', 2020, '§1.1, ejercicio 21(A)', 'https://example.com',
	'CC BY 4.0', 'https://creativecommons.org/licenses/by/4.0/', 'es', 'Traducción',
	'21(A)', '1.1', '1', 'regular', '[]',
	'hash', '', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'
);
`
	if _, err := db.Exec(legacySchema); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()
	for _, table := range []string{"exercises", "exercise_meta"} {
		has, err := tableHasColumn(st.DB, table, "numero_ejercicio")
		if err != nil {
			t.Fatal(err)
		}
		if has {
			t.Fatalf("%s.%s debió eliminarse", table, "numero_ejercicio")
		}
	}
	ex, err := st.GetExercise("ex_legacy")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ex.Identification.NumerosEjercicio, []string{"21(A)"}) {
		t.Fatalf("números migrados = %#v", ex.Identification.NumerosEjercicio)
	}
	items, _, err := st.BrowseExercises(ExerciseSearchOptions{
		Limit: 10, Filters: ExerciseFilters{Ejercicio: []string{"21(a)"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "ex_legacy" {
		t.Fatalf("filtro tras migración = %+v", items)
	}
}

package store

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenEmptyDatabaseSetsSchemaVersion(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	path := filepath.Join(t.TempDir(), "test.db")

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var version int
	if err := st.DB.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Fatalf("user_version = %d, quiero %d", version, schemaVersion)
	}
	for _, table := range []string{"professors", "reviews", "exercises", "exercise_fts", "exercise_fts_trigram", "exercise_meta", "exercise_numbers"} {
		var name string
		if err := st.DB.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name); err != nil {
			t.Fatalf("falta la tabla %s: %v", table, err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st2.Close() }()
	if err := st2.DB.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Fatalf("user_version tras reabrir = %d, quiero %d", version, schemaVersion)
	}
}

func TestOpenMigratesUnversionedDatabaseAndThenSkipsRepair(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	path := filepath.Join(t.TempDir(), "test.db")

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	res, err := st.DB.Exec(`INSERT INTO professors (slug, name, normalized_name, created_at, updated_at)
		VALUES ('p', 'Profesor', 'profesor', ?, ?)`, now(), now())
	if err != nil {
		t.Fatal(err)
	}
	profID, _ := res.LastInsertId()
	res, err = st.DB.Exec(`INSERT INTO reviews (professor_id, source, would_take_again, comment, tags, created_at)
		VALUES (?, 'misprofesores', 0, 'Buen curso', '["Tomaría su clase otra vez"]', ?)`, profID, now())
	if err != nil {
		t.Fatal(err)
	}
	reviewID, _ := res.LastInsertId()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	// Simula una base existente anterior al versionado de esquema.
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`PRAGMA user_version = 0`); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	st2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var version, take int
	if err := st2.DB.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Fatalf("user_version = %d, quiero %d", version, schemaVersion)
	}
	if err := st2.DB.QueryRow(`SELECT would_take_again FROM reviews WHERE id=?`, reviewID).Scan(&take); err != nil {
		t.Fatal(err)
	}
	if take != 1 {
		t.Fatalf("la reparación de migración debió actualizar would_take_again a 1, quedó %d", take)
	}

	// Ya con la versión estampada, un arranque normal no vuelve a reparar.
	if _, err := st2.DB.Exec(`UPDATE reviews SET would_take_again=0 WHERE id=?`, reviewID); err != nil {
		t.Fatal(err)
	}
	if err := st2.Close(); err != nil {
		t.Fatal(err)
	}
	st3, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st3.Close() }()
	if err := st3.DB.QueryRow(`SELECT would_take_again FROM reviews WHERE id=?`, reviewID).Scan(&take); err != nil {
		t.Fatal(err)
	}
	if take != 0 {
		t.Fatalf("el arranque normal no debe ejecutar repairImportedTakeAgain; quedó %d", take)
	}
}

func TestOpenFromVersion1OnlyRunsRetentionIndexMigration(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	path := filepath.Join(t.TempDir(), "test.db")

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	res, err := st.DB.Exec(`INSERT INTO professors (slug, name, normalized_name, created_at, updated_at)
		VALUES ('p', 'Profesor', 'profesor', ?, ?)`, now(), now())
	if err != nil {
		t.Fatal(err)
	}
	profID, _ := res.LastInsertId()
	res, err = st.DB.Exec(`INSERT INTO reviews (professor_id, source, would_take_again, comment, tags, created_at)
		VALUES (?, 'misprofesores', 0, 'Buen curso', '["Tomaría su clase otra vez"]', ?)`, profID, now())
	if err != nil {
		t.Fatal(err)
	}
	reviewID, _ := res.LastInsertId()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	// Simula una base de v1.4.0: user_version=1 y sin los índices nuevos.
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"idx_reviews_ip_hash_old",
		"idx_aula_reports_ip_hash_old",
		"idx_requests_retention",
		"idx_reports_retention",
		"idx_aula_reports_retention",
	} {
		if _, err := raw.Exec(`DROP INDEX IF EXISTS ` + name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := raw.Exec(`PRAGMA user_version = 1`); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	st2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st2.Close() }()
	var version, take int
	if err := st2.DB.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Fatalf("user_version = %d, quiero %d", version, schemaVersion)
	}
	if err := st2.DB.QueryRow(`SELECT would_take_again FROM reviews WHERE id=?`, reviewID).Scan(&take); err != nil {
		t.Fatal(err)
	}
	if take != 0 {
		t.Fatalf("la migración v1→v2 no debe repetir reparaciones de datos; quedó %d", take)
	}
	for _, name := range []string{
		"idx_reviews_ip_hash_old",
		"idx_aula_reports_ip_hash_old",
		"idx_requests_retention",
		"idx_reports_retention",
		"idx_aula_reports_retention",
	} {
		var got string
		if err := st2.DB.QueryRow(`SELECT name FROM sqlite_master WHERE type='index' AND name=?`, name).Scan(&got); err != nil {
			t.Fatalf("falta índice %s: %v", name, err)
		}
	}

	plans := []struct {
		query string
		index string
	}{
		{`UPDATE reviews SET ip_hash='' WHERE ip_hash != '' AND created_at < '2000-01-01'`, "idx_reviews_ip_hash_old"},
		{`UPDATE aula_reports SET ip_hash='' WHERE ip_hash != '' AND created_at < '2000-01-01'`, "idx_aula_reports_ip_hash_old"},
		{`DELETE FROM requests WHERE status != 'open' AND created_at < '2000-01-01'`, "idx_requests_retention"},
		{`DELETE FROM reports WHERE status != 'open' AND created_at < '2000-01-01'`, "idx_reports_retention"},
		{`DELETE FROM aula_reports WHERE status != 'pending' AND created_at < '2000-01-01'`, "idx_aula_reports_retention"},
	}
	for _, p := range plans {
		rows, err := st2.DB.Query(`EXPLAIN QUERY PLAN ` + p.query)
		if err != nil {
			t.Fatal(err)
		}
		used := false
		for rows.Next() {
			var id, parent, notUsed int
			var detail string
			if err := rows.Scan(&id, &parent, &notUsed, &detail); err != nil {
				_ = rows.Close()
				t.Fatal(err)
			}
			if strings.Contains(detail, p.index) {
				used = true
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			t.Fatal(err)
		}
		_ = rows.Close()
		if !used {
			t.Fatalf("la consulta %q no usa el índice %s", p.query, p.index)
		}
	}
}

func TestExerciseWritesStoreNormalizedNumbers(t *testing.T) {
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	in := testExerciseInput("Ejercicio con número normalizado.")
	in.Identification.NumerosEjercicio = []string{" 21 (A) "}
	ex, err := st.CreateExercise(in)
	if err != nil {
		t.Fatal(err)
	}
	var numero, normalized string
	if err := st.DB.QueryRow(`SELECT numero, numero_normalizado FROM exercise_numbers WHERE exercise_id=?`, ex.ID).Scan(&numero, &normalized); err != nil {
		t.Fatal(err)
	}
	if numero != "21 (A)" || normalized != "21(a)" {
		t.Fatalf("número guardado = %q / %q, quiero %q / %q", numero, normalized, "21 (A)", "21(a)")
	}

	in.Identification.NumerosEjercicio = []string{" 47 ( B ) "}
	if _, err := st.UpdateExercise(ex.ID, in); err != nil {
		t.Fatal(err)
	}
	if err := st.DB.QueryRow(`SELECT numero, numero_normalizado FROM exercise_numbers WHERE exercise_id=?`, ex.ID).Scan(&numero, &normalized); err != nil {
		t.Fatal(err)
	}
	if numero != "47 ( B )" || normalized != "47(b)" {
		t.Fatalf("número actualizado = %q / %q, quiero %q / %q", numero, normalized, "47 ( B )", "47(b)")
	}
}

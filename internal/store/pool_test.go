package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func openPoolTestStore(t *testing.T) *Store {
	t.Helper()
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestReadPoolSizeFromEnv(t *testing.T) {
	t.Setenv("DB_READ_CONNS", "")
	if n, err := readPoolSize(); err != nil || n != 4 {
		t.Fatalf("default readPoolSize() = %d, %v; quiero 4, nil", n, err)
	}
	t.Setenv("DB_READ_CONNS", "2")
	if n, err := readPoolSize(); err != nil || n != 2 {
		t.Fatalf("readPoolSize() = %d, %v; quiero 2, nil", n, err)
	}
	for _, raw := range []string{"0", "17", "-1", "abc"} {
		t.Setenv("DB_READ_CONNS", raw)
		if _, err := readPoolSize(); err == nil {
			t.Fatalf("DB_READ_CONNS=%q debió ser inválido", raw)
		}
	}
}

func TestPoolsApplyPragmasToEveryConnection(t *testing.T) {
	ctx := context.Background()
	st := openPoolTestStore(t)
	defer func() { _ = st.Close() }()

	if st.readDB == nil || st.readDB == st.DB {
		t.Fatal("se esperaban pools separados para escritura y lectura")
	}
	if got := st.DB.Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("writer MaxOpenConnections = %d, quiero 1", got)
	}
	if got := st.readDB.Stats().MaxOpenConnections; got != 4 {
		t.Fatalf("reader MaxOpenConnections = %d, quiero 4", got)
	}

	checkPragmas := func(conn *sql.Conn, label string, wantQueryOnly int) {
		t.Helper()
		var busy, fk, synchronous, queryOnly int
		var journal string
		for _, q := range []struct {
			sql string
			dst any
		}{
			{`PRAGMA busy_timeout`, &busy},
			{`PRAGMA foreign_keys`, &fk},
			{`PRAGMA journal_mode`, &journal},
			{`PRAGMA synchronous`, &synchronous},
			{`PRAGMA query_only`, &queryOnly},
		} {
			if err := conn.QueryRowContext(ctx, q.sql).Scan(q.dst); err != nil {
				t.Fatalf("%s: %s: %v", label, q.sql, err)
			}
		}
		if busy != 5000 {
			t.Fatalf("%s: busy_timeout = %d, quiero 5000", label, busy)
		}
		if fk != 1 {
			t.Fatalf("%s: foreign_keys = %d, quiero 1", label, fk)
		}
		if journal != "wal" {
			t.Fatalf("%s: journal_mode = %q, quiero wal", label, journal)
		}
		if synchronous != 2 {
			t.Fatalf("%s: synchronous = %d, quiero 2 (FULL)", label, synchronous)
		}
		if queryOnly != wantQueryOnly {
			t.Fatalf("%s: query_only = %d, quiero %d", label, queryOnly, wantQueryOnly)
		}
	}

	wconn, err := st.DB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	checkPragmas(wconn, "writer", 0)
	_ = wconn.Close()

	// Adquirir todas las conexiones del pool lector fuerza a validar cada una.
	conns := make([]*sql.Conn, 4)
	for i := range conns {
		conn, err := st.readDB.Conn(ctx)
		if err != nil {
			t.Fatalf("reader conn %d: %v", i, err)
		}
		conns[i] = conn
	}
	for i, conn := range conns {
		checkPragmas(conn, "reader", 1)
		_ = conn.Close()
		_ = i
	}
	if _, err := st.readDB.Exec(`CREATE TABLE forbidden_write (x INTEGER)`); err == nil {
		t.Fatal("el pool lector debió rechazar escrituras por query_only")
	}
}

func TestReaderServesWhileWriterTransactionIsOpen(t *testing.T) {
	st := openPoolTestStore(t)
	defer func() { _ = st.Close() }()

	res, err := st.DB.Exec(`INSERT INTO professors (slug, name, normalized_name, verified, department, origin, created_at, updated_at)
		VALUES ('prof', 'Original', 'original', 0, '', 'user', ?, ?)`, now(), now())
	if err != nil {
		t.Fatal(err)
	}
	profID, _ := res.LastInsertId()

	tx, err := st.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE professors SET name='Cambiado' WHERE id=?`, profID); err != nil {
		t.Fatal(err)
	}

	type result struct {
		p   *Professor
		err error
	}
	done := make(chan result, 1)
	go func() {
		p, err := st.GetProfessorByID(profID)
		done <- result{p: p, err: err}
	}()

	var got result
	select {
	case got = <-done:
	case <-time.After(2 * time.Second):
		_ = tx.Rollback()
		t.Fatal("la lectura quedó bloqueada por la transacción del escritor; el pool lector no se está usando")
	}
	if got.err != nil {
		t.Fatal(got.err)
	}
	if got.p.Name != "Original" {
		t.Fatalf("la lectura durante la transacción devolvió %q, quiero %q", got.p.Name, "Original")
	}

	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	got.p, got.err = st.GetProfessorByID(profID)
	if got.err != nil {
		t.Fatal(got.err)
	}
	if got.p.Name != "Cambiado" {
		t.Fatalf("tras el commit la lectura devolvió %q, quiero %q", got.p.Name, "Cambiado")
	}
}

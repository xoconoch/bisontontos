package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestConsumeTOTPStepPreventsReplay(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	ok, err := st.ConsumeTOTPStep(100)
	if err != nil || !ok {
		t.Fatalf("first consume = (%v,%v), want (true,nil)", ok, err)
	}
	ok, err = st.ConsumeTOTPStep(100)
	if err != nil || ok {
		t.Fatalf("replay consume = (%v,%v), want (false,nil)", ok, err)
	}
	ok, err = st.ConsumeTOTPStep(99)
	if err != nil || ok {
		t.Fatalf("older consume = (%v,%v), want (false,nil)", ok, err)
	}
	ok, err = st.ConsumeTOTPStep(101)
	if err != nil || !ok {
		t.Fatalf("newer consume = (%v,%v), want (true,nil)", ok, err)
	}
}

func TestCleanupRetention(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	old := time.Now().UTC().AddDate(0, 0, -200).Format(time.RFC3339)
	recent := now()
	_, err = st.DB.Exec(`INSERT INTO professors (slug, name, normalized_name, created_at, updated_at) VALUES ('p','P','p',?,?)`, old, old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO reviews (professor_id, comment, created_at, ip_hash) VALUES (1,'reseña vieja',?,'hashviejo')`, old); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO reviews (professor_id, comment, created_at, ip_hash) VALUES (1,'reseña nueva',?,'hashnuevo')`, recent); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO requests (name, email, message, created_at, status) VALUES ('A','a@b.com','hola',?,'resolved')`, old); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO requests (name, email, message, created_at, status) VALUES ('B','b@b.com','hola',?,'open')`, old); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO security_events (kind, detail, created_at) VALUES ('x','viejo',?)`, old); err != nil {
		t.Fatal(err)
	}
	if err := st.CleanupRetention(180); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = st.DB.QueryRow(`SELECT COUNT(*) FROM requests WHERE status='resolved'`).Scan(&n)
	if n != 0 {
		t.Fatalf("resolved old request not deleted: %d", n)
	}
	_ = st.DB.QueryRow(`SELECT COUNT(*) FROM requests WHERE status='open'`).Scan(&n)
	if n != 1 {
		t.Fatalf("open request should be kept: %d", n)
	}
	var oldHash string
	_ = st.DB.QueryRow(`SELECT ip_hash FROM reviews WHERE comment='reseña vieja'`).Scan(&oldHash)
	if oldHash != "" {
		t.Fatalf("old ip hash not cleared: %q", oldHash)
	}
	var newHash string
	_ = st.DB.QueryRow(`SELECT ip_hash FROM reviews WHERE comment='reseña nueva'`).Scan(&newHash)
	if newHash != "hashnuevo" {
		t.Fatalf("recent ip hash altered: %q", newHash)
	}
	_ = st.DB.QueryRow(`SELECT COUNT(*) FROM security_events`).Scan(&n)
	if n != 0 {
		t.Fatalf("old security event not deleted: %d", n)
	}
}

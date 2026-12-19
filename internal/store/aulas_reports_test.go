package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func seedSemester(t *testing.T, st *Store, name, room string, day, start, end int) {
	t.Helper()
	err := st.ReplaceSemesterSchedule(name, "", []string{room}, []ClassSession{{
		Room: room, Day: day, StartMin: start, EndMin: end,
		Subject: "CALCULO", GroupName: "A", Teacher: "Ana", Modality: "PRESENCIAL",
	}}, true)
	if err != nil {
		t.Fatal(err)
	}
}

func TestAulaReportsAndOccupanciesFlow(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()
	seedSemester(t, st, "ene-jun-2027", "101", 1, 420, 480)

	// First report creates a pending row.
	dup, err := st.CreateAulaReport("ene-jun-2027", "101", 1, 540, 600, "Evento", "ip")
	if err != nil || dup {
		t.Fatalf("create report dup=%v err=%v", dup, err)
	}
	// Identical pending report is deduplicated.
	dup, err = st.CreateAulaReport("ene-jun-2027", "101", 1, 540, 600, "Otro", "ip2")
	if err != nil || !dup {
		t.Fatalf("expected duplicate, dup=%v err=%v", dup, err)
	}
	pending, err := st.ListAulaReports("pending", 50)
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending=%v err=%v", pending, err)
	}
	if pending[0].Semester != "ene-jun-2027" || pending[0].Status != "pending" {
		t.Fatalf("unexpected pending report: %+v", pending[0])
	}

	// Approving creates a manual occupancy and marks report approved.
	occ, err := st.ApproveAulaReport(pending[0].ID, "101", 1, 540, 660, "Examen")
	if err != nil {
		t.Fatal(err)
	}
	if occ.ID == 0 || occ.ReportID == nil || *occ.ReportID != pending[0].ID || occ.Note != "Examen" {
		t.Fatalf("unexpected occupancy: %+v", occ)
	}
	if _, err := st.ApproveAulaReport(pending[0].ID, "101", 1, 540, 600, ""); err == nil {
		t.Fatal("approving twice must fail")
	}
	resolved, err := st.ListAulaReports("resolved", 50)
	if err != nil || len(resolved) != 1 || resolved[0].Status != "approved" || resolved[0].EndMin != 660 {
		t.Fatalf("resolved=%v err=%v", resolved, err)
	}

	// Public data includes the manual occupancy, labeled as such.
	data, err := st.GetPublicAulas()
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Sessions) != 2 {
		t.Fatalf("expected pdf + manual sessions, got %+v", data.Sessions)
	}
	var foundManual bool
	for _, s := range data.Sessions {
		if s.Kind == "manual" {
			foundManual = true
			if s.Subject != "Ocupación reportada" || s.Note != "Examen" {
				t.Fatalf("unexpected manual session: %+v", s)
			}
		}
	}
	if !foundManual {
		t.Fatalf("manual session missing: %+v", data.Sessions)
	}

	// A new overlapping report warns about the existing manual occupancy.
	dup, err = st.CreateAulaReport("ene-jun-2027", "101", 1, 600, 720, "", "ip")
	if err != nil || dup {
		t.Fatalf("overlap report dup=%v err=%v", dup, err)
	}
	pending, _ = st.ListAulaReports("pending", 50)
	if len(pending) != 1 || !strings.Contains(pending[0].OverlapWarning, "ocupación manual") {
		t.Fatalf("expected overlap warning, got %+v", pending)
	}
	if err := st.RejectAulaReport(pending[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := st.RejectAulaReport(pending[0].ID); err == nil {
		t.Fatal("rejecting twice must fail")
	}

	// Direct occupancy update and delete.
	updated, err := st.UpdateAulaOccupancy(occ.ID, "101", 1, 600, 720, "Cambio")
	if err != nil || updated.Note != "Cambio" || updated.StartMin != 600 {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	if err := st.DeleteAulaOccupancy(occ.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteAulaOccupancy(occ.ID); err == nil {
		t.Fatal("deleting missing occupancy must fail")
	}

	// Occupancies are scoped by semester and do not leak when active changes.
	if _, err := st.CreateAulaOccupancy(AulaOccupancy{Semester: "ene-jun-2027", Room: "101", Day: 1, StartMin: 420, EndMin: 480}); err != nil {
		t.Fatal(err)
	}
	seedSemester(t, st, "ago-dic-2027", "202", 2, 540, 600)
	data, _ = st.GetPublicAulas()
	if data.Semester != "ago-dic-2027" || len(data.Sessions) != 1 || data.Sessions[0].Room != "202" {
		t.Fatalf("semester scoping failed: %+v", data)
	}
}

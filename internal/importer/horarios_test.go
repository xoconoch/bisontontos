package importer

import (
	"path/filepath"
	"testing"

	"bisontontos/internal/store"
)

func TestImportHorariosLinksUnverifiedTeacherIgnoringAccentsAndCase(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	p, err := st.CreateProfessor("JOSE ANGEL ABREGO MARTINEZ", "LMAD", "user", "", "jose-angel-abrego-martinez", false)
	if err != nil {
		t.Fatal(err)
	}
	rows := []HorarioRow{
		{Code: "430010", Subject: "CALCULO DIFERENCIAL", Modality: "PRESENCIAL", Teacher: "Abrego Martínez José Ángel", Schedule: "09:00-10:00", Freq: "L-V", Group: "101", SemNum: "1"},
		{Code: "430010", Subject: "CALCULO DIFERENCIAL", Modality: "PRESENCIAL", Teacher: "ABREGO MARTINEZ JOSE ANGEL, DR.", Schedule: "11:00-12:00", Freq: "L-V", Group: "102", SemNum: "1"},
	}
	res, err := ImportHorarios(st, rows, ImportOptions{Semester: "enero-junio-2027", Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.NewTeachers) != 0 {
		t.Fatalf("expected no new teachers, got %v", res.NewTeachers)
	}
	if len(res.LinkedTeachers) != 1 {
		t.Fatalf("expected one linked teacher, got %v", res.LinkedTeachers)
	}
	updated, err := st.GetProfessorByID(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.Verified {
		t.Fatal("expected teacher to be verified")
	}
	all, _ := st.FindAllProfessorsLight()
	if len(all) != 1 {
		t.Fatalf("expected 1 professor, got %d", len(all))
	}
}

package store

import (
	"path/filepath"
	"testing"
)

func TestMergeKeepsMultipleMisProfesoresSources(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	target, err := st.CreateProfessor("Profesor Verificado", "", "official", "100", "profesor-verificado", true)
	if err != nil {
		t.Fatal(err)
	}
	source, err := st.CreateProfessor("Profe Verificado Alias", "", "misprofesores", "200", "profe-verificado-alias", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateReview(NewReview{ProfessorID: source.ID, Source: "misprofesores", SourceID: "r1", Comment: "Una resena de prueba suficientemente larga"}); err != nil {
		t.Fatal(err)
	}
	if err := st.MergeProfessors(target.ID, source.ID); err != nil {
		t.Fatal(err)
	}
	found, err := st.ProfessorByMisProfesoresID("200")
	if err != nil {
		t.Fatal(err)
	}
	if found.ID != target.ID {
		t.Fatalf("expected source id to resolve to target %d, got %d", target.ID, found.ID)
	}
	if _, err := st.ProfessorByMisProfesoresID("100"); err != nil {
		t.Fatalf("expected original source id to keep resolving: %v", err)
	}
	reviews, err := st.ListReviews(target.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(reviews) != 1 {
		t.Fatalf("expected 1 review on target, got %d", len(reviews))
	}
	all, _ := st.FindAllProfessorsLight()
	if len(all) != 1 {
		t.Fatalf("expected source professor to be deleted, got %d professors", len(all))
	}
}

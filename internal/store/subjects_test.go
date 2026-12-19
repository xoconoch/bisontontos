package store

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMergeSubjectsPersistsAcrossImports(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	cleanName := "Introducción a la Geometría Algebráica"
	badName := "INTRODUCCIÓN A LA GEOMETRÍA ALGE"
	target, err := st.CreateSubject(cleanName, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateSubject(cleanName, nil); !errors.Is(err, ErrSubjectExists) {
		t.Fatalf("expected duplicate subject error, got %v", err)
	}

	prof, err := st.CreateProfessor("Ana Lopez", "", "official", "", "ana-lopez", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddCourse(prof.ID, Course{Subject: badName, GroupName: "A", Semester: "ene-jun-2027", Schedule: "09:00-10:00 L-V", Modality: "PRESENCIAL"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SyncOfficialSubjects(prof.ID); err != nil {
		t.Fatal(err)
	}

	subjects, err := st.ListSubjects()
	if err != nil {
		t.Fatal(err)
	}
	var source *Subject
	for i := range subjects {
		if subjects[i].Name == badName {
			source = &subjects[i]
		}
	}
	if source == nil || source.ID == target.ID {
		t.Fatalf("expected separate source subject, got %+v", subjects)
	}
	if err := st.MergeSubjects(source.ID, target.ID); err != nil {
		t.Fatal(err)
	}

	subjects, _ = st.ListSubjects()
	if len(subjects) != 1 || subjects[0].Name != cleanName {
		t.Fatalf("source subject should be removed after merge, got %+v", subjects)
	}
	if id, err := st.ResolveSubjectID(badName); err != nil || id != target.ID {
		t.Fatalf("bad name should resolve to target: id=%d err=%v", id, err)
	}
	admin, err := st.ListAdminSubjects()
	if err != nil || len(admin) != 1 {
		t.Fatalf("admin subjects=%+v err=%v", admin, err)
	}
	wantAlias := NormalizeSubject(badName)
	if !reflect.DeepEqual(admin[0].Aliases, []string{wantAlias}) {
		t.Fatalf("aliases = %v, want [%s]", admin[0].Aliases, wantAlias)
	}
	if admin[0].ProfessorCount != 1 || admin[0].CourseCount != 1 {
		t.Fatalf("unexpected counts after merge: %+v", admin[0])
	}

	// Course display resolves to the canonical target even though the raw PDF
	// string stays intact.
	seedSemester(t, st, "ene-jun-2027", "101", 1, 420, 480)
	updatedProf, err := st.GetProfessorByID(prof.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(updatedProf.Courses) != 1 || updatedProf.Courses[0].CanonicalSubject != cleanName {
		t.Fatalf("course canonical subject missing: %+v", updatedProf.Courses)
	}
	if len(updatedProf.Subjects) != 1 || updatedProf.Subjects[0].Name != cleanName || updatedProf.Subjects[0].OfficialCount != 1 {
		t.Fatalf("professor subjects not merged: %+v", updatedProf.Subjects)
	}

	// A future PDF import with the ugly name must not recreate a separate subject.
	if err := st.AddCourse(prof.ID, Course{Subject: badName, GroupName: "B", Semester: "ago-dic-2027", Schedule: "11:00-12:00 L-V", Modality: "PRESENCIAL"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SyncOfficialSubjects(prof.ID); err != nil {
		t.Fatal(err)
	}
	subjects, _ = st.ListSubjects()
	if len(subjects) != 1 || subjects[0].Name != cleanName {
		t.Fatalf("import recreated merged subject: %+v", subjects)
	}
	updatedProf, _ = st.GetProfessorByID(prof.ID)
	if len(updatedProf.Subjects) != 1 || updatedProf.Subjects[0].OfficialCount != 2 {
		t.Fatalf("expected counts to accumulate on target: %+v", updatedProf.Subjects)
	}
}

func TestProfessorCoursesFollowActiveSemester(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	prof, err := st.CreateProfessor("Ana Lopez", "", "official", "", "ana-lopez", true)
	if err != nil {
		t.Fatal(err)
	}
	seedSemester(t, st, "ene-jun-2027", "101", 1, 420, 480)
	if err := st.AddCourse(prof.ID, Course{Subject: "CALCULO", GroupName: "A", Semester: "ene-jun-2027"}); err != nil {
		t.Fatal(err)
	}
	seedSemester(t, st, "ago-dic-2027", "202", 2, 540, 600)
	if err := st.AddCourse(prof.ID, Course{Subject: "FISICA", GroupName: "B", Semester: "ago-dic-2027"}); err != nil {
		t.Fatal(err)
	}

	updated, err := st.GetProfessorByID(prof.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Courses) != 1 || updated.Courses[0].Semester != "ago-dic-2027" || updated.Courses[0].Subject != "FISICA" {
		t.Fatalf("expected only active semester courses, got %+v", updated.Courses)
	}
	if err := st.SetActiveSemester("ene-jun-2027"); err != nil {
		t.Fatal(err)
	}
	updated, err = st.GetProfessorByID(prof.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Courses) != 1 || updated.Courses[0].Semester != "ene-jun-2027" || updated.Courses[0].Subject != "CALCULO" {
		t.Fatalf("after switching active semester, got %+v", updated.Courses)
	}
}

func TestListProfessorsSubjectSearchUsesActiveSemester(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	current, err := st.CreateProfessor("Ana Actual", "", "official", "", "ana-actual", true)
	if err != nil {
		t.Fatal(err)
	}
	previous, err := st.CreateProfessor("Luis Anterior", "", "official", "", "luis-anterior", true)
	if err != nil {
		t.Fatal(err)
	}
	reviewOnly, err := st.CreateProfessor("Marta Reseña", "", "official", "", "marta-resena", true)
	if err != nil {
		t.Fatal(err)
	}

	// Semestre anterior: solo Luis impartió la materia.
	seedSemester(t, st, "ene-jun-2026", "101", 1, 420, 480)
	if err := st.AddCourse(previous.ID, Course{Subject: "Cálculo Diferencial", GroupName: "A", Semester: "ene-jun-2026"}); err != nil {
		t.Fatal(err)
	}

	// Semestre activo: solo Ana imparte la materia.
	seedSemester(t, st, "ago-dic-2026", "202", 2, 540, 600)
	if err := st.AddCourse(current.ID, Course{Subject: "CALCULO DIFERENCIAL", GroupName: "B", Semester: "ago-dic-2026"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SyncOfficialSubjects(current.ID); err != nil {
		t.Fatal(err)
	}

	// Marta solo tiene una reseña asociada a la materia, sin curso vigente.
	subjectID, err := st.ResolveSubjectID("CALCULO DIFERENCIAL")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddProfessorSubjectReview(reviewOnly.ID, subjectID); err != nil {
		t.Fatal(err)
	}

	got, total, err := st.ListProfessors(ProfessorFilter{Query: "calculo"})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(got) != 1 || got[0].ID != current.ID {
		t.Fatalf("expected only current-semester professor, total=%d got=%+v", total, got)
	}

	// Al cambiar el semestre activo, el resultado debe seguir al semestre actual.
	if err := st.SetActiveSemester("ene-jun-2026"); err != nil {
		t.Fatal(err)
	}
	got, total, err = st.ListProfessors(ProfessorFilter{Query: "calculo"})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(got) != 1 || got[0].ID != previous.ID {
		t.Fatalf("expected only newly active semester professor, total=%d got=%+v", total, got)
	}
}

func TestListProfessorsSubjectSearchMatchesCanonicalAndAlias(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	cleanName := "Introducción a la Geometría Algebráica"
	badName := "INTRODUCCIÓN A LA GEOMETRÍA ALGE"
	target, err := st.CreateSubject(cleanName, []string{badName})
	if err != nil {
		t.Fatal(err)
	}
	prof, err := st.CreateProfessor("Ana Lopez", "", "official", "", "ana-lopez", true)
	if err != nil {
		t.Fatal(err)
	}
	seedSemester(t, st, "ago-dic-2026", "202", 2, 540, 600)
	if err := st.AddCourse(prof.ID, Course{Subject: badName, GroupName: "A", Semester: "ago-dic-2026"}); err != nil {
		t.Fatal(err)
	}

	for _, query := range []string{"geometria algebraica", "GEOMETRÍA ALGE", "alge"} {
		got, total, err := st.ListProfessors(ProfessorFilter{Query: query})
		if err != nil {
			t.Fatalf("query %q: %v", query, err)
		}
		if total != 1 || len(got) != 1 || got[0].ID != prof.ID {
			t.Fatalf("query %q: expected professor for subject %d, total=%d got=%+v", query, target.ID, total, got)
		}
	}
}

func TestCreateSubjectWithAliasesBackfillsFutureImports(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	cleanName := "Cálculo Variacional y Tensorial"
	badName := "CÁLCULO VARIACIONAL Y TENSIORAL"
	target, err := st.CreateSubject(cleanName, []string{badName})
	if err != nil {
		t.Fatal(err)
	}
	prof, err := st.CreateProfessor("Luis Perez", "", "official", "", "luis-perez", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddCourse(prof.ID, Course{Subject: badName, GroupName: "A", Semester: "ene-jun-2027"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SyncOfficialSubjects(prof.ID); err != nil {
		t.Fatal(err)
	}
	subjects, _ := st.ListSubjects()
	if len(subjects) != 1 || subjects[0].ID != target.ID {
		t.Fatalf("alias subject created separately: %+v", subjects)
	}
	updatedProf, _ := st.GetProfessorByID(prof.ID)
	if len(updatedProf.Subjects) != 1 || updatedProf.Subjects[0].OfficialCount != 1 {
		t.Fatalf("professor subjects mismatch: %+v", updatedProf.Subjects)
	}
}

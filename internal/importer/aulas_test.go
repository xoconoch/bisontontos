package importer

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"bisontontos/internal/store"
)

func TestParseDays(t *testing.T) {
	cases := []struct {
		in   string
		want []int
	}{
		{"LU", []int{1}},
		{"L-V", []int{1, 2, 3, 4, 5}},
		{"LU,MA y MI", []int{1, 2, 3}},
		{"LU,JU y VI", []int{1, 4, 5}},
		{"MI, JU y VI", []int{3, 4, 5}},
		{"SA", []int{6}},
	}
	for _, tc := range cases {
		got, err := ParseDays(tc.in)
		if err != nil {
			t.Fatalf("ParseDays(%q) error: %v", tc.in, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("ParseDays(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
	if _, err := ParseDays("XX"); err == nil {
		t.Fatal("expected error for invalid frequency")
	}
}

func TestExtractScheduleFiltersRoomsAndWarns(t *testing.T) {
	rows := []HorarioRow{
		{Code: "1", Subject: "CALCULO", Modality: "PRESENCIAL", Teacher: "Ana", Schedule: "07:30-10:30", Freq: "L-V", Group: "A", Room: "101"},
		{Code: "2", Subject: "CULTURA", Modality: "EN LINEA", Teacher: "Luis", Schedule: "07:00-09:00", Freq: "LU", Group: "A", Room: "AVI40"},
		{Code: "3", Subject: "FISICA", Modality: "MIXTA", Teacher: "Eva", Schedule: "09:00-11:00", Freq: "SA", Group: "B", Room: "101, 101,"},
		{Code: "4", Subject: "QUIMICA", Modality: "MIXTA", Teacher: "Eva", Schedule: "09:00-11:00", Freq: "SA", Group: "B", Room: "206"},
		{Code: "5", Subject: "TALLER", Modality: "PRESENCIAL", Teacher: "Ana", Schedule: "09:00-10:00", Freq: "MA", Group: "C", Room: "POR ASIGNAR"},
		{Code: "6", Subject: "ROTA", Modality: "PRESENCIAL", Teacher: "Ana", Schedule: "25:00-26:00", Freq: "MA", Group: "D", Room: "102"},
	}
	ext := ExtractSchedule(rows)
	if !reflect.DeepEqual(ext.Rooms, []string{"101", "102"}) {
		t.Fatalf("rooms = %v, want [101 102]", ext.Rooms)
	}
	// 101 gets 5 sessions from L-V plus 1 from SA; AVI40 and 206 must not exist.
	if len(ext.Sessions) != 6 {
		t.Fatalf("sessions = %d, want 6: %+v", len(ext.Sessions), ext.Sessions)
	}
	for _, s := range ext.Sessions {
		if s.Room != "101" {
			t.Fatalf("unexpected room in sessions: %+v", s)
		}
	}
	joined := strings.Join(ext.Warnings, "\n")
	if !strings.Contains(joined, "sin aula física") {
		t.Fatalf("expected no-room warning, got %q", joined)
	}
	if !strings.Contains(joined, "horario inválido") {
		t.Fatalf("expected bad-schedule warning, got %q", joined)
	}
}

func TestImportHorariosSessionsAndActiveSemester(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DB.Close() }()

	empty, err := st.GetPublicAulas()
	if err != nil {
		t.Fatal(err)
	}
	if empty.Available || empty.Reason != "sin_horario" {
		t.Fatalf("fresh db should have no schedule: %+v", empty)
	}

	rows := []HorarioRow{
		{Code: "1", Subject: "CALCULO", Modality: "PRESENCIAL", Teacher: "Ana Lopez", Schedule: "07:30-10:30", Freq: "L-V", Group: "A", Room: "101"},
		{Code: "2", Subject: "CULTURA", Modality: "EN LINEA", Teacher: "Luis Perez", Schedule: "07:00-09:00", Freq: "LU", Group: "A", Room: "AVI40"},
	}
	res, err := ImportHorarios(st, rows, ImportOptions{Semester: "enero-junio-2027", Apply: true, SourceURL: "https://example.com/horarios.pdf", Activate: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Sessions != 5 || !reflect.DeepEqual(res.Rooms, []string{"101"}) || !res.Activated {
		t.Fatalf("unexpected import result: %+v", res)
	}
	data, err := st.GetPublicAulas()
	if err != nil {
		t.Fatal(err)
	}
	if !data.Available || data.Semester != "enero-junio-2027" || data.SourceURL != "https://example.com/horarios.pdf" {
		t.Fatalf("unexpected aulas data: %+v", data)
	}
	if data.StartMin != 420 || data.EndMin != 660 {
		t.Fatalf("range = %d-%d, want 420-660", data.StartMin, data.EndMin)
	}
	if !reflect.DeepEqual(data.Days, []int{1, 2, 3, 4, 5}) {
		t.Fatalf("days = %v", data.Days)
	}
	if !reflect.DeepEqual(data.Rooms, []string{"101"}) || len(data.Sessions) != 5 {
		t.Fatalf("rooms/sessions mismatch: %+v", data)
	}

	// Reimporting the same semester must replace, not duplicate, its sessions.
	rows2 := []HorarioRow{
		{Code: "1", Subject: "CALCULO", Modality: "PRESENCIAL", Teacher: "Ana Lopez", Schedule: "07:00-09:00", Freq: "MA", Group: "A", Room: "101"},
	}
	if _, err := ImportHorarios(st, rows2, ImportOptions{Semester: "enero-junio-2027", Apply: true, Activate: true}); err != nil {
		t.Fatal(err)
	}
	data, _ = st.GetPublicAulas()
	if len(data.Sessions) != 1 || len(data.Days) != 1 || data.Days[0] != 2 {
		t.Fatalf("reimport did not replace sessions: %+v", data.Sessions)
	}
	if data.SourceURL != "" {
		t.Fatalf("source URL should update on reimport, got %q", data.SourceURL)
	}

	// Importing a second semester without activating must leave the first active.
	rows3 := []HorarioRow{
		{Code: "1", Subject: "ALGEBRA", Modality: "PRESENCIAL", Teacher: "Eva Ruiz", Schedule: "10:00-12:00", Freq: "SA", Group: "B", Room: "202"},
	}
	res3, err := ImportHorarios(st, rows3, ImportOptions{Semester: "agosto-diciembre-2027", Apply: true, Activate: false})
	if err != nil {
		t.Fatal(err)
	}
	if res3.Activated {
		t.Fatal("second semester should not be active yet")
	}
	data, _ = st.GetPublicAulas()
	if data.Semester != "enero-junio-2027" {
		t.Fatalf("active semester changed unexpectedly: %q", data.Semester)
	}
	if err := st.SetActiveSemester("agosto-diciembre-2027"); err != nil {
		t.Fatal(err)
	}
	data, _ = st.GetPublicAulas()
	if data.Semester != "agosto-diciembre-2027" || !reflect.DeepEqual(data.Rooms, []string{"202"}) {
		t.Fatalf("active semester switch failed: %+v", data)
	}
	sems, err := st.ListSemesters()
	if err != nil || len(sems) != 2 {
		t.Fatalf("expected two retained semesters, got %v err=%v", sems, err)
	}
}

package dump

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"bisontontos/internal/store"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	t.Setenv("EMBEDDING_DIM", "4")
	t.Setenv("EMBEDDING_MODEL", "test")
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestConfigEnabledOnlyWithRepoAndToken(t *testing.T) {
	t.Setenv("DUMP_REPO", "")
	t.Setenv("DUMP_TOKEN", "")
	if ConfigFromEnv().Enabled() {
		t.Fatal("no debe habilitarse sin variables")
	}
	t.Setenv("DUMP_REPO", "owner/repo")
	if ConfigFromEnv().Enabled() {
		t.Fatal("no debe habilitarse sin token")
	}
	t.Setenv("DUMP_TOKEN", "secret")
	if !ConfigFromEnv().Enabled() {
		t.Fatal("debe habilitarse con repo y token")
	}
}

func TestBuildSnapshotWhitelistAndDeterminism(t *testing.T) {
	st := openTestStore(t)

	prof, err := st.CreateProfessor("Profesor Público", "Depto interno NO_DEBE_SALIR", "misprofesores", "mp-1", "profesor-publico", true)
	if err != nil {
		t.Fatal(err)
	}
	rating, diff, take := 9, 3, 1
	if _, err := st.CreateReview(store.NewReview{
		ProfessorID: prof.ID, Source: "local", Rating: &rating, Difficulty: &diff,
		WouldTakeAgain: &take, Comment: "Reseña visible pública", Status: "visible",
		RawJSON: `{"raw":"NO_DEBE_SALIR_RAW"}`, IPHash: "NO_DEBE_SALIR_IP", Alias: "Anónimo",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateReview(store.NewReview{
		ProfessorID: prof.ID, Source: "local", Comment: "Reseña oculta NO_DEBE_SALIR_OCULTA",
		Status: "hidden", RawJSON: `{"raw":"NO_DEBE_SALIR_RAW"}`, IPHash: "NO_DEBE_SALIR_IP",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO requests (professor_id, name, email, message, created_at, status)
		VALUES (?, 'Solicitante', 'NO_DEBE_SALIR_EMAIL@example.com', 'mensaje privado', ?, 'open')`, prof.ID, time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	st.LogSecurityEvent("test", "admin", "NO_DEBE_SALIR_IP", "detalle privado NO_DEBE_SALIR_EVENTO")
	if _, _, err := st.CreateAPIToken("token público NO_DEBE_SALIR_TOKEN", "ejercicios:escribir"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(st.FiguresDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO figures (id, file_name, mime, width, height, bytes, original_name, created_at)
		VALUES ('fig_1', 'fig_1.webp', 'image/webp', 10, 10, 4, 'x.png', ?)`, time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(st.FiguresDir, "fig_1.webp"), []byte("webp"), 0o644); err != nil {
		t.Fatal(err)
	}

	snap, err := BuildSnapshot(st.Reader(), st.FiguresDir)
	if err != nil {
		t.Fatal(err)
	}
	sql := string(snap.SQL)
	for _, want := range []string{
		"CREATE TABLE IF NOT EXISTS reviews",
		"Reseña visible pública",
		"CREATE TABLE IF NOT EXISTS professors",
		"Profesor Público",
		"CREATE TABLE IF NOT EXISTS figures",
		"fig_1.webp",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("el dump no contiene %q", want)
		}
	}
	for _, forbidden := range []string{
		"NO_DEBE_SALIR", "Depto interno", "admin_sessions", "api_tokens", "security_events",
		"CREATE TABLE IF NOT EXISTS requests", "raw_json", "ip_hash",
	} {
		if strings.Contains(sql, forbidden) {
			t.Fatalf("el dump contiene dato/columna excluida %q", forbidden)
		}
	}
	if got := string(snap.Figures["figuras/fig_1.webp"]); got != "webp" {
		t.Fatalf("figura inesperada: %q", got)
	}

	snap2, err := BuildSnapshot(st.Reader(), st.FiguresDir)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(snap.SQL, snap2.SQL) {
		t.Fatal("el dump SQL no es determinista")
	}
}

func TestBuildSnapshotFiltersAulaReportsByStatus(t *testing.T) {
	st := openTestStore(t)
	ts := time.Now().UTC().Format(time.RFC3339)
	if _, err := st.DB.Exec(`INSERT INTO aula_reports (semester, room, day, start_min, end_min, note, status, created_at, reviewed_at, ip_hash)
		VALUES ('2027-1', 'A1', 1, 600, 660, 'aprobado público', 'approved', ?, ?, 'NO_DEBE_SALIR_IP')`, ts, ts); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO aula_reports (semester, room, day, start_min, end_min, note, status, created_at, ip_hash)
		VALUES ('2027-1', 'A2', 1, 600, 660, 'pendiente NO_DEBE_SALIR_PENDIENTE', 'pending', ?, 'NO_DEBE_SALIR_IP')`, ts); err != nil {
		t.Fatal(err)
	}
	snap, err := BuildSnapshot(st.Reader(), st.FiguresDir)
	if err != nil {
		t.Fatal(err)
	}
	sql := string(snap.SQL)
	if !strings.Contains(sql, "aprobado público") {
		t.Fatal("falta el reporte aprobado")
	}
	if strings.Contains(sql, "NO_DEBE_SALIR") {
		t.Fatal("se filtró un reporte pendiente o un hash de IP")
	}
}

func TestScheduleHelpers(t *testing.T) {
	loc, err := time.LoadLocation(MonterreyTZ)
	if err != nil {
		t.Fatal(err)
	}
	early := time.Date(2026, 12, 19, 2, 0, 0, 0, loc)
	if got := nextScheduled(early, loc); !got.Equal(time.Date(2026, 12, 19, 3, 0, 0, 0, loc)) {
		t.Fatalf("nextScheduled temprano = %v", got)
	}
	late := time.Date(2026, 12, 19, 4, 0, 0, 0, loc)
	if got := nextScheduled(late, loc); !got.Equal(time.Date(2026, 12, 20, 3, 0, 0, 0, loc)) {
		t.Fatalf("nextScheduled tarde = %v", got)
	}
	if got := initialWait(late, time.Time{}, loc); got != 0 {
		t.Fatalf("sin dump previo el catch-up debe ser inmediato, got %v", got)
	}
	if got := initialWait(late, late.Add(-25*time.Hour), loc); got != 0 {
		t.Fatalf("con más de 24h el catch-up debe ser inmediato, got %v", got)
	}
	if got := initialWait(late, late.Add(-2*time.Hour), loc); got != 23*time.Hour {
		t.Fatalf("espera hasta las 03:00 = %v, quiero 23h", got)
	}
}

type fakeGH struct {
	mu       sync.Mutex
	head     string
	treeSHA  string
	files    map[string]string // path -> blob sha
	blobs    map[string][]byte // sha -> content
	commits  map[string]string // commit sha -> tree sha
	messages []string
	seq      int
	failRefs int
	refPOST  int
	refPATCH int
}

func newFakeGH() *fakeGH {
	return &fakeGH{
		head:    "commit-0",
		treeSHA: "tree-0",
		files:   map[string]string{},
		blobs:   map[string][]byte{},
		commits: map[string]string{},
	}
}

func (f *fakeGH) addFile(path string, content []byte) {
	sha := gitBlobSHA(content)
	f.blobs[sha] = content
	f.files[path] = sha
}

func (f *fakeGH) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != "Bearer test-token" {
		http.Error(w, `{"message":"bad token"}`, http.StatusUnauthorized)
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/repos/owner/repo")
	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/git/ref/heads/"):
		if f.failRefs > 0 {
			f.failRefs--
			http.Error(w, `{"message":"temporal"}`, http.StatusInternalServerError)
			return
		}
		if f.head == "" {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": f.head}})
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/git/commits/"):
		sha := strings.TrimPrefix(p, "/git/commits/")
		_ = json.NewEncoder(w).Encode(map[string]any{"tree": map[string]string{"sha": f.commits[sha]}})
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/git/trees/"):
		tree := []map[string]string{}
		for path, sha := range f.files {
			tree = append(tree, map[string]string{"path": path, "type": "blob", "sha": sha})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"tree": tree, "truncated": false})
	case r.Method == http.MethodPost && p == "/git/blobs":
		var in struct {
			Content  string `json:"content"`
			Encoding string `json:"encoding"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Encoding != "base64" {
			http.Error(w, `{"message":"bad blob"}`, http.StatusUnprocessableEntity)
			return
		}
		data, _ := base64.StdEncoding.DecodeString(in.Content)
		sha := gitBlobSHA(data)
		f.blobs[sha] = data
		_ = json.NewEncoder(w).Encode(map[string]string{"sha": sha})
	case r.Method == http.MethodPost && p == "/git/trees":
		var in struct {
			BaseTree string `json:"base_tree"`
			Tree     []struct {
				Path string  `json:"path"`
				SHA  *string `json:"sha"`
			} `json:"tree"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, `{"message":"bad tree"}`, http.StatusUnprocessableEntity)
			return
		}
		for _, e := range in.Tree {
			if e.SHA == nil {
				delete(f.files, e.Path)
			} else {
				f.files[e.Path] = *e.SHA
			}
		}
		f.seq++
		f.treeSHA = "tree-" + string(rune('0'+f.seq))
		_ = json.NewEncoder(w).Encode(map[string]string{"sha": f.treeSHA})
	case r.Method == http.MethodPost && p == "/git/commits":
		var in struct {
			Message string   `json:"message"`
			Tree    string   `json:"tree"`
			Parents []string `json:"parents"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, `{"message":"bad commit"}`, http.StatusUnprocessableEntity)
			return
		}
		if len(in.Parents) > 0 && in.Parents[0] != f.head {
			http.Error(w, `{"message":"parent mismatch"}`, http.StatusConflict)
			return
		}
		f.seq++
		sha := "commit-" + string(rune('0'+f.seq))
		f.commits[sha] = in.Tree
		f.messages = append(f.messages, in.Message)
		_ = json.NewEncoder(w).Encode(map[string]string{"sha": sha})
	case r.Method == http.MethodPatch && p == "/git/refs/heads/main":
		var in struct {
			SHA string `json:"sha"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.head = in.SHA
		f.refPATCH++
		_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": f.head}})
	case r.Method == http.MethodPost && p == "/git/refs":
		var in struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Ref != "refs/heads/main" {
			http.Error(w, `{"message":"bad ref"}`, http.StatusUnprocessableEntity)
			return
		}
		f.head = in.SHA
		f.refPOST++
		_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": f.head}})
	default:
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	}
}

func (f *fakeGH) content(path string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	sha, ok := f.files[path]
	if !ok {
		return ""
	}
	return string(f.blobs[sha])
}

func TestServiceUploadsAtomicSnapshotAndPrunesStaleFigures(t *testing.T) {
	st := openTestStore(t)
	if _, err := st.DB.Exec(`INSERT INTO figures (id, file_name, mime, width, height, bytes, original_name, created_at)
		VALUES ('fig_new', 'fig_new.webp', 'image/webp', 1, 1, 3, 'n.png', ?)`, time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(st.FiguresDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(st.FiguresDir, "fig_new.webp"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}

	fake := newFakeGH()
	fake.addFile("README.md", []byte("docs"))
	fake.addFile("dump.sql", []byte("-- viejo"))
	fake.addFile("figuras/fig_old.webp", []byte("old"))
	fake.commits[fake.head] = fake.treeSHA
	ts := httptest.NewServer(fake)
	defer ts.Close()

	svc := New(st, Config{Repo: "owner/repo", Token: "test-token", APIBaseURL: ts.URL, RetryBaseDelay: time.Millisecond})
	res, err := svc.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Commit == "" || res.Figures != 1 || res.Files != 2 {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	if !strings.Contains(fake.content("dump.sql"), "CREATE TABLE IF NOT EXISTS reviews") {
		t.Fatal("dump.sql no se actualizó")
	}
	if fake.content("figuras/fig_new.webp") != "new" {
		t.Fatal("no se subió la figura nueva")
	}
	if _, ok := fake.files["figuras/fig_old.webp"]; ok {
		t.Fatal("no se borró la figura obsoleta")
	}
	if fake.content("README.md") != "docs" {
		t.Fatal("no se debe tocar archivos ajenos al dump")
	}
	if len(fake.messages) != 1 || !strings.HasPrefix(fake.messages[0], "chore: dump público ") {
		t.Fatalf("mensaje de commit inesperado: %v", fake.messages)
	}
	if fake.refPATCH != 1 || fake.refPOST != 0 {
		t.Fatalf("actualización de ref inesperada: patch=%d post=%d", fake.refPATCH, fake.refPOST)
	}
	last, err := st.LastDumpSuccess()
	if err != nil || last.IsZero() {
		t.Fatalf("no se guardó la fecha del dump: %v %v", last, err)
	}
}

func TestServiceRetriesTransientErrors(t *testing.T) {
	st := openTestStore(t)
	fake := newFakeGH()
	fake.addFile("dump.sql", []byte("viejo"))
	fake.commits[fake.head] = fake.treeSHA
	fake.failRefs = 1
	ts := httptest.NewServer(fake)
	defer ts.Close()

	svc := New(st, Config{Repo: "owner/repo", Token: "test-token", APIBaseURL: ts.URL, RetryBaseDelay: time.Millisecond})
	if _, err := svc.Run(context.Background()); err != nil {
		t.Fatalf("debió reintentar y tener éxito: %v", err)
	}
	if len(fake.messages) != 1 {
		t.Fatalf("commits = %d, quiero 1", len(fake.messages))
	}
}

func TestServiceCreatesInitialCommitOnEmptyRepo(t *testing.T) {
	st := openTestStore(t)
	fake := newFakeGH()
	fake.head = ""
	fake.treeSHA = ""
	ts := httptest.NewServer(fake)
	defer ts.Close()

	svc := New(st, Config{Repo: "owner/repo", Token: "test-token", APIBaseURL: ts.URL, RetryBaseDelay: time.Millisecond})
	if _, err := svc.Run(context.Background()); err != nil {
		t.Fatalf("Run en repo vacío: %v", err)
	}
	if fake.refPOST != 1 || fake.refPATCH != 0 {
		t.Fatalf("refs inesperadas: post=%d patch=%d", fake.refPOST, fake.refPATCH)
	}
	if !strings.Contains(fake.content("dump.sql"), "BEGIN TRANSACTION") {
		t.Fatal("no se creó dump.sql")
	}
}

func TestServiceDisabled(t *testing.T) {
	st := openTestStore(t)
	svc := New(st, Config{})
	if svc.Enabled() {
		t.Fatal("servicio sin config no debe estar habilitado")
	}
	if _, err := svc.Run(context.Background()); err != ErrDisabled {
		t.Fatalf("err = %v, quiero ErrDisabled", err)
	}
}

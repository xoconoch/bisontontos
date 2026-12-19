package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
	_ "modernc.org/sqlite/vec"
)

type Store struct {
	DB         *sql.DB // pool escritor serializado (1 conexión)
	readDB     *sql.DB // pool lector concurrente en WAL
	FiguresDir string
}

type Professor struct {
	ID              int64              `json:"id"`
	Slug            string             `json:"slug"`
	Name            string             `json:"name"`
	NormalizedName  string             `json:"-"`
	Verified        bool               `json:"verified"`
	Department      string             `json:"-"`
	Origin          string             `json:"origin"`
	MisProfesoresID string             `json:"misprofesores_id,omitempty"`
	CreatedAt       string             `json:"created_at"`
	ReviewCount     int                `json:"review_count"`
	Average         *float64           `json:"average"`
	ImportedCount   int                `json:"imported_count"`
	LocalCount      int                `json:"local_count"`
	Courses         []Course           `json:"courses,omitempty"`
	Subjects        []ProfessorSubject `json:"subjects,omitempty"`
}

type Subject struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	NormalizedName string `json:"-"`
}

type ProfessorSubject struct {
	SubjectID     int64  `json:"subject_id"`
	Name          string `json:"name"`
	OfficialCount int    `json:"official_count"`
	ReviewCount   int    `json:"review_count"`
	Inferred      bool   `json:"inferred"`
}

type Course struct {
	ID               int64  `json:"id"`
	Subject          string `json:"subject"`
	CanonicalSubject string `json:"canonical_subject,omitempty"`
	GroupName        string `json:"group_name"`
	Semester         string `json:"semester"`
	Schedule         string `json:"schedule"`
	Modality         string `json:"modality"`
}

type AdminSubject struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	NormalizedName string   `json:"normalized_name"`
	ProfessorCount int      `json:"professor_count"`
	CourseCount    int      `json:"course_count"`
	Aliases        []string `json:"aliases"`
}

type Review struct {
	ID               int64    `json:"id"`
	ProfessorID      int64    `json:"professor_id"`
	ProfessorName    string   `json:"professor_name,omitempty"`
	ProfessorSlug    string   `json:"professor_slug,omitempty"`
	Source           string   `json:"source"`
	SourceID         string   `json:"source_id,omitempty"`
	SourceURL        string   `json:"source_url,omitempty"`
	Rating           *int     `json:"rating"`
	Difficulty       *int     `json:"difficulty"`
	WouldTakeAgain   *int     `json:"would_take_again"`
	Comment          string   `json:"comment"`
	Subject          string   `json:"subject"`
	CanonicalSubject string   `json:"canonical_subject,omitempty"`
	Period           string   `json:"period"`
	Tags             []string `json:"tags"`
	Alias            string   `json:"alias"`
	CreatedAt        string   `json:"created_at"`
	ImportedAt       *string  `json:"imported_at,omitempty"`
	Status           string   `json:"status"`
}

type Report struct {
	ID        int64  `json:"id"`
	ReviewID  int64  `json:"review_id"`
	Reason    string `json:"reason"`
	Details   string `json:"details"`
	CreatedAt string `json:"created_at"`
	Status    string `json:"status"`
}

type Request struct {
	ID          int64  `json:"id"`
	ProfessorID *int64 `json:"professor_id"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	Message     string `json:"message"`
	CreatedAt   string `json:"created_at"`
	Status      string `json:"status"`
}

type Semester struct {
	Name       string `json:"name"`
	SourceURL  string `json:"source_url"`
	ImportedAt string `json:"imported_at"`
	IsActive   bool   `json:"is_active"`
	Sessions   int    `json:"sessions"`
	Rooms      int    `json:"rooms"`
}

type ClassSession struct {
	Room      string `json:"room"`
	Day       int    `json:"day"`
	StartMin  int    `json:"start_min"`
	EndMin    int    `json:"end_min"`
	Subject   string `json:"subject"`
	GroupName string `json:"group_name"`
	Teacher   string `json:"teacher"`
	Modality  string `json:"modality"`
	Kind      string `json:"kind,omitempty"`
	Note      string `json:"note,omitempty"`
}

type AulaReport struct {
	ID             int64  `json:"id"`
	Semester       string `json:"semester"`
	Room           string `json:"room"`
	Day            int    `json:"day"`
	StartMin       int    `json:"start_min"`
	EndMin         int    `json:"end_min"`
	Note           string `json:"note"`
	Status         string `json:"status"`
	CreatedAt      string `json:"created_at"`
	ReviewedAt     string `json:"reviewed_at,omitempty"`
	OverlapWarning string `json:"overlap_warning,omitempty"`
}

type AulaOccupancy struct {
	ID          int64  `json:"id"`
	Semester    string `json:"semester"`
	Room        string `json:"room"`
	Day         int    `json:"day"`
	StartMin    int    `json:"start_min"`
	EndMin      int    `json:"end_min"`
	Note        string `json:"note"`
	ReportID    *int64 `json:"report_id,omitempty"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	OverlapWarn string `json:"overlap_warning,omitempty"`
}

type AulaScheduleMeta struct {
	Semester  string   `json:"semester"`
	Available bool     `json:"available"`
	Rooms     []string `json:"rooms"`
	Days      []int    `json:"days"`
	StartMin  int      `json:"start_min"`
	EndMin    int      `json:"end_min"`
}

type AulasData struct {
	Available  bool           `json:"available"`
	Reason     string         `json:"reason,omitempty"`
	Semester   string         `json:"semester,omitempty"`
	SourceURL  string         `json:"source_url,omitempty"`
	ImportedAt string         `json:"imported_at,omitempty"`
	Days       []int          `json:"days"`
	StartMin   int            `json:"start_min"`
	EndMin     int            `json:"end_min"`
	Rooms      []string       `json:"rooms"`
	Sessions   []ClassSession `json:"sessions"`
}

type PendingLink struct {
	ID              int64   `json:"id"`
	MisProfesoresID string  `json:"misprofesores_id"`
	CandidateName   string  `json:"candidate_name"`
	ProfessorID     *int64  `json:"professor_id"`
	Score           float64 `json:"score"`
	Reason          string  `json:"reason"`
	Status          string  `json:"status"`
	CreatedAt       string  `json:"created_at"`
}

// schemaVersion identifica el estado de esquema/datos ya migrado. Las
// migraciones costosas se ejecutan una sola vez; los arranques posteriores
// solo verifican la configuración del índice de embeddings.
const schemaVersion = 3

func readPoolSize() (int, error) {
	raw := strings.TrimSpace(os.Getenv("DB_READ_CONNS"))
	if raw == "" {
		return 4, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 16 {
		return 0, fmt.Errorf("DB_READ_CONNS inválida: %q (usa un entero entre 1 y 16)", raw)
	}
	return n, nil
}

func sqliteDSN(path, query string) string {
	if strings.Contains(path, "?") {
		return path + "&" + query
	}
	return path + "?" + query
}

func Open(path string) (*Store, error) {
	readConns, err := readPoolSize()
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", sqliteDSN(path,
		"_busy_timeout=5000&_foreign_keys=on&_journal_mode=WAL&_synchronous=FULL&_txlock=immediate"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	s := &Store{DB: db, FiguresDir: filepath.Join(filepath.Dir(path), "figuras")}
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		_ = db.Close()
		return nil, err
	}
	baseline := version < 1
	if baseline {
		if err := s.migrate(); err != nil {
			_ = db.Close()
			return nil, err
		}
		if err := s.migrateExercises(); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if version < 2 {
		if err := s.migrateRetentionIndexes(); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if version < 3 {
		if err := s.migrateDumpState(); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if err := s.ensureEmbeddingIndex(baseline); err != nil {
		_ = db.Close()
		return nil, err
	}
	if version < schemaVersion {
		if _, err := db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	rdb, err := sql.Open("sqlite", sqliteDSN(path,
		"_busy_timeout=5000&_foreign_keys=on&_query_only=1"))
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	rdb.SetMaxOpenConns(readConns)
	rdb.SetMaxIdleConns(readConns)
	if err := rdb.Ping(); err != nil {
		_ = rdb.Close()
		_ = db.Close()
		return nil, err
	}
	s.readDB = rdb
	return s, nil
}

func (s *Store) reader() *sql.DB {
	if s.readDB != nil {
		return s.readDB
	}
	return s.DB
}

// migrateRetentionIndexes (versión 2) hace que la limpieza de retención use
// índices parciales en lugar de recorrer tablas completas en cada ejecución.
func (s *Store) migrateRetentionIndexes() error {
	for _, stmt := range []string{
		`CREATE INDEX IF NOT EXISTS idx_reviews_ip_hash_old ON reviews(created_at) WHERE ip_hash != ''`,
		`CREATE INDEX IF NOT EXISTS idx_aula_reports_ip_hash_old ON aula_reports(created_at) WHERE ip_hash != ''`,
		`CREATE INDEX IF NOT EXISTS idx_requests_retention ON requests(created_at) WHERE status != 'open'`,
		`CREATE INDEX IF NOT EXISTS idx_reports_retention ON reports(created_at) WHERE status != 'open'`,
		`CREATE INDEX IF NOT EXISTS idx_aula_reports_retention ON aula_reports(created_at) WHERE status != 'pending'`,
	} {
		if _, err := s.DB.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// Close cierra el pool lector, hace checkpoint del WAL y cierra el escritor.
func (s *Store) Close() error {
	if s == nil || s.DB == nil {
		return nil
	}
	var readErr error
	if s.readDB != nil && s.readDB != s.DB {
		readErr = s.readDB.Close()
	}
	_, checkpointErr := s.DB.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	closeErr := s.DB.Close()
	if readErr != nil {
		return readErr
	}
	if checkpointErr != nil {
		return checkpointErr
	}
	return closeErr
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS professors (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	slug TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	normalized_name TEXT NOT NULL,
	verified INTEGER NOT NULL DEFAULT 0,
	department TEXT NOT NULL DEFAULT '',
	origin TEXT NOT NULL DEFAULT 'user',
	misprofesores_id TEXT UNIQUE,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_prof_norm ON professors(normalized_name);
CREATE INDEX IF NOT EXISTS idx_prof_verified ON professors(verified);
CREATE TABLE IF NOT EXISTS courses (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	professor_id INTEGER NOT NULL REFERENCES professors(id) ON DELETE CASCADE,
	subject TEXT NOT NULL,
	group_name TEXT NOT NULL DEFAULT '',
	semester TEXT NOT NULL,
	schedule TEXT NOT NULL DEFAULT '',
	modality TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS reviews (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	professor_id INTEGER NOT NULL REFERENCES professors(id) ON DELETE CASCADE,
	source TEXT NOT NULL DEFAULT 'local',
	source_id TEXT,
	source_url TEXT NOT NULL DEFAULT '',
	rating INTEGER,
	difficulty INTEGER,
	would_take_again INTEGER,
	comment TEXT NOT NULL,
	subject TEXT NOT NULL DEFAULT '',
	period TEXT NOT NULL DEFAULT '',
	tags TEXT NOT NULL DEFAULT '[]',
	raw_json TEXT NOT NULL DEFAULT '',
	alias TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	imported_at TEXT,
	status TEXT NOT NULL DEFAULT 'visible',
	ip_hash TEXT NOT NULL DEFAULT '',
	UNIQUE(source, source_id)
);
CREATE INDEX IF NOT EXISTS idx_reviews_prof ON reviews(professor_id, status);
CREATE INDEX IF NOT EXISTS idx_reviews_take_again_pending ON reviews(id, tags) WHERE source='misprofesores' AND would_take_again=0;
CREATE TABLE IF NOT EXISTS reports (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	review_id INTEGER NOT NULL REFERENCES reviews(id) ON DELETE CASCADE,
	reason TEXT NOT NULL,
	details TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'open'
);
CREATE TABLE IF NOT EXISTS requests (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	professor_id INTEGER,
	name TEXT NOT NULL,
	email TEXT NOT NULL,
	message TEXT NOT NULL,
	created_at TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'open'
);
CREATE TABLE IF NOT EXISTS pending_links (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	misprofesores_id TEXT NOT NULL,
	candidate_name TEXT NOT NULL,
	professor_id INTEGER,
	score REAL NOT NULL DEFAULT 0,
	reason TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'open',
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS imports (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	kind TEXT NOT NULL,
	summary TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS professor_sources (
	misprofesores_id TEXT PRIMARY KEY,
	professor_id INTEGER NOT NULL REFERENCES professors(id) ON DELETE CASCADE,
	candidate_name TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_prof_sources_prof ON professor_sources(professor_id);
CREATE TABLE IF NOT EXISTS subjects (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	normalized_name TEXT NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS subject_aliases (
	alias_normalized TEXT PRIMARY KEY,
	subject_id INTEGER NOT NULL REFERENCES subjects(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS professor_subjects (
	professor_id INTEGER NOT NULL REFERENCES professors(id) ON DELETE CASCADE,
	subject_id INTEGER NOT NULL REFERENCES subjects(id) ON DELETE CASCADE,
	official_count INTEGER NOT NULL DEFAULT 0,
	review_count INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (professor_id, subject_id)
);
CREATE INDEX IF NOT EXISTS idx_prof_subjects_prof ON professor_subjects(professor_id);
CREATE TABLE IF NOT EXISTS semesters (
	name TEXT PRIMARY KEY,
	source_url TEXT NOT NULL DEFAULT '',
	imported_at TEXT NOT NULL,
	is_active INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS class_sessions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	semester TEXT NOT NULL REFERENCES semesters(name) ON DELETE CASCADE,
	room TEXT NOT NULL,
	day INTEGER NOT NULL,
	start_min INTEGER NOT NULL,
	end_min INTEGER NOT NULL,
	subject TEXT NOT NULL,
	group_name TEXT NOT NULL DEFAULT '',
	teacher TEXT NOT NULL DEFAULT '',
	modality TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_sessions_sem_room_day ON class_sessions(semester, room, day);
CREATE TABLE IF NOT EXISTS semester_rooms (
	semester TEXT NOT NULL REFERENCES semesters(name) ON DELETE CASCADE,
	room TEXT NOT NULL,
	PRIMARY KEY (semester, room)
);
CREATE TABLE IF NOT EXISTS aula_reports (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	semester TEXT NOT NULL,
	room TEXT NOT NULL,
	day INTEGER NOT NULL,
	start_min INTEGER NOT NULL,
	end_min INTEGER NOT NULL,
	note TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'pending',
	created_at TEXT NOT NULL,
	reviewed_at TEXT,
	ip_hash TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_aula_reports_status ON aula_reports(status, semester, created_at);
CREATE TABLE IF NOT EXISTS aula_occupancies (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	semester TEXT NOT NULL,
	room TEXT NOT NULL,
	day INTEGER NOT NULL,
	start_min INTEGER NOT NULL,
	end_min INTEGER NOT NULL,
	note TEXT NOT NULL DEFAULT '',
	report_id INTEGER,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_aula_occ_sem ON aula_occupancies(semester, day, room);
CREATE TABLE IF NOT EXISTS admin_sessions (
	token_hash TEXT PRIMARY KEY,
	password_tag TEXT NOT NULL,
	created_at TEXT NOT NULL,
	expires_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_admin_sessions_expires ON admin_sessions(expires_at);
CREATE TABLE IF NOT EXISTS admin_totp_state (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	last_step INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS security_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	kind TEXT NOT NULL,
	actor TEXT NOT NULL DEFAULT '',
	ip_hash TEXT NOT NULL DEFAULT '',
	detail TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_security_events_created ON security_events(created_at);
CREATE TABLE IF NOT EXISTS api_tokens (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	token_hash TEXT NOT NULL UNIQUE,
	scopes TEXT NOT NULL,
	created_at TEXT NOT NULL,
	last_used_at TEXT,
	revoked_at TEXT
);
`
	_, err := s.DB.Exec(schema)
	if err != nil {
		return err
	}
	if _, err = s.DB.Exec(`INSERT OR IGNORE INTO professor_sources (misprofesores_id, professor_id, candidate_name, created_at)
		SELECT misprofesores_id, id, name, created_at FROM professors WHERE misprofesores_id IS NOT NULL AND misprofesores_id != ''`); err != nil {
		return err
	}
	return s.repairImportedTakeAgain()
}

// repairImportedTakeAgain corrige reseñas importadas antiguas que quedaron con
// would_take_again=0 porque el scraper leía el bloque comentado de
// MisProfesores. Ahora se deriva de la etiqueta "Tomaría su clase otra vez" y,
// si no hay señal, se deja como desconocido (NULL).
func (s *Store) repairImportedTakeAgain() error {
	rows, err := s.DB.Query(`SELECT id, tags FROM reviews WHERE source='misprofesores' AND would_take_again=0`)
	if err != nil {
		return err
	}
	type fix struct {
		id   int64
		take *int
	}
	var fixes []fix
	for rows.Next() {
		var id int64
		var tagsJSON string
		if err := rows.Scan(&id, &tagsJSON); err != nil {
			_ = rows.Close()
			return err
		}
		var tags []string
		_ = json.Unmarshal([]byte(tagsJSON), &tags)
		var take *int
		for _, tag := range tags {
			t := strings.ToLower(tag)
			t = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u").Replace(t)
			if strings.Contains(t, "tomar") && strings.Contains(t, "otra vez") {
				if strings.Contains(t, "no ") {
					v := 0
					take = &v
				} else {
					v := 1
					take = &v
				}
				break
			}
		}
		fixes = append(fixes, fix{id: id, take: take})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if len(fixes) == 0 {
		return nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmtSet, err := tx.Prepare(`UPDATE reviews SET would_take_again=1 WHERE id=?`)
	if err != nil {
		return err
	}
	defer func() { _ = stmtSet.Close() }()
	stmtClear, err := tx.Prepare(`UPDATE reviews SET would_take_again=NULL WHERE id=?`)
	if err != nil {
		return err
	}
	defer func() { _ = stmtClear.Close() }()
	for _, f := range fixes {
		if f.take == nil {
			if _, err := stmtClear.Exec(f.id); err != nil {
				return err
			}
		} else if *f.take == 1 {
			if _, err := stmtSet.Exec(f.id); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func (s *Store) LogImport(kind, summary string) {
	_, _ = s.DB.Exec(`INSERT INTO imports (kind, summary, created_at) VALUES (?,?,?)`, kind, summary, now())
}

func (s *Store) RecentImports(limit int) ([]map[string]any, error) {
	rows, err := s.reader().Query(`SELECT id, kind, summary, created_at FROM imports ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []map[string]any
	for rows.Next() {
		var id int64
		var kind, summary, created string
		if err := rows.Scan(&id, &kind, &summary, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "kind": kind, "summary": summary, "created_at": created})
	}
	return out, nil
}

func nullInt(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	i := int(v.Int64)
	return &i
}

func scanProfessor(row interface{ Scan(...any) error }) (Professor, error) {
	var p Professor
	var verified int
	var mpID sql.NullString
	err := row.Scan(&p.ID, &p.Slug, &p.Name, &p.NormalizedName, &verified, &p.Department, &p.Origin, &mpID, &p.CreatedAt)
	if err != nil {
		return p, err
	}
	p.Verified = verified == 1
	if mpID.Valid {
		p.MisProfesoresID = mpID.String
	}
	return p, nil
}

const profSelect = `SELECT p.id, p.slug, p.name, p.normalized_name, p.verified, p.department, p.origin, p.misprofesores_id, p.created_at,
 COALESCE(SUM(CASE WHEN r.status='visible' THEN 1 ELSE 0 END),0) as review_count,
 AVG(CASE WHEN r.status='visible' AND r.rating IS NOT NULL THEN r.rating END) as average,
 COALESCE(SUM(CASE WHEN r.status='visible' AND r.source='misprofesores' THEN 1 ELSE 0 END),0) as imported_count,
 COALESCE(SUM(CASE WHEN r.status='visible' AND r.source='local' THEN 1 ELSE 0 END),0) as local_count
 FROM professors p LEFT JOIN reviews r ON r.professor_id = p.id`

func scanProfessorWithStats(row interface{ Scan(...any) error }) (Professor, error) {
	var p Professor
	var verified int
	var mpID sql.NullString
	var avg sql.NullFloat64
	err := row.Scan(&p.ID, &p.Slug, &p.Name, &p.NormalizedName, &verified, &p.Department, &p.Origin, &mpID, &p.CreatedAt, &p.ReviewCount, &avg, &p.ImportedCount, &p.LocalCount)
	if err != nil {
		return p, err
	}
	p.Verified = verified == 1
	if mpID.Valid {
		p.MisProfesoresID = mpID.String
	}
	if avg.Valid {
		v := avg.Float64
		p.Average = &v
	}
	return p, nil
}

type ProfessorFilter struct {
	Query      string
	Verified   string
	Department string
	Sort       string
	Limit      int
	Offset     int
}

var accentPairs = [][2]string{
	{"á", "a"}, {"à", "a"}, {"ä", "a"}, {"â", "a"}, {"ã", "a"}, {"å", "a"},
	{"é", "e"}, {"è", "e"}, {"ë", "e"}, {"ê", "e"},
	{"í", "i"}, {"ì", "i"}, {"ï", "i"}, {"î", "i"},
	{"ó", "o"}, {"ò", "o"}, {"ö", "o"}, {"ô", "o"}, {"õ", "o"},
	{"ú", "u"}, {"ù", "u"}, {"ü", "u"}, {"û", "u"},
	{"ñ", "n"}, {"ç", "c"},
	{"Á", "a"}, {"À", "a"}, {"Ä", "a"}, {"Â", "a"}, {"Ã", "a"}, {"Å", "a"},
	{"É", "e"}, {"È", "e"}, {"Ë", "e"}, {"Ê", "e"},
	{"Í", "i"}, {"Ì", "i"}, {"Ï", "i"}, {"Î", "i"},
	{"Ó", "o"}, {"Ò", "o"}, {"Ö", "o"}, {"Ô", "o"}, {"Õ", "o"},
	{"Ú", "u"}, {"Ù", "u"}, {"Ü", "u"}, {"Û", "u"},
	{"Ñ", "n"}, {"Ç", "c"},
}

// foldSQL returns a SQL expression that lowercases and strips diacritics,
// so LIKE comparisons are case- and accent-insensitive.
func foldSQL(expr string) string {
	for _, p := range accentPairs {
		expr = "REPLACE(" + expr + ",'" + p[0] + "','" + p[1] + "')"
	}
	return "LOWER(" + expr + ")"
}

// activeSubjectProfessorIDs devuelve los IDs de profesores que imparten en el
// semestre activo alguna materia cuya nombre canónico, alias o texto oficial
// coincide con la búsqueda.
func (s *Store) activeSubjectProfessorIDs(query string) ([]int64, error) {
	q := stripAccents(strings.ToLower(query))
	sem, err := s.ActiveSemester()
	if err != nil {
		return nil, err
	}
	if sem == nil {
		return nil, nil
	}

	subjectNames := map[int64]string{}
	subjectByName := map[string]int64{}
	rows, err := s.reader().Query(`SELECT id, name, normalized_name FROM subjects`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var name, norm string
		if err := rows.Scan(&id, &name, &norm); err != nil {
			_ = rows.Close()
			return nil, err
		}
		subjectNames[id] = name
		subjectByName[norm] = id
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	subjectByAlias := map[string]int64{}
	aliasesBySubject := map[int64][]string{}
	rows, err = s.reader().Query(`SELECT alias_normalized, subject_id FROM subject_aliases`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var alias string
		var id int64
		if err := rows.Scan(&alias, &id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		subjectByAlias[alias] = id
		aliasesBySubject[id] = append(aliasesBySubject[id], alias)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	courseMatches := map[string]bool{}
	matched := map[int64]bool{}
	rows, err = s.reader().Query(`SELECT DISTINCT professor_id, subject FROM courses WHERE semester=?`, sem.Name)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var professorID int64
		var raw string
		if err := rows.Scan(&professorID, &raw); err != nil {
			_ = rows.Close()
			return nil, err
		}
		match, seen := courseMatches[raw]
		if !seen {
			match = strings.Contains(stripAccents(strings.ToLower(raw)), q)
			if !match {
				norm := NormalizeSubject(raw)
				sid, ok := subjectByName[norm]
				if !ok {
					sid, ok = subjectByAlias[norm]
				}
				if ok {
					match = strings.Contains(stripAccents(strings.ToLower(subjectNames[sid])), q)
					if !match {
						for _, alias := range aliasesBySubject[sid] {
							if strings.Contains(stripAccents(strings.ToLower(alias)), q) {
								match = true
								break
							}
						}
					}
				}
			}
			courseMatches[raw] = match
		}
		if match {
			matched[professorID] = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	ids := make([]int64, 0, len(matched))
	for id := range matched {
		ids = append(ids, id)
	}
	return ids, nil
}

func (s *Store) ListProfessors(f ProfessorFilter) ([]Professor, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if f.Query != "" {
		like := "%" + stripAccents(strings.ToLower(f.Query)) + "%"
		conditions := []string{foldSQL("p.name") + ` LIKE ?`}
		args = append(args, like)
		subjectProfessorIDs, err := s.activeSubjectProfessorIDs(f.Query)
		if err != nil {
			return nil, 0, err
		}
		if len(subjectProfessorIDs) > 0 {
			placeholders := make([]string, len(subjectProfessorIDs))
			for i, id := range subjectProfessorIDs {
				placeholders[i] = "?"
				args = append(args, id)
			}
			conditions = append(conditions, "p.id IN ("+strings.Join(placeholders, ",")+")")
		}
		where = append(where, `(`+strings.Join(conditions, " OR ")+`)`)
	}
	switch f.Verified {
	case "verified":
		where = append(where, "p.verified=1")
	case "unverified":
		where = append(where, "p.verified=0")
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.reader().QueryRow(`SELECT COUNT(*) FROM professors p WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := "review_count DESC, p.name COLLATE NOCASE ASC"
	switch f.Sort {
	case "name":
		order = "p.name COLLATE NOCASE ASC"
	case "rating":
		order = "average DESC NULLS LAST, review_count DESC"
	case "recent":
		order = "p.created_at DESC"
	}
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 30
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	q := profSelect + ` WHERE ` + whereSQL + ` GROUP BY p.id ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	args = append(args, f.Limit, f.Offset)
	rows, err := s.reader().Query(q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	var out []Professor
	for rows.Next() {
		p, err := scanProfessorWithStats(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for i := range out {
		_ = s.attachSubjects(&out[i])
	}
	return out, total, nil
}

func (s *Store) GetProfessorBySlug(slug string) (*Professor, error) {
	q := profSelect + ` WHERE p.slug=? GROUP BY p.id`
	p, err := scanProfessorWithStats(s.reader().QueryRow(q, slug))
	if err != nil {
		return nil, err
	}
	if err := s.attachCourses(&p); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) GetProfessorByID(id int64) (*Professor, error) {
	q := profSelect + ` WHERE p.id=? GROUP BY p.id`
	p, err := scanProfessorWithStats(s.reader().QueryRow(q, id))
	if err != nil {
		return nil, err
	}
	if err := s.attachCourses(&p); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) attachCourses(p *Professor) error {
	sem, err := s.ActiveSemester()
	if err != nil {
		return err
	}
	if sem == nil {
		return s.attachSubjects(p)
	}
	rows, err := s.reader().Query(`SELECT id, subject, group_name, semester, schedule, modality FROM courses WHERE professor_id=? AND semester=? ORDER BY subject`, p.ID, sem.Name)
	if err != nil {
		return err
	}
	for rows.Next() {
		var c Course
		if err := rows.Scan(&c.ID, &c.Subject, &c.GroupName, &c.Semester, &c.Schedule, &c.Modality); err != nil {
			_ = rows.Close()
			return err
		}
		p.Courses = append(p.Courses, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for i := range p.Courses {
		if sid, err := s.ResolveSubjectID(p.Courses[i].Subject); err == nil {
			_ = s.reader().QueryRow(`SELECT name FROM subjects WHERE id=?`, sid).Scan(&p.Courses[i].CanonicalSubject)
		}
	}
	return s.attachSubjects(p)
}

func (s *Store) attachSubjects(p *Professor) error {
	rows, err := s.reader().Query(`SELECT s.id, s.name, ps.official_count, ps.review_count
		FROM professor_subjects ps JOIN subjects s ON s.id=ps.subject_id
		WHERE ps.professor_id=? ORDER BY (ps.official_count>0) DESC, ps.review_count DESC, s.name COLLATE NOCASE`, p.ID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var ps ProfessorSubject
		if err := rows.Scan(&ps.SubjectID, &ps.Name, &ps.OfficialCount, &ps.ReviewCount); err != nil {
			return err
		}
		ps.Inferred = ps.OfficialCount == 0 && ps.ReviewCount > 0
		p.Subjects = append(p.Subjects, ps)
	}
	return rows.Err()
}

func (s *Store) ProfessorByNormalized(norm string) ([]Professor, error) {
	rows, err := s.reader().Query(profSelect+` WHERE p.normalized_name=? GROUP BY p.id`, norm)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Professor
	for rows.Next() {
		p, err := scanProfessorWithStats(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) ProfessorByMisProfesoresID(id string) (*Professor, error) {
	if id == "" {
		return nil, sql.ErrNoRows
	}
	var pid int64
	err := s.reader().QueryRow(`SELECT professor_id FROM professor_sources WHERE misprofesores_id=?`, id).Scan(&pid)
	if err == nil {
		return s.GetProfessorByID(pid)
	}
	q := profSelect + ` WHERE p.misprofesores_id=? GROUP BY p.id`
	p, err := scanProfessorWithStats(s.reader().QueryRow(q, id))
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) FindAllProfessorsLight() ([]Professor, error) {
	rows, err := s.reader().Query(`SELECT id, slug, name, normalized_name, verified, department, origin, misprofesores_id, created_at FROM professors`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Professor
	for rows.Next() {
		p, err := scanProfessor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) CreateProfessor(name, department, origin, misID, slug string, verified bool) (*Professor, error) {
	t := now()
	v := 0
	if verified {
		v = 1
	}
	var mp any
	if misID != "" {
		mp = misID
	}
	res, err := s.DB.Exec(`INSERT INTO professors (slug, name, normalized_name, verified, department, origin, misprofesores_id, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		slug, name, NormalizeName(name), v, department, origin, mp, t, t)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if misID != "" {
		_, _ = s.DB.Exec(`INSERT OR REPLACE INTO professor_sources (misprofesores_id, professor_id, candidate_name, created_at) VALUES (?,?,?,?)`, misID, id, name, t)
	}
	return s.GetProfessorByID(id)
}

func (s *Store) UpdateProfessor(id int64, name, department, slug string, verified bool) error {
	v := 0
	if verified {
		v = 1
	}
	norm := NormalizeName(name)
	_, err := s.DB.Exec(`UPDATE professors SET name=?, normalized_name=?, department=?, slug=?, verified=?, updated_at=? WHERE id=?`, name, norm, department, slug, v, now(), id)
	return err
}

func (s *Store) SetProfessorSlug(id int64, slug string) error {
	_, err := s.DB.Exec(`UPDATE professors SET slug=?, updated_at=? WHERE id=?`, slug, now(), id)
	return err
}

func (s *Store) DeleteProfessor(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM professors WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) MergeProfessors(targetID, sourceID int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var sourceMis sql.NullString
	if err := tx.QueryRow(`SELECT misprofesores_id FROM professors WHERE id=?`, sourceID).Scan(&sourceMis); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE reviews SET professor_id=? WHERE professor_id=?`, targetID, sourceID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE courses SET professor_id=? WHERE professor_id=?`, targetID, sourceID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE professor_sources SET professor_id=? WHERE professor_id=?`, targetID, sourceID); err != nil {
		return err
	}
	if sourceMis.Valid && sourceMis.String != "" {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO professor_sources (misprofesores_id, professor_id, created_at) VALUES (?,?,?)`, sourceMis.String, targetID, now()); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM professors WHERE id=?`, sourceID); err != nil {
		return err
	}
	if sourceMis.Valid && sourceMis.String != "" {
		if _, err := tx.Exec(`UPDATE professors SET misprofesores_id=COALESCE(misprofesores_id, ?), updated_at=? WHERE id=?`, sourceMis.String, now(), targetID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) AddCourse(professorID int64, c Course) error {
	_, err := s.DB.Exec(`INSERT INTO courses (professor_id, subject, group_name, semester, schedule, modality) VALUES (?,?,?,?,?,?)`,
		professorID, c.Subject, c.GroupName, c.Semester, c.Schedule, c.Modality)
	return err
}

func (s *Store) ReplaceCoursesForSemester(professorID int64, semester string, courses []Course) error {
	if _, err := s.DB.Exec(`DELETE FROM courses WHERE professor_id=? AND semester=?`, professorID, semester); err != nil {
		return err
	}
	for _, c := range courses {
		if err := s.AddCourse(professorID, c); err != nil {
			return err
		}
	}
	return s.SyncOfficialSubjects(professorID)
}

func (s *Store) ListReviews(professorID int64, includeHidden bool) ([]Review, error) {
	q := `SELECT id, professor_id, source, COALESCE(source_id,''), source_url, rating, difficulty, would_take_again, comment, subject, period, tags, alias, created_at, imported_at, status FROM reviews WHERE professor_id=?`
	if !includeHidden {
		q += ` AND status='visible'`
	}
	q += ` ORDER BY created_at DESC, id DESC`
	rows, err := s.reader().Query(q, professorID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	reviews, err := scanReviews(rows)
	if err != nil {
		return nil, err
	}
	s.attachCanonicalSubjects(reviews)
	return reviews, nil
}

// attachCanonicalSubjects resolves each review's raw subject against the
// canonical catalog (normalized name or alias). Unknown or placeholder values
// (e.g. "---") resolve to an empty CanonicalSubject.
func (s *Store) attachCanonicalSubjects(reviews []Review) {
	cache := map[string]string{}
	for i := range reviews {
		raw := strings.TrimSpace(reviews[i].Subject)
		if raw == "" {
			continue
		}
		name, ok := cache[raw]
		if !ok {
			if id, err := s.ResolveSubjectID(raw); err == nil {
				_ = s.reader().QueryRow(`SELECT name FROM subjects WHERE id=?`, id).Scan(&name)
			}
			cache[raw] = name
		}
		reviews[i].CanonicalSubject = name
	}
}

func scanReviews(rows *sql.Rows) ([]Review, error) {
	var out []Review
	for rows.Next() {
		var r Review
		var rating, diff, take sql.NullInt64
		var imported sql.NullString
		var tags string
		if err := rows.Scan(&r.ID, &r.ProfessorID, &r.Source, &r.SourceID, &r.SourceURL, &rating, &diff, &take, &r.Comment, &r.Subject, &r.Period, &tags, &r.Alias, &r.CreatedAt, &imported, &r.Status); err != nil {
			return nil, err
		}
		r.Rating = nullInt(rating)
		r.Difficulty = nullInt(diff)
		r.WouldTakeAgain = nullInt(take)
		if imported.Valid {
			v := imported.String
			r.ImportedAt = &v
		}
		r.Tags = []string{}
		_ = json.Unmarshal([]byte(tags), &r.Tags)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ListAllReviews(status string, limit int) ([]Review, error) {
	q := `SELECT r.id, r.professor_id, r.source, COALESCE(r.source_id,''), r.source_url, r.rating, r.difficulty, r.would_take_again, r.comment, r.subject, r.period, r.tags, r.alias, r.created_at, r.imported_at, r.status, p.name, p.slug FROM reviews r JOIN professors p ON p.id=r.professor_id`
	args := []any{}
	if status != "" {
		q += ` WHERE r.status=?`
		args = append(args, status)
	}
	q += ` ORDER BY r.id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.reader().Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Review
	for rows.Next() {
		var r Review
		var rating, diff, take sql.NullInt64
		var imported sql.NullString
		var tags string
		if err := rows.Scan(&r.ID, &r.ProfessorID, &r.Source, &r.SourceID, &r.SourceURL, &rating, &diff, &take, &r.Comment, &r.Subject, &r.Period, &tags, &r.Alias, &r.CreatedAt, &imported, &r.Status, &r.ProfessorName, &r.ProfessorSlug); err != nil {
			return nil, err
		}
		r.Rating = nullInt(rating)
		r.Difficulty = nullInt(diff)
		r.WouldTakeAgain = nullInt(take)
		if imported.Valid {
			v := imported.String
			r.ImportedAt = &v
		}
		r.Tags = []string{}
		_ = json.Unmarshal([]byte(tags), &r.Tags)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) RecentReviews(limit int) ([]Review, error) {
	q := `SELECT r.id, r.professor_id, r.source, COALESCE(r.source_id,''), r.source_url, r.rating, r.difficulty, r.would_take_again, r.comment, r.subject, r.period, r.tags, r.alias, r.created_at, r.imported_at, r.status, p.name, p.slug FROM reviews r JOIN professors p ON p.id=r.professor_id WHERE r.status='visible' AND r.source='local' ORDER BY r.id DESC LIMIT ?`
	rows, err := s.reader().Query(q, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Review
	for rows.Next() {
		var r Review
		var rating, diff, take sql.NullInt64
		var imported sql.NullString
		var tags string
		if err := rows.Scan(&r.ID, &r.ProfessorID, &r.Source, &r.SourceID, &r.SourceURL, &rating, &diff, &take, &r.Comment, &r.Subject, &r.Period, &tags, &r.Alias, &r.CreatedAt, &imported, &r.Status, &r.ProfessorName, &r.ProfessorSlug); err != nil {
			return nil, err
		}
		r.Rating = nullInt(rating)
		r.Difficulty = nullInt(diff)
		r.WouldTakeAgain = nullInt(take)
		if imported.Valid {
			v := imported.String
			r.ImportedAt = &v
		}
		r.Tags = []string{}
		_ = json.Unmarshal([]byte(tags), &r.Tags)
		out = append(out, r)
	}
	return out, rows.Err()
}

type NewReview struct {
	ProfessorID    int64
	Source         string
	SourceID       string
	SourceURL      string
	Rating         *int
	Difficulty     *int
	WouldTakeAgain *int
	Comment        string
	Subject        string
	Period         string
	Tags           []string
	RawJSON        string
	Alias          string
	CreatedAt      string
	ImportedAt     *string
	Status         string
	IPHash         string
}

func (s *Store) CreateReview(n NewReview) (int64, error) {
	if n.CreatedAt == "" {
		n.CreatedAt = now()
	}
	if n.Status == "" {
		n.Status = "visible"
	}
	if n.Tags == nil {
		n.Tags = []string{}
	}
	tags, _ := json.Marshal(n.Tags)
	var rating, diff, take, imported, sourceID any
	if n.Rating != nil {
		rating = *n.Rating
	}
	if n.Difficulty != nil {
		diff = *n.Difficulty
	}
	if n.WouldTakeAgain != nil {
		take = *n.WouldTakeAgain
	}
	if n.ImportedAt != nil {
		imported = *n.ImportedAt
	}
	if n.SourceID != "" {
		sourceID = n.SourceID
	}
	res, err := s.DB.Exec(`INSERT INTO reviews (professor_id, source, source_id, source_url, rating, difficulty, would_take_again, comment, subject, period, tags, raw_json, alias, created_at, imported_at, status, ip_hash) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		n.ProfessorID, n.Source, sourceID, n.SourceURL, rating, diff, take, n.Comment, n.Subject, n.Period, string(tags), n.RawJSON, n.Alias, n.CreatedAt, imported, n.Status, n.IPHash)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if strings.TrimSpace(n.Subject) != "" {
		if sid, err := s.ResolveSubjectID(n.Subject); err == nil {
			_ = s.AddProfessorSubjectReview(n.ProfessorID, sid)
		}
	}
	return id, nil
}

func (s *Store) ReviewExists(source, sourceID string) bool {
	if sourceID == "" {
		return false
	}
	var n int
	_ = s.reader().QueryRow(`SELECT COUNT(*) FROM reviews WHERE source=? AND source_id=?`, source, sourceID).Scan(&n)
	return n > 0
}

func (s *Store) DeleteReview(id int64) error {
	var professorID int64
	var subject string
	err := s.DB.QueryRow(`SELECT professor_id, subject FROM reviews WHERE id=?`, id).Scan(&professorID, &subject)
	if errors.Is(err, sql.ErrNoRows) {
		return sql.ErrNoRows
	}
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(`DELETE FROM reviews WHERE id=?`, id); err != nil {
		return err
	}
	if strings.TrimSpace(subject) != "" {
		if sid, err := s.ResolveSubjectID(subject); err == nil {
			_, _ = s.DB.Exec(`UPDATE professor_subjects SET review_count=MAX(review_count-1,0) WHERE professor_id=? AND subject_id=?`, professorID, sid)
			_, _ = s.DB.Exec(`DELETE FROM professor_subjects WHERE professor_id=? AND subject_id=? AND official_count=0 AND review_count=0`, professorID, sid)
		}
	}
	return nil
}

func (s *Store) SetReviewStatus(id int64, status string) error {
	res, err := s.DB.Exec(`UPDATE reviews SET status=? WHERE id=?`, status, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) CreateReport(reviewID int64, reason, details string) (int64, error) {
	res, err := s.DB.Exec(`INSERT INTO reports (review_id, reason, details, created_at) VALUES (?,?,?,?)`, reviewID, reason, details, now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ListReports(status string) ([]Report, error) {
	q := `SELECT id, review_id, reason, details, created_at, status FROM reports`
	args := []any{}
	if status != "" {
		q += ` WHERE status=?`
		args = append(args, status)
	}
	q += ` ORDER BY id DESC`
	rows, err := s.reader().Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Report
	for rows.Next() {
		var r Report
		if err := rows.Scan(&r.ID, &r.ReviewID, &r.Reason, &r.Details, &r.CreatedAt, &r.Status); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ResolveReport(id int64, status string) error {
	res, err := s.DB.Exec(`UPDATE reports SET status=? WHERE id=?`, status, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) CreateRequest(professorID *int64, name, email, message string) (int64, error) {
	res, err := s.DB.Exec(`INSERT INTO requests (professor_id, name, email, message, created_at) VALUES (?,?,?,?,?)`, professorID, name, email, message, now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ListRequests() ([]Request, error) {
	rows, err := s.reader().Query(`SELECT id, professor_id, name, email, message, created_at, status FROM requests ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Request
	for rows.Next() {
		var r Request
		var pid sql.NullInt64
		if err := rows.Scan(&r.ID, &pid, &r.Name, &r.Email, &r.Message, &r.CreatedAt, &r.Status); err != nil {
			return nil, err
		}
		if pid.Valid {
			v := pid.Int64
			r.ProfessorID = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ResolveRequest(id int64, status string) error {
	res, err := s.DB.Exec(`UPDATE requests SET status=? WHERE id=?`, status, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) AddPendingLink(misID, name string, professorID *int64, score float64, reason string) error {
	_, err := s.DB.Exec(`INSERT INTO pending_links (misprofesores_id, candidate_name, professor_id, score, reason, created_at) VALUES (?,?,?,?,?,?)`, misID, name, professorID, score, reason, now())
	return err
}

func (s *Store) ListPendingLinks() ([]PendingLink, error) {
	rows, err := s.reader().Query(`SELECT id, misprofesores_id, candidate_name, professor_id, score, reason, status, created_at FROM pending_links WHERE status='open' ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []PendingLink
	for rows.Next() {
		var p PendingLink
		var pid sql.NullInt64
		if err := rows.Scan(&p.ID, &p.MisProfesoresID, &p.CandidateName, &pid, &p.Score, &p.Reason, &p.Status, &p.CreatedAt); err != nil {
			return nil, err
		}
		if pid.Valid {
			v := pid.Int64
			p.ProfessorID = &v
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) ResolvePendingLink(id int64, professorID int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var misID string
	var placeholderID sql.NullInt64
	if err := tx.QueryRow(`SELECT misprofesores_id, professor_id FROM pending_links WHERE id=?`, id).Scan(&misID, &placeholderID); err != nil {
		return err
	}
	var misArg any
	if misID != "" {
		misArg = misID
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO professor_sources (misprofesores_id, professor_id, created_at) SELECT ?, ?, ? WHERE ? != ''`, misID, professorID, now(), misID); err != nil {
		return err
	}
	if placeholderID.Valid && placeholderID.Int64 != professorID {
		srcID := placeholderID.Int64
		if _, err := tx.Exec(`UPDATE reviews SET professor_id=? WHERE professor_id=?`, professorID, srcID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE courses SET professor_id=? WHERE professor_id=?`, professorID, srcID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE professor_sources SET professor_id=? WHERE professor_id=?`, professorID, srcID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM professors WHERE id=?`, srcID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE professors SET misprofesores_id=COALESCE(misprofesores_id, ?) WHERE id=?`, misArg, professorID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE pending_links SET status='resolved', professor_id=? WHERE id=?`, professorID, id); err != nil {
		return err
	}
	if misID != "" {
		if _, err := tx.Exec(`UPDATE pending_links SET status='resolved' WHERE misprofesores_id=? AND status='open'`, misID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DismissPendingLink(id int64) error {
	res, err := s.DB.Exec(`UPDATE pending_links SET status='dismissed' WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) DeletePendingForMisID(misID string) error {
	_, err := s.DB.Exec(`UPDATE pending_links SET status='resolved' WHERE misprofesores_id=?`, misID)
	return err
}

func (s *Store) Stats() (map[string]any, error) {
	var profs, verified, reviews, imported, pending, reports int
	_ = s.reader().QueryRow(`SELECT COUNT(*) FROM professors`).Scan(&profs)
	_ = s.reader().QueryRow(`SELECT COUNT(*) FROM professors WHERE verified=1`).Scan(&verified)
	_ = s.reader().QueryRow(`SELECT COUNT(*) FROM reviews WHERE status='visible'`).Scan(&reviews)
	_ = s.reader().QueryRow(`SELECT COUNT(*) FROM reviews WHERE source='misprofesores' AND status='visible'`).Scan(&imported)
	_ = s.reader().QueryRow(`SELECT COUNT(*) FROM pending_links WHERE status='open'`).Scan(&pending)
	_ = s.reader().QueryRow(`SELECT COUNT(*) FROM reports WHERE status='open'`).Scan(&reports)
	return map[string]any{"professors": profs, "verified": verified, "reviews": reviews, "imported_reviews": imported, "pending_links": pending, "open_reports": reports}, nil
}

var ErrNotFound = errors.New("not found")
var ErrDuplicate = errors.New("duplicate")

func IsUniqueErr(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "unique")
}

func (s *Store) ListDepartments() ([]string, error) {
	rows, err := s.reader().Query(`SELECT DISTINCT department FROM professors WHERE department != '' ORDER BY department COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) CountCourses() (int, error) {
	var n int
	err := s.reader().QueryRow(`SELECT COUNT(*) FROM courses`).Scan(&n)
	return n, err
}

func (s *Store) ListSubjects() ([]Subject, error) {
	rows, err := s.reader().Query(`SELECT id, name, normalized_name FROM subjects ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Subject
	for rows.Next() {
		var sub Subject
		if err := rows.Scan(&sub.ID, &sub.Name, &sub.NormalizedName); err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

func (s *Store) ResolveSubjectID(name string) (int64, error) {
	norm := NormalizeSubject(name)
	if norm == "" {
		return 0, sql.ErrNoRows
	}
	var id int64
	if err := s.reader().QueryRow(`SELECT id FROM subjects WHERE normalized_name=?`, norm).Scan(&id); err == nil {
		return id, nil
	}
	if err := s.reader().QueryRow(`SELECT subject_id FROM subject_aliases WHERE alias_normalized=?`, norm).Scan(&id); err == nil {
		return id, nil
	}
	return 0, sql.ErrNoRows
}

func (s *Store) AddProfessorSubjectReview(professorID, subjectID int64) error {
	_, err := s.DB.Exec(`INSERT INTO professor_subjects (professor_id, subject_id, official_count, review_count) VALUES (?,?,0,1)
		ON CONFLICT(professor_id, subject_id) DO UPDATE SET review_count=review_count+1`, professorID, subjectID)
	return err
}

func (s *Store) SyncOfficialSubjects(professorID int64) error {
	rows, err := s.DB.Query(`SELECT subject FROM courses WHERE professor_id=?`, professorID)
	if err != nil {
		return err
	}
	var raws []string
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			_ = rows.Close()
			return err
		}
		raws = append(raws, raw)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	counts := map[int64]int{}
	for _, raw := range raws {
		sid, err := s.ResolveSubjectID(raw)
		if errors.Is(err, sql.ErrNoRows) {
			norm := NormalizeSubject(raw)
			if norm != "" {
				if _, ierr := s.DB.Exec(`INSERT OR IGNORE INTO subjects (name, normalized_name) VALUES (?,?)`, raw, norm); ierr == nil {
					_ = s.DB.QueryRow(`SELECT id FROM subjects WHERE normalized_name=?`, norm).Scan(&sid)
				}
			}
		}
		if sid > 0 {
			counts[sid]++
		}
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE professor_subjects SET official_count=0 WHERE professor_id=?`, professorID); err != nil {
		return err
	}
	for sid, cnt := range counts {
		if _, err := tx.Exec(`INSERT INTO professor_subjects (professor_id, subject_id, official_count, review_count) VALUES (?,?,?,0)
			ON CONFLICT(professor_id, subject_id) DO UPDATE SET official_count=excluded.official_count`, professorID, sid, cnt); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM professor_subjects WHERE professor_id=? AND official_count=0 AND review_count=0`, professorID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DebugCount(table string) (int, error) {
	if table != "professors" && table != "reviews" && table != "courses" && table != "pending_links" {
		return 0, fmt.Errorf("bad table")
	}
	var n int
	err := s.reader().QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n)
	return n, err
}

func (s *Store) MarkProfessorVerified(id int64, department string) error {
	if department == "" {
		_, err := s.DB.Exec(`UPDATE professors SET verified=1, updated_at=? WHERE id=?`, now(), id)
		return err
	}
	_, err := s.DB.Exec(`UPDATE professors SET verified=1, department=CASE WHEN department='' THEN ? ELSE department END, updated_at=? WHERE id=?`, department, now(), id)
	return err
}

func (s *Store) SetMisProfesoresID(id int64, misID string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`INSERT INTO professor_sources (misprofesores_id, professor_id, candidate_name, created_at)
		SELECT ?, ?, name, ? FROM professors WHERE id=?
		ON CONFLICT(misprofesores_id) DO UPDATE SET professor_id=excluded.professor_id`, misID, id, now(), id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE professors SET misprofesores_id=COALESCE(misprofesores_id, ?), updated_at=? WHERE id=?`, misID, now(), id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UpdateDepartmentIfEmpty(id int64, department string) error {
	if department == "" {
		return nil
	}
	_, err := s.DB.Exec(`UPDATE professors SET department=?, updated_at=? WHERE id=? AND department=''`, department, now(), id)
	return err
}

// RecentImportsByKinds devuelve registros de la bitácora filtrados por tipo.
func (s *Store) RecentImportsByKinds(kinds []string, limit int) ([]map[string]any, error) {
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	if len(kinds) == 0 {
		return s.RecentImports(limit)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(kinds)), ",")
	args := make([]any, 0, len(kinds)+1)
	for _, k := range kinds {
		args = append(args, k)
	}
	args = append(args, limit)
	rows, err := s.reader().Query(`SELECT id, kind, summary, created_at FROM imports WHERE kind IN (`+placeholders+`) ORDER BY id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var kind, summary, created string
		if err := rows.Scan(&id, &kind, &summary, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "kind": kind, "summary": summary, "created_at": created})
	}
	return out, rows.Err()
}

func (s *Store) GetReviewByID(id int64) (*Review, error) {
	row := s.reader().QueryRow(`SELECT r.id, r.professor_id, r.source, COALESCE(r.source_id,''), COALESCE(r.source_url,''), r.rating, r.difficulty, r.would_take_again, r.comment, r.subject, r.period, r.tags, r.alias, r.created_at, r.imported_at, r.status, p.name, p.slug
		FROM reviews r JOIN professors p ON p.id=r.professor_id WHERE r.id=?`, id)
	var r Review
	var rating, diff, take sql.NullInt64
	var imported sql.NullString
	var tags string
	if err := row.Scan(&r.ID, &r.ProfessorID, &r.Source, &r.SourceID, &r.SourceURL, &rating, &diff, &take, &r.Comment, &r.Subject, &r.Period, &tags, &r.Alias, &r.CreatedAt, &imported, &r.Status, &r.ProfessorName, &r.ProfessorSlug); err != nil {
		return nil, err
	}
	r.Rating = nullInt(rating)
	r.Difficulty = nullInt(diff)
	r.WouldTakeAgain = nullInt(take)
	if imported.Valid {
		v := imported.String
		r.ImportedAt = &v
	}
	r.Tags = []string{}
	_ = json.Unmarshal([]byte(tags), &r.Tags)
	return &r, nil
}

func (s *Store) GetReport(id int64) (*Report, error) {
	var r Report
	err := s.reader().QueryRow(`SELECT id, review_id, reason, details, created_at, status FROM reports WHERE id=?`, id).
		Scan(&r.ID, &r.ReviewID, &r.Reason, &r.Details, &r.CreatedAt, &r.Status)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) GetRequest(id int64) (*Request, error) {
	var r Request
	var pid sql.NullInt64
	err := s.reader().QueryRow(`SELECT id, professor_id, name, email, message, created_at, status FROM requests WHERE id=?`, id).
		Scan(&r.ID, &pid, &r.Name, &r.Email, &r.Message, &r.CreatedAt, &r.Status)
	if err != nil {
		return nil, err
	}
	if pid.Valid {
		v := pid.Int64
		r.ProfessorID = &v
	}
	return &r, nil
}

func (s *Store) GetPendingLink(id int64) (*PendingLink, error) {
	var p PendingLink
	var pid sql.NullInt64
	err := s.reader().QueryRow(`SELECT id, misprofesores_id, candidate_name, professor_id, score, reason, status, created_at FROM pending_links WHERE id=?`, id).
		Scan(&p.ID, &p.MisProfesoresID, &p.CandidateName, &pid, &p.Score, &p.Reason, &p.Status, &p.CreatedAt)
	if err != nil {
		return nil, err
	}
	if pid.Valid {
		v := pid.Int64
		p.ProfessorID = &v
	}
	return &p, nil
}

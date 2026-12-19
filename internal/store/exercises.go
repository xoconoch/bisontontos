package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var ErrExerciseNotFound = errors.New("ejercicio no encontrado")
var ErrExternalIDConflict = errors.New("id_externo ya pertenece a otro ejercicio")

type ExerciseMetadata struct {
	Authors          string `json:"authors"`
	Title            string `json:"title"`
	Edition          string `json:"edition,omitempty"`
	Publisher        string `json:"publisher,omitempty"`
	Year             int    `json:"year"`
	Locator          string `json:"locator"`
	URL              string `json:"url,omitempty"`
	License          string `json:"license"`
	LicenseURL       string `json:"license_url"`
	OriginalLanguage string `json:"original_language"`
	Attribution      string `json:"attribution"`
}

type Exercise struct {
	ID             string                 `json:"id"`
	ExternalID     string                 `json:"external_id,omitempty"`
	Typst          string                 `json:"typst"`
	Katex          string                 `json:"katex"`
	Summary        string                 `json:"summary"`
	Pedagogical    json.RawMessage        `json:"pedagogical"`
	Identification ExerciseIdentification `json:"identification"`
	Metadata       ExerciseMetadata       `json:"metadata"`
	References     []ExerciseReference    `json:"references,omitempty"`
	Related        []RelatedExercise      `json:"related,omitempty"`
	Figures        []ExerciseFigure       `json:"figures,omitempty"`
	ContentHash    string                 `json:"-"`
	EmbeddedHash   string                 `json:"-"`
	Embedded       bool                   `json:"embedded"`
	CreatedAt      string                 `json:"created_at"`
	UpdatedAt      string                 `json:"updated_at"`
}

type ExerciseInput struct {
	ExternalID     string                 `json:"external_id"`
	Typst          string                 `json:"typst"`
	Katex          string                 `json:"katex"`
	Summary        string                 `json:"summary"`
	Pedagogical    json.RawMessage        `json:"pedagogical"`
	Identification ExerciseIdentification `json:"identification"`
	Figures        []ExerciseFigure       `json:"figures"`
	Metadata       ExerciseMetadata       `json:"metadata"`
}

type ExerciseFigure struct {
	ID       string `json:"id"`
	FigureID string `json:"figura_id,omitempty"`
	URL      string `json:"url,omitempty"`
	Alt      string `json:"alt"`
	Caption  string `json:"leyenda,omitempty"`
}

type RelatedExercise struct {
	ID               string   `json:"id"`
	ExternalID       string   `json:"id_externo,omitempty"`
	Title            string   `json:"titulo"`
	NumerosEjercicio []string `json:"numeros_ejercicio"`
	Seccion          string   `json:"seccion"`
	Capitulo         string   `json:"capitulo"`
	TipoEjercicio    string   `json:"tipo_ejercicio"`
}

type PendingEmbedding struct {
	ExerciseID  string `json:"id"`
	ContentHash string `json:"content_hash"`
	Text        string `json:"text"`
}

type ExerciseSearchOptions struct {
	Query      []float32
	QueryText  string // texto original para el ranking léxico (FTS5 + RRF)
	Mode       string
	Limit      int
	Offset     int
	SeedID     string // para similares: excluye este ejercicio
	Order      string // similitud (por defecto), canonico o aleatorio
	RandomSeed string // semilla para mantener estable la paginación aleatoria
	Filters    ExerciseFilters
}

type ExerciseResult struct {
	Exercise
	Distance   float64 `json:"distance"`
	Similarity float64 `json:"similarity"`
}

const (
	minCountForCentering = 8
	hubnessRefCount      = 64
	minVectorNorm        = 1e-4
	hubnessAlpha         = 0.15
)

func embeddingConfig() (int, string, error) {
	dim := 768
	if raw := strings.TrimSpace(os.Getenv("EMBEDDING_DIM")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 || n > 8192 {
			return 0, "", fmt.Errorf("EMBEDDING_DIM inválida: %q", raw)
		}
		dim = n
	}
	model := strings.TrimSpace(os.Getenv("EMBEDDING_MODEL"))
	if model == "" {
		model = "intfloat/multilingual-e5-base"
	}
	return dim, model, nil
}

func (s *Store) migrateExercises() error {
	schema := `
CREATE TABLE IF NOT EXISTS exercises (
	id TEXT PRIMARY KEY,
	external_id TEXT UNIQUE,
	typst TEXT NOT NULL,
	katex TEXT NOT NULL,
	summary TEXT NOT NULL DEFAULT '',
	pedagogical_json TEXT NOT NULL DEFAULT '{}',
	authors TEXT NOT NULL,
	title TEXT NOT NULL,
	edition TEXT NOT NULL DEFAULT '',
	publisher TEXT NOT NULL DEFAULT '',
	year INTEGER NOT NULL,
	locator TEXT NOT NULL,
	url TEXT NOT NULL DEFAULT '',
	license TEXT NOT NULL,
	license_url TEXT NOT NULL,
	original_language TEXT NOT NULL,
	attribution TEXT NOT NULL,
	seccion TEXT NOT NULL DEFAULT '',
	capitulo TEXT NOT NULL DEFAULT '',
	tipo_ejercicio TEXT NOT NULL DEFAULT '',
	figures_json TEXT NOT NULL DEFAULT '[]',
	content_hash TEXT NOT NULL,
	embedded_hash TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_exercises_external ON exercises(external_id);
CREATE TABLE IF NOT EXISTS embedding_settings (
	id INTEGER PRIMARY KEY CHECK(id=1),
	model TEXT NOT NULL,
	dim INTEGER NOT NULL,
	text_version INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS embedding_stats (
	id INTEGER PRIMARY KEY CHECK(id=1),
	count INTEGER NOT NULL DEFAULT 0,
	sum BLOB NOT NULL
);
CREATE VIRTUAL TABLE IF NOT EXISTS exercise_fts USING fts5(
	text,
	tokenize='unicode61 remove_diacritics 2'
);
CREATE VIRTUAL TABLE IF NOT EXISTS exercise_fts_trigram USING fts5(
	text,
	tokenize='trigram'
);
CREATE TABLE IF NOT EXISTS exercise_meta (
	exercise_id TEXT PRIMARY KEY,
	dominio TEXT NOT NULL DEFAULT '',
	dominio_label TEXT NOT NULL DEFAULT '',
	tema TEXT NOT NULL DEFAULT '',
	tema_label TEXT NOT NULL DEFAULT '',
	subtema TEXT NOT NULL DEFAULT '',
	nivel TEXT NOT NULL DEFAULT '',
	nivel_label TEXT NOT NULL DEFAULT '',
	tipo TEXT NOT NULL DEFAULT '',
	tipo_label TEXT NOT NULL DEFAULT '',
	competencias TEXT NOT NULL DEFAULT '',
	palabras_clave TEXT NOT NULL DEFAULT '',
	sinonimos TEXT NOT NULL DEFAULT '',
	prerequisitos TEXT NOT NULL DEFAULT '',
	etiquetas TEXT NOT NULL DEFAULT '',
	autores TEXT NOT NULL DEFAULT '',
	titulo TEXT NOT NULL DEFAULT '',
	editorial TEXT NOT NULL DEFAULT '',
	licencia TEXT NOT NULL DEFAULT '',
	idioma TEXT NOT NULL DEFAULT '',
	idioma_label TEXT NOT NULL DEFAULT '',
	anio INTEGER NOT NULL DEFAULT 0,
	seccion TEXT NOT NULL DEFAULT '',
	capitulo TEXT NOT NULL DEFAULT '',
	tipo_ejercicio TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS exercise_numbers (
	exercise_id TEXT NOT NULL REFERENCES exercises(id) ON DELETE CASCADE,
	numero TEXT NOT NULL,
	numero_normalizado TEXT NOT NULL,
	orden INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (exercise_id, numero_normalizado)
);
CREATE INDEX IF NOT EXISTS idx_exercise_numbers_numero ON exercise_numbers(numero_normalizado);
CREATE TABLE IF NOT EXISTS figures (
	id TEXT PRIMARY KEY,
	file_name TEXT NOT NULL,
	mime TEXT NOT NULL,
	width INTEGER NOT NULL,
	height INTEGER NOT NULL,
	bytes INTEGER NOT NULL,
	original_name TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS exercise_references (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	source_id TEXT NOT NULL REFERENCES exercises(id) ON DELETE CASCADE,
	target_id TEXT REFERENCES exercises(id) ON DELETE SET NULL,
	raw_text TEXT NOT NULL,
	start_pos INTEGER NOT NULL DEFAULT 0,
	end_pos INTEGER NOT NULL DEFAULT 0,
	kind TEXT NOT NULL,
	expected_titulo TEXT NOT NULL DEFAULT '',
	expected_seccion TEXT NOT NULL DEFAULT '',
	expected_numero TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_exercise_meta_dominio ON exercise_meta(dominio);
CREATE INDEX IF NOT EXISTS idx_exercise_meta_tema ON exercise_meta(tema);
CREATE INDEX IF NOT EXISTS idx_exercise_meta_nivel ON exercise_meta(nivel);
CREATE INDEX IF NOT EXISTS idx_exercise_meta_tipo ON exercise_meta(tipo);
CREATE INDEX IF NOT EXISTS idx_exercise_meta_idioma ON exercise_meta(idioma);
`
	if _, err := s.DB.Exec(schema); err != nil {
		return err
	}
	if err := s.ensureExerciseColumns(); err != nil {
		return err
	}
	if err := s.ensureEmbeddingSettingsColumns(); err != nil {
		return err
	}
	if err := s.migrateExerciseNumbers(); err != nil {
		return err
	}
	if err := s.ensureExerciseReferenceIndexes(); err != nil {
		return err
	}
	if err := s.syncExerciseFTS(); err != nil {
		return err
	}
	return s.syncExerciseQueryIndexes()
}

// ensureEmbeddingIndex verifica en cada arranque solo la configuración del
// índice vectorial. La reconstrucción completa de FTS/trigram/meta ocurre una
// sola vez en migrateExercises, no aquí.
func (s *Store) ensureEmbeddingIndex(ensureVector bool) error {
	dim, model, err := embeddingConfig()
	if err != nil {
		return err
	}
	var storedModel string
	var storedDim, storedVersion int
	err = s.DB.QueryRow(`SELECT model, dim, text_version FROM embedding_settings WHERE id=1`).Scan(&storedModel, &storedDim, &storedVersion)
	needReset := false
	if errors.Is(err, sql.ErrNoRows) {
		needReset = true
	} else if err != nil {
		return err
	} else if storedModel != model || storedDim != dim || storedVersion != exerciseEmbeddingVersion {
		// Cambió el modelo, la dimensión o la versión del texto embebido:
		// se invalidan todos los vectores.
		needReset = true
	}

	if needReset {
		if err := s.resetEmbeddingIndex(dim, model, exerciseEmbeddingVersion); err != nil {
			return err
		}
		if err := s.ensureVectorTable(dim); err != nil {
			return err
		}
	} else if ensureVector {
		if err := s.ensureVectorTable(dim); err != nil {
			return err
		}
	}

	// Asegura la fila de estadísticas.
	var cnt int
	if err := s.DB.QueryRow(`SELECT count(*) FROM embedding_stats WHERE id=1`).Scan(&cnt); err != nil {
		return err
	}
	if cnt == 0 {
		if err := s.writeStats(0, make([]float64, dim)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ensureVectorTable(dim int) error {
	_, err := s.DB.Exec(`CREATE VIRTUAL TABLE IF NOT EXISTS exercise_vectors USING vec0(embedding float[` + strconv.Itoa(dim) + `])`)
	return err
}

func (s *Store) ensureEmbeddingSettingsColumns() error {
	rows, err := s.DB.Query(`PRAGMA table_info(embedding_settings)`)
	if err != nil {
		return err
	}
	hasVersion := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return err
		}
		if name == "text_version" {
			hasVersion = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if hasVersion {
		return nil
	}
	_, err = s.DB.Exec(`ALTER TABLE embedding_settings ADD COLUMN text_version INTEGER NOT NULL DEFAULT 0`)
	return err
}

func (s *Store) resetEmbeddingIndex(dim int, model string, textVersion int) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DROP TABLE IF EXISTS exercise_vectors`); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO embedding_settings (id, model, dim, text_version) VALUES (1, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET model=excluded.model, dim=excluded.dim, text_version=excluded.text_version`,
		model, dim, textVersion); err != nil {
		return err
	}
	type hashUpdate struct{ id, hash string }
	rows, err := tx.Query(`SELECT id, katex, summary, pedagogical_json FROM exercises`)
	if err != nil {
		return err
	}
	var updates []hashUpdate
	for rows.Next() {
		var id, katex, summary, pedJSON string
		if err := rows.Scan(&id, &katex, &summary, &pedJSON); err != nil {
			_ = rows.Close()
			return err
		}
		updates = append(updates, hashUpdate{id: id, hash: contentHashOf(ExerciseSearchText(katex, summary, pedJSON))})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for _, u := range updates {
		if _, err := tx.Exec(`UPDATE exercises SET content_hash=?, embedded_hash='' WHERE id=?`, u.hash, u.id); err != nil {
			return err
		}
	}
	sum := make([]byte, dim*8)
	if _, err := tx.Exec(`INSERT INTO embedding_stats (id, count, sum) VALUES (1, 0, ?)
		ON CONFLICT(id) DO UPDATE SET count=0, sum=excluded.sum`, sum); err != nil {
		return err
	}
	return tx.Commit()
}

// EmbeddingModel devuelve el modelo y dimensión activos.
func (s *Store) EmbeddingModel() (string, int, error) {
	var model string
	var dim int
	err := s.reader().QueryRow(`SELECT model, dim FROM embedding_settings WHERE id=1`).Scan(&model, &dim)
	return model, dim, err
}

// EmbeddingText deriva una representación textual plana y determinista del
// enunciado en KaTeX para el modelo de embeddings.
func EmbeddingText(katex string) string {
	text := katex
	// Quita delimitadores matemáticos de KaTeX.
	text = strings.NewReplacer(`\[`, " ", `\]`, " ", `\(`, " ", `\)`, " ", `$$`, " ", `$`, " ").Replace(text)

	// Construcciones comunes de LaTeX a texto legible.
	replacements := []struct{ re, repl string }{
		{`\\frac\s*\{([^{}]*)\}\s*\{([^{}]*)\}`, ` $1 / $2 `},
		{`\\dfrac\s*\{([^{}]*)\}\s*\{([^{}]*)\}`, ` $1 / $2 `},
		{`\\sqrt\s*\[([^\]]*)\]\s*\{([^{}]*)\}`, ` raíz $1 de $2 `},
		{`\\sqrt\s*\{([^{}]*)\}`, ` raíz de $1 `},
		{`\\(?:text|mathrm|mathbf|mathit|textbf|textit|operatorname)\s*\{([^{}]*)\}`, ` $1 `},
		{`\\begin\s*\{[^{}]*\}`, ` `},
		{`\\end\s*\{[^{}]*\}`, ` `},
		{`\\\\`, ` `},
		{`\\[,;:!]`, ` `},
	}
	for _, r := range replacements {
		re := regexp.MustCompile(r.re)
		for re.MatchString(text) {
			next := re.ReplaceAllString(text, r.repl)
			if next == text {
				break
			}
			text = next
		}
	}
	// Símbolos y letras griegas frecuentes.
	words := map[string]string{
		`\alpha`: "alfa", `\beta`: "beta", `\gamma`: "gamma", `\delta`: "delta",
		`\theta`: "theta", `\lambda`: "lambda", `\mu`: "mu", `\pi`: "pi",
		`\sigma`: "sigma", `\omega`: "omega", `\infty`: "infinito",
		`\leq`: "<=", `\geq`: ">=", `\neq`: "!=", `\approx`: "aproximadamente",
		`\times`: " por ", `\cdot`: " por ", `\div`: " entre ", `\pm`: " más menos ",
		`\to`: " tiende a ", `\rightarrow`: " tiende a ", `\Rightarrow`: " implica ",
		`\in`: " pertenece a ", `\sum`: " suma ", `\int`: " integral ",
		`\lim`: " límite ", `\sin`: " sen ", `\cos`: " cos ", `\tan`: " tan ",
		`\log`: " log ", `\ln`: " ln ", `\left`: " ", `\right`: " ",
		`\quad`: " ", `\qquad`: " ",
	}
	cmdRe := regexp.MustCompile(`\\[A-Za-z]+`)
	text = cmdRe.ReplaceAllStringFunc(text, func(cmd string) string {
		if word, ok := words[cmd]; ok {
			return word
		}
		return " "
	})
	// Llaves restantes.
	text = strings.NewReplacer(`{`, " ", `}`, " ", `^`, " elevado a ", `_`, " sub ", `&`, " ", `~`, " ").Replace(text)
	// Operadores y signos que no aportan al embedding.
	text = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) || strings.ContainsRune("áéíóúüñÁÉÍÓÚÜÑ.,;:¿?¡!+-=()/%<>", r) {
			return r
		}
		return ' '
	}, text)
	text = strings.Join(strings.Fields(text), " ")
	return text
}

// exerciseEmbeddingVersion identifica el formato del texto embebido.
// v2 añade tema, subtema, palabras_clave y sinonimos de pedagogico.
const exerciseEmbeddingVersion = 2

func pedagogicalRawText(v any) string {
	switch t := v.(type) {
	case string:
		return strings.Join(strings.Fields(strings.TrimSpace(t)), " ")
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok {
				if n := strings.Join(strings.Fields(strings.TrimSpace(s)), " "); n != "" {
					parts = append(parts, n)
				}
			}
		}
		return strings.Join(parts, ", ")
	case []string:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			if n := strings.Join(strings.Fields(strings.TrimSpace(item)), " "); n != "" {
				parts = append(parts, n)
			}
		}
		return strings.Join(parts, ", ")
	}
	return ""
}

// pedagogicalEmbeddingText extrae los campos curados de pedagogico que
// ayudan a la recuperación semántica (sin metadata bibliográfica).
func pedagogicalEmbeddingText(pedJSON string) string {
	if strings.TrimSpace(pedJSON) == "" || pedJSON == "{}" {
		return ""
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(pedJSON), &obj); err != nil || obj == nil {
		return ""
	}
	fields := []struct{ key, label string }{
		{"tema", "Tema"},
		{"subtema", "Subtema"},
		{"palabras_clave", "Palabras clave"},
		{"sinonimos", "Sinónimos"},
	}
	lines := make([]string, 0, len(fields))
	for _, f := range fields {
		if val := pedagogicalRawText(obj[f.key]); val != "" {
			lines = append(lines, f.label+": "+val)
		}
	}
	return strings.Join(lines, "\n")
}

// ExerciseSearchText arma el texto que se embebe: el resumen aportado por el
// pusher, los campos curados de pedagogico y el enunciado normalizado desde
// KaTeX.
func ExerciseSearchText(katex, summary, pedJSON string) string {
	parts := make([]string, 0, 3)
	if summary = strings.TrimSpace(summary); summary != "" {
		parts = append(parts, summary)
	}
	if ped := pedagogicalEmbeddingText(pedJSON); ped != "" {
		parts = append(parts, ped)
	}
	if base := EmbeddingText(katex); base != "" {
		parts = append(parts, base)
	}
	return strings.Join(parts, "\n")
}

func normalizePedagogical(raw json.RawMessage) (string, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return "{}", nil
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil || obj == nil {
		return "", errors.New("pedagogico debe ser un objeto JSON")
	}
	buf, err := json.Marshal(obj)
	if err != nil {
		return "", err
	}
	return string(buf), nil
}

func flattenJSONText(v any, b *strings.Builder) {
	switch t := v.(type) {
	case string:
		b.WriteString(" ")
		b.WriteString(t)
	case float64:
		b.WriteString(" ")
		b.WriteString(strconv.FormatFloat(t, 'f', -1, 64))
	case bool:
		if t {
			b.WriteString(" true")
		} else {
			b.WriteString(" false")
		}
	case []any:
		for _, item := range t {
			flattenJSONText(item, b)
		}
	case map[string]any:
		for _, item := range t {
			flattenJSONText(item, b)
		}
	}
}

func pedagogicalSearchText(pedJSON string) string {
	if strings.TrimSpace(pedJSON) == "" || pedJSON == "{}" {
		return ""
	}
	var obj any
	if err := json.Unmarshal([]byte(pedJSON), &obj); err != nil {
		return ""
	}
	var b strings.Builder
	flattenJSONText(obj, &b)
	return b.String()
}

func exerciseIndexText(katex, summary, pedJSON string) string {
	text := ExerciseSearchText(katex, summary, "")
	if extra := strings.TrimSpace(pedagogicalSearchText(pedJSON)); extra != "" {
		text += " " + extra
	}
	return text
}

func (s *Store) ensureExerciseColumns() error {
	addColumns := func(table string, columns [][2]string) error {
		rows, err := s.DB.Query(`PRAGMA table_info(` + table + `)`)
		if err != nil {
			return err
		}
		cols := map[string]bool{}
		for rows.Next() {
			var cid int
			var name, typ string
			var notnull int
			var dflt sql.NullString
			var pk int
			if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
				_ = rows.Close()
				return err
			}
			cols[name] = true
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		_ = rows.Close()
		for _, col := range columns {
			if cols[col[0]] {
				continue
			}
			if _, err := s.DB.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + col[0] + ` ` + col[1]); err != nil {
				return err
			}
		}
		return nil
	}
	if err := addColumns("exercises", [][2]string{
		{"summary", "TEXT NOT NULL DEFAULT ''"},
		{"pedagogical_json", "TEXT NOT NULL DEFAULT '{}'"},
		{"seccion", "TEXT NOT NULL DEFAULT ''"},
		{"capitulo", "TEXT NOT NULL DEFAULT ''"},
		{"tipo_ejercicio", "TEXT NOT NULL DEFAULT ''"},
		{"figures_json", "TEXT NOT NULL DEFAULT '[]'"},
	}); err != nil {
		return err
	}
	if err := addColumns("exercise_meta", [][2]string{
		{"seccion", "TEXT NOT NULL DEFAULT ''"},
		{"capitulo", "TEXT NOT NULL DEFAULT ''"},
		{"tipo_ejercicio", "TEXT NOT NULL DEFAULT ''"},
		{"etiquetas", "TEXT NOT NULL DEFAULT ''"},
	}); err != nil {
		return err
	}
	return nil
}

func tableHasColumn(q sqlQueryer, table, column string) (bool, error) {
	rows, err := q.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func replaceExerciseNumbersTx(tx *sql.Tx, exerciseID string, numbers []string) error {
	if _, err := tx.Exec(`DELETE FROM exercise_numbers WHERE exercise_id=?`, exerciseID); err != nil {
		return err
	}
	for orden, raw := range numbers {
		n := strings.TrimSpace(raw)
		if n == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO exercise_numbers (exercise_id, numero, numero_normalizado, orden)
			VALUES (?,?,?,?)`, exerciseID, n, normalizeReferenceNumber(n), orden); err != nil {
			return err
		}
	}
	return nil
}

// migrateExerciseNumbers migra las bases de datos antiguas que tenían una
// columna singular numero_ejercicio hacia la tabla normalizada exercise_numbers.
func (s *Store) migrateExerciseNumbers() error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS exercise_numbers (
		exercise_id TEXT NOT NULL REFERENCES exercises(id) ON DELETE CASCADE,
		numero TEXT NOT NULL,
		numero_normalizado TEXT NOT NULL,
		orden INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (exercise_id, numero_normalizado)
	)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_exercise_numbers_numero ON exercise_numbers(numero_normalizado)`); err != nil {
		return err
	}
	hasOld, err := tableHasColumn(tx, "exercises", "numero_ejercicio")
	if err != nil {
		return err
	}
	if hasOld {
		rows, err := tx.Query(`SELECT id, numero_ejercicio FROM exercises WHERE TRIM(numero_ejercicio) != ''`)
		if err != nil {
			return err
		}
		type legacyNumber struct{ id, numero string }
		var legacy []legacyNumber
		for rows.Next() {
			var item legacyNumber
			if err := rows.Scan(&item.id, &item.numero); err != nil {
				_ = rows.Close()
				return err
			}
			legacy = append(legacy, item)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		_ = rows.Close()
		for _, item := range legacy {
			n := strings.TrimSpace(item.numero)
			if n == "" {
				continue
			}
			if _, err := tx.Exec(`INSERT OR IGNORE INTO exercise_numbers
				(exercise_id, numero, numero_normalizado, orden) VALUES (?,?,?,0)`,
				item.id, n, normalizeReferenceNumber(n)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DROP INDEX IF EXISTS idx_exercise_meta_numero`); err != nil {
			return err
		}
		if hasMeta, err := tableHasColumn(tx, "exercise_meta", "numero_ejercicio"); err != nil {
			return err
		} else if hasMeta {
			if _, err := tx.Exec(`ALTER TABLE exercise_meta DROP COLUMN numero_ejercicio`); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`ALTER TABLE exercises DROP COLUMN numero_ejercicio`); err != nil {
			return err
		}
	}
	// Canoniza los números normalizados (por ejemplo si el script SQL los dejó
	// con espacios o mayúsculas).
	rows, err := tx.Query(`SELECT exercise_id, numero, numero_normalizado, orden FROM exercise_numbers`)
	if err != nil {
		return err
	}
	type numberRow struct {
		exerciseID, numero, normalized string
		orden                          int
	}
	var all []numberRow
	for rows.Next() {
		var r numberRow
		if err := rows.Scan(&r.exerciseID, &r.numero, &r.normalized, &r.orden); err != nil {
			_ = rows.Close()
			return err
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for _, r := range all {
		norm := normalizeReferenceNumber(r.numero)
		if norm == r.normalized {
			continue
		}
		if _, err := tx.Exec(`DELETE FROM exercise_numbers WHERE exercise_id=? AND numero_normalizado=?`, r.exerciseID, r.normalized); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO exercise_numbers (exercise_id, numero, numero_normalizado, orden)
			VALUES (?,?,?,?)`, r.exerciseID, r.numero, norm, r.orden); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ensureExerciseReferenceIndexes() error {
	for _, stmt := range []string{
		`CREATE INDEX IF NOT EXISTS idx_exercise_numbers_numero ON exercise_numbers(numero_normalizado)`,
		`CREATE INDEX IF NOT EXISTS idx_exercise_meta_seccion ON exercise_meta(seccion)`,
		`CREATE INDEX IF NOT EXISTS idx_exercise_meta_capitulo ON exercise_meta(capitulo)`,
		`CREATE INDEX IF NOT EXISTS idx_exercise_refs_source ON exercise_references(source_id)`,
		`CREATE INDEX IF NOT EXISTS idx_exercise_refs_target ON exercise_references(target_id)`,
		`CREATE INDEX IF NOT EXISTS idx_exercise_refs_expected ON exercise_references(expected_titulo, expected_seccion, expected_numero)`,
	} {
		if _, err := s.DB.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func contentHashOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func newExerciseID() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "ex_" + hex.EncodeToString(buf), nil
}

func validateExerciseInput(in ExerciseInput) error {
	if _, err := validateExerciseIdentification(in.Identification); err != nil {
		return err
	}
	if strings.TrimSpace(in.Typst) == "" {
		return errors.New("typst es obligatorio")
	}
	if strings.TrimSpace(in.Katex) == "" {
		return errors.New("katex es obligatorio")
	}
	if len(in.Typst) > 200000 || len(in.Katex) > 200000 {
		return errors.New("las fuentes exceden el tamaño máximo")
	}
	if len([]rune(strings.TrimSpace(in.Summary))) > 4000 {
		return errors.New("el resumen excede el tamaño máximo (4000 caracteres)")
	}
	m := in.Metadata
	required := [][2]string{
		{"autores", m.Authors},
		{"título", m.Title},
		{"ubicación", m.Locator},
		{"licencia", m.License},
		{"url de licencia", m.LicenseURL},
		{"idioma original", m.OriginalLanguage},
		{"atribución", m.Attribution},
	}
	for _, pair := range required {
		if strings.TrimSpace(pair[1]) == "" {
			return fmt.Errorf("metadatos.%s es obligatorio", pair[0])
		}
	}
	if m.Year < 1 || m.Year > 3000 {
		return errors.New("metadatos.anio debe ser un año válido")
	}
	langRe := regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
	if !langRe.MatchString(m.OriginalLanguage) {
		return errors.New("metadatos.idioma_original debe ser un código BCP 47")
	}
	if !isHTTPURL(m.LicenseURL) {
		return errors.New("metadatos.url_licencia debe ser una URL http(s)")
	}
	if m.URL != "" && !isHTTPURL(m.URL) {
		return errors.New("metadatos.url debe ser una URL http(s)")
	}
	if len(in.ExternalID) > 256 {
		return errors.New("id_externo demasiado largo")
	}
	if err := validateExerciseFiguresBasic(in.Figures); err != nil {
		return err
	}
	return nil
}

func isHTTPURL(v string) bool {
	if !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
		return false
	}
	rest := v[strings.Index(v, "://")+3:]
	return rest != "" && !strings.ContainsAny(rest, " \t\r\n")
}

// CreateExercise crea un ejercicio nuevo y le asigna un id opaco.
func (s *Store) CreateExercise(in ExerciseInput) (*Exercise, error) {
	ident, err := validateExerciseIdentification(in.Identification)
	if err != nil {
		return nil, err
	}
	in.Identification = ident
	if err := validateExerciseInput(in); err != nil {
		return nil, err
	}
	figs, figuresJSON, err := s.normalizeExerciseFigures(in.Figures)
	if err != nil {
		return nil, err
	}
	in.Figures = figs
	id, err := newExerciseID()
	if err != nil {
		return nil, err
	}
	pedJSON, err := normalizePedagogical(in.Pedagogical)
	if err != nil {
		return nil, err
	}
	summary := strings.TrimSpace(in.Summary)
	text := ExerciseSearchText(in.Katex, summary, pedJSON)
	hash := contentHashOf(text)
	now := time.Now().UTC().Format(time.RFC3339)
	m := in.Metadata
	var external any
	if in.ExternalID != "" {
		external = in.ExternalID
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(`INSERT INTO exercises (
		id, external_id, typst, katex, summary, pedagogical_json, authors, title, edition, publisher, year, locator, url,
		license, license_url, original_language, attribution,
		seccion, capitulo, tipo_ejercicio, figures_json,
		content_hash, embedded_hash, created_at, updated_at
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,'',?,?)`,
		id, external, in.Typst, in.Katex, summary, pedJSON, m.Authors, m.Title, m.Edition, m.Publisher, m.Year, m.Locator, m.URL,
		m.License, m.LicenseURL, m.OriginalLanguage, m.Attribution,
		ident.Seccion, ident.Capitulo, ident.TipoEjercicio, figuresJSON,
		hash, now, now)
	if err != nil {
		if IsUniqueErr(err) {
			return nil, ErrExternalIDConflict
		}
		return nil, err
	}
	rowid, _ := res.LastInsertId()
	if err := replaceExerciseNumbersTx(tx, id, ident.NumerosEjercicio); err != nil {
		return nil, err
	}
	indexText := exerciseIndexText(in.Katex, summary, pedJSON)
	if err := insertFTS(tx, rowid, indexText); err != nil {
		return nil, err
	}
	if err := upsertExerciseQueryIndexTx(tx, id, rowid, indexText, pedJSON, m, ident); err != nil {
		return nil, err
	}
	keys, err := replaceExerciseReferencesTx(tx, id, in.Katex, m.Title, ident)
	if err != nil {
		return nil, err
	}
	for _, key := range identificationReferenceKeys(m.Title, ident) {
		keys[key] = true
	}
	if err := s.resolveReferenceKeysTx(tx, keys); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetExercise(id)
}

// UpsertByExternalID crea o actualiza según external_id.
func (s *Store) UpsertByExternalID(in ExerciseInput) (*Exercise, bool, error) {
	if strings.TrimSpace(in.ExternalID) == "" {
		ex, err := s.CreateExercise(in)
		return ex, true, err
	}
	var id string
	err := s.DB.QueryRow(`SELECT id FROM exercises WHERE external_id=?`, in.ExternalID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		ex, err := s.CreateExercise(in)
		return ex, true, err
	}
	if err != nil {
		return nil, false, err
	}
	ex, err := s.UpdateExercise(id, in)
	return ex, false, err
}

func (s *Store) GetExercise(id string) (*Exercise, error) {
	row := s.reader().QueryRow(`SELECT id, COALESCE(external_id,''), typst, katex, summary, pedagogical_json,
		authors, title, edition, publisher, year, locator, url, license, license_url, original_language, attribution,
		seccion, capitulo, tipo_ejercicio, figures_json,
		content_hash, embedded_hash, created_at, updated_at FROM exercises WHERE id=?`, id)
	var ex Exercise
	var m ExerciseMetadata
	var pedJSON, figuresJSON string
	err := row.Scan(&ex.ID, &ex.ExternalID, &ex.Typst, &ex.Katex, &ex.Summary, &pedJSON,
		&m.Authors, &m.Title, &m.Edition, &m.Publisher,
		&m.Year, &m.Locator, &m.URL, &m.License, &m.LicenseURL, &m.OriginalLanguage, &m.Attribution,
		&ex.Identification.Seccion,
		&ex.Identification.Capitulo, &ex.Identification.TipoEjercicio, &figuresJSON,
		&ex.ContentHash, &ex.EmbeddedHash, &ex.CreatedAt, &ex.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrExerciseNotFound
	}
	if err != nil {
		return nil, err
	}
	ex.Metadata = m
	if ex.Identification.NumerosEjercicio, err = loadExerciseNumbers(s.reader(), id); err != nil {
		return nil, err
	}
	if strings.TrimSpace(pedJSON) == "" {
		pedJSON = "{}"
	}
	ex.Pedagogical = json.RawMessage(pedJSON)
	ex.Figures = parseExerciseFigures(figuresJSON)
	refs, related, err := s.loadExerciseReferences(id)
	if err != nil {
		return nil, err
	}
	ex.References = refs
	ex.Related = related
	ex.Embedded = ex.EmbeddedHash != "" && ex.EmbeddedHash == ex.ContentHash
	return &ex, nil
}

// UpdateExercise actualiza un ejercicio conservando su id. Si cambia el texto
// a embeber, elimina el vector vigente y lo deja pendiente.
func (s *Store) UpdateExercise(id string, in ExerciseInput) (*Exercise, error) {
	ident, err := validateExerciseIdentification(in.Identification)
	if err != nil {
		return nil, err
	}
	in.Identification = ident
	if err := validateExerciseInput(in); err != nil {
		return nil, err
	}
	figs, figuresJSON, err := s.normalizeExerciseFigures(in.Figures)
	if err != nil {
		return nil, err
	}
	in.Figures = figs
	current, err := s.GetExercise(id)
	if err != nil {
		return nil, err
	}
	oldKeys := identificationReferenceKeys(current.Metadata.Title, current.Identification)
	pedJSON, err := normalizePedagogical(in.Pedagogical)
	if err != nil {
		return nil, err
	}
	summary := strings.TrimSpace(in.Summary)
	text := ExerciseSearchText(in.Katex, summary, pedJSON)
	hash := contentHashOf(text)
	m := in.Metadata
	now := time.Now().UTC().Format(time.RFC3339)

	var external any
	if in.ExternalID != "" {
		external = in.ExternalID
	} else {
		// Si no se envía external_id en un update, conserva el existente.
		if current.ExternalID != "" {
			external = current.ExternalID
		}
	}

	dim, _, err := s.embeddingConfigFromDB()
	if err != nil {
		return nil, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if hash != current.ContentHash {
		if err := s.deleteVectorTx(tx, id, dim); err != nil {
			return nil, err
		}
	}
	res, err := tx.Exec(`UPDATE exercises SET external_id=?, typst=?, katex=?, summary=?, pedagogical_json=?,
		authors=?, title=?, edition=?, publisher=?,
		year=?, locator=?, url=?, license=?, license_url=?, original_language=?, attribution=?,
		seccion=?, capitulo=?, tipo_ejercicio=?, figures_json=?,
		content_hash=?, updated_at=? WHERE id=?`,
		external, in.Typst, in.Katex, summary, pedJSON, m.Authors, m.Title, m.Edition, m.Publisher,
		m.Year, m.Locator, m.URL, m.License, m.LicenseURL, m.OriginalLanguage, m.Attribution,
		ident.Seccion, ident.Capitulo, ident.TipoEjercicio, figuresJSON,
		hash, now, id)
	if err != nil {
		if IsUniqueErr(err) {
			return nil, ErrExternalIDConflict
		}
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrExerciseNotFound
	}
	if err := replaceExerciseNumbersTx(tx, id, ident.NumerosEjercicio); err != nil {
		return nil, err
	}
	indexText := exerciseIndexText(in.Katex, summary, pedJSON)
	if err := refreshFTS(tx, id, indexText); err != nil {
		return nil, err
	}
	var rowid int64
	if err := tx.QueryRow(`SELECT rowid FROM exercises WHERE id=?`, id).Scan(&rowid); err != nil {
		return nil, err
	}
	if err := upsertExerciseQueryIndexTx(tx, id, rowid, indexText, pedJSON, m, ident); err != nil {
		return nil, err
	}
	newKeys := identificationReferenceKeys(m.Title, ident)
	if err := clearMismatchedTargetReferencesTx(tx, id, newKeys); err != nil {
		return nil, err
	}
	keys, err := replaceExerciseReferencesTx(tx, id, in.Katex, m.Title, ident)
	if err != nil {
		return nil, err
	}
	for _, key := range newKeys {
		keys[key] = true
	}
	for _, key := range oldKeys {
		if key.complete() {
			keys[key] = true
		}
	}
	if err := s.resolveReferenceKeysTx(tx, keys); err != nil {
		return nil, err
	}
	if err := s.reanchorManualReferencesTx(tx, id, in.Katex); err != nil {
		return nil, err
	}
	if hash != current.ContentHash {
		if _, err := tx.Exec(`UPDATE exercises SET embedded_hash='' WHERE id=?`, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetExercise(id)
}

func (s *Store) DeleteExercise(id string) error {
	current, err := s.GetExercise(id)
	if err != nil {
		return err
	}
	oldKeys := identificationReferenceKeys(current.Metadata.Title, current.Identification)
	dim, _, err := s.embeddingConfigFromDB()
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var rowid int64
	if err := tx.QueryRow(`SELECT rowid FROM exercises WHERE id=?`, id).Scan(&rowid); err != nil {
		return err
	}
	if err := s.deleteVectorTx(tx, id, dim); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM exercise_fts WHERE rowid=?`, rowid); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM exercise_fts_trigram WHERE rowid=?`, rowid); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM exercise_references WHERE source_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM exercise_meta WHERE exercise_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM exercise_numbers WHERE exercise_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM exercises WHERE id=?`, id); err != nil {
		return err
	}
	for _, key := range oldKeys {
		if key.complete() {
			if err := s.resolvePendingReferenceKeyTx(tx, key); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

// ListPendingEmbeddings devuelve ejercicios sin vector vigente.
func (s *Store) ListPendingEmbeddings(limit int) ([]PendingEmbedding, error) {
	if limit <= 0 || limit > 256 {
		limit = 16
	}
	rows, err := s.reader().Query(`SELECT id, content_hash, katex, summary, pedagogical_json FROM exercises
		WHERE embedded_hash = '' OR embedded_hash != content_hash
		ORDER BY updated_at LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []PendingEmbedding{}
	for rows.Next() {
		var p PendingEmbedding
		var katex, summary, pedJSON string
		if err := rows.Scan(&p.ExerciseID, &p.ContentHash, &katex, &summary, &pedJSON); err != nil {
			return nil, err
		}
		p.Text = ExerciseSearchText(katex, summary, pedJSON)
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetExerciseEmbedding guarda el vector normalizado si el hash sigue vigente.
func (s *Store) SetExerciseEmbedding(id, contentHash string, vec []float32) error {
	dim, _, err := s.embeddingConfigFromDB()
	if err != nil {
		return err
	}
	if len(vec) != dim {
		return fmt.Errorf("el embedding debe tener dimensión %d, recibido %d", dim, len(vec))
	}
	normalized := normalizeF32(vec)
	blob := encodeF32(normalized)

	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var currentHash string
	var rowid int64
	err = tx.QueryRow(`SELECT rowid, content_hash FROM exercises WHERE id=?`, id).Scan(&rowid, &currentHash)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrExerciseNotFound
	}
	if err != nil {
		return err
	}
	if currentHash != contentHash {
		// El ejercicio cambió mientras se calculaba el embedding; se descarta.
		return nil
	}

	stats, err := readStatsTx(tx, dim)
	if err != nil {
		return err
	}
	oldVec, err := getVectorTx(tx, rowid, dim)
	if err != nil {
		return err
	}
	if oldVec != nil {
		stats.add(oldVec, -1)
		if _, err := tx.Exec(`DELETE FROM exercise_vectors WHERE rowid=?`, rowid); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO exercise_vectors (rowid, embedding) VALUES (?, ?)`, rowid, blob); err != nil {
		return err
	}
	stats.add(normalized, 1)
	if err := writeStatsTx(tx, stats); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE exercises SET embedded_hash=? WHERE id=?`, contentHash, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) embeddingConfigFromDB() (int, string, error) {
	var model string
	var dim int
	err := s.reader().QueryRow(`SELECT model, dim FROM embedding_settings WHERE id=1`).Scan(&model, &dim)
	return dim, model, err
}

func (s *Store) deleteVectorTx(tx *sql.Tx, id string, dim int) error {
	var rowid int64
	var embeddedHash string
	err := tx.QueryRow(`SELECT rowid, embedded_hash FROM exercises WHERE id=?`, id).Scan(&rowid, &embeddedHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if embeddedHash == "" {
		return nil
	}
	oldVec, err := getVectorTx(tx, rowid, dim)
	if err != nil {
		return err
	}
	if oldVec != nil {
		stats, err := readStatsTx(tx, dim)
		if err != nil {
			return err
		}
		stats.add(oldVec, -1)
		if err := writeStatsTx(tx, stats); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM exercise_vectors WHERE rowid=?`, rowid); err != nil {
		return err
	}
	return nil
}

type embeddingStats struct {
	count int64
	sum   []float64
}

func (s *embeddingStats) add(vec []float32, delta int64) {
	for i := range s.sum {
		if i < len(vec) {
			s.sum[i] += float64(vec[i]) * float64(delta)
		}
	}
	s.count += delta
}

func (s embeddingStats) mean(dim int) []float64 {
	mean := make([]float64, dim)
	if s.count <= 0 {
		return mean
	}
	inv := 1.0 / float64(s.count)
	for i := 0; i < dim && i < len(s.sum); i++ {
		mean[i] = s.sum[i] * inv
	}
	return mean
}

func readStatsTx(tx *sql.Tx, dim int) (embeddingStats, error) {
	var count int64
	var blob []byte
	err := tx.QueryRow(`SELECT count, sum FROM embedding_stats WHERE id=1`).Scan(&count, &blob)
	if err != nil {
		return embeddingStats{}, err
	}
	sum := make([]float64, dim)
	n := len(blob) / 8
	for i := 0; i < n && i < dim; i++ {
		sum[i] = math.Float64frombits(binary.LittleEndian.Uint64(blob[i*8:]))
	}
	return embeddingStats{count: count, sum: sum}, nil
}

func writeStatsTx(tx *sql.Tx, stats embeddingStats) error {
	blob := make([]byte, len(stats.sum)*8)
	for i, v := range stats.sum {
		binary.LittleEndian.PutUint64(blob[i*8:], math.Float64bits(v))
	}
	_, err := tx.Exec(`INSERT INTO embedding_stats (id, count, sum) VALUES (1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET count=excluded.count, sum=excluded.sum`, stats.count, blob)
	return err
}

func (s *Store) writeStats(count int64, sum []float64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := writeStatsTx(tx, embeddingStats{count: count, sum: sum}); err != nil {
		return err
	}
	return tx.Commit()
}

func getVectorTx(tx *sql.Tx, rowid int64, dim int) ([]float32, error) {
	var blob []byte
	err := tx.QueryRow(`SELECT embedding FROM exercise_vectors WHERE rowid=?`, rowid).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeF32(blob), nil
}

func encodeF32(vec []float32) []byte {
	blob := make([]byte, len(vec)*4)
	for i, v := range vec {
		binary.LittleEndian.PutUint32(blob[i*4:], math.Float32bits(v))
	}
	return blob
}

func decodeF32(blob []byte) []float32 {
	n := len(blob) / 4
	out := make([]float32, n)
	for i := 0; i < n; i++ {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:]))
	}
	return out
}

func normalizeF32(vec []float32) []float32 {
	var sum float64
	for _, v := range vec {
		sum += float64(v) * float64(v)
	}
	norm := math.Sqrt(sum)
	out := make([]float32, len(vec))
	if norm < minVectorNorm {
		copy(out, vec)
		return out
	}
	for i, v := range vec {
		out[i] = float32(float64(v) / norm)
	}
	return out
}

func decodeF32ToF64(blob []byte) []float64 {
	n := len(blob) / 4
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		out[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:])))
	}
	return out
}

func l2norm(v []float64) float64 {
	var sum float64
	for _, x := range v {
		sum += x * x
	}
	return math.Sqrt(sum)
}

func dot(a, b []float64) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	var sum float64
	for i := 0; i < n; i++ {
		sum += a[i] * b[i]
	}
	return sum
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

type vectorCandidate struct {
	rowid       int64
	id          string
	distance    float64
	raw         []float64
	centered    []float64
	norm        float64
	rawCos      float64
	centeredCos float64
	relevance   float64
	similarity  float64
	outDist     float64
}

// SearchExercises consulta primero sqlite-vec por los candidatos más cercanos
// y luego aplica el ranking (coseno crudo, centrado o híbrido con penalización
// de hubness, como en abspitch).
func (s *Store) SearchExercises(opts ExerciseSearchOptions) ([]ExerciseResult, bool, error) {
	items, total, err := s.SearchExercisesPage(opts)
	if err != nil {
		return nil, false, err
	}
	return items, total > opts.Offset+opts.Limit, nil
}

func (s *Store) SearchExercisesPage(opts ExerciseSearchOptions) ([]ExerciseResult, int, error) {
	dim, _, err := s.embeddingConfigFromDB()
	if err != nil {
		return nil, 0, err
	}
	if len(opts.Query) != dim {
		return nil, 0, fmt.Errorf("el embedding de consulta debe tener dimensión %d, recibido %d", dim, len(opts.Query))
	}
	if opts.Limit <= 0 {
		opts.Limit = 20
	}
	if opts.Limit > 100 {
		opts.Limit = 100
	}
	if opts.Offset < 0 {
		opts.Offset = 0
	}
	switch opts.Mode {
	case "raw", "centered", "hybrid":
	default:
		opts.Mode = "raw"
	}
	queryVec := normalizeF32(opts.Query)
	queryBlob := encodeF32(queryVec)

	allowedIDs, hasFilters, err := s.exercisesAllowedIDs(opts.Filters)
	if err != nil {
		return nil, 0, err
	}
	if hasFilters && len(allowedIDs) == 0 {
		return []ExerciseResult{}, 0, nil
	}

	needed := opts.Offset + opts.Limit
	var candidates []vectorCandidate
	if hasFilters || needed > 1000 {
		// Con filtros (o paginación profunda) se puntúan exactamente todos los
		// vectores permitidos en vez de recortar el top-k global y filtrar
		// después, que devolvía 0 resultados en filtros estrechos.
		candidates, err = s.loadVectorCandidatesExact(queryVec, allowedIDs, opts.SeedID, opts.Mode != "raw")
		if err != nil {
			return nil, 0, err
		}
	} else {
		k := needed * 8
		if k < 256 {
			k = 256
		}
		if k > 1000 {
			k = 1000
		}
		rows, err := s.reader().Query(`SELECT rowid, distance, embedding FROM exercise_vectors
			WHERE embedding MATCH ? AND k = ?`, queryBlob, k)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var c vectorCandidate
			var blob []byte
			if err := rows.Scan(&c.rowid, &c.distance, &blob); err != nil {
				_ = rows.Close()
				return nil, 0, err
			}
			if opts.Mode != "raw" {
				c.raw = decodeF32ToF64(blob)
			}
			c.rawCos = clamp01(1 - c.distance/2)
			candidates = append(candidates, c)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		_ = rows.Close()

		if len(candidates) == 0 {
			return []ExerciseResult{}, 0, nil
		}

		// Mapa rowid -> id del ejercicio (y exclusión del seed).
		idRows, err := s.reader().Query(`SELECT rowid, id FROM exercises`)
		if err != nil {
			return nil, 0, err
		}
		rowidToID := map[int64]string{}
		for idRows.Next() {
			var rid int64
			var id string
			if err := idRows.Scan(&rid, &id); err != nil {
				_ = idRows.Close()
				return nil, 0, err
			}
			rowidToID[rid] = id
		}
		if err := idRows.Err(); err != nil {
			_ = idRows.Close()
			return nil, 0, err
		}
		_ = idRows.Close()

		filtered := candidates[:0]
		for _, c := range candidates {
			id, ok := rowidToID[c.rowid]
			if !ok {
				continue
			}
			if opts.SeedID != "" && id == opts.SeedID {
				continue
			}
			c.id = id
			filtered = append(filtered, c)
		}
		candidates = filtered
	}

	if len(candidates) == 0 {
		return []ExerciseResult{}, 0, nil
	}

	tx, err := s.reader().Begin()
	if err != nil {
		return nil, 0, err
	}
	stats, err := readStatsTx(tx, dim)
	if err != nil {
		_ = tx.Rollback()
		return nil, 0, err
	}
	var refs [][]float64
	useCentered := opts.Mode != "raw" && stats.count >= minCountForCentering
	mean := stats.mean(dim)
	seedCentered := make([]float64, dim)
	seedNorm := 0.0
	if useCentered {
		for i := 0; i < dim; i++ {
			seedCentered[i] = float64(queryVec[i]) - mean[i]
		}
		seedNorm = l2norm(seedCentered)
		if seedNorm < minVectorNorm {
			useCentered = false
		} else {
			for i := range seedCentered {
				seedCentered[i] /= seedNorm
			}
			refs, err = loadHubnessRefsTx(tx, dim, mean)
			if err != nil {
				_ = tx.Rollback()
				return nil, 0, err
			}
		}
	}
	for i := range candidates {
		c := &candidates[i]
		if useCentered {
			if c.raw == nil {
				// Cargado por el camino exacto sin vectores crudos.
				blob, err := getVectorByRowidTx(tx, c.rowid)
				if err == nil && blob != nil {
					c.raw = decodeF32ToF64(blob)
				}
			}
			if c.raw == nil {
				c.centeredCos = -1
			} else {
				c.centered = make([]float64, dim)
				for j := 0; j < dim; j++ {
					c.centered[j] = c.raw[j] - mean[j]
				}
				c.norm = l2norm(c.centered)
				if c.norm >= minVectorNorm {
					c.centeredCos = dot(seedCentered, c.centered) / c.norm
					if opts.Mode == "hybrid" && len(refs) > 0 {
						var sum float64
						for _, ref := range refs {
							sum += dot(c.centered, ref) / c.norm
						}
						c.centeredCos -= hubnessAlpha * (sum / float64(len(refs)))
					}
				} else {
					c.centeredCos = -1
				}
			}
			c.relevance = c.centeredCos
			c.similarity = clamp01((c.relevance + 1) / 2)
			c.outDist = 1 - c.similarity
		} else {
			c.relevance = c.rawCos
			c.similarity = c.rawCos
			c.outDist = 1 - c.rawCos
		}
	}
	_ = tx.Rollback()

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].relevance == candidates[j].relevance {
			return candidates[i].rowid < candidates[j].rowid
		}
		return candidates[i].relevance > candidates[j].relevance
	})

	if opts.QueryText != "" {
		return s.hybridTextSearch(opts, queryVec, candidates, allowedIDs)
	}

	order := normalizeExerciseOrder(opts.Order)
	if order == "canonico" || order == "aleatorio" {
		ids := make([]string, len(candidates))
		for i, c := range candidates {
			ids[i] = c.id
		}
		ordered, err := s.orderExerciseIDs(ids, order, opts.RandomSeed)
		if err != nil {
			return nil, 0, err
		}
		rank := rankByOrderedIDs(ordered)
		sort.SliceStable(candidates, func(i, j int) bool {
			return rank[candidates[i].id] < rank[candidates[j].id]
		})
	}

	total := len(candidates)
	end := opts.Offset + opts.Limit
	if end > len(candidates) {
		end = len(candidates)
	}
	page := candidates[:0]
	if opts.Offset < len(candidates) {
		page = candidates[opts.Offset:end]
	}
	results := make([]ExerciseResult, 0, len(page))
	for _, c := range page {
		ex, err := s.GetExercise(c.id)
		if err != nil {
			continue
		}
		results = append(results, ExerciseResult{
			Exercise:   *ex,
			Distance:   c.outDist,
			Similarity: c.similarity,
		})
	}
	return results, total, nil
}

func dotF32(a, b []float32) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	var sum float64
	for i := 0; i < n; i++ {
		sum += float64(a[i]) * float64(b[i])
	}
	return sum
}

// loadVectorCandidatesExact puntúa todos los vectores permitidos (sin recorte
// top-k global) para búsquedas filtradas o paginación profunda.
func (s *Store) loadVectorCandidatesExact(queryVec []float32, allowedIDs map[string]bool, seedID string, needRaw bool) ([]vectorCandidate, error) {
	scan := func(where string, args []any) ([]vectorCandidate, error) {
		rows, err := s.reader().Query(`SELECT e.rowid, e.id, v.embedding
			FROM exercise_vectors v JOIN exercises e ON e.rowid = v.rowid
			WHERE e.embedded_hash != '' AND e.embedded_hash = e.content_hash`+where, args...)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rows.Close() }()
		var out []vectorCandidate
		for rows.Next() {
			var rowid int64
			var id string
			var blob []byte
			if err := rows.Scan(&rowid, &id, &blob); err != nil {
				return nil, err
			}
			if seedID != "" && id == seedID {
				continue
			}
			vec := decodeF32(blob)
			rawCos := clamp01(dotF32(queryVec, vec))
			dist := 2 - 2*rawCos
			if dist < 0 {
				dist = 0
			}
			c := vectorCandidate{
				rowid:    rowid,
				id:       id,
				distance: dist,
				rawCos:   rawCos,
			}
			if needRaw {
				c.raw = make([]float64, len(vec))
				for i, v := range vec {
					c.raw[i] = float64(v)
				}
			}
			out = append(out, c)
		}
		return out, rows.Err()
	}

	if allowedIDs == nil {
		return scan("", nil)
	}
	ids := make([]string, 0, len(allowedIDs))
	for id := range allowedIDs {
		ids = append(ids, id)
	}
	var all []vectorCandidate
	for start := 0; start < len(ids); start += 400 {
		end := start + 400
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}
		cands, err := scan(` AND e.id IN (`+strings.Join(placeholders, ",")+`)`, args)
		if err != nil {
			return nil, err
		}
		all = append(all, cands...)
	}
	return all, nil
}

func (s *Store) getExerciseVectorsByIDs(ids []string) (map[string][]float32, error) {
	out := make(map[string][]float32, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	seen := map[string]bool{}
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	for start := 0; start < len(unique); start += 400 {
		end := start + 400
		if end > len(unique) {
			end = len(unique)
		}
		chunk := unique[start:end]
		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}
		rows, err := s.reader().Query(`SELECT e.id, v.embedding
			FROM exercise_vectors v JOIN exercises e ON e.rowid = v.rowid
			WHERE e.embedded_hash != '' AND e.embedded_hash = e.content_hash
				AND e.id IN (`+strings.Join(placeholders, ",")+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			var blob []byte
			if err := rows.Scan(&id, &blob); err != nil {
				_ = rows.Close()
				return nil, err
			}
			out[id] = decodeF32(blob)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}
	return out, nil
}

// hybridTextSearch combina el ranking vectorial y el léxico (BM25) mediante
// Reciprocal Rank Fusion. El vector conserva el peso semántico principal y el
// léxico asegura que un término exacto ("induccion") no se pierda entre
// resultados semánticamente cercanos pero de otro tema.
func (s *Store) hybridTextSearch(opts ExerciseSearchOptions, queryVec []float32, candidates []vectorCandidate, allowedIDs map[string]bool) ([]ExerciseResult, int, error) {
	const (
		rrfK      = 60.0
		lexWeight = 0.4
	)
	type hybridItem struct {
		id         string
		similarity float64
		distance   float64
		vecRank    int
		lexRank    int
		rrf        float64
	}
	items := make([]hybridItem, 0, len(candidates))
	byID := map[string]int{}
	for i, c := range candidates {
		byID[c.id] = len(items)
		items = append(items, hybridItem{
			id: c.id, similarity: c.similarity, distance: c.outDist, vecRank: i + 1,
		})
	}

	lexLimit := 400
	if allowedIDs != nil {
		lexLimit = 1000
	}
	lexHits, err := s.combinedLexicalHits(opts.QueryText, lexLimit)
	if err != nil {
		return nil, 0, err
	}
	coverageByID := map[string]float64{}
	var lexOnlyIDs []string
	for i, hit := range lexHits {
		id := hit.ID
		if opts.SeedID != "" && id == opts.SeedID {
			continue
		}
		if allowedIDs != nil && !allowedIDs[id] {
			continue
		}
		coverageByID[id] = hit.Coverage
		if idx, ok := byID[id]; ok {
			if items[idx].lexRank == 0 {
				items[idx].lexRank = i + 1
			}
			continue
		}
		byID[id] = -1
		lexOnlyIDs = append(lexOnlyIDs, id)
	}
	if len(lexOnlyIDs) > 0 {
		vectors, err := s.getExerciseVectorsByIDs(lexOnlyIDs)
		if err != nil {
			return nil, 0, err
		}
		for i, hit := range lexHits {
			id := hit.ID
			if byID[id] != -1 {
				continue
			}
			vec := vectors[id]
			if vec == nil {
				continue
			}
			sim := clamp01(dotF32(queryVec, vec))
			byID[id] = len(items)
			items = append(items, hybridItem{
				id: id, similarity: sim, distance: 1 - sim, lexRank: i + 1,
			})
		}
	}

	for i := range items {
		it := &items[i]
		if it.vecRank > 0 {
			it.rrf += 1.0 / (rrfK + float64(it.vecRank))
		}
		if it.lexRank > 0 {
			it.rrf += lexWeight * coverageByID[it.id] / (rrfK + float64(it.lexRank))
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].rrf == items[j].rrf {
			if items[i].vecRank == 0 {
				return false
			}
			if items[j].vecRank == 0 {
				return true
			}
			return items[i].vecRank < items[j].vecRank
		}
		return items[i].rrf > items[j].rrf
	})

	order := normalizeExerciseOrder(opts.Order)
	if order == "canonico" || order == "aleatorio" {
		ids := make([]string, len(items))
		for i, it := range items {
			ids[i] = it.id
		}
		ordered, err := s.orderExerciseIDs(ids, order, opts.RandomSeed)
		if err != nil {
			return nil, 0, err
		}
		rank := rankByOrderedIDs(ordered)
		sort.SliceStable(items, func(i, j int) bool {
			return rank[items[i].id] < rank[items[j].id]
		})
	}

	total := len(items)
	end := opts.Offset + opts.Limit
	if end > len(items) {
		end = len(items)
	}
	page := items[:0]
	if opts.Offset < len(items) {
		page = items[opts.Offset:end]
	}
	results := make([]ExerciseResult, 0, len(page))
	for _, it := range page {
		ex, err := s.GetExercise(it.id)
		if err != nil {
			continue
		}
		results = append(results, ExerciseResult{
			Exercise:   *ex,
			Distance:   it.distance,
			Similarity: it.similarity,
		})
	}
	return results, total, nil
}

func loadHubnessRefsTx(tx *sql.Tx, dim int, mean []float64) ([][]float64, error) {
	rows, err := tx.Query(`SELECT rowid FROM exercise_vectors ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	var rowids []int64
	for rows.Next() {
		var rid int64
		if err := rows.Scan(&rid); err != nil {
			_ = rows.Close()
			return nil, err
		}
		rowids = append(rowids, rid)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	if len(rowids) == 0 {
		return nil, nil
	}
	step := len(rowids) / hubnessRefCount
	if step < 1 {
		step = 1
	}
	refs := [][]float64{}
	for i := 0; i < len(rowids) && len(refs) < hubnessRefCount; i += step {
		blob, err := getVectorByRowidTx(tx, rowids[i])
		if err != nil {
			return nil, err
		}
		if blob == nil {
			continue
		}
		v := decodeF32ToF64(blob)
		centered := make([]float64, dim)
		for j := 0; j < dim; j++ {
			centered[j] = v[j] - mean[j]
		}
		norm := l2norm(centered)
		if norm < minVectorNorm {
			continue
		}
		for j := range centered {
			centered[j] /= norm
		}
		refs = append(refs, centered)
	}
	return refs, nil
}

func getVectorByRowidTx(tx *sql.Tx, rowid int64) ([]byte, error) {
	var blob []byte
	err := tx.QueryRow(`SELECT embedding FROM exercise_vectors WHERE rowid=?`, rowid).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return blob, nil
}

// GetExerciseVector devuelve el vector vigente del ejercicio si existe.
func (s *Store) GetExerciseVector(id string) ([]float32, error) {
	var rowid int64
	var embeddedHash, contentHash string
	err := s.reader().QueryRow(`SELECT rowid, embedded_hash, content_hash FROM exercises WHERE id=?`, id).Scan(&rowid, &embeddedHash, &contentHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrExerciseNotFound
	}
	if err != nil {
		return nil, err
	}
	if embeddedHash == "" || embeddedHash != contentHash {
		return nil, nil
	}
	dim, _, err := s.embeddingConfigFromDB()
	if err != nil {
		return nil, err
	}
	tx, err := s.reader().Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	vec, err := getVectorTx(tx, rowid, dim)
	if err != nil {
		return nil, err
	}
	return vec, nil
}

// SearchSimilar busca vecinos de un ejercicio usando su vector almacenado.
func (s *Store) SearchSimilar(id, mode string, limit, offset int) ([]ExerciseResult, bool, error) {
	vec, err := s.GetExerciseVector(id)
	if err != nil {
		return nil, false, err
	}
	if vec == nil {
		return nil, false, nil
	}
	return s.SearchExercises(ExerciseSearchOptions{
		Query:  vec,
		Mode:   mode,
		Limit:  limit,
		Offset: offset,
		SeedID: id,
	})
}

// RebuildEmbeddingStats recalcula las estadísticas del centro desde los vectores.
func (s *Store) RebuildEmbeddingStats() error {
	dim, _, err := s.embeddingConfigFromDB()
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(`SELECT embedding FROM exercise_vectors`)
	if err != nil {
		return err
	}
	stats := embeddingStats{sum: make([]float64, dim)}
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil {
			_ = rows.Close()
			return err
		}
		stats.add(decodeF32(blob), 1)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	return s.writeStats(stats.count, stats.sum)
}

// CountEmbedded devuelve cuántos ejercicios tienen vector vigente.
func (s *Store) CountEmbedded() (int, error) {
	var n int
	err := s.reader().QueryRow(`SELECT COUNT(*) FROM exercises WHERE embedded_hash != '' AND embedded_hash = content_hash`).Scan(&n)
	return n, err
}

package dump

import (
	"bytes"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type columnSpec struct {
	name string
	decl string
}

type tableSpec struct {
	name    string
	columns []columnSpec
	where   string
	orderBy string
}

// publicTables es la lista blanca de datos públicamente accesibles. Cualquier
// tabla o columna fuera de esta lista (sesiones, tokens, IPs, reportes,
// solicitudes, embeddings, etc.) queda excluida del dump.
var publicTables = []tableSpec{
	{
		name: "professors",
		columns: []columnSpec{
			{"id", "INTEGER"}, {"slug", "TEXT"}, {"name", "TEXT"}, {"verified", "INTEGER"},
			{"origin", "TEXT"}, {"misprofesores_id", "TEXT"}, {"created_at", "TEXT"},
		},
		orderBy: "id",
	},
	{
		name:    "subjects",
		columns: []columnSpec{{"id", "INTEGER"}, {"name", "TEXT"}},
		orderBy: "id",
	},
	{
		name:    "subject_aliases",
		columns: []columnSpec{{"alias_normalized", "TEXT"}, {"subject_id", "INTEGER"}},
		orderBy: "alias_normalized",
	},
	{
		name: "professor_subjects",
		columns: []columnSpec{
			{"professor_id", "INTEGER"}, {"subject_id", "INTEGER"},
			{"official_count", "INTEGER"}, {"review_count", "INTEGER"},
		},
		orderBy: "professor_id, subject_id",
	},
	{
		name: "courses",
		columns: []columnSpec{
			{"id", "INTEGER"}, {"professor_id", "INTEGER"}, {"subject", "TEXT"},
			{"group_name", "TEXT"}, {"semester", "TEXT"}, {"schedule", "TEXT"}, {"modality", "TEXT"},
		},
		orderBy: "id",
	},
	{
		name: "semesters",
		columns: []columnSpec{
			{"name", "TEXT"}, {"source_url", "TEXT"}, {"imported_at", "TEXT"}, {"is_active", "INTEGER"},
		},
		orderBy: "name",
	},
	{
		name: "class_sessions",
		columns: []columnSpec{
			{"id", "INTEGER"}, {"semester", "TEXT"}, {"room", "TEXT"}, {"day", "INTEGER"},
			{"start_min", "INTEGER"}, {"end_min", "INTEGER"}, {"subject", "TEXT"},
			{"group_name", "TEXT"}, {"teacher", "TEXT"}, {"modality", "TEXT"},
		},
		orderBy: "id",
	},
	{
		name:    "semester_rooms",
		columns: []columnSpec{{"semester", "TEXT"}, {"room", "TEXT"}},
		orderBy: "semester, room",
	},
	{
		name: "professor_sources",
		columns: []columnSpec{
			{"misprofesores_id", "TEXT"}, {"professor_id", "INTEGER"}, {"created_at", "TEXT"},
		},
		orderBy: "misprofesores_id",
	},
	{
		name: "reviews",
		columns: []columnSpec{
			{"id", "INTEGER"}, {"professor_id", "INTEGER"}, {"source", "TEXT"}, {"source_id", "TEXT"},
			{"source_url", "TEXT"}, {"rating", "INTEGER"}, {"difficulty", "INTEGER"},
			{"would_take_again", "INTEGER"}, {"comment", "TEXT"}, {"subject", "TEXT"},
			{"period", "TEXT"}, {"tags", "TEXT"}, {"alias", "TEXT"}, {"created_at", "TEXT"},
			{"imported_at", "TEXT"}, {"status", "TEXT"},
		},
		where:   "status = 'visible'",
		orderBy: "id",
	},
	{
		name: "aula_reports",
		columns: []columnSpec{
			{"id", "INTEGER"}, {"semester", "TEXT"}, {"room", "TEXT"}, {"day", "INTEGER"},
			{"start_min", "INTEGER"}, {"end_min", "INTEGER"}, {"note", "TEXT"}, {"status", "TEXT"},
			{"created_at", "TEXT"}, {"reviewed_at", "TEXT"},
		},
		where:   "status = 'approved'",
		orderBy: "id",
	},
	{
		name: "aula_occupancies",
		columns: []columnSpec{
			{"id", "INTEGER"}, {"semester", "TEXT"}, {"room", "TEXT"}, {"day", "INTEGER"},
			{"start_min", "INTEGER"}, {"end_min", "INTEGER"}, {"note", "TEXT"},
			{"created_at", "TEXT"}, {"updated_at", "TEXT"},
		},
		orderBy: "id",
	},
	{
		name: "exercises",
		columns: []columnSpec{
			{"id", "TEXT"}, {"external_id", "TEXT"}, {"typst", "TEXT"}, {"katex", "TEXT"},
			{"summary", "TEXT"}, {"pedagogical_json", "TEXT"}, {"authors", "TEXT"}, {"title", "TEXT"},
			{"edition", "TEXT"}, {"publisher", "TEXT"}, {"year", "INTEGER"}, {"locator", "TEXT"},
			{"url", "TEXT"}, {"license", "TEXT"}, {"license_url", "TEXT"},
			{"original_language", "TEXT"}, {"attribution", "TEXT"}, {"seccion", "TEXT"},
			{"capitulo", "TEXT"}, {"tipo_ejercicio", "TEXT"}, {"figures_json", "TEXT"},
			{"created_at", "TEXT"}, {"updated_at", "TEXT"},
		},
		orderBy: "id",
	},
	{
		name: "exercise_meta",
		columns: []columnSpec{
			{"exercise_id", "TEXT"}, {"dominio", "TEXT"}, {"dominio_label", "TEXT"},
			{"tema", "TEXT"}, {"tema_label", "TEXT"}, {"subtema", "TEXT"}, {"nivel", "TEXT"},
			{"nivel_label", "TEXT"}, {"tipo", "TEXT"}, {"tipo_label", "TEXT"},
			{"competencias", "TEXT"}, {"palabras_clave", "TEXT"}, {"sinonimos", "TEXT"},
			{"prerequisitos", "TEXT"}, {"etiquetas", "TEXT"}, {"autores", "TEXT"},
			{"titulo", "TEXT"}, {"editorial", "TEXT"}, {"licencia", "TEXT"}, {"idioma", "TEXT"},
			{"idioma_label", "TEXT"}, {"anio", "INTEGER"}, {"seccion", "TEXT"},
			{"capitulo", "TEXT"}, {"tipo_ejercicio", "TEXT"},
		},
		orderBy: "exercise_id",
	},
	{
		name: "exercise_numbers",
		columns: []columnSpec{
			{"exercise_id", "TEXT"}, {"numero", "TEXT"}, {"numero_normalizado", "TEXT"},
			{"orden", "INTEGER"},
		},
		orderBy: "exercise_id, orden, numero_normalizado",
	},
	{
		name: "exercise_references",
		columns: []columnSpec{
			{"id", "INTEGER"}, {"source_id", "TEXT"}, {"target_id", "TEXT"}, {"raw_text", "TEXT"},
			{"start_pos", "INTEGER"}, {"end_pos", "INTEGER"}, {"kind", "TEXT"},
			{"expected_titulo", "TEXT"}, {"expected_seccion", "TEXT"},
			{"expected_numero", "TEXT"}, {"created_at", "TEXT"},
		},
		orderBy: "id",
	},
	{
		name: "figures",
		columns: []columnSpec{
			{"id", "TEXT"}, {"file_name", "TEXT"}, {"mime", "TEXT"}, {"width", "INTEGER"},
			{"height", "INTEGER"}, {"bytes", "INTEGER"}, {"original_name", "TEXT"},
			{"created_at", "TEXT"},
		},
		orderBy: "id",
	},
}

// Snapshot es el resultado de un dump público: el SQL y las figuras.
type Snapshot struct {
	SQL     []byte
	Figures map[string][]byte // rutas relativas dentro del repo, p. ej. figuras/fig_x.webp
}

func quoteSQLString(v string) string {
	return "'" + strings.ReplaceAll(v, "'", "''") + "'"
}

func formatSQLValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case bool:
		if x {
			return "1"
		}
		return "0"
	case string:
		return quoteSQLString(x)
	case []byte:
		return "X'" + hex.EncodeToString(x) + "'"
	case time.Time:
		return quoteSQLString(x.UTC().Format(time.RFC3339))
	default:
		return quoteSQLString(fmt.Sprint(x))
	}
}

func tableDDL(t tableSpec) string {
	cols := make([]string, 0, len(t.columns))
	for _, c := range t.columns {
		cols = append(cols, c.name+" "+c.decl)
	}
	return "CREATE TABLE IF NOT EXISTS " + t.name + " (\n  " + strings.Join(cols, ",\n  ") + "\n);"
}

// BuildSnapshot genera un dump SQL determinista de los datos públicos y lee
// las figuras referenciadas desde el directorio de figuras.
func BuildSnapshot(db *sql.DB, figuresDir string) (*Snapshot, error) {
	var b bytes.Buffer
	b.WriteString("-- Dump público de Bisontontos (solo datos públicamente accesibles)\n")
	b.WriteString("PRAGMA foreign_keys=OFF;\nBEGIN TRANSACTION;\n")
	for _, t := range publicTables {
		b.WriteString("\n")
		b.WriteString(tableDDL(t))
		b.WriteString("\n")
		colNames := make([]string, len(t.columns))
		quoted := make([]string, len(t.columns))
		for i, c := range t.columns {
			colNames[i] = c.name
			quoted[i] = `"` + c.name + `"`
		}
		query := "SELECT " + strings.Join(quoted, ", ") + " FROM " + t.name
		if t.where != "" {
			query += " WHERE " + t.where
		}
		if t.orderBy != "" {
			query += " ORDER BY " + t.orderBy
		}
		rows, err := db.Query(query)
		if err != nil {
			return nil, fmt.Errorf("dump de tabla %s: %w", t.name, err)
		}
		values := make([]any, len(t.columns))
		ptrs := make([]any, len(t.columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		prefix := "INSERT INTO " + t.name + " (" + strings.Join(colNames, ", ") + ") VALUES ("
		for rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("dump de tabla %s: %w", t.name, err)
			}
			b.WriteString(prefix)
			for i, v := range values {
				if i > 0 {
					b.WriteString(", ")
				}
				b.WriteString(formatSQLValue(v))
			}
			b.WriteString(");\n")
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("dump de tabla %s: %w", t.name, err)
		}
		_ = rows.Close()
	}
	b.WriteString("\nCOMMIT;\n")

	snap := &Snapshot{SQL: b.Bytes(), Figures: map[string][]byte{}}
	if figuresDir == "" {
		return snap, nil
	}
	rows, err := db.Query(`SELECT file_name FROM figures ORDER BY file_name`)
	if err != nil {
		return nil, fmt.Errorf("dump de figuras: %w", err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("dump de figuras: %w", err)
		}
		if name == "" || strings.ContainsAny(name, "/\\") || name == "." || name == ".." {
			_ = rows.Close()
			return nil, fmt.Errorf("figura con nombre de archivo inválido: %q", name)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("dump de figuras: %w", err)
	}
	_ = rows.Close()
	sort.Strings(names)
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(figuresDir, name))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("leer figura %s: %w", name, err)
		}
		snap.Figures["figuras/"+name] = data
	}
	return snap, nil
}

package api

import (
	"encoding/json"
	"strings"

	"bisontontos/internal/store"
)

type subjectES struct {
	ID     int64  `json:"id"`
	Nombre string `json:"nombre"`
}

func subjectToES(s store.Subject) subjectES {
	return subjectES{ID: s.ID, Nombre: s.Name}
}

func subjectsToES(items []store.Subject) []subjectES {
	out := make([]subjectES, 0, len(items))
	for _, s := range items {
		out = append(out, subjectToES(s))
	}
	return out
}

type professorSubjectES struct {
	IDMateria    int64  `json:"id_materia"`
	Nombre       string `json:"nombre"`
	TotalOficial int    `json:"total_oficial"`
	TotalResenas int    `json:"total_resenas"`
	Inferida     bool   `json:"inferida"`
}

func professorSubjectToES(s store.ProfessorSubject) professorSubjectES {
	return professorSubjectES{
		IDMateria:    s.SubjectID,
		Nombre:       s.Name,
		TotalOficial: s.OfficialCount,
		TotalResenas: s.ReviewCount,
		Inferida:     s.Inferred,
	}
}

type courseES struct {
	ID              int64  `json:"id"`
	Materia         string `json:"materia"`
	MateriaCanonica string `json:"materia_canonica,omitempty"`
	Grupo           string `json:"grupo"`
	Semestre        string `json:"semestre"`
	Horario         string `json:"horario"`
	Modalidad       string `json:"modalidad"`
}

func courseToES(c store.Course) courseES {
	return courseES{
		ID: c.ID, Materia: c.Subject, MateriaCanonica: c.CanonicalSubject,
		Grupo: c.GroupName, Semestre: c.Semester, Horario: c.Schedule, Modalidad: c.Modality,
	}
}

type professorES struct {
	ID              int64                `json:"id"`
	Slug            string               `json:"slug"`
	Nombre          string               `json:"nombre"`
	Verificado      bool                 `json:"verificado"`
	Origen          string               `json:"origen"`
	MisProfesoresID string               `json:"misprofesores_id,omitempty"`
	CreadoEn        string               `json:"creado_en"`
	TotalResenas    int                  `json:"total_resenas"`
	Promedio        *float64             `json:"promedio"`
	TotalImportadas int                  `json:"total_importadas"`
	TotalLocales    int                  `json:"total_locales"`
	Cursos          []courseES           `json:"cursos,omitempty"`
	Materias        []professorSubjectES `json:"materias,omitempty"`
}

func professorToES(p *store.Professor) professorES {
	out := professorES{
		ID: p.ID, Slug: p.Slug, Nombre: p.Name, Verificado: p.Verified,
		Origen: p.Origin, MisProfesoresID: p.MisProfesoresID, CreadoEn: p.CreatedAt,
		TotalResenas: p.ReviewCount, Promedio: p.Average,
		TotalImportadas: p.ImportedCount, TotalLocales: p.LocalCount,
	}
	if len(p.Courses) > 0 {
		out.Cursos = make([]courseES, 0, len(p.Courses))
		for _, c := range p.Courses {
			out.Cursos = append(out.Cursos, courseToES(c))
		}
	}
	if len(p.Subjects) > 0 {
		out.Materias = make([]professorSubjectES, 0, len(p.Subjects))
		for _, s := range p.Subjects {
			out.Materias = append(out.Materias, professorSubjectToES(s))
		}
	}
	return out
}

type reviewES struct {
	ID              int64    `json:"id"`
	IDProfesor      int64    `json:"id_profesor"`
	NombreProfesor  string   `json:"nombre_profesor,omitempty"`
	SlugProfesor    string   `json:"slug_profesor,omitempty"`
	Origen          string   `json:"origen"`
	IDOrigen        string   `json:"id_origen,omitempty"`
	URLOrigen       string   `json:"url_origen,omitempty"`
	Calificacion    *int     `json:"calificacion"`
	Dificultad      *int     `json:"dificultad"`
	VolveriaATomar  *int     `json:"volveria_a_tomar"`
	Comentario      string   `json:"comentario"`
	Materia         string   `json:"materia"`
	MateriaCanonica string   `json:"materia_canonica,omitempty"`
	Periodo         string   `json:"periodo"`
	Etiquetas       []string `json:"etiquetas"`
	Alias           string   `json:"alias"`
	CreadoEn        string   `json:"creado_en"`
	ImportadoEn     *string  `json:"importado_en,omitempty"`
	Estado          string   `json:"estado"`
}

func reviewToES(r store.Review) reviewES {
	tags := r.Tags
	if tags == nil {
		tags = []string{}
	}
	return reviewES{
		ID: r.ID, IDProfesor: r.ProfessorID, NombreProfesor: r.ProfessorName,
		SlugProfesor: r.ProfessorSlug, Origen: r.Source, IDOrigen: r.SourceID,
		URLOrigen: r.SourceURL, Calificacion: r.Rating, Dificultad: r.Difficulty,
		VolveriaATomar: r.WouldTakeAgain, Comentario: r.Comment, Materia: r.Subject,
		MateriaCanonica: r.CanonicalSubject, Periodo: r.Period, Etiquetas: tags,
		Alias: r.Alias, CreadoEn: r.CreatedAt, ImportadoEn: r.ImportedAt, Estado: estadoResenaES(r.Status),
	}
}

func reviewsToES(items []store.Review) []reviewES {
	out := make([]reviewES, 0, len(items))
	for _, r := range items {
		out = append(out, reviewToES(r))
	}
	return out
}

type classSessionES struct {
	Aula      string `json:"aula"`
	Dia       int    `json:"dia"`
	InicioMin int    `json:"inicio_min"`
	FinMin    int    `json:"fin_min"`
	Materia   string `json:"materia"`
	Grupo     string `json:"grupo"`
	Profesor  string `json:"profesor"`
	Modalidad string `json:"modalidad"`
	Tipo      string `json:"tipo,omitempty"`
	Nota      string `json:"nota,omitempty"`
}

type aulasDataES struct {
	Disponible  bool             `json:"disponible"`
	Motivo      string           `json:"motivo,omitempty"`
	Semestre    string           `json:"semestre,omitempty"`
	URLFuente   string           `json:"url_fuente,omitempty"`
	ImportadoEn string           `json:"importado_en,omitempty"`
	Dias        []int            `json:"dias"`
	InicioMin   int              `json:"inicio_min"`
	FinMin      int              `json:"fin_min"`
	Aulas       []string         `json:"aulas"`
	Sesiones    []classSessionES `json:"sesiones"`
}

func aulasDataToES(d store.AulasData) aulasDataES {
	sesiones := make([]classSessionES, 0, len(d.Sessions))
	for _, s := range d.Sessions {
		sesiones = append(sesiones, classSessionES{
			Aula: s.Room, Dia: s.Day, InicioMin: s.StartMin, FinMin: s.EndMin,
			Materia: s.Subject, Grupo: s.GroupName, Profesor: s.Teacher,
			Modalidad: s.Modality, Tipo: s.Kind, Nota: s.Note,
		})
	}
	dias := d.Days
	if dias == nil {
		dias = []int{}
	}
	aulas := d.Rooms
	if aulas == nil {
		aulas = []string{}
	}
	return aulasDataES{
		Disponible: d.Available, Motivo: d.Reason, Semestre: d.Semester,
		URLFuente: d.SourceURL, ImportadoEn: d.ImportedAt, Dias: dias,
		InicioMin: d.StartMin, FinMin: d.EndMin, Aulas: aulas, Sesiones: sesiones,
	}
}

type exerciseMetadataES struct {
	Autores        string `json:"autores"`
	Titulo         string `json:"titulo"`
	Edicion        string `json:"edicion,omitempty"`
	Editorial      string `json:"editorial,omitempty"`
	Anio           int    `json:"anio"`
	Ubicacion      string `json:"ubicacion"`
	URL            string `json:"url,omitempty"`
	Licencia       string `json:"licencia"`
	URLLicencia    string `json:"url_licencia"`
	IdiomaOriginal string `json:"idioma_original"`
	Atribucion     string `json:"atribucion"`
}

func metadataToES(m store.ExerciseMetadata) exerciseMetadataES {
	return exerciseMetadataES{
		Autores: m.Authors, Titulo: m.Title, Edicion: m.Edition, Editorial: m.Publisher,
		Anio: m.Year, Ubicacion: m.Locator, URL: m.URL, Licencia: m.License,
		URLLicencia: m.LicenseURL, IdiomaOriginal: m.OriginalLanguage, Atribucion: m.Attribution,
	}
}

func metadataFromES(m exerciseMetadataES) store.ExerciseMetadata {
	return store.ExerciseMetadata{
		Authors: m.Autores, Title: m.Titulo, Edition: m.Edicion, Publisher: m.Editorial,
		Year: m.Anio, Locator: m.Ubicacion, URL: m.URL, License: m.Licencia,
		LicenseURL: m.URLLicencia, OriginalLanguage: m.IdiomaOriginal, Attribution: m.Atribucion,
	}
}

type exerciseIdentificationES struct {
	NumerosEjercicio []string `json:"numeros_ejercicio"`
	Seccion          string   `json:"seccion"`
	Capitulo         string   `json:"capitulo"`
	TipoEjercicio    string   `json:"tipo_ejercicio"`
}

func identificationToES(i store.ExerciseIdentification) exerciseIdentificationES {
	nums := append([]string{}, i.NumerosEjercicio...)
	return exerciseIdentificationES{
		NumerosEjercicio: nums,
		Seccion:          i.Seccion,
		Capitulo:         i.Capitulo,
		TipoEjercicio:    i.TipoEjercicio,
	}
}

func identificationFromES(i exerciseIdentificationES) store.ExerciseIdentification {
	return store.ExerciseIdentification{
		NumerosEjercicio: append([]string{}, i.NumerosEjercicio...),
		Seccion:          i.Seccion,
		Capitulo:         i.Capitulo,
		TipoEjercicio:    i.TipoEjercicio,
	}
}

type exerciseReferenceES struct {
	Texto                   string   `json:"texto"`
	Inicio                  int      `json:"inicio"`
	Fin                     int      `json:"fin"`
	Origen                  string   `json:"origen"`
	DestinoID               string   `json:"destino_id,omitempty"`
	DestinoIDExterno        string   `json:"destino_id_externo,omitempty"`
	DestinoTitulo           string   `json:"destino_titulo,omitempty"`
	DestinoNumerosEjercicio []string `json:"destino_numeros_ejercicio,omitempty"`
	DestinoSeccion          string   `json:"destino_seccion,omitempty"`
	DestinoCapitulo         string   `json:"destino_capitulo,omitempty"`
	DestinoTipoEjercicio    string   `json:"destino_tipo_ejercicio,omitempty"`
}

type exerciseRelatedES struct {
	ID               string   `json:"id"`
	IDExterno        string   `json:"id_externo,omitempty"`
	Titulo           string   `json:"titulo"`
	NumerosEjercicio []string `json:"numeros_ejercicio"`
	Seccion          string   `json:"seccion"`
	Capitulo         string   `json:"capitulo"`
	TipoEjercicio    string   `json:"tipo_ejercicio"`
}

type exerciseFigureES struct {
	ID       string `json:"id"`
	FiguraID string `json:"figura_id,omitempty"`
	URL      string `json:"url"`
	Alt      string `json:"alt"`
	Leyenda  string `json:"leyenda,omitempty"`
}

func figuresToES(figs []store.ExerciseFigure) []exerciseFigureES {
	out := make([]exerciseFigureES, 0, len(figs))
	for _, f := range figs {
		out = append(out, exerciseFigureES{
			ID: f.ID, FiguraID: f.FigureID, URL: f.URL, Alt: f.Alt, Leyenda: f.Caption,
		})
	}
	return out
}

func figuresFromES(figs []exerciseFigureES) []store.ExerciseFigure {
	out := make([]store.ExerciseFigure, 0, len(figs))
	for _, f := range figs {
		out = append(out, store.ExerciseFigure{
			ID: f.ID, FigureID: f.FiguraID, URL: f.URL, Alt: f.Alt, Caption: f.Leyenda,
		})
	}
	return out
}

type exerciseES struct {
	ID             string                   `json:"id"`
	IDExterno      string                   `json:"id_externo,omitempty"`
	Typst          string                   `json:"typst"`
	Katex          string                   `json:"katex"`
	Resumen        string                   `json:"resumen"`
	Pedagogico     json.RawMessage          `json:"pedagogico"`
	Identificacion exerciseIdentificationES `json:"identificacion"`
	Metadatos      exerciseMetadataES       `json:"metadatos"`
	Referencias    []exerciseReferenceES    `json:"referencias"`
	Relacionados   []exerciseRelatedES      `json:"relacionados"`
	Figuras        []exerciseFigureES       `json:"figuras"`
	Embebido       bool                     `json:"embebido"`
	CreadoEn       string                   `json:"creado_en"`
	ActualizadoEn  string                   `json:"actualizado_en"`
}

type exerciseResultES struct {
	exerciseES
	Distancia float64 `json:"distancia"`
	Similitud float64 `json:"similitud"`
}

func exerciseToES(ex store.Exercise) exerciseES {
	ped := ex.Pedagogical
	if len(ped) == 0 {
		ped = json.RawMessage(`{}`)
	}
	refs := make([]exerciseReferenceES, 0, len(ex.References))
	for _, r := range ex.References {
		refs = append(refs, exerciseReferenceES{
			Texto: r.Texto, Inicio: r.Inicio, Fin: r.Fin, Origen: r.Origen,
			DestinoID: r.DestinoID, DestinoIDExterno: r.DestinoIDExterno,
			DestinoTitulo: r.DestinoTitulo, DestinoNumerosEjercicio: r.DestinoNumerosEjercicio,
			DestinoSeccion: r.DestinoSeccion, DestinoCapitulo: r.DestinoCapitulo,
			DestinoTipoEjercicio: r.DestinoTipoEjercicio,
		})
	}
	related := make([]exerciseRelatedES, 0, len(ex.Related))
	for _, r := range ex.Related {
		related = append(related, exerciseRelatedES{
			ID: r.ID, IDExterno: r.ExternalID, Titulo: r.Title,
			NumerosEjercicio: r.NumerosEjercicio, Seccion: r.Seccion,
			Capitulo: r.Capitulo, TipoEjercicio: r.TipoEjercicio,
		})
	}
	return exerciseES{
		ID: ex.ID, IDExterno: ex.ExternalID, Typst: ex.Typst, Katex: ex.Katex,
		Resumen: ex.Summary, Pedagogico: ped,
		Identificacion: identificationToES(ex.Identification),
		Metadatos:      metadataToES(ex.Metadata), Referencias: refs,
		Relacionados: related, Figuras: figuresToES(ex.Figures),
		Embebido: ex.Embedded, CreadoEn: ex.CreatedAt, ActualizadoEn: ex.UpdatedAt,
	}
}

func exerciseResultToES(r store.ExerciseResult) exerciseResultES {
	return exerciseResultES{
		exerciseES: exerciseToES(r.Exercise),
		Distancia:  r.Distance, Similitud: r.Similarity,
	}
}

func exerciseResultsToES(items []store.ExerciseResult) []exerciseResultES {
	out := make([]exerciseResultES, 0, len(items))
	for _, it := range items {
		out = append(out, exerciseResultToES(it))
	}
	return out
}

type exerciseMetadataInputES struct {
	Autores        string `json:"autores"`
	Titulo         string `json:"titulo"`
	Edicion        string `json:"edicion"`
	Editorial      string `json:"editorial"`
	Anio           int    `json:"anio"`
	Ubicacion      string `json:"ubicacion"`
	URL            string `json:"url"`
	Licencia       string `json:"licencia"`
	URLLicencia    string `json:"url_licencia"`
	IdiomaOriginal string `json:"idioma_original"`
	Atribucion     string `json:"atribucion"`
}

type exerciseInputES struct {
	IDExterno      string                   `json:"id_externo"`
	Typst          string                   `json:"typst"`
	Katex          string                   `json:"katex"`
	Resumen        string                   `json:"resumen"`
	Pedagogico     json.RawMessage          `json:"pedagogico"`
	Identificacion exerciseIdentificationES `json:"identificacion"`
	Figuras        []exerciseFigureES       `json:"figuras"`
	Metadatos      exerciseMetadataInputES  `json:"metadatos"`
}

func exerciseInputFromES(in exerciseInputES) store.ExerciseInput {
	return store.ExerciseInput{
		ExternalID: in.IDExterno, Typst: in.Typst, Katex: in.Katex, Summary: in.Resumen,
		Pedagogical:    in.Pedagogico,
		Identification: identificationFromES(in.Identificacion),
		Figures:        figuresFromES(in.Figuras),
		Metadata: metadataFromES(exerciseMetadataES{
			Autores: in.Metadatos.Autores, Titulo: in.Metadatos.Titulo,
			Edicion: in.Metadatos.Edicion, Editorial: in.Metadatos.Editorial,
			Anio: in.Metadatos.Anio, Ubicacion: in.Metadatos.Ubicacion,
			URL: in.Metadatos.URL, Licencia: in.Metadatos.Licencia,
			URLLicencia: in.Metadatos.URLLicencia, IdiomaOriginal: in.Metadatos.IdiomaOriginal,
			Atribucion: in.Metadatos.Atribucion,
		}),
	}
}

func parseListParam(raw []string) []string {
	var out []string
	for _, value := range raw {
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

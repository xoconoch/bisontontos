package api

import (
	"strings"

	"bisontontos/internal/store"
)

func estadoResenaES(status string) string {
	if status == "hidden" {
		return "oculta"
	}
	return "visible"
}

func estadoResenaStore(estado string) (string, bool) {
	switch estado {
	case "visible":
		return "visible", true
	case "oculta":
		return "hidden", true
	default:
		return "", false
	}
}

func estadoReporteES(status string) string {
	if status == "resolved" {
		return "resuelto"
	}
	return "abierto"
}

func estadoReporteStore(estado string) (string, bool) {
	switch estado {
	case "abierto":
		return "open", true
	case "resuelto":
		return "resolved", true
	default:
		return "", false
	}
}

func estadoSolicitudES(status string) string {
	if status == "resolved" {
		return "resuelta"
	}
	return "abierta"
}

func estadoSolicitudStore(estado string) (string, bool) {
	switch estado {
	case "abierta":
		return "open", true
	case "resuelta":
		return "resolved", true
	default:
		return "", false
	}
}

func estadoVinculacionES(status string) string {
	switch status {
	case "resolved":
		return "aceptada"
	case "dismissed":
		return "descartada"
	default:
		return "pendiente"
	}
}

func estadoAulaReporteES(status string) string {
	switch status {
	case "approved":
		return "aprobado"
	case "rejected":
		return "rechazado"
	default:
		return "pendiente"
	}
}

func estadoAulaReporteStore(estado string) (string, bool) {
	switch estado {
	case "pendiente":
		return "pending", true
	case "aprobado":
		return "approved", true
	case "rechazado":
		return "rejected", true
	default:
		return "", false
	}
}

type adminSubjectES struct {
	ID                int64    `json:"id"`
	Nombre            string   `json:"nombre"`
	NombreNormalizado string   `json:"nombre_normalizado"`
	Profesores        int      `json:"profesores"`
	Cursos            int      `json:"cursos"`
	Alias             []string `json:"alias"`
}

func adminSubjectToES(s store.AdminSubject) adminSubjectES {
	aliases := s.Aliases
	if aliases == nil {
		aliases = []string{}
	}
	return adminSubjectES{
		ID: s.ID, Nombre: s.Name, NombreNormalizado: s.NormalizedName,
		Profesores: s.ProfessorCount, Cursos: s.CourseCount, Alias: aliases,
	}
}

type reportES struct {
	ID       int64  `json:"id"`
	IDResena int64  `json:"id_resena"`
	Motivo   string `json:"motivo"`
	Detalles string `json:"detalles"`
	CreadoEn string `json:"creado_en"`
	Estado   string `json:"estado"`
}

func reportToES(r store.Report) reportES {
	return reportES{
		ID: r.ID, IDResena: r.ReviewID, Motivo: r.Reason, Detalles: r.Details,
		CreadoEn: r.CreatedAt, Estado: estadoReporteES(r.Status),
	}
}

type requestES struct {
	ID         int64  `json:"id"`
	IDProfesor *int64 `json:"id_profesor,omitempty"`
	Nombre     string `json:"nombre"`
	Correo     string `json:"correo"`
	Mensaje    string `json:"mensaje"`
	CreadoEn   string `json:"creado_en"`
	Estado     string `json:"estado"`
}

func requestToES(r store.Request) requestES {
	return requestES{
		ID: r.ID, IDProfesor: r.ProfessorID, Nombre: r.Name, Correo: r.Email,
		Mensaje: r.Message, CreadoEn: r.CreatedAt, Estado: estadoSolicitudES(r.Status),
	}
}

type pendingLinkES struct {
	ID              int64   `json:"id"`
	IDMisProfesores string  `json:"id_misprofesores"`
	Candidato       string  `json:"candidato"`
	IDProfesor      *int64  `json:"id_profesor,omitempty"`
	Puntaje         float64 `json:"puntaje"`
	Motivo          string  `json:"motivo"`
	Estado          string  `json:"estado"`
	CreadoEn        string  `json:"creado_en"`
}

func pendingLinkToES(p store.PendingLink) pendingLinkES {
	return pendingLinkES{
		ID: p.ID, IDMisProfesores: p.MisProfesoresID, Candidato: p.CandidateName,
		IDProfesor: p.ProfessorID, Puntaje: p.Score, Motivo: p.Reason,
		Estado: estadoVinculacionES(p.Status), CreadoEn: p.CreatedAt,
	}
}

type semesterES struct {
	Nombre      string `json:"nombre"`
	URLFuente   string `json:"url_fuente,omitempty"`
	ImportadoEn string `json:"importado_en,omitempty"`
	Activo      bool   `json:"activo"`
	Sesiones    int    `json:"sesiones"`
	Aulas       int    `json:"aulas"`
}

func semesterToES(s store.Semester) semesterES {
	return semesterES{
		Nombre: s.Name, URLFuente: sanitizeSourceURL(s.SourceURL), ImportadoEn: s.ImportedAt,
		Activo: s.IsActive, Sesiones: s.Sessions, Aulas: s.Rooms,
	}
}

func semestersToES(items []store.Semester) []semesterES {
	out := make([]semesterES, 0, len(items))
	for _, s := range items {
		out = append(out, semesterToES(s))
	}
	return out
}

type aulaReportES struct {
	ID                  int64  `json:"id"`
	Semestre            string `json:"semestre"`
	Aula                string `json:"aula"`
	Dia                 int    `json:"dia"`
	InicioMin           int    `json:"inicio_min"`
	FinMin              int    `json:"fin_min"`
	Nota                string `json:"nota"`
	Estado              string `json:"estado"`
	CreadoEn            string `json:"creado_en"`
	RevisadoEn          string `json:"revisado_en,omitempty"`
	AdvertenciaTraslape string `json:"advertencia_traslape,omitempty"`
}

func aulaReportToES(r store.AulaReport) aulaReportES {
	return aulaReportES{
		ID: r.ID, Semestre: r.Semester, Aula: r.Room, Dia: r.Day,
		InicioMin: r.StartMin, FinMin: r.EndMin, Nota: r.Note,
		Estado: estadoAulaReporteES(r.Status), CreadoEn: r.CreatedAt,
		RevisadoEn: r.ReviewedAt, AdvertenciaTraslape: r.OverlapWarning,
	}
}

type aulaOccupancyES struct {
	ID                  int64  `json:"id"`
	Semestre            string `json:"semestre"`
	Aula                string `json:"aula"`
	Dia                 int    `json:"dia"`
	InicioMin           int    `json:"inicio_min"`
	FinMin              int    `json:"fin_min"`
	Nota                string `json:"nota"`
	IDReporte           *int64 `json:"id_reporte,omitempty"`
	CreadoEn            string `json:"creado_en"`
	ActualizadoEn       string `json:"actualizado_en"`
	AdvertenciaTraslape string `json:"advertencia_traslape,omitempty"`
}

func aulaOccupancyToES(o store.AulaOccupancy) aulaOccupancyES {
	return aulaOccupancyES{
		ID: o.ID, Semestre: o.Semester, Aula: o.Room, Dia: o.Day,
		InicioMin: o.StartMin, FinMin: o.EndMin, Nota: o.Note,
		IDReporte: o.ReportID, CreadoEn: o.CreatedAt, ActualizadoEn: o.UpdatedAt,
		AdvertenciaTraslape: o.OverlapWarn,
	}
}

type aulaScheduleMetaES struct {
	Semestre   string   `json:"semestre"`
	Disponible bool     `json:"disponible"`
	Aulas      []string `json:"aulas"`
	Dias       []int    `json:"dias"`
	InicioMin  int      `json:"inicio_min"`
	FinMin     int      `json:"fin_min"`
}

func aulaScheduleMetaToES(m store.AulaScheduleMeta) aulaScheduleMetaES {
	rooms := m.Rooms
	if rooms == nil {
		rooms = []string{}
	}
	days := m.Days
	if days == nil {
		days = []int{}
	}
	return aulaScheduleMetaES{
		Semestre: m.Semester, Disponible: m.Available, Aulas: rooms,
		Dias: days, InicioMin: m.StartMin, FinMin: m.EndMin,
	}
}

type securityEventES struct {
	ID       int64  `json:"id"`
	Tipo     string `json:"tipo"`
	Actor    string `json:"actor"`
	IPHash   string `json:"ip_hash,omitempty"`
	Detalle  string `json:"detalle"`
	CreadoEn string `json:"creado_en"`
}

func securityEventToES(e store.SecurityEvent) securityEventES {
	return securityEventES{
		ID: e.ID, Tipo: e.Kind, Actor: e.Actor, IPHash: e.IPHash,
		Detalle: e.Detail, CreadoEn: e.CreatedAt,
	}
}

type apiTokenES struct {
	ID          int64  `json:"id"`
	Nombre      string `json:"nombre"`
	Scopes      string `json:"scopes"`
	CreadoEn    string `json:"creado_en"`
	UltimoUsoEn string `json:"ultimo_uso_en,omitempty"`
	RevocadoEn  string `json:"revocado_en,omitempty"`
}

func apiTokenToES(t store.APIToken) apiTokenES {
	return apiTokenES{
		ID: t.ID, Nombre: t.Name, Scopes: t.Scopes, CreadoEn: t.CreatedAt,
		UltimoUsoEn: t.LastUsedAt, RevocadoEn: t.RevokedAt,
	}
}

type bitacoraES struct {
	ID       int64  `json:"id"`
	Tipo     string `json:"tipo"`
	Resumen  string `json:"resumen"`
	CreadoEn string `json:"creado_en"`
}

func kindToES(kind string) string {
	return strings.ReplaceAll(kind, " ", "_")
}

func bitacoraFromMap(m map[string]any) bitacoraES {
	id, _ := m["id"].(int64)
	kind, _ := m["kind"].(string)
	summary, _ := m["summary"].(string)
	created, _ := m["created_at"].(string)
	return bitacoraES{ID: id, Tipo: kindToES(kind), Resumen: summary, CreadoEn: created}
}

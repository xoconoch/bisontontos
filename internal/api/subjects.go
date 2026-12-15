package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"bisontontos/internal/store"
)

func (s *Server) handleAdminSubjects(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListAdminSubjects()
	if err != nil {
		writeErr(w, 500, "error al listar materias")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAdminCreateSubject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string   `json:"name"`
		Aliases []string `json:"aliases"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	name := cleanText(body.Name)
	if name == "" || len([]rune(name)) > 200 {
		writeErr(w, 400, "nombre de materia inválido")
		return
	}
	aliases := make([]string, 0, len(body.Aliases))
	for _, raw := range body.Aliases {
		alias := cleanText(raw)
		if alias == "" {
			continue
		}
		if len([]rune(alias)) > 200 {
			writeErr(w, 400, "una variante es demasiado larga")
			return
		}
		aliases = append(aliases, alias)
	}
	subject, err := s.Store.CreateSubject(name, aliases)
	if err != nil {
		if errors.Is(err, store.ErrSubjectExists) || errors.Is(err, store.ErrSubjectAliasExists) {
			writeErr(w, 409, err.Error())
			return
		}
		if strings.Contains(err.Error(), "inválido") {
			writeErr(w, 400, err.Error())
			return
		}
		writeErr(w, 500, "no se pudo crear la materia")
		return
	}
	s.Store.LogImport("materias manuales", "materia creada manualmente: "+subject.Name)
	writeJSON(w, 201, map[string]any{"ok": true, "subject": subject})
}

func (s *Server) handleAdminMergeSubjects(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SourceID int64 `json:"source_id"`
		TargetID int64 `json:"target_id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.SourceID <= 0 || body.TargetID <= 0 {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	if body.SourceID == body.TargetID {
		writeErr(w, 400, "no puedes mezclar una materia consigo misma")
		return
	}
	if err := s.Store.MergeSubjects(body.SourceID, body.TargetID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "materia no encontrada")
			return
		}
		writeErr(w, 500, "no se pudieron mezclar las materias")
		return
	}
	s.Store.LogImport("materias mezcladas", "mezcla de materias aplicada; la variante se conservará en futuras importaciones")
	writeJSON(w, 200, map[string]any{"ok": true})
}

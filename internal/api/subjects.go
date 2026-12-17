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
	out := make([]adminSubjectES, 0, len(items))
	for _, it := range items {
		out = append(out, adminSubjectToES(it))
	}
	writeJSON(w, 200, map[string]any{"elementos": out})
}

func (s *Server) handleAdminCreateSubject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Nombre string   `json:"nombre"`
		Alias  []string `json:"alias"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, 400, "solicitud inválida")
		return
	}
	name := cleanText(body.Nombre)
	if name == "" || len([]rune(name)) > 200 {
		writeValidation(w, 400, map[string]string{"nombre": "inválido"}, "nombre de materia inválido")
		return
	}
	aliases := make([]string, 0, len(body.Alias))
	for _, raw := range body.Alias {
		alias := cleanText(raw)
		if alias == "" {
			continue
		}
		if len([]rune(alias)) > 200 {
			writeValidation(w, 400, map[string]string{"alias": "una variante es demasiado larga"}, "alias inválido")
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
			writeValidation(w, 400, map[string]string{"nombre": err.Error()}, err.Error())
			return
		}
		writeErr(w, 500, "no se pudo crear la materia")
		return
	}
	s.Store.LogImport("materias manuales", "materia creada manualmente: "+subject.Name)
	items, err := s.Store.ListAdminSubjects()
	if err == nil {
		for _, it := range items {
			if it.ID == subject.ID {
				writeJSON(w, 201, adminSubjectToES(it))
				return
			}
		}
	}
	writeJSON(w, 201, adminSubjectES{ID: subject.ID, Nombre: subject.Name, Alias: []string{}})
}

func (s *Server) handleAdminMergeSubjects(w http.ResponseWriter, r *http.Request) {
	sourceID, ok := parseIDParam(r, "id")
	if !ok {
		writeValidation(w, 400, map[string]string{"id": "inválido"}, "id inválido")
		return
	}
	var body struct {
		HaciaID int64 `json:"hacia_id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.HaciaID <= 0 {
		writeValidation(w, 400, map[string]string{"hacia_id": "es obligatorio"}, "solicitud inválida")
		return
	}
	if body.HaciaID == sourceID {
		writeErr(w, 422, "no puedes fusionar una materia consigo misma")
		return
	}
	if err := s.Store.MergeSubjects(sourceID, body.HaciaID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, 404, "materia no encontrada")
			return
		}
		writeErr(w, 500, "no se pudieron fusionar las materias")
		return
	}
	s.Store.LogImport("materias mezcladas", "mezcla de materias aplicada; la variante se conservará en futuras importaciones")
	items, err := s.Store.ListAdminSubjects()
	if err != nil {
		writeErr(w, 200, "materias fusionadas")
		return
	}
	for _, it := range items {
		if it.ID == body.HaciaID {
			writeJSON(w, 200, adminSubjectToES(it))
			return
		}
	}
	writeErr(w, 404, "materia de destino no encontrada")
}

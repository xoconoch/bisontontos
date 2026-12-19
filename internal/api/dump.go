package api

import (
	"errors"
	"log"
	"net/http"

	"bisontontos/internal/dump"
)

func (s *Server) handleAdminDump(w http.ResponseWriter, r *http.Request) {
	if s.Dump == nil || !s.Dump.Enabled() {
		writeErrCode(w, http.StatusServiceUnavailable, "dump_deshabilitado",
			"configura DUMP_REPO y DUMP_TOKEN para habilitar el dump público")
		return
	}
	res, err := s.Dump.Run(r.Context())
	if err != nil {
		if errors.Is(err, dump.ErrBusy) {
			writeErrCode(w, http.StatusConflict, "dump_en_curso", "ya hay un dump en curso")
			return
		}
		log.Printf("dump público falló: %v", err)
		writeErrCode(w, http.StatusBadGateway, "dump_fallido", "no se pudo subir el dump: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

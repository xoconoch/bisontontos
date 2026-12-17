package api

import (
	"net/http"
	"strconv"
	"strings"
)

type apiErrorBody struct {
	Codigo  string            `json:"codigo"`
	Mensaje string            `json:"mensaje"`
	Campos  map[string]string `json:"campos,omitempty"`
}

type apiErrorResponse struct {
	Error apiErrorBody `json:"error"`
}

func errorCodeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return "validacion"
	case http.StatusUnauthorized:
		return "no_autenticado"
	case http.StatusForbidden:
		return "sin_permiso"
	case http.StatusNotFound:
		return "no_encontrado"
	case http.StatusConflict:
		return "conflicto"
	case http.StatusRequestEntityTooLarge:
		return "payload_grande"
	case http.StatusTooManyRequests:
		return "limite_excedido"
	default:
		if status >= 500 {
			return "error_interno"
		}
		return "regla_negocio"
	}
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	if code == "" {
		code = errorCodeForStatus(status)
	}
	writeJSON(w, status, apiErrorResponse{Error: apiErrorBody{Codigo: code, Mensaje: message}})
}

func writeErr(w http.ResponseWriter, status int, message string) {
	writeAPIError(w, status, errorCodeForStatus(status), message)
}

func writeErrCode(w http.ResponseWriter, status int, code, message string) {
	writeAPIError(w, status, code, message)
}

func writeValidation(w http.ResponseWriter, status int, campos map[string]string, message string) {
	if message == "" {
		message = "revisa los campos marcados"
	}
	writeJSON(w, status, apiErrorResponse{Error: apiErrorBody{
		Codigo: "validacion", Mensaje: message, Campos: campos,
	}})
}

func parsePagination(r *http.Request, defaultLimit, maxLimit int) (page, limit, offset int) {
	q := r.URL.Query()
	page, _ = strconv.Atoi(q.Get("pagina"))
	if page < 1 {
		page = 1
	}
	limit, _ = strconv.Atoi(q.Get("limite"))
	if limit <= 0 {
		limit = defaultLimit
	}
	if maxLimit > 0 && limit > maxLimit {
		limit = maxLimit
	}
	return page, limit, (page - 1) * limit
}

func searchParam(r *http.Request) string {
	return strings.TrimSpace(r.URL.Query().Get("buscar"))
}

// Package handler содержит HTTP-обработчики: разбор запросов, вызов сервисов,
// формирование JSON-ответов. Здесь — общие помощники для ответов.
package handler

import (
	"encoding/json"
	"net/http"
)

// errorResponse — единый формат тела ошибки для всего API.
type errorResponse struct {
	Error string `json:"error"`
}

// writeJSON сериализует payload в JSON и отправляет с указанным статусом.
func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if payload != nil {
		_ = json.NewEncoder(w).Encode(payload)
	}
}

// writeError отправляет ошибку в едином формате {"error": "..."}.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

// decodeJSON читает тело запроса в dst. При ошибке сам отправляет 400
// и возвращает false — тогда handler'у достаточно сделать `return`.
//
// DisallowUnknownFields включает строгий режим: запрос с лишними/незнакомыми
// полями будет отклонён (защита от опечаток и подозрительных данных).
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный JSON: "+err.Error())
		return false
	}
	return true
}

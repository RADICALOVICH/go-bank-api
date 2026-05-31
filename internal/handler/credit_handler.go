package handler

import (
	"errors"
	"net/http"

	"bankapi/internal/middleware"
	"bankapi/internal/models"
	"bankapi/internal/repository"
	"bankapi/internal/service"
)

// CreditHandler обрабатывает защищённые эндпоинты кредитов.
type CreditHandler struct {
	credits *service.CreditService
}

// NewCreditHandler создаёт handler поверх сервиса кредитов.
func NewCreditHandler(credits *service.CreditService) *CreditHandler {
	return &CreditHandler{credits: credits}
}

// Issue — POST /credits: оформить кредит на свой счёт.
func (h *CreditHandler) Issue(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "не удалось определить пользователя")
		return
	}

	var req models.CreateCreditRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	credit, err := h.credits.Issue(userID, req.AccountID, req.Amount, req.TermMonths)
	if err != nil {
		writeCreditError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, credit)
}

// Schedule — GET /credits/{creditId}/schedule: график платежей по кредиту.
func (h *CreditHandler) Schedule(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "не удалось определить пользователя")
		return
	}

	creditID, err := idFromPath(r, "creditId")
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректный id кредита")
		return
	}

	schedule, err := h.credits.Schedule(userID, creditID)
	if err != nil {
		writeCreditError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, schedule)
}

// writeCreditError переводит доменные ошибки кредитов в HTTP-статусы.
func writeCreditError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeError(w, http.StatusNotFound, "кредит не найден")
	case errors.Is(err, service.ErrForbidden):
		writeError(w, http.StatusForbidden, "ресурс принадлежит другому пользователю")
	default:
		// Сюда попадает в т.ч. недоступность ЦБ РФ.
		writeError(w, http.StatusInternalServerError, "не удалось выполнить операцию по кредиту")
	}
}

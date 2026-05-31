package handler

import (
	"errors"
	"net/http"

	"bankapi/internal/middleware"
	"bankapi/internal/models"
	"bankapi/internal/repository"
	"bankapi/internal/service"
)

// CardHandler обрабатывает защищённые эндпоинты работы с картами.
type CardHandler struct {
	cards *service.CardService
}

// NewCardHandler создаёт handler поверх сервиса карт.
func NewCardHandler(cards *service.CardService) *CardHandler {
	return &CardHandler{cards: cards}
}

// Issue — POST /cards: выпустить карту для своего счёта.
func (h *CardHandler) Issue(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "не удалось определить пользователя")
		return
	}

	var req models.CreateCardRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	card, err := h.cards.Issue(userID, req.AccountID)
	if err != nil {
		writeCardError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, card)
}

// List — GET /accounts/{id}/cards: маскированный список карт счёта.
func (h *CardHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "не удалось определить пользователя")
		return
	}

	accountID, err := idFromPath(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректный id счёта")
		return
	}

	cards, err := h.cards.List(userID, accountID)
	if err != nil {
		writeCardError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cards)
}

// Get — GET /cards/{id}: одна карта с полным расшифрованным номером.
func (h *CardHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "не удалось определить пользователя")
		return
	}

	cardID, err := idFromPath(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "некорректный id карты")
		return
	}

	card, err := h.cards.Get(userID, cardID)
	if err != nil {
		writeCardError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}

// writeCardError переводит доменные ошибки карт в HTTP-статусы.
func writeCardError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeError(w, http.StatusNotFound, "не найдено")
	case errors.Is(err, service.ErrForbidden):
		writeError(w, http.StatusForbidden, "ресурс принадлежит другому пользователю")
	case errors.Is(err, service.ErrCardIntegrity):
		writeError(w, http.StatusInternalServerError, "нарушена целостность данных карты")
	default:
		writeError(w, http.StatusInternalServerError, "операция не выполнена")
	}
}

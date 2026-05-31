package handler

import (
	"errors"
	"net/http"
	"strconv"

	"bankapi/internal/middleware"
	"bankapi/internal/repository"
	"bankapi/internal/service"
)

// AnalyticsHandler обрабатывает эндпоинты аналитики.
type AnalyticsHandler struct {
	analytics *service.AnalyticsService
}

// NewAnalyticsHandler создаёт handler поверх сервиса аналитики.
func NewAnalyticsHandler(analytics *service.AnalyticsService) *AnalyticsHandler {
	return &AnalyticsHandler{analytics: analytics}
}

// Overview — GET /analytics: доходы/расходы за месяц + кредитная нагрузка.
func (h *AnalyticsHandler) Overview(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "не удалось определить пользователя")
		return
	}

	result, err := h.analytics.Overview(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось собрать аналитику")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// Predict — GET /accounts/{id}/predict?days=N: прогноз баланса на N дней.
func (h *AnalyticsHandler) Predict(w http.ResponseWriter, r *http.Request) {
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

	// days из query-параметра; по умолчанию 30.
	days := 30
	if raw := r.URL.Query().Get("days"); raw != "" {
		days, err = strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "некорректный параметр days")
			return
		}
	}

	prediction, err := h.analytics.Predict(userID, accountID, days)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidDays):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, repository.ErrNotFound):
			writeError(w, http.StatusNotFound, "счёт не найден")
		case errors.Is(err, service.ErrForbidden):
			writeError(w, http.StatusForbidden, "счёт принадлежит другому пользователю")
		default:
			writeError(w, http.StatusInternalServerError, "не удалось построить прогноз")
		}
		return
	}
	writeJSON(w, http.StatusOK, prediction)
}

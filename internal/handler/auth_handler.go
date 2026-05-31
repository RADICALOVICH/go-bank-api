package handler

import (
	"errors"
	"net/http"

	"bankapi/internal/models"
	"bankapi/internal/repository"
	"bankapi/internal/service"
)

// AuthHandler обрабатывает публичные эндпоинты /register и /login.
type AuthHandler struct {
	auth *service.AuthService
}

// NewAuthHandler создаёт handler поверх сервиса аутентификации.
func NewAuthHandler(auth *service.AuthService) *AuthHandler {
	return &AuthHandler{auth: auth}
}

// Register — POST /register: регистрация нового пользователя.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	// 1. Распарсить тело запроса (decodeJSON сам ответит 400 при ошибке).
	var req models.RegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	// 2. Провалидировать формат полей.
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// 3. Вызвать бизнес-логику.
	user, err := h.auth.Register(req)
	if err != nil {
		// email/username занят → 409 Conflict.
		if errors.Is(err, repository.ErrUserExists) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		// Всё остальное — внутренняя ошибка, детали наружу не отдаём.
		writeError(w, http.StatusInternalServerError, "не удалось зарегистрировать пользователя")
		return
	}

	// 4. Сформировать ответ: 201 Created + созданный пользователь.
	writeJSON(w, http.StatusCreated, user)
}

// Login — POST /login: аутентификация, выдача JWT.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req models.LoginRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.auth.Login(req)
	if err != nil {
		// Неверные данные → 401 Unauthorized.
		if errors.Is(err, service.ErrInvalidCredentials) {
			writeError(w, http.StatusUnauthorized, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "не удалось выполнить вход")
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

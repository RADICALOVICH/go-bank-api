// Package middleware содержит HTTP-middleware — прослойки, через которые
// проходит запрос до попадания в handler (проверка JWT, контекст и т.п.).
package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"bankapi/internal/security"
)

// contextKey — собственный тип для ключей контекста. Свой тип нужен, чтобы
// ключи не пересеклись со значениями из других пакетов (string-ключи опасны).
type contextKey string

const userIDKey contextKey = "userID"

// Auth — middleware, проверяющий JWT. Хранит ссылку на JWT-менеджер.
type Auth struct {
	jwt *security.JWTManager
}

// NewAuth создаёт middleware поверх JWT-менеджера.
func NewAuth(jwt *security.JWTManager) *Auth {
	return &Auth{jwt: jwt}
}

// Handle — сама прослойка. Принимает следующий обработчик в цепочке и
// возвращает обёртку, которая сначала проверяет токен, а потом (если всё ок)
// вызывает next.
func (a *Auth) Handle(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Ожидаем заголовок вида: "Authorization: Bearer <token>".
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			unauthorized(w, "требуется заголовок Authorization")
			return
		}

		tokenString, ok := strings.CutPrefix(authHeader, "Bearer ")
		if !ok || tokenString == "" {
			unauthorized(w, "ожидается формат: Bearer <token>")
			return
		}

		userID, err := a.jwt.Parse(tokenString)
		if err != nil {
			unauthorized(w, "невалидный или просроченный токен")
			return
		}

		// Кладём userID в контекст запроса — handler достанет его оттуда.
		ctx := context.WithValue(r.Context(), userIDKey, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// UserIDFromContext достаёт userID, положенный middleware. Второй результат —
// признак, что значение есть и нужного типа (на защищённых роутах всегда true).
func UserIDFromContext(ctx context.Context) (int64, bool) {
	userID, ok := ctx.Value(userIDKey).(int64)
	return userID, ok
}

// unauthorized — единый ответ 401 в формате {"error": "..."}.
func unauthorized(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

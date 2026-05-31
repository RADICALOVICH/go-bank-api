// Package security содержит примитивы безопасности: работу с JWT, хеширование,
// шифрование. Здесь — выпуск и проверка JWT-токенов.
package security

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ErrInvalidToken — токен отсутствует, испорчен, просрочен или подписан не нашим секретом.
var ErrInvalidToken = errors.New("невалидный токен")

// JWTManager выпускает и проверяет токены. Хранит секрет и срок жизни,
// чтобы не таскать их по всему коду.
type JWTManager struct {
	secret []byte
	ttl    time.Duration
}

// NewJWTManager создаёт менеджер с заданным секретом и сроком жизни токена.
func NewJWTManager(secret string, ttl time.Duration) *JWTManager {
	return &JWTManager{
		secret: []byte(secret),
		ttl:    ttl,
	}
}

// Generate создаёт подписанный JWT для пользователя с указанным id.
// id кладём в стандартное поле Subject (sub) в виде строки.
func (m *JWTManager) Generate(userID int64) (string, error) {
	claims := jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(m.ttl)),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", fmt.Errorf("sign token: %w", err)
	}
	return signed, nil
}

// Parse проверяет подпись и срок действия токена и возвращает id пользователя.
// Любая проблема (битый токен, чужая подпись, истёк срок) → ErrInvalidToken.
func (m *JWTManager) Parse(tokenString string) (int64, error) {
	claims := &jwt.RegisteredClaims{}

	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (interface{}, error) {
		// Защита от подмены алгоритма: принимаем только HMAC (HS256).
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("неожиданный метод подписи: %v", t.Header["alg"])
		}
		return m.secret, nil
	})
	if err != nil || !token.Valid {
		return 0, ErrInvalidToken
	}

	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil {
		return 0, ErrInvalidToken
	}
	return userID, nil
}

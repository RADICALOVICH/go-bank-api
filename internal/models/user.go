package models

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// User — доменная модель пользователя, соответствует таблице users.
// Поле PasswordHash имеет тег `json:"-"`, поэтому НИКОГДА не попадёт в JSON-ответ.
type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// RegisterRequest — тело запроса POST /register.
type RegisterRequest struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginRequest — тело запроса POST /login.
// Login — это email ИЛИ username (вход по любому из них).
type LoginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// AuthResponse — ответ на успешный логин: JWT-токен и данные пользователя.
type AuthResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

// emailRegex — упрощённая, но практичная проверка формата email.
var emailRegex = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// usernameRegex — латиница, цифры, точка, дефис и подчёркивание.
var usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

// Validate проверяет корректность данных регистрации.
// Возвращает первую найденную ошибку с понятным сообщением.
func (r *RegisterRequest) Validate() error {
	r.Email = strings.TrimSpace(strings.ToLower(r.Email))
	r.Username = strings.TrimSpace(r.Username)

	if r.Email == "" || !emailRegex.MatchString(r.Email) {
		return errors.New("некорректный email")
	}
	if len(r.Username) < 3 || len(r.Username) > 30 {
		return errors.New("username должен быть от 3 до 30 символов")
	}
	if !usernameRegex.MatchString(r.Username) {
		return errors.New("username может содержать только латиницу, цифры, точку, дефис и подчёркивание")
	}
	if err := validatePassword(r.Password); err != nil {
		return err
	}
	return nil
}

// Validate проверяет данные логина (минимально — поля не пустые).
func (r *LoginRequest) Validate() error {
	r.Login = strings.TrimSpace(r.Login)
	if r.Login == "" {
		return errors.New("укажите email или username")
	}
	if r.Password == "" {
		return errors.New("укажите пароль")
	}
	return nil
}

// validatePassword:
// минимум 8 символов, хотя бы одна буква и хотя бы одна цифра.
func validatePassword(pw string) error {
	if len(pw) < 8 {
		return errors.New("пароль должен быть не короче 8 символов")
	}
	var hasLetter, hasDigit bool
	for _, ch := range pw {
		switch {
		case unicode.IsLetter(ch):
			hasLetter = true
		case unicode.IsDigit(ch):
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return errors.New("пароль должен содержать хотя бы одну букву и одну цифру")
	}
	return nil
}

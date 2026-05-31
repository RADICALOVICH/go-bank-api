// Package service реализует бизнес-логику приложения. Сервисы вызывают
// репозитории для доступа к данным и примитивы безопасности, а наружу
// (в handlers) отдают готовые результаты и понятные ошибки.
package service

import (
	"errors"
	"fmt"

	"bankapi/internal/models"
	"bankapi/internal/repository"
	"bankapi/internal/security"

	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"
)

// ErrInvalidCredentials — неверный логin или пароль (общая ошибка, чтобы не
// подсказывать атакующему, что именно неверно).
var ErrInvalidCredentials = errors.New("неверный логин или пароль")

// AuthService отвечает за регистрацию и аутентификацию пользователей.
type AuthService struct {
	users *repository.UserRepository
	jwt   *security.JWTManager
	log   *logrus.Logger
}

// NewAuthService собирает сервис из его зависимостей.
func NewAuthService(users *repository.UserRepository, jwt *security.JWTManager, log *logrus.Logger) *AuthService {
	return &AuthService{users: users, jwt: jwt, log: log}
}

// Register создаёт нового пользователя: хеширует пароль и сохраняет в БД.
// Предполагается, что req уже прошёл валидацию в handler.
func (s *AuthService) Register(req models.RegisterRequest) (*models.User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := &models.User{
		Email:        req.Email,
		Username:     req.Username,
		PasswordHash: string(hash),
	}

	if err := s.users.Create(user); err != nil {
		// ErrUserExists пробрасываем как есть — handler превратит её в 409.
		if errors.Is(err, repository.ErrUserExists) {
			return nil, err
		}
		return nil, fmt.Errorf("create user: %w", err)
	}

	s.log.WithFields(logrus.Fields{
		"user_id":  user.ID,
		"username": user.Username,
	}).Info("зарегистрирован новый пользователь")

	return user, nil
}

// Login проверяет логин/пароль и при успехе возвращает JWT-токен и пользователя.
func (s *AuthService) Login(req models.LoginRequest) (*models.AuthResponse, error) {
	user, err := s.users.FindByLogin(req.Login)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Пользователь не найден — отвечаем той же общей ошибкой.
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("find user: %w", err)
	}

	// Сравниваем присланный пароль с сохранённым bcrypt-хешем.
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	token, err := s.jwt.Generate(user.ID)
	if err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}

	s.log.WithField("user_id", user.ID).Info("успешный вход")

	return &models.AuthResponse{
		Token: token,
		User:  *user,
	}, nil
}

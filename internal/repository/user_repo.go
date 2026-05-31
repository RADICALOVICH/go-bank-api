// Package repository инкапсулирует доступ к данным (SQL-запросы к PostgreSQL).
// Слой выше (service) работает с этими методами, не зная деталей запросов.
package repository

import (
	"database/sql"
	"errors"
	"fmt"

	"bankapi/internal/models"

	"github.com/lib/pq"
)

// Доменные ошибки репозитория. Сервис и handler ориентируются на них,
// а не на конкретные коды PostgreSQL.
var (
	// ErrUserExists — email или username уже заняты (нарушение UNIQUE).
	ErrUserExists = errors.New("пользователь с таким email или username уже существует")
	// ErrNotFound — запись не найдена.
	ErrNotFound = errors.New("не найдено")
)

// UserRepository отвечает за таблицу users.
type UserRepository struct {
	db *sql.DB
}

// NewUserRepository создаёт репозиторий поверх пула соединений.
func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

// Create вставляет нового пользователя и возвращает его с заполненными
// id/created_at/updated_at (их генерирует БД через RETURNING).
func (r *UserRepository) Create(u *models.User) error {
	const query = `
		INSERT INTO users (email, username, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, created_at, updated_at`

	err := r.db.QueryRow(query, u.Email, u.Username, u.PasswordHash).
		Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		// Проверяем, не нарушение ли это UNIQUE-ограничения (email/username занят).
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return ErrUserExists
		}
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

// FindByLogin ищет пользователя по email ИЛИ username (вход по любому из них).
// Возвращает ErrNotFound, если пользователь не найден.
func (r *UserRepository) FindByLogin(login string) (*models.User, error) {
	const query = `
		SELECT id, email, username, password_hash, created_at, updated_at
		FROM users
		WHERE email = $1 OR username = $1`

	var u models.User
	err := r.db.QueryRow(query, login).Scan(
		&u.ID, &u.Email, &u.Username, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user by login: %w", err)
	}
	return &u, nil
}

// FindByID ищет пользователя по идентификатору (пригодится для middleware/профиля).
func (r *UserRepository) FindByID(id int64) (*models.User, error) {
	const query = `
		SELECT id, email, username, password_hash, created_at, updated_at
		FROM users
		WHERE id = $1`

	var u models.User
	err := r.db.QueryRow(query, id).Scan(
		&u.ID, &u.Email, &u.Username, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user by id: %w", err)
	}
	return &u, nil
}

package repository

import (
	"database/sql"
	"errors"
	"fmt"

	"bankapi/internal/models"
)

// CardRepository отвечает за таблицу cards.
type CardRepository struct {
	db *sql.DB
}

// NewCardRepository создаёт репозиторий поверх пула соединений.
func NewCardRepository(db *sql.DB) *CardRepository {
	return &CardRepository{db: db}
}

// Create вставляет карту с уже зашифрованными/хешированными полями.
func (r *CardRepository) Create(card *models.Card) error {
	const query = `
		INSERT INTO cards
			(account_id, number_encrypted, expiry_encrypted, cvv_hash, number_hmac, last4)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at`

	err := r.db.QueryRow(query,
		card.AccountID,
		card.NumberEncrypted, // []byte → BYTEA
		card.ExpiryEncrypted,
		card.CVVHash,
		card.NumberHMAC,
		card.Last4,
	).Scan(&card.ID, &card.CreatedAt)
	if err != nil {
		return fmt.Errorf("create card: %w", err)
	}
	return nil
}

// GetByID возвращает карту по id или ErrNotFound.
func (r *CardRepository) GetByID(id int64) (*models.Card, error) {
	const query = `
		SELECT id, account_id, number_encrypted, expiry_encrypted,
		       cvv_hash, number_hmac, last4, created_at
		FROM cards
		WHERE id = $1`

	card, err := scanCard(r.db.QueryRow(query, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get card by id: %w", err)
	}
	return card, nil
}

// ListByAccount возвращает все карты счёта (может быть пустым списком).
func (r *CardRepository) ListByAccount(accountID int64) ([]models.Card, error) {
	const query = `
		SELECT id, account_id, number_encrypted, expiry_encrypted,
		       cvv_hash, number_hmac, last4, created_at
		FROM cards
		WHERE account_id = $1
		ORDER BY id`

	rows, err := r.db.Query(query, accountID)
	if err != nil {
		return nil, fmt.Errorf("list cards: %w", err)
	}
	defer rows.Close()

	cards := make([]models.Card, 0)
	for rows.Next() {
		card, err := scanCard(rows)
		if err != nil {
			return nil, fmt.Errorf("scan card: %w", err)
		}
		cards = append(cards, *card)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cards: %w", err)
	}
	return cards, nil
}

// scanRow — общий интерфейс для *sql.Row и *sql.Rows (у обоих есть Scan).
// Позволяет переиспользовать scanCard и для одной строки, и для итерации.
type scanRow interface {
	Scan(dest ...any) error
}

// scanCard читает одну строку карты в модель.
func scanCard(row scanRow) (*models.Card, error) {
	var c models.Card
	err := row.Scan(
		&c.ID, &c.AccountID, &c.NumberEncrypted, &c.ExpiryEncrypted,
		&c.CVVHash, &c.NumberHMAC, &c.Last4, &c.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

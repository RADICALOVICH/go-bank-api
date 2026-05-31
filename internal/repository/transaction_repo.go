package repository

import (
	"database/sql"
	"fmt"

	"bankapi/internal/models"
)

// TransactionRepository отвечает за чтение истории операций (таблица transactions).
// Запись истории происходит внутри денежных операций AccountRepository (в их транзакциях).
type TransactionRepository struct {
	db *sql.DB
}

// NewTransactionRepository создаёт репозиторий поверх пула соединений.
func NewTransactionRepository(db *sql.DB) *TransactionRepository {
	return &TransactionRepository{db: db}
}

// ListByAccount возвращает историю операций по счёту, новые сверху.
func (r *TransactionRepository) ListByAccount(accountID int64) ([]models.Transaction, error) {
	const query = `
		SELECT id, account_id, type, amount, related_account_id, description, created_at
		FROM transactions
		WHERE account_id = $1
		ORDER BY id DESC`

	rows, err := r.db.Query(query, accountID)
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	defer rows.Close()

	txs := make([]models.Transaction, 0)
	for rows.Next() {
		var t models.Transaction
		// related_account_id в БД может быть NULL — читаем через NullInt64.
		var related sql.NullInt64
		if err := rows.Scan(
			&t.ID, &t.AccountID, &t.Type, &t.Amount, &related, &t.Description, &t.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		if related.Valid {
			t.RelatedAccountID = &related.Int64
		}
		txs = append(txs, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate transactions: %w", err)
	}
	return txs, nil
}

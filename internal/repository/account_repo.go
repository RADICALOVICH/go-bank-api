package repository

import (
	"database/sql"
	"errors"
	"fmt"

	"bankapi/internal/models"
)

// recordTx вставляет запись в историю операций в рамках уже открытой транзакции.
// related может быть nil (для пополнения/списания второй стороны нет).
func recordTx(tx *sql.Tx, accountID int64, txType string, amount float64, related *int64) error {
	const query = `
		INSERT INTO transactions (account_id, type, amount, related_account_id)
		VALUES ($1, $2, $3, $4)`
	if _, err := tx.Exec(query, accountID, txType, amount, related); err != nil {
		return fmt.Errorf("record transaction: %w", err)
	}
	return nil
}

// ErrInsufficientFunds — на счёте недостаточно средств для списания.
var ErrInsufficientFunds = errors.New("недостаточно средств")

// AccountRepository отвечает за таблицу accounts.
type AccountRepository struct {
	db *sql.DB
}

// NewAccountRepository создаёт репозиторий поверх пула соединений.
func NewAccountRepository(db *sql.DB) *AccountRepository {
	return &AccountRepository{db: db}
}

// Create создаёт новый счёт с нулевым балансом для пользователя.
func (r *AccountRepository) Create(account *models.Account) error {
	const query = `
		INSERT INTO accounts (user_id)
		VALUES ($1)
		RETURNING id, balance, currency, created_at, updated_at`

	err := r.db.QueryRow(query, account.UserID).Scan(
		&account.ID, &account.Balance, &account.Currency,
		&account.CreatedAt, &account.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create account: %w", err)
	}
	return nil
}

// GetByID возвращает счёт по id или ErrNotFound.
func (r *AccountRepository) GetByID(id int64) (*models.Account, error) {
	const query = `
		SELECT id, user_id, balance, currency, created_at, updated_at
		FROM accounts
		WHERE id = $1`

	var a models.Account
	err := r.db.QueryRow(query, id).Scan(
		&a.ID, &a.UserID, &a.Balance, &a.Currency, &a.CreatedAt, &a.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get account by id: %w", err)
	}
	return &a, nil
}

// ListByUser возвращает все счета пользователя (может быть пустым списком).
func (r *AccountRepository) ListByUser(userID int64) ([]models.Account, error) {
	const query = `
		SELECT id, user_id, balance, currency, created_at, updated_at
		FROM accounts
		WHERE user_id = $1
		ORDER BY id`

	rows, err := r.db.Query(query, userID)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer rows.Close()

	accounts := make([]models.Account, 0)
	for rows.Next() {
		var a models.Account
		if err := rows.Scan(
			&a.ID, &a.UserID, &a.Balance, &a.Currency, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan account: %w", err)
		}
		accounts = append(accounts, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate accounts: %w", err)
	}
	return accounts, nil
}

// Deposit пополняет счёт и записывает операцию в историю в одной транзакции.
func (r *AccountRepository) Deposit(id int64, amount float64) (float64, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback() // если не было Commit — откатим; после Commit это no-op

	var newBalance float64
	err = tx.QueryRow(
		`UPDATE accounts SET balance = balance + $1, updated_at = now()
		 WHERE id = $2 RETURNING balance`, amount, id,
	).Scan(&newBalance)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("deposit update: %w", err)
	}

	if err := recordTx(tx, id, models.TxDeposit, amount, nil); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return newBalance, nil
}

// Withdraw списывает средства (условие balance >= amount защищает от ухода в
// минус и от гонки) и пишет операцию в историю. Всё — в одной транзакции.
func (r *AccountRepository) Withdraw(id int64, amount float64) (float64, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	var newBalance float64
	err = tx.QueryRow(
		`UPDATE accounts SET balance = balance - $1, updated_at = now()
		 WHERE id = $2 AND balance >= $1 RETURNING balance`, amount, id,
	).Scan(&newBalance)
	if errors.Is(err, sql.ErrNoRows) {
		// Вызывающий уже проверил существование/права → причина в нехватке средств.
		return 0, ErrInsufficientFunds
	}
	if err != nil {
		return 0, fmt.Errorf("withdraw update: %w", err)
	}

	// amount со знаком минус — это расход.
	if err := recordTx(tx, id, models.TxWithdrawal, -amount, nil); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return newBalance, nil
}

// Transfer переводит средства между счетами атомарно: списание у отправителя,
// зачисление получателю и две записи в историю — либо всё вместе, либо ничего.
func (r *AccountRepository) Transfer(fromID, toID int64, amount float64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// Блокируем оба счёта (FOR UPDATE) в порядке возрастания id — это исключает
	// взаимную блокировку (deadlock), если два встречных перевода идут разом.
	first, second := fromID, toID
	if second < first {
		first, second = second, first
	}
	for _, id := range []int64{first, second} {
		var dummy int64
		err := tx.QueryRow(`SELECT id FROM accounts WHERE id = $1 FOR UPDATE`, id).Scan(&dummy)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock account %d: %w", id, err)
		}
	}

	// Списание у отправителя с проверкой достаточности средств.
	res, err := tx.Exec(
		`UPDATE accounts SET balance = balance - $1, updated_at = now()
		 WHERE id = $2 AND balance >= $1`, amount, fromID,
	)
	if err != nil {
		return fmt.Errorf("debit: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrInsufficientFunds
	}

	// Зачисление получателю.
	if _, err := tx.Exec(
		`UPDATE accounts SET balance = balance + $1, updated_at = now() WHERE id = $2`,
		amount, toID,
	); err != nil {
		return fmt.Errorf("credit: %w", err)
	}

	// Двойная запись: расход у отправителя (−), приход у получателя (+).
	if err := recordTx(tx, fromID, models.TxTransfer, -amount, &toID); err != nil {
		return err
	}
	if err := recordTx(tx, toID, models.TxTransfer, amount, &fromID); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

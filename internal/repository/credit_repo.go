package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"bankapi/internal/models"
)

// PaymentOutcome — исход обработки одного просроченного платежа шедулером.
type PaymentOutcome string

const (
	OutcomePaid      PaymentOutcome = "paid"      // успешно списано
	OutcomePenalized PaymentOutcome = "penalized" // не хватило средств, начислен штраф
	OutcomeUnpaid    PaymentOutcome = "unpaid"    // не хватило, штраф уже был начислен ранее
	OutcomeSkipped   PaymentOutcome = "skipped"   // уже оплачен (гонка)
)

// DuePayment — минимальные данные просроченного платежа для шедулера.
type DuePayment struct {
	ScheduleID int64
}

// ProcessResult — итог обработки платежа. При OutcomePaid заполнены UserEmail и
// Amount (для отправки уведомления).
type ProcessResult struct {
	Outcome   PaymentOutcome
	UserEmail string
	Amount    float64
}

// CreditRepository отвечает за таблицы credits и payment_schedules.
type CreditRepository struct {
	db *sql.DB
}

// NewCreditRepository создаёт репозиторий поверх пула соединений.
func NewCreditRepository(db *sql.DB) *CreditRepository {
	return &CreditRepository{db: db}
}

// Create оформляет кредит атомарно: запись кредита + график + зачисление тела
// на счёт + проводка в истории. Либо всё вместе, либо ничего.
func (r *CreditRepository) Create(credit *models.Credit, schedules []models.PaymentSchedule) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. Сам кредит.
	err = tx.QueryRow(`
		INSERT INTO credits
			(user_id, account_id, principal, interest_rate, term_months, monthly_payment)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, status, created_at`,
		credit.UserID, credit.AccountID, credit.Principal,
		credit.InterestRate, credit.TermMonths, credit.MonthlyPayment,
	).Scan(&credit.ID, &credit.Status, &credit.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert credit: %w", err)
	}

	// 2. График платежей.
	for i := range schedules {
		s := &schedules[i]
		if _, err := tx.Exec(`
			INSERT INTO payment_schedules
				(credit_id, payment_number, due_date, amount, principal_part, interest_part)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			credit.ID, s.PaymentNumber, s.DueDate, s.Amount, s.PrincipalPart, s.InterestPart,
		); err != nil {
			return fmt.Errorf("insert schedule %d: %w", s.PaymentNumber, err)
		}
	}

	// 3. Зачисляем тело кредита на счёт.
	if _, err := tx.Exec(
		`UPDATE accounts SET balance = balance + $1, updated_at = now() WHERE id = $2`,
		credit.Principal, credit.AccountID,
	); err != nil {
		return fmt.Errorf("disburse to account: %w", err)
	}

	// 4. Проводка в историю (пополнение со стороны банка).
	if err := recordTx(tx, credit.AccountID, models.TxDeposit, credit.Principal, nil); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// GetByID возвращает кредит по id или ErrNotFound.
func (r *CreditRepository) GetByID(id int64) (*models.Credit, error) {
	const query = `
		SELECT id, user_id, account_id, principal, interest_rate,
		       term_months, monthly_payment, status, created_at
		FROM credits
		WHERE id = $1`

	var c models.Credit
	err := r.db.QueryRow(query, id).Scan(
		&c.ID, &c.UserID, &c.AccountID, &c.Principal, &c.InterestRate,
		&c.TermMonths, &c.MonthlyPayment, &c.Status, &c.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get credit by id: %w", err)
	}
	return &c, nil
}

// GetSchedule возвращает график платежей кредита по возрастанию номера.
func (r *CreditRepository) GetSchedule(creditID int64) ([]models.PaymentSchedule, error) {
	const query = `
		SELECT id, credit_id, payment_number, due_date, amount,
		       principal_part, interest_part, penalty, paid, paid_at
		FROM payment_schedules
		WHERE credit_id = $1
		ORDER BY payment_number`

	rows, err := r.db.Query(query, creditID)
	if err != nil {
		return nil, fmt.Errorf("get schedule: %w", err)
	}
	defer rows.Close()

	schedules := make([]models.PaymentSchedule, 0)
	for rows.Next() {
		var s models.PaymentSchedule
		var paidAt sql.NullTime
		if err := rows.Scan(
			&s.ID, &s.CreditID, &s.PaymentNumber, &s.DueDate, &s.Amount,
			&s.PrincipalPart, &s.InterestPart, &s.Penalty, &s.Paid, &paidAt,
		); err != nil {
			return nil, fmt.Errorf("scan schedule: %w", err)
		}
		if paidAt.Valid {
			s.PaidAt = &paidAt.Time
		}
		schedules = append(schedules, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate schedule: %w", err)
	}
	return schedules, nil
}

// DueSchedules возвращает id неоплаченных платежей, срок которых уже наступил.
func (r *CreditRepository) DueSchedules(now time.Time) ([]DuePayment, error) {
	const query = `
		SELECT id
		FROM payment_schedules
		WHERE paid = false AND due_date <= $1
		ORDER BY id`

	rows, err := r.db.Query(query, now)
	if err != nil {
		return nil, fmt.Errorf("due schedules: %w", err)
	}
	defer rows.Close()

	due := make([]DuePayment, 0)
	for rows.Next() {
		var d DuePayment
		if err := rows.Scan(&d.ScheduleID); err != nil {
			return nil, fmt.Errorf("scan due: %w", err)
		}
		due = append(due, d)
	}
	return due, rows.Err()
}

// ProcessDuePayment обрабатывает один просроченный платёж в транзакции:
// при достатке средств — списывает и помечает оплаченным (закрывая кредит,
// если это последний платёж); иначе — однократно начисляет штраф +10%.
func (r *CreditRepository) ProcessDuePayment(scheduleID int64) (ProcessResult, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return ProcessResult{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// Блокируем строку платежа, заодно берём счёт кредита и email владельца.
	var (
		creditID, accountID int64
		amount, penalty     float64
		paid                bool
		userEmail           string
	)
	err = tx.QueryRow(`
		SELECT ps.credit_id, c.account_id, ps.amount, ps.penalty, ps.paid, u.email
		FROM payment_schedules ps
		JOIN credits c ON c.id = ps.credit_id
		JOIN users u ON u.id = c.user_id
		WHERE ps.id = $1
		FOR UPDATE OF ps`, scheduleID,
	).Scan(&creditID, &accountID, &amount, &penalty, &paid, &userEmail)
	if err != nil {
		return ProcessResult{}, fmt.Errorf("lock schedule: %w", err)
	}
	if paid {
		return ProcessResult{Outcome: OutcomeSkipped}, tx.Commit()
	}

	due := round2(amount + penalty)

	// Пытаемся списать всю сумму платежа со счёта (атомарно, без ухода в минус).
	res, err := tx.Exec(
		`UPDATE accounts SET balance = balance - $1, updated_at = now()
		 WHERE id = $2 AND balance >= $1`, due, accountID,
	)
	if err != nil {
		return ProcessResult{}, fmt.Errorf("debit account: %w", err)
	}
	affected, _ := res.RowsAffected()

	if affected == 0 {
		// Недостаточно средств. Штраф начисляем только один раз.
		if penalty == 0 {
			if _, err := tx.Exec(
				`UPDATE payment_schedules SET penalty = $1 WHERE id = $2`,
				round2(amount*0.10), scheduleID,
			); err != nil {
				return ProcessResult{}, fmt.Errorf("apply penalty: %w", err)
			}
			return ProcessResult{Outcome: OutcomePenalized}, tx.Commit()
		}
		return ProcessResult{Outcome: OutcomeUnpaid}, tx.Commit()
	}

	// Списание прошло: помечаем платёж оплаченным и пишем проводку.
	if _, err := tx.Exec(
		`UPDATE payment_schedules SET paid = true, paid_at = now() WHERE id = $1`, scheduleID,
	); err != nil {
		return ProcessResult{}, fmt.Errorf("mark paid: %w", err)
	}
	if err := recordTx(tx, accountID, models.TxCreditPayment, -due, nil); err != nil {
		return ProcessResult{}, err
	}

	// Если неоплаченных платежей больше нет — закрываем кредит.
	var remaining int
	if err := tx.QueryRow(
		`SELECT count(*) FROM payment_schedules WHERE credit_id = $1 AND paid = false`, creditID,
	).Scan(&remaining); err != nil {
		return ProcessResult{}, fmt.Errorf("count remaining: %w", err)
	}
	if remaining == 0 {
		if _, err := tx.Exec(`UPDATE credits SET status = 'paid' WHERE id = $1`, creditID); err != nil {
			return ProcessResult{}, fmt.Errorf("close credit: %w", err)
		}
	}

	return ProcessResult{Outcome: OutcomePaid, UserEmail: userEmail, Amount: due}, tx.Commit()
}

// round2 округляет до копеек.
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

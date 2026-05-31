package repository

import (
	"database/sql"
	"fmt"
	"time"

	"bankapi/internal/models"
)

// AnalyticsRepository выполняет агрегирующие запросы для аналитики.
type AnalyticsRepository struct {
	db *sql.DB
}

// NewAnalyticsRepository создаёт репозиторий поверх пула соединений.
func NewAnalyticsRepository(db *sql.DB) *AnalyticsRepository {
	return &AnalyticsRepository{db: db}
}

// MonthlyStats считает доходы и расходы пользователя за период [from, to).
func (r *AnalyticsRepository) MonthlyStats(userID int64, from, to time.Time) (income, expense float64, err error) {
	const query = `
		SELECT
			COALESCE(SUM(t.amount) FILTER (WHERE t.amount > 0), 0)  AS income,
			COALESCE(SUM(-t.amount) FILTER (WHERE t.amount < 0), 0) AS expense
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		WHERE a.user_id = $1 AND t.created_at >= $2 AND t.created_at < $3`

	if err = r.db.QueryRow(query, userID, from, to).Scan(&income, &expense); err != nil {
		return 0, 0, fmt.Errorf("monthly stats: %w", err)
	}
	return income, expense, nil
}

// CreditLoad считает кредитную нагрузку: активные кредиты, сумму платежей и остаток долга.
func (r *AnalyticsRepository) CreditLoad(userID int64) (models.CreditLoad, error) {
	var load models.CreditLoad

	const activeQuery = `
		SELECT COALESCE(COUNT(*), 0), COALESCE(SUM(monthly_payment), 0)
		FROM credits
		WHERE user_id = $1 AND status = 'active'`
	if err := r.db.QueryRow(activeQuery, userID).Scan(&load.ActiveCredits, &load.MonthlyPayment); err != nil {
		return load, fmt.Errorf("credit load (active): %w", err)
	}

	const debtQuery = `
		SELECT COALESCE(SUM(ps.amount + ps.penalty), 0)
		FROM payment_schedules ps
		JOIN credits c ON c.id = ps.credit_id
		WHERE c.user_id = $1 AND ps.paid = false`
	if err := r.db.QueryRow(debtQuery, userID).Scan(&load.RemainingDebt); err != nil {
		return load, fmt.Errorf("credit load (debt): %w", err)
	}

	return load, nil
}

// UpcomingPayments возвращает неоплаченные платежи по счёту со сроком до until.
func (r *AnalyticsRepository) UpcomingPayments(accountID int64, until time.Time) ([]models.UpcomingPayment, error) {
	const query = `
		SELECT ps.credit_id, ps.due_date, ps.amount + ps.penalty
		FROM payment_schedules ps
		JOIN credits c ON c.id = ps.credit_id
		WHERE c.account_id = $1 AND ps.paid = false AND ps.due_date <= $2
		ORDER BY ps.due_date`

	rows, err := r.db.Query(query, accountID, until)
	if err != nil {
		return nil, fmt.Errorf("upcoming payments: %w", err)
	}
	defer rows.Close()

	payments := make([]models.UpcomingPayment, 0)
	for rows.Next() {
		var p models.UpcomingPayment
		if err := rows.Scan(&p.CreditID, &p.DueDate, &p.Amount); err != nil {
			return nil, fmt.Errorf("scan upcoming: %w", err)
		}
		payments = append(payments, p)
	}
	return payments, rows.Err()
}

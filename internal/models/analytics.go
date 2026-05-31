package models

import "time"

// MonthlyStats — доходы/расходы за период (обычно текущий месяц).
type MonthlyStats struct {
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Income  float64   `json:"income"`  // сумма поступлений (amount > 0)
	Expense float64   `json:"expense"` // сумма списаний (модуль amount < 0)
	Net     float64   `json:"net"`     // income − expense
}

// CreditLoad — сводка кредитной нагрузки пользователя.
type CreditLoad struct {
	ActiveCredits  int     `json:"active_credits"`         // число активных кредитов
	MonthlyPayment float64 `json:"monthly_payment_total"`  // сумма ежемесячных платежей
	RemainingDebt  float64 `json:"remaining_debt"`         // остаток долга (неоплаченные платежи)
}

// AnalyticsResponse — ответ GET /analytics.
type AnalyticsResponse struct {
	Month      MonthlyStats `json:"month"`
	CreditLoad CreditLoad   `json:"credit_load"`
}

// UpcomingPayment — предстоящий платёж в прогнозе.
type UpcomingPayment struct {
	CreditID int64     `json:"credit_id"`
	DueDate  time.Time `json:"due_date"`
	Amount   float64   `json:"amount"`
}

// BalancePrediction — ответ GET /accounts/{id}/predict.
type BalancePrediction struct {
	AccountID        int64             `json:"account_id"`
	CurrentBalance   float64           `json:"current_balance"`
	Days             int               `json:"days"`
	ScheduledOutflow float64           `json:"scheduled_outflow"` // сумма платежей в окне
	PredictedBalance float64           `json:"predicted_balance"` // current − outflow
	Upcoming         []UpcomingPayment `json:"upcoming"`
}

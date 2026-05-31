package models

import (
	"errors"
	"time"
)

// Credit — кредит, соответствует таблице credits.
type Credit struct {
	ID             int64     `json:"id"`
	UserID         int64     `json:"user_id"`
	AccountID      int64     `json:"account_id"`
	Principal      float64   `json:"principal"`
	InterestRate   float64   `json:"interest_rate"` // годовая ставка %
	TermMonths     int       `json:"term_months"`
	MonthlyPayment float64   `json:"monthly_payment"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
}

// PaymentSchedule — строка графика платежей (таблица payment_schedules).
type PaymentSchedule struct {
	ID            int64      `json:"id"`
	CreditID      int64      `json:"credit_id"`
	PaymentNumber int        `json:"payment_number"`
	DueDate       time.Time  `json:"due_date"`
	Amount        float64    `json:"amount"`
	PrincipalPart float64    `json:"principal_part"`
	InterestPart  float64    `json:"interest_part"`
	Penalty       float64    `json:"penalty"`
	Paid          bool       `json:"paid"`
	PaidAt        *time.Time `json:"paid_at,omitempty"`
}

// CreateCreditRequest — тело запроса POST /credits.
type CreateCreditRequest struct {
	AccountID  int64   `json:"account_id"`
	Amount     float64 `json:"amount"`      // тело кредита
	TermMonths int     `json:"term_months"` // срок в месяцах
}

// Validate проверяет запрос на оформление кредита.
func (r *CreateCreditRequest) Validate() error {
	if r.AccountID <= 0 {
		return errors.New("укажите корректный account_id")
	}
	if r.Amount <= 0 {
		return errors.New("сумма кредита должна быть больше нуля")
	}
	if r.Amount > 100_000_000 {
		return errors.New("сумма кредита слишком большая")
	}
	if r.TermMonths < 1 || r.TermMonths > 360 {
		return errors.New("срок кредита должен быть от 1 до 360 месяцев")
	}
	return nil
}

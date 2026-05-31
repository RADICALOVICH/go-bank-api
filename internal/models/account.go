package models

import (
	"errors"
	"time"
)

// Account — банковский счёт, соответствует таблице accounts.
type Account struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Balance   float64   `json:"balance"`
	Currency  string    `json:"currency"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AmountRequest — тело запросов пополнения/списания: {"amount": 100.50}.
type AmountRequest struct {
	Amount float64 `json:"amount"`
}

// Validate проверяет, что сумма положительная и не превышает разумного предела.
func (r *AmountRequest) Validate() error {
	if r.Amount <= 0 {
		return errors.New("сумма должна быть больше нуля")
	}
	// Защита от абсурдных значений и переполнений NUMERIC(15,2).
	if r.Amount > 1_000_000_000 {
		return errors.New("сумма слишком большая")
	}
	return nil
}

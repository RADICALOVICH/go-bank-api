package models

import (
	"errors"
	"time"
)

// Типы операций в истории.
const (
	TxDeposit       = "deposit"
	TxWithdrawal    = "withdrawal"
	TxTransfer      = "transfer"
	TxCreditPayment = "credit_payment"
)

// Transaction — запись в истории операций (таблица transactions).
// RelatedAccountID — указатель, т.к. у пополнения/списания второй стороны нет (NULL).
type Transaction struct {
	ID               int64     `json:"id"`
	AccountID        int64     `json:"account_id"`
	Type             string    `json:"type"`
	Amount           float64   `json:"amount"`
	RelatedAccountID *int64    `json:"related_account_id,omitempty"`
	Description      string    `json:"description,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

// TransferRequest — тело запроса POST /transfer.
type TransferRequest struct {
	FromAccountID int64   `json:"from_account_id"`
	ToAccountID   int64   `json:"to_account_id"`
	Amount        float64 `json:"amount"`
}

// Validate проверяет корректность запроса перевода.
func (r *TransferRequest) Validate() error {
	if r.FromAccountID <= 0 || r.ToAccountID <= 0 {
		return errors.New("укажите корректные id счетов")
	}
	if r.FromAccountID == r.ToAccountID {
		return errors.New("нельзя переводить на тот же счёт")
	}
	if r.Amount <= 0 {
		return errors.New("сумма должна быть больше нуля")
	}
	if r.Amount > 1_000_000_000 {
		return errors.New("сумма слишком большая")
	}
	return nil
}

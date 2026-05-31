package service

import (
	"errors"
	"fmt"
	"math"

	"bankapi/internal/models"
	"bankapi/internal/repository"

	"github.com/sirupsen/logrus"
)

// ErrForbidden — попытка обратиться к чужому ресурсу (например, чужому счёту).
var ErrForbidden = errors.New("доступ запрещён")

// AccountService реализует бизнес-логику работы со счетами.
type AccountService struct {
	accounts     *repository.AccountRepository
	transactions *repository.TransactionRepository
	log          *logrus.Logger
}

// NewAccountService собирает сервис из зависимостей.
func NewAccountService(
	accounts *repository.AccountRepository,
	transactions *repository.TransactionRepository,
	log *logrus.Logger,
) *AccountService {
	return &AccountService{accounts: accounts, transactions: transactions, log: log}
}

// Create создаёт новый счёт для пользователя.
func (s *AccountService) Create(userID int64) (*models.Account, error) {
	account := &models.Account{UserID: userID}
	if err := s.accounts.Create(account); err != nil {
		return nil, fmt.Errorf("create account: %w", err)
	}
	s.log.WithFields(logrus.Fields{"user_id": userID, "account_id": account.ID}).
		Info("создан счёт")
	return account, nil
}

// List возвращает все счета пользователя.
func (s *AccountService) List(userID int64) ([]models.Account, error) {
	return s.accounts.ListByUser(userID)
}

// Get возвращает счёт с проверкой прав: счёт должен принадлежать userID.
func (s *AccountService) Get(userID, accountID int64) (*models.Account, error) {
	return s.ownedAccount(userID, accountID)
}

// Deposit пополняет собственный счёт пользователя.
func (s *AccountService) Deposit(userID, accountID int64, amount float64) (*models.Account, error) {
	if _, err := s.ownedAccount(userID, accountID); err != nil {
		return nil, err
	}

	amount = round2(amount)
	if _, err := s.accounts.Deposit(accountID, amount); err != nil {
		return nil, fmt.Errorf("deposit: %w", err)
	}

	s.log.WithFields(logrus.Fields{
		"user_id": userID, "account_id": accountID, "amount": amount,
	}).Info("пополнение счёта")

	return s.accounts.GetByID(accountID)
}

// Withdraw списывает средства с собственного счёта пользователя.
func (s *AccountService) Withdraw(userID, accountID int64, amount float64) (*models.Account, error) {
	if _, err := s.ownedAccount(userID, accountID); err != nil {
		return nil, err
	}

	amount = round2(amount)
	_, err := s.accounts.Withdraw(accountID, amount)
	if err != nil {
		// ErrInsufficientFunds пробрасываем как есть (handler сделает 422/409).
		if errors.Is(err, repository.ErrInsufficientFunds) {
			return nil, err
		}
		return nil, fmt.Errorf("withdraw: %w", err)
	}

	s.log.WithFields(logrus.Fields{
		"user_id": userID, "account_id": accountID, "amount": amount,
	}).Info("списание со счёта")

	return s.accounts.GetByID(accountID)
}

// Transfer переводит средства с собственного счёта пользователя на другой счёт.
func (s *AccountService) Transfer(userID, fromID, toID int64, amount float64) error {
	// Право на списание: счёт-источник должен принадлежать пользователю.
	if _, err := s.ownedAccount(userID, fromID); err != nil {
		return err
	}

	amount = round2(amount)
	if err := s.accounts.Transfer(fromID, toID, amount); err != nil {
		// ErrNotFound (нет получателя) и ErrInsufficientFunds пробрасываем как есть.
		if errors.Is(err, repository.ErrNotFound) || errors.Is(err, repository.ErrInsufficientFunds) {
			return err
		}
		return fmt.Errorf("transfer: %w", err)
	}

	s.log.WithFields(logrus.Fields{
		"user_id": userID, "from": fromID, "to": toID, "amount": amount,
	}).Info("перевод между счетами")
	return nil
}

// History возвращает историю операций по собственному счёту пользователя.
func (s *AccountService) History(userID, accountID int64) ([]models.Transaction, error) {
	if _, err := s.ownedAccount(userID, accountID); err != nil {
		return nil, err
	}
	return s.transactions.ListByAccount(accountID)
}

// ownedAccount загружает счёт и проверяет, что он принадлежит пользователю.
// Возвращает ErrNotFound (нет счёта) или ErrForbidden (чужой счёт).
func (s *AccountService) ownedAccount(userID, accountID int64) (*models.Account, error) {
	account, err := s.accounts.GetByID(accountID)
	if err != nil {
		return nil, err // ErrNotFound или внутренняя ошибка
	}
	if account.UserID != userID {
		return nil, ErrForbidden
	}
	return account, nil
}

// round2 округляет сумму до двух знаков (копеек).
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

package service

import (
	"errors"
	"fmt"
	"time"

	"bankapi/internal/models"
	"bankapi/internal/repository"
)

// ErrInvalidDays — некорректный горизонт прогноза (вне 1..365).
var ErrInvalidDays = errors.New("период прогноза должен быть от 1 до 365 дней")

// AnalyticsService собирает аналитику: доходы/расходы, нагрузку, прогноз.
type AnalyticsService struct {
	analytics *repository.AnalyticsRepository
	accounts  *repository.AccountRepository
}

// NewAnalyticsService собирает сервис из зависимостей.
func NewAnalyticsService(analytics *repository.AnalyticsRepository, accounts *repository.AccountRepository) *AnalyticsService {
	return &AnalyticsService{analytics: analytics, accounts: accounts}
}

// Overview возвращает аналитику за текущий месяц + кредитную нагрузку.
func (s *AnalyticsService) Overview(userID int64) (*models.AnalyticsResponse, error) {
	now := time.Now()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	to := from.AddDate(0, 1, 0) // первый день следующего месяца (граница не включается)

	income, expense, err := s.analytics.MonthlyStats(userID, from, to)
	if err != nil {
		return nil, fmt.Errorf("monthly stats: %w", err)
	}

	load, err := s.analytics.CreditLoad(userID)
	if err != nil {
		return nil, fmt.Errorf("credit load: %w", err)
	}

	return &models.AnalyticsResponse{
		Month: models.MonthlyStats{
			From:    from,
			To:      to,
			Income:  round2(income),
			Expense: round2(expense),
			Net:     round2(income - expense),
		},
		CreditLoad: load,
	}, nil
}

// Predict строит прогноз баланса счёта на days дней вперёд с учётом платежей.
func (s *AnalyticsService) Predict(userID, accountID int64, days int) (*models.BalancePrediction, error) {
	if days < 1 || days > 365 {
		return nil, ErrInvalidDays
	}

	account, err := s.ownedAccount(userID, accountID)
	if err != nil {
		return nil, err
	}

	until := time.Now().AddDate(0, 0, days)
	upcoming, err := s.analytics.UpcomingPayments(accountID, until)
	if err != nil {
		return nil, fmt.Errorf("upcoming payments: %w", err)
	}

	var outflow float64
	for _, p := range upcoming {
		outflow += p.Amount
	}
	outflow = round2(outflow)

	return &models.BalancePrediction{
		AccountID:        accountID,
		CurrentBalance:   account.Balance,
		Days:             days,
		ScheduledOutflow: outflow,
		PredictedBalance: round2(account.Balance - outflow),
		Upcoming:         upcoming,
	}, nil
}

// ownedAccount проверяет, что счёт принадлежит пользователю.
func (s *AnalyticsService) ownedAccount(userID, accountID int64) (*models.Account, error) {
	account, err := s.accounts.GetByID(accountID)
	if err != nil {
		return nil, err
	}
	if account.UserID != userID {
		return nil, ErrForbidden
	}
	return account, nil
}

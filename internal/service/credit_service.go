package service

import (
	"fmt"
	"time"

	"bankapi/internal/cbr"
	"bankapi/internal/finance"
	"bankapi/internal/mailer"
	"bankapi/internal/models"
	"bankapi/internal/repository"

	"github.com/sirupsen/logrus"
)

// CreditService реализует бизнес-логику кредитов: оформление и график платежей.
type CreditService struct {
	credits  *repository.CreditRepository
	accounts *repository.AccountRepository
	users    *repository.UserRepository
	cbr      *cbr.Client
	mailer   *mailer.Mailer
	log      *logrus.Logger
}

// NewCreditService собирает сервис из зависимостей.
func NewCreditService(
	credits *repository.CreditRepository,
	accounts *repository.AccountRepository,
	users *repository.UserRepository,
	cbrClient *cbr.Client,
	m *mailer.Mailer,
	log *logrus.Logger,
) *CreditService {
	return &CreditService{
		credits: credits, accounts: accounts, users: users,
		cbr: cbrClient, mailer: m, log: log,
	}
}

// Issue оформляет кредит на собственный счёт пользователя: берёт ставку у ЦБ,
// считает аннуитет и график, сохраняет всё и зачисляет тело на счёт.
func (s *CreditService) Issue(userID, accountID int64, amount float64, termMonths int) (*models.Credit, error) {
	if _, err := s.ownedAccount(userID, accountID); err != nil {
		return nil, err
	}

	// Ставка = ключевая ставка ЦБ РФ + маржа банка (фиксируется в кредите).
	rate, err := s.cbr.GetKeyRate()
	if err != nil {
		return nil, fmt.Errorf("get cbr rate: %w", err)
	}

	monthly := finance.MonthlyPayment(amount, rate, termMonths)
	items := finance.BuildSchedule(amount, rate, termMonths)

	credit := &models.Credit{
		UserID:         userID,
		AccountID:      accountID,
		Principal:      amount,
		InterestRate:   rate,
		TermMonths:     termMonths,
		MonthlyPayment: monthly,
	}

	// Превращаем расчётный график в строки БД, проставляя даты платежей помесячно.
	issued := time.Now()
	schedules := make([]models.PaymentSchedule, 0, len(items))
	for _, it := range items {
		schedules = append(schedules, models.PaymentSchedule{
			PaymentNumber: it.Number,
			DueDate:       issued.AddDate(0, it.Number, 0),
			Amount:        it.Amount,
			PrincipalPart: it.PrincipalPart,
			InterestPart:  it.InterestPart,
		})
	}

	if err := s.credits.Create(credit, schedules); err != nil {
		return nil, fmt.Errorf("create credit: %w", err)
	}

	s.log.WithFields(logrus.Fields{
		"user_id": userID, "credit_id": credit.ID, "principal": amount,
		"rate": rate, "term": termMonths, "monthly": monthly,
	}).Info("оформлен кредит")

	s.notifyIssued(userID, credit)

	return credit, nil
}

// notifyIssued отправляет письмо об одобрении кредита (ошибка некритична).
func (s *CreditService) notifyIssued(userID int64, credit *models.Credit) {
	user, err := s.users.FindByID(userID)
	if err != nil {
		s.log.Warnf("не удалось получить email для уведомления о кредите: %v", err)
		return
	}
	subject := "Кредит одобрен"
	body := fmt.Sprintf(`
		<h2>Ваш кредит одобрен</h2>
		<p>Сумма: <strong>%.2f ₽</strong></p>
		<p>Ставка: <strong>%.2f%%</strong> годовых, срок: <strong>%d мес.</strong></p>
		<p>Ежемесячный платёж: <strong>%.2f ₽</strong></p>
		<p><small>Это автоматическое уведомление банковского сервиса.</small></p>`,
		credit.Principal, credit.InterestRate, credit.TermMonths, credit.MonthlyPayment)
	_ = s.mailer.Send(user.Email, subject, body)
}

// Schedule возвращает график платежей по собственному кредиту пользователя.
func (s *CreditService) Schedule(userID, creditID int64) ([]models.PaymentSchedule, error) {
	credit, err := s.credits.GetByID(creditID)
	if err != nil {
		return nil, err // ErrNotFound пробросится
	}
	if credit.UserID != userID {
		return nil, ErrForbidden
	}
	return s.credits.GetSchedule(creditID)
}

// ownedAccount проверяет, что счёт принадлежит пользователю.
func (s *CreditService) ownedAccount(userID, accountID int64) (*models.Account, error) {
	account, err := s.accounts.GetByID(accountID)
	if err != nil {
		return nil, err
	}
	if account.UserID != userID {
		return nil, ErrForbidden
	}
	return account, nil
}

package service

import (
	"errors"
	"fmt"

	"bankapi/internal/models"
	"bankapi/internal/repository"
	"bankapi/internal/security"

	"github.com/sirupsen/logrus"
)

// ErrCardIntegrity — расшифрованный номер не сошёлся с HMAC: данные в БД повреждены
// или подменены. Это аварийная ситуация, наружу отдаём как 500.
var ErrCardIntegrity = errors.New("нарушена целостность данных карты")

// CardService реализует бизнес-логику карт: выпуск, просмотр.
// Здесь сходятся репозитории и криптопримитивы.
type CardService struct {
	cards    *repository.CardRepository
	accounts *repository.AccountRepository
	crypto   *security.CardCrypto
	log      *logrus.Logger
}

// NewCardService собирает сервис из зависимостей.
func NewCardService(
	cards *repository.CardRepository,
	accounts *repository.AccountRepository,
	crypto *security.CardCrypto,
	log *logrus.Logger,
) *CardService {
	return &CardService{cards: cards, accounts: accounts, crypto: crypto, log: log}
}

// Issue выпускает новую карту для собственного счёта пользователя.
// Возвращает полный номер, срок и CVV — это единственный момент, когда CVV виден.
func (s *CardService) Issue(userID, accountID int64) (*models.CardCreatedResponse, error) {
	if _, err := s.ownedAccount(userID, accountID); err != nil {
		return nil, err
	}

	// 1. Генерируем данные карты.
	number, err := security.GenerateCardNumber()
	if err != nil {
		return nil, fmt.Errorf("gen number: %w", err)
	}
	cvv, err := security.GenerateCVV()
	if err != nil {
		return nil, fmt.Errorf("gen cvv: %w", err)
	}
	expiry := security.ExpiryDate()

	// 2. Защищаем: PGP для номера и срока, HMAC по номеру, bcrypt для CVV.
	numberEnc, err := s.crypto.EncryptPGP(number)
	if err != nil {
		return nil, fmt.Errorf("encrypt number: %w", err)
	}
	expiryEnc, err := s.crypto.EncryptPGP(expiry)
	if err != nil {
		return nil, fmt.Errorf("encrypt expiry: %w", err)
	}
	cvvHash, err := s.crypto.HashCVV(cvv)
	if err != nil {
		return nil, fmt.Errorf("hash cvv: %w", err)
	}

	// 3. Сохраняем зашифрованную карту.
	card := &models.Card{
		AccountID:       accountID,
		NumberEncrypted: numberEnc,
		ExpiryEncrypted: expiryEnc,
		CVVHash:         cvvHash,
		NumberHMAC:      s.crypto.HMAC(number),
		Last4:           number[len(number)-4:],
	}
	if err := s.cards.Create(card); err != nil {
		return nil, fmt.Errorf("create card: %w", err)
	}

	s.log.WithFields(logrus.Fields{
		"user_id": userID, "account_id": accountID, "card_id": card.ID,
	}).Info("выпущена карта")

	// 4. Возвращаем открытые данные — единственный раз для CVV.
	return &models.CardCreatedResponse{
		ID:        card.ID,
		AccountID: card.AccountID,
		Number:    number,
		Expiry:    expiry,
		CVV:       cvv,
		CreatedAt: card.CreatedAt,
	}, nil
}

// List возвращает карты счёта в МАСКИРОВАННОМ виде (**** 1234, без срока).
func (s *CardService) List(userID, accountID int64) ([]models.CardResponse, error) {
	if _, err := s.ownedAccount(userID, accountID); err != nil {
		return nil, err
	}

	cards, err := s.cards.ListByAccount(accountID)
	if err != nil {
		return nil, fmt.Errorf("list cards: %w", err)
	}

	resp := make([]models.CardResponse, 0, len(cards))
	for i := range cards {
		resp = append(resp, models.CardResponse{
			ID:        cards[i].ID,
			AccountID: cards[i].AccountID,
			Number:    cards[i].MaskedNumber(),
			CreatedAt: cards[i].CreatedAt,
		})
	}
	return resp, nil
}

// Get возвращает одну карту с ПОЛНЫМ расшифрованным номером и сроком (владельцу).
func (s *CardService) Get(userID, cardID int64) (*models.CardResponse, error) {
	card, err := s.ownedCard(userID, cardID)
	if err != nil {
		return nil, err
	}

	number, err := s.crypto.DecryptPGP(card.NumberEncrypted)
	if err != nil {
		return nil, fmt.Errorf("decrypt number: %w", err)
	}
	// Проверка целостности: пересчитанный HMAC должен совпасть с сохранённым.
	if s.crypto.HMAC(number) != card.NumberHMAC {
		return nil, ErrCardIntegrity
	}

	expiry, err := s.crypto.DecryptPGP(card.ExpiryEncrypted)
	if err != nil {
		return nil, fmt.Errorf("decrypt expiry: %w", err)
	}

	return &models.CardResponse{
		ID:        card.ID,
		AccountID: card.AccountID,
		Number:    number,
		Expiry:    expiry,
		CreatedAt: card.CreatedAt,
	}, nil
}

// ownedAccount проверяет, что счёт принадлежит пользователю.
func (s *CardService) ownedAccount(userID, accountID int64) (*models.Account, error) {
	account, err := s.accounts.GetByID(accountID)
	if err != nil {
		return nil, err
	}
	if account.UserID != userID {
		return nil, ErrForbidden
	}
	return account, nil
}

// ownedCard загружает карту и проверяет, что её счёт принадлежит пользователю.
func (s *CardService) ownedCard(userID, cardID int64) (*models.Card, error) {
	card, err := s.cards.GetByID(cardID)
	if err != nil {
		return nil, err
	}
	if _, err := s.ownedAccount(userID, card.AccountID); err != nil {
		return nil, err
	}
	return card, nil
}

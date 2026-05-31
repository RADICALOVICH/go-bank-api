package models

import (
	"errors"
	"time"
)

// Card — карта как она хранится в БД. Все чувствительные поля помечены json:"-",
// чтобы зашифрованные байты/хеши НИКОГДА не попали в ответ API.
type Card struct {
	ID              int64     `json:"id"`
	AccountID       int64     `json:"account_id"`
	NumberEncrypted []byte    `json:"-"` // PGP-шифртекст номера
	ExpiryEncrypted []byte    `json:"-"` // PGP-шифртекст срока
	CVVHash         string    `json:"-"` // bcrypt-хеш CVV
	NumberHMAC      string    `json:"-"` // HMAC-SHA256 номера
	Last4           string    `json:"-"` // последние 4 цифры (для маски)
	CreatedAt       time.Time `json:"created_at"`
}

// CardResponse — то, что отдаём клиенту. Заполняется сервисом после расшифровки.
// В списке Number маскируется, Expiry опускается; при просмотре одной карты —
// полный номер и срок.
type CardResponse struct {
	ID        int64     `json:"id"`
	AccountID int64     `json:"account_id"`
	Number    string    `json:"number"`           // полный или маскированный
	Expiry    string    `json:"expiry,omitempty"` // MM/YY, только при детальном просмотре
	CreatedAt time.Time `json:"created_at"`
}

// CardCreatedResponse — ответ на выпуск карты. CVV и полный номер показываются
// ТОЛЬКО здесь, один раз: в БД CVV хранится лишь как bcrypt-хеш и больше нигде
// не возвращается.
type CardCreatedResponse struct {
	ID        int64     `json:"id"`
	AccountID int64     `json:"account_id"`
	Number    string    `json:"number"`
	Expiry    string    `json:"expiry"`
	CVV       string    `json:"cvv"`
	CreatedAt time.Time `json:"created_at"`
}

// CreateCardRequest — тело запроса POST /cards: для какого счёта выпустить карту.
type CreateCardRequest struct {
	AccountID int64 `json:"account_id"`
}

// Validate проверяет запрос на выпуск карты.
func (r *CreateCardRequest) Validate() error {
	if r.AccountID <= 0 {
		return errors.New("укажите корректный account_id")
	}
	return nil
}

// MaskedNumber возвращает номер в виде "**** **** **** 1234" по last4.
func (c *Card) MaskedNumber() string {
	return "**** **** **** " + c.Last4
}

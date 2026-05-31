package security

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"golang.org/x/crypto/bcrypt"
)

// CardCrypto собирает все криптооперации над данными карты:
// симметричное PGP-шифрование (номер, срок), HMAC (целостность), bcrypt (CVV).
// Секреты хранятся внутри и приходят из конфигурации.
type CardCrypto struct {
	passphrase []byte // для симметричного PGP
	hmacSecret []byte // ключ для HMAC-SHA256
}

// NewCardCrypto создаёт набор криптоопераций из секретов конфигурации.
func NewCardCrypto(passphrase, hmacSecret string) *CardCrypto {
	return &CardCrypto{
		passphrase: []byte(passphrase),
		hmacSecret: []byte(hmacSecret),
	}
}

// --- PGP (симметричное, обратимое: для номера и срока) ---

// EncryptPGP шифрует строку парольной фразой и возвращает PGP-пакет (байты).
func (c *CardCrypto) EncryptPGP(plaintext string) ([]byte, error) {
	var buf bytes.Buffer
	w, err := openpgp.SymmetricallyEncrypt(&buf, c.passphrase, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("pgp encrypt init: %w", err)
	}
	if _, err := w.Write([]byte(plaintext)); err != nil {
		return nil, fmt.Errorf("pgp write: %w", err)
	}
	if err := w.Close(); err != nil { // Close дописывает финальные байты пакета
		return nil, fmt.Errorf("pgp close: %w", err)
	}
	return buf.Bytes(), nil
}

// DecryptPGP расшифровывает PGP-пакет той же парольной фразой.
func (c *CardCrypto) DecryptPGP(ciphertext []byte) (string, error) {
	// ReadMessage запрашивает пароль через prompt. Чтобы при неверном пароле не
	// зациклиться, отдаём его лишь один раз, дальше — ошибку.
	tried := false
	prompt := func(_ []openpgp.Key, _ bool) ([]byte, error) {
		if tried {
			return nil, errors.New("неверная парольная фраза")
		}
		tried = true
		return c.passphrase, nil
	}

	md, err := openpgp.ReadMessage(bytes.NewReader(ciphertext), nil, prompt, nil)
	if err != nil {
		return "", fmt.Errorf("pgp decrypt: %w", err)
	}
	plaintext, err := io.ReadAll(md.UnverifiedBody)
	if err != nil {
		return "", fmt.Errorf("pgp read body: %w", err)
	}
	return string(plaintext), nil
}

// --- HMAC (детерминированный, с ключом: целостность + поиск) ---

// HMAC возвращает HMAC-SHA256 от данных в виде hex-строки.
func (c *CardCrypto) HMAC(data string) string {
	h := hmac.New(sha256.New, c.hmacSecret)
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}

// --- bcrypt (необратимый: для CVV) ---

// HashCVV возвращает bcrypt-хеш CVV.
func (c *CardCrypto) HashCVV(cvv string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(cvv), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash cvv: %w", err)
	}
	return string(h), nil
}

// CheckCVV проверяет CVV против сохранённого bcrypt-хеша (nil = совпало).
func (c *CardCrypto) CheckCVV(hash, cvv string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(cvv))
}

// --- Генерация данных карты (без секретов) ---

// GenerateCardNumber создаёт 16-значный номер, валидный по алгоритму Луна.
// Первые 15 цифр случайны (crypto/rand), 16-я — контрольная.
func GenerateCardNumber() (string, error) {
	digits := make([]int, 16)
	for i := 0; i < 15; i++ {
		d, err := randomDigit()
		if err != nil {
			return "", err
		}
		digits[i] = d
	}
	digits[15] = luhnCheckDigit(digits[:15])

	var sb strings.Builder
	for _, d := range digits {
		sb.WriteByte(byte('0' + d))
	}
	return sb.String(), nil
}

// GenerateCVV возвращает случайный трёхзначный CVV (с ведущими нулями).
func GenerateCVV() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000))
	if err != nil {
		return "", fmt.Errorf("gen cvv: %w", err)
	}
	return fmt.Sprintf("%03d", n.Int64()), nil
}

// ExpiryDate возвращает срок действия в формате MM/YY (текущая дата + 3 года).
func ExpiryDate() string {
	return time.Now().AddDate(3, 0, 0).Format("01/06")
}

// ValidLuhn проверяет, проходит ли номер контроль по алгоритму Луна.
func ValidLuhn(number string) bool {
	sum := 0
	double := false
	for i := len(number) - 1; i >= 0; i-- {
		c := number[i]
		if c < '0' || c > '9' {
			return false
		}
		d := int(c - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

// luhnCheckDigit вычисляет контрольную цифру для набора первых цифр номера.
func luhnCheckDigit(payload []int) int {
	sum := 0
	double := true // ближайшая к контрольной цифра (справа) — удваивается
	for i := len(payload) - 1; i >= 0; i-- {
		d := payload[i]
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return (10 - sum%10) % 10
}

// randomDigit возвращает криптослучайную цифру 0..9.
func randomDigit() (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10))
	if err != nil {
		return 0, fmt.Errorf("rand digit: %w", err)
	}
	return int(n.Int64()), nil
}

package security

import "testing"

func TestGeneratedCardNumberPassesLuhn(t *testing.T) {
	for i := 0; i < 100; i++ {
		number, err := GenerateCardNumber()
		if err != nil {
			t.Fatalf("генерация номера: %v", err)
		}
		if len(number) != 16 {
			t.Fatalf("ожидали 16 цифр, получили %d (%s)", len(number), number)
		}
		if !ValidLuhn(number) {
			t.Fatalf("номер %s не прошёл Луна", number)
		}
	}
}

func TestValidLuhnRejectsBadNumber(t *testing.T) {
	// 1111111111111111 не кратно по Луну.
	if ValidLuhn("1111111111111111") {
		t.Fatal("ожидали, что номер невалиден по Луна")
	}
}

func TestPGPRoundTrip(t *testing.T) {
	c := NewCardCrypto("test-passphrase", "test-hmac")
	const plaintext = "4561261212345467"

	ciphertext, err := c.EncryptPGP(plaintext)
	if err != nil {
		t.Fatalf("шифрование: %v", err)
	}
	if string(ciphertext) == plaintext {
		t.Fatal("шифртекст совпал с открытым текстом")
	}

	decrypted, err := c.DecryptPGP(ciphertext)
	if err != nil {
		t.Fatalf("расшифровка: %v", err)
	}
	if decrypted != plaintext {
		t.Fatalf("после расшифровки ожидали %q, получили %q", plaintext, decrypted)
	}
}

func TestPGPWrongPassphraseFails(t *testing.T) {
	enc := NewCardCrypto("right-pass", "h")
	ciphertext, err := enc.EncryptPGP("secret")
	if err != nil {
		t.Fatalf("шифрование: %v", err)
	}

	dec := NewCardCrypto("wrong-pass", "h")
	if _, err := dec.DecryptPGP(ciphertext); err == nil {
		t.Fatal("ожидали ошибку при неверной парольной фразе")
	}
}

func TestHMACDeterministic(t *testing.T) {
	c := NewCardCrypto("p", "secret-key")
	a := c.HMAC("4561261212345467")
	b := c.HMAC("4561261212345467")
	if a != b {
		t.Fatal("HMAC должен быть детерминирован для одного входа")
	}
	if a == c.HMAC("4561261212345468") {
		t.Fatal("HMAC разных номеров не должен совпадать")
	}
}

func TestCVVHashAndCheck(t *testing.T) {
	c := NewCardCrypto("p", "h")
	hash, err := c.HashCVV("123")
	if err != nil {
		t.Fatalf("хеш CVV: %v", err)
	}
	if err := c.CheckCVV(hash, "123"); err != nil {
		t.Fatalf("верный CVV не прошёл проверку: %v", err)
	}
	if err := c.CheckCVV(hash, "999"); err == nil {
		t.Fatal("неверный CVV не должен проходить проверку")
	}
}

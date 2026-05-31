-- Банковские карты. Чувствительные данные хранятся защищённо:
--   number_encrypted / expiry_encrypted — PGP-шифртекст (BYTEA),
--   cvv_hash — bcrypt-хеш (необратим),
--   number_hmac — HMAC-SHA256 по номеру (целостность + поиск без расшифровки),
--   last4 — последние 4 цифры открыто, только для маскированного показа (**** 1234).
CREATE TABLE IF NOT EXISTS cards (
    id               BIGSERIAL   PRIMARY KEY,
    account_id       BIGINT      NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    number_encrypted BYTEA       NOT NULL,
    expiry_encrypted BYTEA       NOT NULL,
    cvv_hash         TEXT        NOT NULL,
    number_hmac      TEXT        NOT NULL UNIQUE,
    last4            TEXT        NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Поиск карты по HMAC номера (например, при оплате по номеру).
CREATE INDEX IF NOT EXISTS idx_cards_account_id ON cards(account_id);

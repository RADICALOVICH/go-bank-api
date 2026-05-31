-- Банковские счета пользователей.
CREATE TABLE IF NOT EXISTS accounts (
    id         BIGSERIAL     PRIMARY KEY,
    user_id    BIGINT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    balance    NUMERIC(15,2) NOT NULL DEFAULT 0 CHECK (balance >= 0),
    currency   TEXT          NOT NULL DEFAULT 'RUB' CHECK (currency = 'RUB'),
    created_at TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ   NOT NULL DEFAULT now()
);

-- Ускоряет выборку всех счетов пользователя (GET /accounts).
CREATE INDEX IF NOT EXISTS idx_accounts_user_id ON accounts(user_id);

-- История денежных операций (двойная запись: перевод = 2 строки).
-- amount со знаком: + приход на счёт, - расход со счёта.
CREATE TABLE IF NOT EXISTS transactions (
    id                 BIGSERIAL     PRIMARY KEY,
    account_id         BIGINT        NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    type               TEXT          NOT NULL, -- deposit | withdrawal | transfer
    amount             NUMERIC(15,2) NOT NULL,
    related_account_id BIGINT        REFERENCES accounts(id) ON DELETE SET NULL,
    description        TEXT          NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ   NOT NULL DEFAULT now()
);

-- Быстрая выборка истории по счёту (GET /accounts/{id}/transactions).
CREATE INDEX IF NOT EXISTS idx_transactions_account_id ON transactions(account_id);

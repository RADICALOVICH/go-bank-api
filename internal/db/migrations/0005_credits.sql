-- Кредиты пользователей.
CREATE TABLE IF NOT EXISTS credits (
    id              BIGSERIAL     PRIMARY KEY,
    user_id         BIGINT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_id      BIGINT        NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    principal       NUMERIC(15,2) NOT NULL,          -- тело кредита
    interest_rate   NUMERIC(6,2)  NOT NULL,          -- годовая ставка % (ЦБ + маржа)
    term_months     INT           NOT NULL,          -- срок в месяцах
    monthly_payment NUMERIC(15,2) NOT NULL,          -- аннуитетный платёж
    status          TEXT          NOT NULL DEFAULT 'active', -- active | paid
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_credits_user_id ON credits(user_id);

-- График платежей по кредиту.
CREATE TABLE IF NOT EXISTS payment_schedules (
    id             BIGSERIAL     PRIMARY KEY,
    credit_id      BIGINT        NOT NULL REFERENCES credits(id) ON DELETE CASCADE,
    payment_number INT           NOT NULL,           -- 1..term_months
    due_date       DATE          NOT NULL,           -- дата платежа
    amount         NUMERIC(15,2) NOT NULL,           -- сумма платежа за период
    principal_part NUMERIC(15,2) NOT NULL,           -- часть тела
    interest_part  NUMERIC(15,2) NOT NULL,           -- часть процентов
    penalty        NUMERIC(15,2) NOT NULL DEFAULT 0, -- штраф за просрочку (+10%)
    paid           BOOLEAN       NOT NULL DEFAULT false,
    paid_at        TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_schedules_credit_id ON payment_schedules(credit_id);
-- Для шедулера (блок 7): быстро найти неоплаченные просроченные платежи.
CREATE INDEX IF NOT EXISTS idx_schedules_due ON payment_schedules(due_date) WHERE paid = false;

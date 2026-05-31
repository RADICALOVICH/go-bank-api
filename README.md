# Bank API — банковский REST-сервис на Go

REST API банковского сервиса: пользователи, счета, переводы, виртуальные карты,
кредиты с аннуитетными платежами, аналитика. Интеграции с **ЦБ РФ** (ключевая
ставка по SOAP) и **SMTP** (email-уведомления). Чистая слоистая архитектура,
JWT-аутентификация, шифрование данных карт (PGP + HMAC + bcrypt).

## Содержание
- [Возможности](#возможности)
- [Архитектура](#архитектура)
- [Стек](#стек)
- [Быстрый старт](#быстрый-старт)
- [Переменные окружения](#переменные-окружения)
- [Эндпоинты](#эндпоинты)
- [Примеры запросов](#примеры-запросов)
- [Безопасность](#безопасность)
- [Структура проекта](#структура-проекта)

## Возможности

- Регистрация и аутентификация (JWT, срок 24 часа).
- Банковские счета: создание, пополнение, списание.
- Переводы между счетами (атомарная транзакция БД, двойная запись).
- История операций по счёту.
- Виртуальные карты: генерация номера по алгоритму Луна, хранение номера/срока
  в PGP-шифровании, HMAC для целостности, CVV — bcrypt.
- Кредиты: расчёт аннуитетного платежа, график платежей, ставка = ключевая
  ставка ЦБ РФ + маржа банка.
- Шедулер: автосписание платежей по графику, штраф +10% при нехватке средств.
- Аналитика: доходы/расходы за месяц, кредитная нагрузка, прогноз баланса.
- Email-уведомления о выдаче кредита и списании платежа.

## Архитектура

Чистая слоистая архитектура — запрос проходит сверху вниз:

```
HTTP → router → middleware (JWT) → handler → service → repository → PostgreSQL
                                       │          │
                                       │          └─ + интеграции (ЦБ РФ, SMTP), finance
                                       └─ валидация, HTTP-статусы
```

- **models** — структуры данных и DTO, валидация полей, JSON-теги.
- **repository** — инкапсуляция SQL, параметризованные запросы, транзакции.
- **service** — бизнес-логика, проверка прав, интеграции.
- **handler** — разбор запроса, вызов сервиса, формирование JSON-ответа.
- **middleware** — проверка JWT, проброс `userID` в контекст.

## Стек

- Go 1.25
- PostgreSQL 17
- gorilla/mux — маршрутизация
- lib/pq — драйвер PostgreSQL
- golang-jwt/jwt/v5 — JWT
- ProtonMail/go-crypto — PGP
- golang.org/x/crypto/bcrypt — хеширование
- beevik/etree — парсинг XML (ЦБ РФ)
- go-mail/mail v2 — отправка email
- logrus — логирование
- Docker Compose (приложение + PostgreSQL + Mailhog)

## Быстрый старт

Нужен установленный Docker.

```bash
# 1. Поднять весь стек (приложение, БД, Mailhog)
docker compose up -d --build

# 2. Проверить, что сервис жив
curl localhost:8080/health
# {"status":"ok"}
```

- API: `http://localhost:8080`
- Mailhog (просмотр писем): `http://localhost:8025`
- PostgreSQL: `localhost:5432` (пользователь/пароль/база — `bank`)

Остановить:
```bash
docker compose down        # остановить
docker compose down -v      # остановить и удалить данные БД
```

Миграции применяются автоматически при старте приложения (встроенный мигратор,
каталог `internal/db/migrations`).

## Переменные окружения

Скопируйте `.env.example` в `.env` при необходимости. Значения по умолчанию
подходят для docker-compose.

| Переменная | По умолчанию | Назначение |
|------------|--------------|------------|
| `APP_PORT` | `8080` | порт HTTP |
| `DB_HOST` `DB_PORT` `DB_USER` `DB_PASSWORD` `DB_NAME` | `db`/`5432`/`bank`… | подключение к PostgreSQL |
| `JWT_SECRET` | — | секрет для подписи JWT |
| `HMAC_SECRET` | — | ключ HMAC для номеров карт |
| `PGP_PASSPHRASE` | — | парольная фраза для PGP-шифрования карт |
| `CREDIT_MARGIN` | `5` | маржа банка к ставке ЦБ (проц. пункты) |
| `SCHEDULER_INTERVAL` | `12h` | период автосписания платежей (`12h`, `30s`…) |
| `SMTP_HOST` `SMTP_PORT` `SMTP_USER` `SMTP_PASSWORD` `SMTP_FROM` | `mailhog`/`1025`… | SMTP; при пустом `SMTP_HOST` письма пропускаются |
| `LOG_LEVEL` | `debug` | `debug`/`info`/`warn`/`error` |

## Эндпоинты

### Публичные
| Метод | Путь | Описание |
|-------|------|----------|
| GET | `/health` | проверка живости |
| POST | `/register` | регистрация |
| POST | `/login` | аутентификация, выдача JWT |

### Защищённые (заголовок `Authorization: Bearer <token>`)
| Метод | Путь | Описание |
|-------|------|----------|
| POST | `/accounts` | создать счёт |
| GET | `/accounts` | список своих счетов |
| GET | `/accounts/{id}` | один счёт |
| POST | `/accounts/{id}/deposit` | пополнить счёт |
| POST | `/accounts/{id}/withdraw` | списать со счёта |
| GET | `/accounts/{id}/transactions` | история операций |
| POST | `/transfer` | перевод между счетами |
| POST | `/cards` | выпустить карту |
| GET | `/accounts/{id}/cards` | карты счёта (маскированные) |
| GET | `/cards/{id}` | карта с полным номером (владельцу) |
| POST | `/credits` | оформить кредит |
| GET | `/credits/{creditId}/schedule` | график платежей |
| GET | `/analytics` | доходы/расходы + кредитная нагрузка |
| GET | `/accounts/{id}/predict?days=N` | прогноз баланса (N ≤ 365) |

Денежные суммы — в рублях (валюта только RUB).

## Примеры запросов

```bash
B=localhost:8080

# Регистрация
curl -X POST $B/register \
  -d '{"email":"vasya@mail.ru","username":"vasya","password":"secret123"}'

# Логин → получить токен
TOKEN=$(curl -s -X POST $B/login \
  -d '{"login":"vasya","password":"secret123"}' \
  | sed -E 's/.*"token":"([^"]+)".*/\1/')

# Создать счёт
curl -X POST $B/accounts -H "Authorization: Bearer $TOKEN"

# Пополнить счёт 1
curl -X POST $B/accounts/1/deposit -H "Authorization: Bearer $TOKEN" \
  -d '{"amount":1000.50}'

# Перевод со счёта 1 на счёт 2
curl -X POST $B/transfer -H "Authorization: Bearer $TOKEN" \
  -d '{"from_account_id":1,"to_account_id":2,"amount":200.25}'

# Выпустить карту для счёта 1 (number/expiry/cvv видны только здесь)
curl -X POST $B/cards -H "Authorization: Bearer $TOKEN" \
  -d '{"account_id":1}'

# Оформить кредит (ставка подтягивается из ЦБ РФ)
curl -X POST $B/credits -H "Authorization: Bearer $TOKEN" \
  -d '{"account_id":1,"amount":100000,"term_months":12}'

# График платежей по кредиту 1
curl $B/credits/1/schedule -H "Authorization: Bearer $TOKEN"

# Аналитика
curl $B/analytics -H "Authorization: Bearer $TOKEN"

# Прогноз баланса счёта 1 на 90 дней
curl "$B/accounts/1/predict?days=90" -H "Authorization: Bearer $TOKEN"
```

## Безопасность

- **Пароли** — bcrypt.
- **Данные карт** — номер и срок шифруются PGP (симметрично), CVV хешируется
  bcrypt, по номеру считается HMAC-SHA256 (целостность + поиск). В БД нет
  открытых номеров и CVV.
- **JWT** — HS256, проверка алгоритма подписи (защита от alg-confusion), срок 24ч.
- **SQL-инъекции** — все запросы параметризованы.
- **Проверка прав** — операции возможны только со своими счетами/картами/кредитами
  (иначе 403).
- **Идемпотентность баланса** — списания атомарны (`balance >= amount` в SQL +
  ограничение `CHECK (balance >= 0)`), переводы — в транзакции с блокировкой строк.

## Структура проекта

```
cmd/server/            точка входа (сборка зависимостей, роуты, graceful shutdown)
internal/
  config/              конфигурация из ENV
  logger/              настройка logrus
  db/                  подключение к БД + мигратор
    migrations/        SQL-миграции (применяются по порядку)
  models/              структуры данных, DTO, валидация
  repository/          SQL-запросы, транзакции
  service/             бизнес-логика, проверка прав
  handler/             HTTP-обработчики, формирование ответов
  middleware/          JWT-аутентификация
  security/            JWT, PGP/HMAC/bcrypt, генерация карт (Луна)
  finance/             расчёт аннуитета и графика платежей
  cbr/                 клиент ЦБ РФ (SOAP)
  mailer/              отправка email
  scheduler/           фоновое автосписание платежей
docker-compose.yml     приложение + PostgreSQL + Mailhog
Dockerfile             multi-stage сборка
```

## Таблицы БД

Схема создаётся автоматически миграциями (`internal/db/migrations`) при первом запуске.

### `users` — пользователи
| Поле | Бизнес-название | Тип | Описание |
|------|-----------------|-----|----------|
| `id` | Идентификатор | BIGSERIAL PK | первичный ключ |
| `email` | Email | TEXT, UNIQUE, NOT NULL | почта, уникальна |
| `username` | Логин | TEXT, UNIQUE, NOT NULL | имя пользователя, уникально |
| `password_hash` | Хеш пароля | TEXT, NOT NULL | bcrypt-хеш пароля |
| `created_at` | Дата создания | TIMESTAMPTZ | момент регистрации |
| `updated_at` | Дата обновления | TIMESTAMPTZ | последнее изменение |

### `accounts` — банковские счета
| Поле | Бизнес-название | Тип | Описание |
|------|-----------------|-----|----------|
| `id` | Идентификатор | BIGSERIAL PK | первичный ключ |
| `user_id` | Владелец | BIGINT FK → users | чей счёт |
| `balance` | Баланс | NUMERIC(15,2), CHECK ≥ 0 | остаток в рублях |
| `currency` | Валюта | TEXT, CHECK = 'RUB' | только RUB |
| `created_at` | Дата создания | TIMESTAMPTZ | момент открытия |
| `updated_at` | Дата обновления | TIMESTAMPTZ | последнее изменение баланса |

### `cards` — банковские карты
| Поле | Бизнес-название | Тип | Описание |
|------|-----------------|-----|----------|
| `id` | Идентификатор | BIGSERIAL PK | первичный ключ |
| `account_id` | Счёт карты | BIGINT FK → accounts | к какому счёту привязана |
| `number_encrypted` | Номер (шифр) | BYTEA, NOT NULL | номер карты, PGP-шифртекст |
| `expiry_encrypted` | Срок (шифр) | BYTEA, NOT NULL | срок действия MM/YY, PGP-шифртекст |
| `cvv_hash` | Хеш CVV | TEXT, NOT NULL | bcrypt-хеш CVV |
| `number_hmac` | HMAC номера | TEXT, UNIQUE, NOT NULL | HMAC-SHA256 номера (целостность + поиск) |
| `last4` | Последние 4 цифры | TEXT, NOT NULL | для маскированного показа |
| `created_at` | Дата выпуска | TIMESTAMPTZ | момент выпуска карты |

### `transactions` — история операций (двойная запись)
| Поле | Бизнес-название | Тип | Описание |
|------|-----------------|-----|----------|
| `id` | Идентификатор | BIGSERIAL PK | первичный ключ |
| `account_id` | Счёт | BIGINT FK → accounts | по какому счёту движение |
| `type` | Тип операции | TEXT | deposit / withdrawal / transfer / credit_payment |
| `amount` | Сумма | NUMERIC(15,2) | со знаком: + приход, − расход |
| `related_account_id` | Вторая сторона | BIGINT FK → accounts, NULL | счёт-контрагент (для переводов) |
| `description` | Описание | TEXT | комментарий к операции |
| `created_at` | Дата операции | TIMESTAMPTZ | момент проводки |

### `credits` — кредиты
| Поле | Бизнес-название | Тип | Описание |
|------|-----------------|-----|----------|
| `id` | Идентификатор | BIGSERIAL PK | первичный ключ |
| `user_id` | Заёмщик | BIGINT FK → users | кому выдан |
| `account_id` | Счёт кредита | BIGINT FK → accounts | куда зачислен / откуда списываются платежи |
| `principal` | Тело кредита | NUMERIC(15,2) | сумма кредита |
| `interest_rate` | Годовая ставка | NUMERIC(6,2) | ставка ЦБ + маржа, % |
| `term_months` | Срок | INT | срок в месяцах |
| `monthly_payment` | Платёж в месяц | NUMERIC(15,2) | аннуитетный платёж |
| `status` | Статус | TEXT | active / paid |
| `created_at` | Дата выдачи | TIMESTAMPTZ | момент оформления |

### `payment_schedules` — график платежей
| Поле | Бизнес-название | Тип | Описание |
|------|-----------------|-----|----------|
| `id` | Идентификатор | BIGSERIAL PK | первичный ключ |
| `credit_id` | Кредит | BIGINT FK → credits | к какому кредиту |
| `payment_number` | Номер платежа | INT | порядковый номер (1..срок) |
| `due_date` | Дата платежа | DATE | плановая дата списания |
| `amount` | Сумма платежа | NUMERIC(15,2) | платёж за период |
| `principal_part` | Часть тела | NUMERIC(15,2) | сколько идёт на тело долга |
| `interest_part` | Часть процентов | NUMERIC(15,2) | сколько идёт на проценты |
| `penalty` | Штраф | NUMERIC(15,2) | штраф за просрочку (+10%) |
| `paid` | Оплачен | BOOLEAN | признак оплаты |
| `paid_at` | Дата оплаты | TIMESTAMPTZ, NULL | момент списания |

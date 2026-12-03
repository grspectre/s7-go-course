# Ledger Library (hw07-ledger)

Библиотека бизнес-логики сервиса учёта финансовых транзакций и управления лимитами бюджетов
(Тема 7: Базы данных).

В ДЗ 7 данные хранятся в **PostgreSQL**, а агрегированные отчёты кэшируются в **Redis**.
Публичные контракты пакета (`Transaction`, `Budget`, валидация, `ErrBudgetExceeded`) сохранены
совместимыми с ДЗ 5–6.

## Изменения относительно hw06-ledger (ДЗ 7)

- Модуль переименован: `hw06-ledger` → `hw07-ledger`.
- Хранилище переведено на **PostgreSQL** (драйвер `github.com/jackc/pgx/v5/stdlib`, `database/sql`):
  - `SetBudget` выполняет UPSERT в таблицу `budgets`;
  - `AddTransactionAndGet` проверяет бюджет через `SUM(amount)` и вставляет запись в `expenses`
    через `INSERT ... RETURNING id`;
  - `ListBudgets`/`ListTransactions` читают данные из БД (пустые результаты — не-nil срезы);
  - `Reset()` очищает таблицы через `TRUNCATE TABLE expenses, budgets RESTART IDENTITY`.
- Добавлен **пул соединений** (`SetMaxOpenConns(10)`, `SetMaxIdleConns(5)`,
  `SetConnMaxLifetime(30m)`) и `PingContext` с таймаутом 5 секунд — см. `internal/db`.
- Добавлен **Redis-кэш** (`github.com/redis/go-redis/v9`, пакет `internal/cache`):
  - `ListBudgets` кэшируется под ключом `budgets:all` (TTL 20 секунд), ключ инвалидируется в `SetBudget`;
  - новый `GetReportSummary(ctx, from, to)` кэшируется под ключом
    `report:summary:<YYYY-MM-DD>:<YYYY-MM-DD>` (TTL 30 секунд).
- **In-memory fallback**: если `*sql.DB` не задан (unit-тесты без Docker), пакет прозрачно
  работает с прежним хранилищем в оперативной памяти. Redis также необязателен.
- Сигнатуры методов чтения изменились: `ListTransactions()`/`ListBudgets()` возвращают
  `([]T, error)`, `Reset()` возвращает `error` (работа с БД может завершиться ошибкой).

## Структура

```text
hw07-ledger
├── ledger.go                  # пакет ledger: доменные модели, валидация, PostgreSQL + fallback
├── ledger_test.go             # unit-тесты + интеграционный тест PostgreSQL (skip без DATABASE_URL)
├── db_test.go                 # helper для интеграционных тестов (открытие пула)
├── migrations/
│   └── 00001_init_schema.sql  # миграция Goose (таблицы budgets/expenses, индекс)
├── internal/db/db.go          # Open(ctx) + настройка пула соединений PostgreSQL
├── internal/cache/cache.go    # клиент Redis, безопасная работа без Redis
├── cmd/ledger/main.go         # демонстрация работы библиотеки
├── docker-compose.yml         # PostgreSQL 16 + Redis 7 с healthcheck
└── budgets.json               # пример файла бюджетов для LoadBudgets
```

## Публичный API

**Модели и интерфейсы:**

- `Transaction{ID, Amount, Category, Description, Date}` с `Validate() error`;
- `Budget{Category, Limit, Period}` с `Validate() error`;
- `Validatable`, `CheckValid(v Validatable) error` (ДЗ 4);
- `Ledger` — хранилище поверх PostgreSQL (`NewLedgerWithDB(db)`), либо `ledger.New(ctx)`,
  которое само открывает PostgreSQL и Redis из переменных окружения;
- `ReportSummary{From, To, Total, ByCategory}` / `ReportCategory{Category, Total}` — отчёт.

**Sentinel-ошибки:**

- `ErrInvalidAmount` (`ErrZeroAmount` — псевдоним), `ErrEmptyCategory`, `ErrInvalidLimit`,
  `ErrInvalidDate`;
- `ErrBudgetExceeded` — превышение лимита (оборачивается в `*BudgetExceededError`,
  проверяется через `errors.Is`);
- `ErrInvalidDateRange` — начало интервала отчёта позже конца.

**Методы `*Ledger`:**

| Метод | Назначение |
|-------|------------|
| `AddTransaction(tx) error` | валидация + проверка лимита + `INSERT` в PostgreSQL |
| `AddTransactionAndGet(tx) (Transaction, error)` | то же, но возвращает сохранённую запись с `ID` |
| `ListTransactions() ([]Transaction, error)` | транзакции из БД (дата/ID по убыванию) |
| `SetBudget(b) error` | валидация + UPSERT бюджета, инвалидация `budgets:all` |
| `GetBudget(category) (Budget, bool)` | поиск без учёта регистра (через `ListBudgets`) |
| `Budgets() map[string]Budget` | бюджеты в виде map |
| `ListBudgets() ([]Budget, error)` | бюджеты (сортировка по категории, Redis-кэш) |
| `LoadBudgets(r io.Reader) error` | загрузка бюджетов из JSON-потока |
| `CategorySpent(category) float64` | сумма расходов по категории |
| `GetReportSummary(ctx, from, to)` | сводный отчёт по категориям с кэшем Redis |
| `Reset() error` | `TRUNCATE` таблиц (или очистка fallback) |

Функции уровня пакета (`InitDB`, `InitCache`, `AddTransaction`, `ListTransactions`, `SetBudget`,
`ListBudgets`, `LoadBudgets`, `GetReportSummary`, `Reset`) работают с глобальным `defaultLedger`.

## Миграции (Goose)

```bash
# Установить goose:
go install github.com/pressly/goose/v3/cmd/goose@latest

export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashcraft?sslmode=disable"

# Применить:
goose -dir ./migrations postgres "$DATABASE_URL" up

# Откатить:
goose -dir ./migrations postgres "$DATABASE_URL" down

# Статус:
goose -dir ./migrations postgres "$DATABASE_URL" status
```

Из корня репозитория путь к миграциям — `./hw07-ledger/migrations`.

## Переменные окружения

| Переменная | Значение по умолчанию | Назначение |
|------------|-----------------------|------------|
| `DATABASE_URL` | — | приоритетный DSN PostgreSQL |
| `DB_HOST` | `localhost` | хост PostgreSQL (если `DATABASE_URL` пуст) |
| `DB_PORT` | `5432` | порт |
| `DB_USER` | `postgres` | пользователь |
| `DB_PASS` | `postgres` | пароль |
| `DB_NAME` | `cashapp` | имя базы |
| `DB_SSLMODE` | `disable` | режим SSL |
| `REDIS_ADDR` | `localhost:6379` | адрес Redis |
| `REDIS_DB` | `0` | номер базы Redis |
| `REDIS_PASSWORD` | `""` | пароль Redis |

Пример DSN: `postgres://postgres:postgres@localhost:5432/cashcraft?sslmode=disable`.

> Обратите внимание: `docker-compose.yml` создаёт базу `cashcraft`, а встроенное значение
> `DB_NAME` по умолчанию — `cashapp`. Поэтому для запуска с compose задайте `DATABASE_URL`
> (как в примерах выше) либо `DB_NAME=cashcraft`.

## Запуск PostgreSQL и Redis

```bash
# Из директории hw07-ledger:
docker compose up -d

# Или вручную:
docker run -d --name hw07-postgres -p 5432:5432 \
  -e POSTGRES_DB=cashcraft -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=postgres \
  postgres:16-alpine

docker run -d --name hw07-redis -p 6379:6379 redis:7-alpine
```

## Запуск демонстрации

```bash
cd hw07-ledger
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashcraft?sslmode=disable"
go run ./cmd/ledger
```

Или из корня репозитория:

```bash
go run ./hw07-ledger/cmd/ledger
```

## Запуск тестов

```bash
cd hw07-ledger
go test -v ./...
```

По умолчанию тесты работают на in-memory fallback и **не требуют Docker**. Интеграционный
тест `TestPostgresLedger` включается только при заданном `DATABASE_URL` и пропускается (`t.Skip`),
если PostgreSQL недоступен:

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashcraft?sslmode=disable"
go test -run TestPostgresLedger -v ./...
```

# s7-go-course

Репозиторий заданий курса «Разработка на Go».

## Структура репозитория

- [`hw01`](./hw01) — Домашнее задание 1: Знакомство с Go и workspace (системный отчёт: пользователь ОС, версия Go, CLI-аргументы).
- [`hw02-gateway`](./hw02-gateway) — Домашнее задание 2 (Задание 1): HTTP-шлюз (Gateway) на порту 8080 с эндпоинтом `GET /ping`.
- [`hw02-ledger`](./hw02-ledger) — Домашнее задание 2 (Задание 2): Сервис бизнес-логики (Ledger) для учёта транзакций в оперативной памяти (`AddTransaction`, `ListTransactions`).
- [`hw03-ledger`](./hw03-ledger) — Домашнее задание 3: Ledger с лимитами бюджетов (`SetBudget`, `GetBudget`, `LoadBudgets`) и ошибкой `ErrBudgetExceeded`.
- [`hw04-ledger`](./hw04-ledger) — Домашнее задание 4: ООП, интерфейс `Validatable` и полиморфная валидация транзакций и бюджетов.
- [`hw05-ledger`](./hw05-ledger) — Домашнее задание 5: бизнес-логика в виде переиспользуемого пакета `ledger` (добавлены `ListBudgets`, потокобезопасность).
- [`hw05-gateway`](./hw05-gateway) — Домашнее задание 5: HTTP-шлюз на стандартной библиотеке `net/http` с REST-эндпоинтами `/api/transactions` и `/api/budgets`.
- [`hw06-ledger`](./hw06-ledger) — Домашнее задание 6: пакет `ledger` с `Reset()` и расширенным набором unit-тестов (`t.Run`, `t.Parallel`, table-driven).
- [`hw06-gateway`](./hw06-gateway) — Домашнее задание 6: HTTP-шлюз с интеграционными тестами (`httptest`) всех эндпоинтов.

## Запуск сервисов ДЗ 2

### Сервис Gateway
```bash
# Из корня репозитория:
go run ./hw02-gateway

# Проверка в отдельном терминале:
curl http://localhost:8080/ping
# Ответ: pong
```

### Сервис Ledger
```bash
# Из корня репозитория:
go run ./hw02-ledger
```

## Запуск сервисов ДЗ 5

```bash
# Из корня репозитория:
go run ./hw05-gateway/cmd/gateway   # HTTP-шлюз на http://localhost:8080
go run ./hw05-ledger/cmd/ledger     # демонстрация бизнес-логики пакета ledger
```

Первичная проверка эндпоинтов (подробные примеры — в [`hw05-gateway/README.md`](./hw05-gateway/README.md)):

```bash
curl -i -X POST http://localhost:8080/api/budgets -H "Content-Type: application/json" -d '{"category":"еда","limit":5000}'
curl -i http://localhost:8080/api/budgets
curl -i -X POST http://localhost:8080/api/transactions -H "Content-Type: application/json" -d '{"amount":1500.5,"category":"еда","description":"Супермаркет"}'
curl -i http://localhost:8080/api/transactions
```

## Запуск сервисов ДЗ 6

```bash
# Из корня репозитория:
go run ./hw06-gateway/cmd/gateway   # HTTP-шлюз на http://localhost:8080
go run ./hw06-ledger/cmd/ledger     # демонстрация бизнес-логики пакета ledger
```

Эндпоинты и примеры запросов совпадают с ДЗ 5 (см. [`hw06-gateway/README.md`](./hw06-gateway/README.md)).

## Тестирование

Запуск всех тестов:
```bash
go test ./hw02-gateway/... ./hw02-ledger/... ./hw03-ledger/... ./hw04-ledger/... ./hw05-ledger/... ./hw05-gateway/... ./hw06-ledger/... ./hw06-gateway/...
```

Сборка, анализ и тесты по модулям (в режиме workspace команды выполняются из директории модуля):
```bash
cd hw05-ledger   && go build ./... && go vet ./... && go test ./...
cd ../hw05-gateway && go build ./... && go vet ./... && go test ./...
cd ../hw06-ledger  && go build ./... && go vet ./... && go test -v -race ./...
cd ../hw06-gateway && go build ./... && go vet ./... && go test -v -race ./...
```

### Покрытие тестами (ДЗ 6)

```bash
cd hw06-ledger && go test ./... -cover -coverprofile=cover.out && go tool cover -html=cover.out -o cover.html
cd ../hw06-gateway && go test ./... -cover -coverprofile=cover.out && go tool cover -html=cover.out -o cover.html
```

| Модуль | Покрытие |
|--------|----------|
| `hw06-ledger` | **93.8%** |
| `hw06-gateway` (`internal/api`) | **92.0%** |

> `cover.out` и `cover.html` — артефакты генерации и не коммитятся (см. `.gitignore`).
> Флаг `-race` требует cgo и установленный C-компилятор (в среде без него используйте `go test ./...`).

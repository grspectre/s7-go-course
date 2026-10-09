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

## Тестирование

Запуск всех тестов:
```bash
go test ./hw02-gateway/... ./hw02-ledger/... ./hw05-ledger/... ./hw05-gateway/...
```

Сборка, анализ и тесты по модулям (в режиме workspace команды выполняются из директории модуля):
```bash
cd hw05-ledger   && go build ./... && go vet ./... && go test ./...
cd ../hw05-gateway && go build ./... && go vet ./... && go test ./...
```


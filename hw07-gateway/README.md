# Gateway Service (hw07-gateway)

HTTP-шлюз (Gateway) сервиса учёта финансовых транзакций (Тема 7: Базы данных).

Сервис реализован на **стандартной библиотеке `net/http`** (роутинг с указанием HTTP-методов,
Go 1.22+) и использует бизнес-логику модуля [`hw07-ledger`](../hw07-ledger). Все данные
сохраняются в **PostgreSQL**, агрегированные отчёты кэшируются в **Redis**.

## Изменения относительно hw06-gateway (ДЗ 7)

- Модуль переименован: `hw06-gateway` → `hw07-gateway` (импорт `ledger "hw07-ledger"`,
  `replace hw07-ledger => ../hw07-ledger`).
- Все операции (`POST/GET /api/budgets`, `POST/GET /api/transactions`) идут напрямую в
  `hw07-ledger` → PostgreSQL. Данные переживают перезапуск gateway и ledger.
- Добавлен эндпоинт **`GET /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD`**
  (сводный отчёт по категориям, ответ с `Content-Type: application/json; charset=utf-8`,
  `400 Bad Request` при невалидных параметрах).
- `cmd/gateway/main.go` инициализирует подключения через `ledger.New(ctx)`: PostgreSQL
  (обязательно) и Redis (опционально), а при завершении закрывает их через `defer store.Close()`.
- DTO даты транзакции принимает как RFC3339, так и `YYYY-MM-DD`.

## Структура

```text
hw07-gateway
├── cmd/gateway/main.go           # точка входа: ledger.New (PostgreSQL + Redis) и запуск сервера
├── internal/api/dto.go           # DTO запросов/ответов, мапперы, парсинг from/to
├── internal/api/middleware.go    # middleware: Content-Type + логирование, функция Chain
├── internal/api/api.go           # HTTP-обработчики и регистрация маршрутов
└── internal/api/handlers_test.go # интеграционные тесты HTTP-слоя (httptest, in-memory)
```

## Связь с hw07-ledger

```go
require hw07-ledger v0.0.0
replace hw07-ledger => ../hw07-ledger
```

Оба модуля включены в корневой `go.work`, поэтому локальные изменения бизнес-логики
подхватываются без публикации модуля.

## Запуск

```bash
# 1. Запустить зависимости (из директории hw07-ledger):
docker compose up -d

# 2. Применить миграции:
goose -dir ./hw07-ledger/migrations postgres \
  "postgres://postgres:postgres@localhost:5432/cashcraft?sslmode=disable" up

# 3. Задать окружение и запустить:
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashcraft?sslmode=disable"
export REDIS_ADDR="localhost:6379"
cd hw07-gateway && go run ./cmd/gateway
```

Или из корня репозитория:

```bash
go run ./hw07-gateway/cmd/gateway
```

Сервер слушает порт `8080` (переопределяется `PORT`). При старте логирует подключения
к PostgreSQL и Redis:

```text
Connected to PostgreSQL
Connected to Redis at localhost:6379 (db=0)
Connected to Redis
Gateway service started on http://localhost:8080
Endpoints: POST|GET /api/transactions, POST|GET /api/budgets, GET /api/reports/summary
```

Если Redis недоступен, сервис продолжает работать без кэша (в лог пишется предупреждение).

## Эндпоинты (префикс `/api`)

| Метод | Путь                              | Успех         | Ошибки                                              |
|-------|-----------------------------------|---------------|-----------------------------------------------------|
| POST  | `/api/transactions`               | `201 Created` | `400` (JSON/валидация), `409` (`budget exceeded`), `500` |
| GET   | `/api/transactions`               | `200 OK`      | `500`                                               |
| POST  | `/api/budgets`                    | `201 Created` | `400` (JSON/валидация), `500`                       |
| GET   | `/api/budgets`                    | `200 OK`      | `500`                                               |
| GET   | `/api/reports/summary?from&to`    | `200 OK`      | `400` (невалидные from/to), `500`                   |

Дополнительно: `405 Method Not Allowed` (заголовок `Allow`) и `404 Not Found` — в JSON.

Все ответы имеют заголовок `Content-Type: application/json; charset=utf-8`,
ошибки отдаются как `{"error": "текст ошибки"}`. Пустые списки — `[]`.

## Примеры проверки (cURL)

В PowerShell используйте `curl.exe`.

### 1. Создание бюджета — `201 Created`

```bash
curl -i -X POST http://localhost:8080/api/budgets \
  -H "Content-Type: application/json" \
  -d '{"category":"еда","limit":5000}'
```

```json
{"category":"еда","limit":5000}
```

### 2. Транзакция в пределах лимита — `201 Created`

```bash
curl -i -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" \
  -d '{"amount":1500.5,"category":"еда","description":"Супермаркет","date":"2026-05-01"}'
```

```json
{"id":1,"amount":1500.5,"category":"еда","description":"Супермаркет","date":"2026-05-01T00:00:00Z"}
```

### 3. Превышение лимита — `409 Conflict`

```bash
curl -i -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" \
  -d '{"amount":4000,"category":"еда","description":"Банкет","date":"2026-05-02"}'
```

```json
{"error":"budget exceeded"}
```

### 4. Persistence после перезапуска

Добавьте данные, остановите и снова запустите `gateway` (`Ctrl+C`, затем повторный запуск),
затем проверьте списки:

```bash
curl -i http://localhost:8080/api/budgets
curl -i http://localhost:8080/api/transactions
```

Данные сохраняются, потому что хранятся в PostgreSQL (а не в памяти процесса).

### 5. Отчёт и Redis-кэш (cache miss → cache hit)

Выполните два одинаковых запроса подряд:

```bash
curl -i "http://localhost:8080/api/reports/summary?from=2026-05-01&to=2026-05-31"
curl -i "http://localhost:8080/api/reports/summary?from=2026-05-01&to=2026-05-31"
```

```json
{"from":"2026-05-01","to":"2026-05-31","total":1500.5,"by_category":[{"category":"еда","total":1500.5}]}
```

В логах сервиса видно работу кэша:

```text
cache miss -> set: report:summary:2026-05-01:2026-05-31
GET /api/reports/summary 5.6ms
cache hit: report:summary:2026-05-01:2026-05-31
GET /api/reports/summary 652µs
```

Первый запрос идёт в PostgreSQL и сохраняет результат в Redis (TTL 30 секунд),
второй берётся из кэша без обращения к БД.

## Сборка, статический анализ и тесты

```bash
cd hw07-gateway
go mod tidy
go build ./...
go vet ./...
go test -v ./...
```

HTTP-тесты используют `httptest` и in-memory fallback ledger, поэтому проходят **без Docker**.
Реальные PostgreSQL/Redis проверяются вручную примерами выше.

Сборка бинарника:

```bash
go build -o gateway.exe ./cmd/gateway
```

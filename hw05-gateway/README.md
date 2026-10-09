# Gateway Service (hw05-gateway)

HTTP-шлюз (Gateway) сервиса учёта финансовых транзакций (Тема 5: Разработка веб-приложений).

Сервис реализован на **чистой стандартной библиотеке `net/http`** (роутинг с указанием HTTP-методов,
Go 1.22+) без внешних зависимостей и использует бизнес-логику локального модуля [`hw05-ledger`](../hw05-ledger).

## Структура

```text
hw05-gateway
├── cmd/gateway/main.go        # точка входа: инициализация ledger и запуск http.ListenAndServe(":8080", handler)
├── internal/api/dto.go        # DTO запросов/ответов и мапперы к доменным моделям ledger
├── internal/api/middleware.go # middleware: Content-Type + логирование, функция Chain
├── internal/api/api.go        # HTTP-обработчики и регистрация маршрутов
└── internal/api/api_test.go   # тесты HTTP-слоя (httptest)
```

## Связь с hw05-ledger

Модуль `hw05-gateway` зависит от модуля `hw05-ledger`:

```go
require hw05-ledger v0.0.0
replace hw05-ledger => ../hw05-ledger
```

Дополнительно оба модуля включены в корневой `go.work`, поэтому локальные изменения
бизнес-логики подхватываются без публикации модуля.

## Запуск сервиса

```bash
cd hw05-gateway
go run ./cmd/gateway
```

Или из корня репозитория:

```bash
go run ./hw05-gateway/cmd/gateway
```

Сервер слушает порт `8080` (переопределяется переменной окружения `PORT`):

```text
Gateway service started on http://localhost:8080
Endpoints: POST|GET /api/transactions, POST|GET /api/budgets
```

## Эндпоинты (префикс `/api`)

| Метод | Путь                | Успех         | Ошибки                                              |
|-------|---------------------|---------------|-----------------------------------------------------|
| POST  | `/api/transactions` | `201 Created` | `400` (JSON/валидация), `409` (`budget exceeded`), `500` |
| GET   | `/api/transactions` | `200 OK`      | —                                                   |
| POST  | `/api/budgets`      | `201 Created` | `400` (JSON/валидация), `500`                       |
| GET   | `/api/budgets`      | `200 OK`      | —                                                   |

Дополнительно:
- `405 Method Not Allowed` — известный путь с неподдерживаемым методом (заголовок `Allow`);
- `404 Not Found` — неизвестный путь.

Все ответы имеют заголовок `Content-Type: application/json; charset=utf-8`,
а ошибки отдаются в едином формате:

```json
{"error": "текст ошибки"}
```

Пустые списки всегда сериализуются как `[]` (а не `null`).

## Примеры запросов (cURL)

В PowerShell вместо `curl` используйте `curl.exe` (алиас `curl` указывает на `Invoke-WebRequest`).

### 1. Создание бюджета — `POST /api/budgets`

```bash
curl -i -X POST http://localhost:8080/api/budgets \
  -H "Content-Type: application/json" \
  -d '{"category":"еда","limit":5000}'
```

```text
HTTP/1.1 201 Created
Content-Type: application/json; charset=utf-8

{"category":"еда","limit":5000}
```

### 2. Список бюджетов — `GET /api/budgets`

```bash
curl -i http://localhost:8080/api/budgets
```

```json
[{"category":"еда","limit":5000}]
```

### 3. Создание транзакции — `POST /api/transactions`

```bash
curl -i -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" \
  -d '{"amount":1500.5,"category":"еда","description":"Супермаркет","date":"2026-10-09T12:30:00Z"}'
```

```text
HTTP/1.1 201 Created
Content-Type: application/json; charset=utf-8

{"id":1,"amount":1500.5,"category":"еда","description":"Супермаркет","date":"2026-10-09T12:30:00Z"}
```

Поле `date` можно не передавать — тогда подставится текущее время:

```bash
curl -i -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" \
  -d '{"amount":350,"category":"транспорт","description":"Автобус"}'
```

### 4. Список транзакций — `GET /api/transactions`

```bash
curl -i http://localhost:8080/api/transactions
```

```json
[{"id":1,"amount":1500.5,"category":"еда","description":"Супермаркет","date":"2026-10-09T12:30:00Z"}]
```

Если записей нет — возвращается пустой массив:

```text
HTTP/1.1 200 OK
Content-Type: application/json; charset=utf-8

[]
```

### 5. Ошибка валидации — `400 Bad Request`

```bash
curl -i -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" \
  -d '{"amount":0,"category":"еда","description":"Обед"}'
```

```json
{"error":"сумма транзакции должна быть строго больше нуля"}
```

### 6. Превышение бюджета — `409 Conflict`

```bash
curl -i -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" \
  -d '{"amount":4000,"category":"еда","description":"Банкет"}'
```

```text
HTTP/1.1 409 Conflict
Content-Type: application/json; charset=utf-8

{"error":"budget exceeded"}
```

### 7. Неизвестный путь и неподдерживаемый метод

```bash
curl -i http://localhost:8080/api/unknown
# HTTP/1.1 404 Not Found
# {"error":"not found"}

curl -i -X PUT http://localhost:8080/api/budgets
# HTTP/1.1 405 Method Not Allowed
# Allow: GET, POST
# {"error":"method not allowed"}
```

## Сборка, статический анализ и тесты

```bash
cd hw05-gateway
go build ./...      # компиляция
go vet ./...        # статический анализ
go test -v ./...    # тесты HTTP-слоя (httptest)
```

Сборка только бинарника шлюза:

```bash
go build -o gateway.exe ./cmd/gateway
```

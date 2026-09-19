# Gateway Service (hw02-gateway)

HTTP-шлюз (Gateway) для проекта учета финансов.

## Описание

Сервис запускает HTTP-сервер на порту `8080` (по умолчанию) и предоставляет эндпоинт проверки работоспособности:
- `GET /ping` — возвращает текстовый ответ `pong` со статусом `200 OK`.

## Запуск сервиса

Перейдите в директорию `hw02-gateway`:

```bash
cd hw02-gateway
go run .
```

Или из корня репозитория:

```bash
go run ./hw02-gateway
```

## Проверка работоспособности

После запуска сервера выполните HTTP GET-запрос к эндпоинту `/ping`:

### Через cURL:
```bash
curl http://localhost:8080/ping
```
Ожидаемый ответ:
```text
pong
```

### Через PowerShell:
```powershell
Invoke-RestMethod -Uri http://localhost:8080/ping
```

### Через браузер:
Откройте адрес [http://localhost:8080/ping](http://localhost:8080/ping).

## Запуск тестов

```bash
go test -v ./hw02-gateway
```

# Ledger Library (hw06-ledger)

Библиотека бизнес-логики сервиса учёта финансовых транзакций и управления лимитами бюджетов
(Тема 6: Тестирование).

## Изменения относительно hw05-ledger (ДЗ 6)

- Модуль переименован: `hw05-ledger` → `hw06-ledger`.
- Добавлены экспортируемые функции сброса состояния **`Reset()`** (глобальное хранилище)
  и метод **`(*Ledger).Reset()`** (конкретный экземпляр) — полностью очищают транзакции и бюджеты.
  Нужны для изоляции тестов в `hw06-ledger` и `hw06-gateway`.
- Тесты переработаны: сценарии оформлены через `t.Run(...)`, а тесты, не затрагивающие
  глобальный `defaultLedger`, помечены `t.Parallel()`. Тесты на функции уровня пакета
  изолируются `Reset()` (в начале теста или через `t.Cleanup`).
- Добавлены table-driven тесты `Transaction.Validate()` и `Budget.Validate()`, а также
  тест бизнес-правила превышения бюджета (`TestBudgetExceededBusinessRule`).
- **Покрытие тестами: 93.8%** (`go test ./... -cover`).

## Изменения относительно hw04-ledger (ДЗ 5)

- Модуль переименован: `hw04-ledger` → `hw05-ledger`.
- Код вынесен в **переиспользуемый пакет `ledger`** (в ДЗ 4 это был `package main`), чтобы его
  мог импортировать сервис-шлюз [`hw06-gateway`](../hw06-gateway): `import ledger "hw06-ledger"`.
- Добавлен метод **`ListBudgets() []Budget`** (и одноимённая функция уровня пакета) — возвращает
  все бюджеты, отсортированные по категории.
- Добавлен метод **`AddTransactionAndGet(tx) (Transaction, error)`** — выполняет те же проверки,
  что и `AddTransaction`, но возвращает сохранённую запись (с назначенными `ID` и датой). Нужен
  HTTP-слою для ответа `201 Created`.
- Хранилище защищено `sync.RWMutex`: сервис-шлюз обрабатывает запросы конкурентно, поэтому
  чтение/запись транзакций и бюджетов теперь потокобезопасны.
- Демонстрационная программа перенесена в `cmd/ledger`.

## Структура

```text
hw06-ledger
├── ledger.go          # пакет ledger: доменные модели, валидация, хранилище
├── ledger_test.go     # тесты бизнес-логики
├── cmd/ledger/main.go # демонстрация работы библиотеки (не нужна для работы шлюза)
└── budgets.json       # пример файла бюджетов для LoadBudgets
```

## Публичный API

**Модели и интерфейсы:**

- `Transaction{ID, Amount, Category, Description, Date}` с `Validate() error`;
- `Budget{Category, Limit, Period}` с `Validate() error`;
- `Validatable` — интерфейс `{ Validate() error }`, `CheckValid(v Validatable) error` —
  полиморфная проверка (ДЗ 4);
- `Ledger` — хранилище в оперативной памяти (`NewLedger()`).

**Sentinel-ошибки:**

- `ErrInvalidAmount` — сумма должна быть строго больше нуля (`ErrZeroAmount` — псевдоним);
- `ErrEmptyCategory` — категория не может быть пустой;
- `ErrInvalidLimit` — лимит бюджета должен быть строго больше нуля;
- `ErrInvalidDate` — некорректная дата транзакции;
- `ErrBudgetExceeded` — превышение лимита бюджета (ошибка оборачивается в
  `*BudgetExceededError` с деталями; проверяется через `errors.Is(err, ErrBudgetExceeded)`).

**Методы `*Ledger`:**

| Метод | Назначение |
|-------|------------|
| `AddTransaction(tx) error` | валидация + проверка лимита + сохранение транзакции |
| `AddTransactionAndGet(tx) (Transaction, error)` | то же, но возвращает сохранённую запись |
| `ListTransactions() []Transaction` | копия списка транзакций |
| `SetBudget(b) error` | валидация + сохранение/обновление бюджета |
| `GetBudget(category) (Budget, bool)` | поиск бюджета без учёта регистра |
| `Budgets() map[string]Budget` | копия бюджетов в виде map |
| `ListBudgets() []Budget` | список бюджетов (сортировка по категории) |
| `LoadBudgets(r io.Reader) error` | загрузка бюджетов из JSON-потока с валидацией |
| `CategorySpent(category) float64` | сумма расходов по категории |
| `Reset()` | полная очистка транзакций и бюджетов экземпляра |

Функции уровня пакета (`AddTransaction`, `ListTransactions`, `SetBudget`, `ListBudgets`,
`LoadBudgets`, `Reset`, `CheckValid`) работают с глобальным экземпляром `defaultLedger` и сохранены
для обратной совместимости с ДЗ 2–4. `Reset()` очищает этот глобальный экземпляр.

## Использование из hw06-gateway

```go
import ledger "hw06-ledger"

store := ledger.NewLedger()
if err := store.SetBudget(ledger.Budget{Category: "еда", Limit: 5000}); err != nil {
	// обработка ошибки валидации
}
_, err := store.AddTransactionAndGet(ledger.Transaction{Amount: 1500.5, Category: "еда"})
if errors.Is(err, ledger.ErrBudgetExceeded) {
	// превышен лимит бюджета
}
```

## Запуск демонстрации

```bash
cd hw06-ledger
go run ./cmd/ledger
```

Или из корня репозитория:

```bash
go run ./hw06-ledger/cmd/ledger
```

## Запуск тестов

```bash
cd hw06-ledger
go test -v ./...

# Проверка гонок (требуется cgo и C-компилятор):
go test -v -race ./...

# Отчёт о покрытии:
go test ./... -cover -coverprofile=cover.out
go tool cover -html=cover.out -o cover.html
```

Покрытие тестами: **93.8%** (`hw06-ledger`).

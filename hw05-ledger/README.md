# Ledger Library (hw05-ledger)

Библиотека бизнес-логики сервиса учёта финансовых транзакций и управления лимитами бюджетов
(Тема 5: Разработка веб-приложений).

## Изменения относительно hw04-ledger

- Модуль переименован: `hw04-ledger` → `hw05-ledger`.
- Код вынесен в **переиспользуемый пакет `ledger`** (в ДЗ 4 это был `package main`), чтобы его
  мог импортировать сервис-шлюз [`hw05-gateway`](../hw05-gateway): `import ledger "hw05-ledger"`.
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
hw05-ledger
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

Функции уровня пакета (`AddTransaction`, `ListTransactions`, `SetBudget`, `ListBudgets`,
`LoadBudgets`, `CheckValid`) работают с глобальным экземпляром `defaultLedger` и сохранены
для обратной совместимости с ДЗ 2–4.

## Использование из hw05-gateway

```go
import ledger "hw05-ledger"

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
cd hw05-ledger
go run ./cmd/ledger
```

Или из корня репозитория:

```bash
go run ./hw05-ledger/cmd/ledger
```

## Запуск тестов

```bash
cd hw05-ledger
go test -v ./...
```

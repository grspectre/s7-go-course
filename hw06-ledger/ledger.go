// Package ledger реализует бизнес-логику сервиса учёта финансовых транзакций
// (Ledger) и управления лимитами бюджетов в оперативной памяти.
//
// Пакет используется как библиотека сервисом-шлюзом hw06-gateway.
package ledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"
)

// Validatable интерфейс для объектов, поддерживающих валидацию своих данных.
type Validatable interface {
	Validate() error
}

var (
	// ErrInvalidAmount возвращается, если сумма транзакции меньше или равна нулю.
	ErrInvalidAmount = errors.New("сумма транзакции должна быть строго больше нуля")
	// ErrEmptyCategory возвращается, если категория не указана или состоит только из пробелов.
	ErrEmptyCategory = errors.New("категория не может быть пустой")
	// ErrInvalidLimit возвращается, если лимит бюджета меньше или равен нулю.
	ErrInvalidLimit = errors.New("лимит бюджета должен быть строго больше нуля")
	// ErrInvalidDate возвращается, если дата транзакции некорректна.
	ErrInvalidDate = errors.New("некорректная дата транзакции")
	// ErrBudgetExceeded базовое значение ошибки превышения лимита бюджета.
	ErrBudgetExceeded = errors.New("budget exceeded")

	// ErrZeroAmount псевдоним ErrInvalidAmount для обратной совместимости с hw03.
	ErrZeroAmount = ErrInvalidAmount
)

// Transaction представляет финансовую транзакцию.
type Transaction struct {
	ID          int       `json:"id"`
	Amount      float64   `json:"amount"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Date        time.Time `json:"date"`
}

// Validate проверяет корректность полей транзакции:
// - Amount > 0 (не 0 и не отрицательный)
// - Category не пустая (с учётом пробелов)
// - Date: если задана, год должен быть в допустимом диапазоне [1970, 2100]
// Метод не логирует, только возвращает error либо nil.
func (tx Transaction) Validate() error {
	if tx.Amount <= 0 {
		return ErrInvalidAmount
	}
	if strings.TrimSpace(tx.Category) == "" {
		return ErrEmptyCategory
	}
	if !tx.Date.IsZero() && (tx.Date.Year() < 1970 || tx.Date.Year() > 2100) {
		return ErrInvalidDate
	}
	return nil
}

// Budget представляет лимит расходов по определенной категории.
type Budget struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
	Period   string  `json:"period,omitempty"`
}

// Validate проверяет корректность полей бюджета:
// - Category не пустая (с учётом пробелов)
// - Limit > 0 (строго положительное число)
// Метод только возвращает error либо nil.
func (b Budget) Validate() error {
	if strings.TrimSpace(b.Category) == "" {
		return ErrEmptyCategory
	}
	if b.Limit <= 0 {
		return ErrInvalidLimit
	}
	return nil
}

// CheckValid демонстрирует полиморфизм, валидируя любой объект типа Validatable.
func CheckValid(v Validatable) error {
	return v.Validate()
}

// BudgetExceededError предоставляет детальную информацию о превышении бюджета.
type BudgetExceededError struct {
	Category string
	Limit    float64
	Current  float64
	Amount   float64
}

func (e *BudgetExceededError) Error() string {
	return fmt.Sprintf("лимит по категории %q превышен: лимит %.2f, текущие траты %.2f, сумма транзакции %.2f (итого %.2f)",
		e.Category, e.Limit, e.Current, e.Amount, e.Current+e.Amount)
}

func (e *BudgetExceededError) Is(target error) bool {
	return target == ErrBudgetExceeded
}

// Ledger управляет хранилищем транзакций и бюджетов.
//
// Методы Ledger безопасны для конкурентного использования (защищены RWMutex),
// так как HTTP-сервер (hw06-gateway) обрабатывает запросы в отдельных горутинах.
type Ledger struct {
	mu           sync.RWMutex
	transactions []Transaction
	budgets      map[string]Budget
}

// NewLedger создает и инициализирует новый экземпляр Ledger.
func NewLedger() *Ledger {
	return &Ledger{
		transactions: make([]Transaction, 0),
		budgets:      make(map[string]Budget),
	}
}

// Reset полностью очищает хранилище: удаляет все транзакции и бюджеты.
// Метод безопасен для конкурентного использования и предназначен в первую
// очередь для изоляции тестов (в том числе HTTP-тестов hw06-gateway).
func (l *Ledger) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.transactions = make([]Transaction, 0)
	l.budgets = make(map[string]Budget)
}

// normalizeCategory приводит категорию к виду, используемому в качестве ключа хранилища.
func normalizeCategory(category string) string {
	return strings.ToLower(strings.TrimSpace(category))
}

// SetBudget добавляет или обновляет бюджет категории после валидации.
// Если валидация не пройдена, бюджет не сохраняется и возвращается ошибка.
func (l *Ledger) SetBudget(b Budget) error {
	if err := b.Validate(); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.budgets[normalizeCategory(b.Category)] = b
	return nil
}

// GetBudget возвращает бюджет для указанной категории (с проверкой без учета регистра).
func (l *Ledger) GetBudget(category string) (Budget, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	b, ok := l.budgets[normalizeCategory(category)]
	return b, ok
}

// Budgets возвращает копию всех установленных бюджетов в виде map.
func (l *Ledger) Budgets() map[string]Budget {
	l.mu.RLock()
	defer l.mu.RUnlock()
	res := make(map[string]Budget, len(l.budgets))
	for k, v := range l.budgets {
		res[k] = v
	}
	return res
}

// ListBudgets возвращает срез всех установленных бюджетов, отсортированный по категории.
// Используется HTTP-слоем (hw06-gateway) для отдачи списка бюджетов наружу.
func (l *Ledger) ListBudgets() []Budget {
	l.mu.RLock()
	defer l.mu.RUnlock()
	result := make([]Budget, 0, len(l.budgets))
	for _, b := range l.budgets {
		result = append(result, b)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Category < result[j].Category
	})
	return result
}

// LoadBudgets декодирует JSON-массив объектов бюджетов из потока r и сохраняет их с валидацией.
func (l *Ledger) LoadBudgets(r io.Reader) error {
	var budgets []Budget
	decoder := json.NewDecoder(r)
	if err := decoder.Decode(&budgets); err != nil {
		return fmt.Errorf("failed to load budgets: %w", err)
	}

	for _, b := range budgets {
		if err := l.SetBudget(b); err != nil {
			return fmt.Errorf("failed to set budget for %q: %w", b.Category, err)
		}
	}

	return nil
}

// CategorySpent подсчитывает текущую сумму расходов по категории.
func (l *Ledger) CategorySpent(category string) float64 {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.categorySpentLocked(normalizeCategory(category))
}

// categorySpentLocked считает расходы по нормализованной категории
// при уже удержанной блокировке хранилища.
func (l *Ledger) categorySpentLocked(normCategory string) float64 {
	var total float64
	for _, tx := range l.transactions {
		if normalizeCategory(tx.Category) == normCategory {
			total += tx.Amount
		}
	}
	return total
}

// AddTransaction добавляет транзакцию в хранилище Ledger.
// Перед добавлением объект валидируется через .Validate().
// Если валидация не пройдена, объект не добавляется и возвращается ошибка.
// Также проверяется непревышение лимита бюджета.
func (l *Ledger) AddTransaction(tx Transaction) error {
	_, err := l.AddTransactionAndGet(tx)
	return err
}

// AddTransactionAndGet добавляет транзакцию и возвращает её сохранённую копию
// (с автоматически назначенными ID и датой). Поведение и все проверки
// полностью совпадают с AddTransaction, но дополнительно возвращается
// сохранённый объект — это нужно HTTP-слою (hw06-gateway) для ответа 201 Created.
func (l *Ledger) AddTransactionAndGet(tx Transaction) (Transaction, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Автоматическое назначение уникального идентификатора ID
	if tx.ID == 0 {
		tx.ID = len(l.transactions) + 1
	}

	// Установка текущей даты и времени, если дата не передана
	if tx.Date.IsZero() {
		tx.Date = time.Now()
	}

	// Валидация перед сохранением
	if err := tx.Validate(); err != nil {
		return Transaction{}, err
	}

	// Проверка бюджета, если задан для данной категории
	normCategory := normalizeCategory(tx.Category)
	if budget, exists := l.budgets[normCategory]; exists {
		spent := l.categorySpentLocked(normCategory)
		if spent+tx.Amount > budget.Limit {
			return Transaction{}, fmt.Errorf("%w: %w", ErrBudgetExceeded, &BudgetExceededError{
				Category: budget.Category,
				Limit:    budget.Limit,
				Current:  spent,
				Amount:   tx.Amount,
			})
		}
	}

	l.transactions = append(l.transactions, tx)
	return tx, nil
}

// ListTransactions возвращает копию всех транзакций из хранилища.
func (l *Ledger) ListTransactions() []Transaction {
	l.mu.RLock()
	defer l.mu.RUnlock()
	result := make([]Transaction, len(l.transactions))
	copy(result, l.transactions)
	return result
}

// Глобальный экземпляр по умолчанию для обратной совместимости с функциями уровня пакета.
var defaultLedger = NewLedger()

// initStorage переинициализирует хранилище по умолчанию.
func initStorage() {
	defaultLedger = NewLedger()
}

// Reset полностью очищает глобальный экземпляр по умолчанию:
// удаляет все транзакции и бюджеты. Предназначена для изоляции тестов
// (как в самом пакете ledger, так и в hw06-gateway).
func Reset() {
	defaultLedger.Reset()
}

// AddTransaction добавляет транзакцию в глобальный экземпляр по умолчанию.
func AddTransaction(tx Transaction) error {
	return defaultLedger.AddTransaction(tx)
}

// ListTransactions возвращает срез всех транзакций из глобального экземпляра.
func ListTransactions() []Transaction {
	return defaultLedger.ListTransactions()
}

// SetBudget устанавливает бюджет в глобальном экземпляре по умолчанию.
func SetBudget(b Budget) error {
	return defaultLedger.SetBudget(b)
}

// ListBudgets возвращает список бюджетов из глобального экземпляра по умолчанию.
func ListBudgets() []Budget {
	return defaultLedger.ListBudgets()
}

// LoadBudgets загружает бюджеты в глобальный экземпляр по умолчанию.
func LoadBudgets(r io.Reader) error {
	return defaultLedger.LoadBudgets(r)
}

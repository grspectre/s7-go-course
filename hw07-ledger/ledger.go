// Package ledger реализует бизнес-логику сервиса учёта финансовых транзакций
// (Ledger) и управления лимитами бюджетов.
//
// Начиная с ДЗ 7 данные хранятся в PostgreSQL, а агрегированные отчёты
// кэшируются в Redis. Если база данных не инициализирована (например, в
// unit-тестах), пакет прозрачно работает с in-memory fallback-хранилищем,
// сохраняя прежние контракты доменных моделей и валидации.
package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"hw07-ledger/internal/cache"
	"hw07-ledger/internal/db"
)

// Параметры кэширования в Redis.
const (
	budgetsCacheKey = "budgets:all"
	budgetsCacheTTL = 20 * time.Second
	reportCacheTTL  = 30 * time.Second
	dbOpTimeout     = 5 * time.Second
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
	// ErrInvalidDateRange возвращается при некорректном интервале отчёта.
	ErrInvalidDateRange = errors.New("некорректный интервал отчёта: начало позже конца")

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

// ReportCategory — суммарные расходы по одной категории в отчёте.
type ReportCategory struct {
	Category string  `json:"category"`
	Total    float64 `json:"total"`
}

// ReportSummary — сводный отчёт по категориям за интервал [From, To].
type ReportSummary struct {
	From       string           `json:"from"`
	To         string           `json:"to"`
	Total      float64          `json:"total"`
	ByCategory []ReportCategory `json:"by_category"`
}

// Ledger управляет хранилищем транзакций и бюджетов.
//
// Если поле db задано, все операции выполняются в PostgreSQL. Иначе Ledger
// работает с in-memory fallback-хранилищем (unit-тесты без Docker).
// In-memory хранилище защищено RWMutex и безопасно для конкурентного доступа.
type Ledger struct {
	db      *sql.DB
	cache   *cache.Cache
	closers []func() error

	mu           sync.RWMutex
	transactions []Transaction
	budgets      map[string]Budget
}

// NewLedger создает и инициализирует новый in-memory экземпляр Ledger.
func NewLedger() *Ledger {
	return &Ledger{
		transactions: make([]Transaction, 0),
		budgets:      make(map[string]Budget),
	}
}

// NewLedgerWithDB создает Ledger, работающий с PostgreSQL (pool *sql.DB).
// Если db == nil, поведение совпадает с NewLedger (in-memory fallback).
func NewLedgerWithDB(db *sql.DB) *Ledger {
	l := NewLedger()
	l.db = db
	return l
}

// New открывает подключения к PostgreSQL и (опционально) Redis из переменных
// окружения и возвращает готовый Ledger с включённым кэшем отчётов.
//
// Подключение к PostgreSQL обязательно: при ошибке возвращается ошибка.
// Redis необязателен: если он недоступен, Ledger продолжает работать без кэша.
func New(ctx context.Context) (*Ledger, error) {
	database, err := db.Open(ctx)
	if err != nil {
		return nil, err
	}

	l := NewLedgerWithDB(database)
	l.closers = append(l.closers, database.Close)
	log.Printf("Connected to PostgreSQL")

	rdb, err := cache.NewFromEnv(ctx)
	if err != nil {
		log.Printf("Redis unavailable, caching disabled: %v", err)
		return l, nil
	}
	l.cache = rdb
	l.closers = append(l.closers, rdb.Close)
	log.Printf("Connected to Redis")

	return l, nil
}

// SetCache подключает Redis-кэш. nil отключает кэширование.
func (l *Ledger) SetCache(c *cache.Cache) {
	l.cache = c
}

// Close закрывает подключения, открытые через New (PostgreSQL, Redis).
func (l *Ledger) Close() error {
	var errs []error
	for i := len(l.closers) - 1; i >= 0; i-- {
		if err := l.closers[i](); err != nil {
			errs = append(errs, err)
		}
	}
	l.closers = nil
	return errors.Join(errs...)
}

// DB возвращает пул соединений PostgreSQL (может быть nil в in-memory режиме).
func (l *Ledger) DB() *sql.DB {
	return l.db
}

// Reset полностью очищает хранилище: удаляет все транзакции и бюджеты.
// При наличии БД таблицы очищаются через TRUNCATE ... RESTART IDENTITY.
// Метод предназначен в первую очередь для изоляции тестов.
func (l *Ledger) Reset() error {
	l.mu.Lock()
	l.transactions = make([]Transaction, 0)
	l.budgets = make(map[string]Budget)
	l.mu.Unlock()

	if l.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), dbOpTimeout)
		defer cancel()

		if _, err := l.db.ExecContext(ctx, `TRUNCATE TABLE expenses, budgets RESTART IDENTITY`); err != nil {
			return fmt.Errorf("failed to reset database: %w", err)
		}
	}

	l.invalidateBudgetsCache()
	l.invalidateReportCache()
	return nil
}

// normalizeCategory приводит категорию к виду, используемому в качестве ключа хранилища.
func normalizeCategory(category string) string {
	return strings.ToLower(strings.TrimSpace(category))
}

// dateOnly отбрасывает время и приводит дату к полуночи UTC.
func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// SetBudget добавляет или обновляет бюджет категории после валидации.
// Если валидация не пройдена, бюджет не сохраняется и возвращается ошибка.
func (l *Ledger) SetBudget(b Budget) error {
	if err := b.Validate(); err != nil {
		return err
	}
	b.Category = normalizeCategory(b.Category)

	if l.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), dbOpTimeout)
		defer cancel()

		const query = `INSERT INTO budgets(category, limit_amount)
VALUES($1, $2)
ON CONFLICT(category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount`
		if _, err := l.db.ExecContext(ctx, query, b.Category, b.Limit); err != nil {
			return fmt.Errorf("failed to set budget for %q: %w", b.Category, err)
		}
	} else {
		l.mu.Lock()
		l.budgets[b.Category] = b
		l.mu.Unlock()
	}

	l.invalidateBudgetsCache()
	return nil
}

// GetBudget возвращает бюджет для указанной категории (без учёта регистра).
func (l *Ledger) GetBudget(category string) (Budget, bool) {
	budgets, err := l.ListBudgets()
	if err != nil {
		return Budget{}, false
	}
	norm := normalizeCategory(category)
	for _, b := range budgets {
		if normalizeCategory(b.Category) == norm {
			return b, true
		}
	}
	return Budget{}, false
}

// Budgets возвращает копию всех установленных бюджетов в виде map.
func (l *Ledger) Budgets() map[string]Budget {
	budgets, err := l.ListBudgets()
	if err != nil {
		return map[string]Budget{}
	}
	res := make(map[string]Budget, len(budgets))
	for _, b := range budgets {
		res[normalizeCategory(b.Category)] = b
	}
	return res
}

// ListBudgets возвращает срез всех установленных бюджетов, отсортированный по категории.
// Если кэш включён, сначала проверяется ключ budgets:all в Redis (TTL 20 секунд).
func (l *Ledger) ListBudgets() ([]Budget, error) {
	if l.cache != nil {
		var cached []Budget
		if l.cache.GetJSON(context.Background(), budgetsCacheKey, &cached) {
			log.Printf("cache hit: %s", budgetsCacheKey)
			if cached == nil {
				cached = []Budget{}
			}
			return cached, nil
		}
	}

	var (
		result []Budget
		err    error
	)
	if l.db != nil {
		result, err = l.listBudgetsDB()
	} else {
		result = l.listBudgetsMemory()
	}
	if err != nil {
		return nil, err
	}

	if l.cache != nil {
		if err := l.cache.SetJSON(context.Background(), budgetsCacheKey, result, budgetsCacheTTL); err != nil {
			log.Printf("cache set %s failed: %v", budgetsCacheKey, err)
		} else {
			log.Printf("cache miss -> set: %s", budgetsCacheKey)
		}
	}
	return result, nil
}

// listBudgetsDB читает бюджеты из PostgreSQL.
func (l *Ledger) listBudgetsDB() ([]Budget, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbOpTimeout)
	defer cancel()

	const query = `SELECT category, limit_amount FROM budgets ORDER BY category`
	rows, err := l.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list budgets: %w", err)
	}
	defer rows.Close()

	result := make([]Budget, 0)
	for rows.Next() {
		var b Budget
		if err := rows.Scan(&b.Category, &b.Limit); err != nil {
			return nil, fmt.Errorf("failed to scan budget: %w", err)
		}
		result = append(result, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate budgets: %w", err)
	}
	return result, nil
}

// listBudgetsMemory возвращает отсортированную копию in-memory бюджетов.
func (l *Ledger) listBudgetsMemory() []Budget {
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
	norm := normalizeCategory(category)

	if l.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), dbOpTimeout)
		defer cancel()

		var spent float64
		const query = `SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE category = $1`
		if err := l.db.QueryRowContext(ctx, query, norm).Scan(&spent); err != nil {
			log.Printf("failed to calculate spent for %q: %v", category, err)
			return 0
		}
		return spent
	}

	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.categorySpentLocked(norm)
}

// categorySpentLocked считает расходы по нормализованной категории
// при уже удержанной блокировке in-memory хранилища.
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
// (с автоматически назначенными ID и датой).
func (l *Ledger) AddTransactionAndGet(tx Transaction) (Transaction, error) {
	if tx.Date.IsZero() {
		tx.Date = time.Now()
	}
	if err := tx.Validate(); err != nil {
		return Transaction{}, err
	}
	tx.Category = normalizeCategory(tx.Category)

	if l.db != nil {
		return l.addTransactionDB(tx)
	}
	return l.addTransactionMemory(tx)
}

// addTransactionMemory добавляет транзакцию в in-memory хранилище.
func (l *Ledger) addTransactionMemory(tx Transaction) (Transaction, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if tx.ID == 0 {
		tx.ID = len(l.transactions) + 1
	}

	if budget, exists := l.budgets[tx.Category]; exists {
		spent := l.categorySpentLocked(tx.Category)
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

// addTransactionDB проверяет лимит и вставляет транзакцию в PostgreSQL.
func (l *Ledger) addTransactionDB(tx Transaction) (Transaction, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbOpTimeout)
	defer cancel()

	var limit float64
	err := l.db.QueryRowContext(ctx,
		`SELECT limit_amount FROM budgets WHERE category = $1`, tx.Category).Scan(&limit)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// Бюджет не задан — добавление разрешено (конвенция hw06-ledger).
	case err != nil:
		return Transaction{}, fmt.Errorf("failed to check budget: %w", err)
	default:
		var spent float64
		const spentQuery = `SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE category = $1`
		if err := l.db.QueryRowContext(ctx, spentQuery, tx.Category).Scan(&spent); err != nil {
			return Transaction{}, fmt.Errorf("failed to calculate spent: %w", err)
		}
		if spent+tx.Amount > limit {
			return Transaction{}, fmt.Errorf("%w: %w", ErrBudgetExceeded, &BudgetExceededError{
				Category: tx.Category,
				Limit:    limit,
				Current:  spent,
				Amount:   tx.Amount,
			})
		}
	}

	date := dateOnly(tx.Date)
	const insert = `INSERT INTO expenses(amount, category, description, date)
VALUES($1, $2, $3, $4)
RETURNING id`
	var id int
	if err := l.db.QueryRowContext(ctx, insert, tx.Amount, tx.Category, tx.Description, date).Scan(&id); err != nil {
		return Transaction{}, fmt.Errorf("failed to add transaction: %w", err)
	}

	tx.ID = id
	tx.Date = date
	return tx, nil
}

// ListTransactions возвращает все транзакции из хранилища.
// В режиме PostgreSQL сортировка — по дате и ID по убыванию.
func (l *Ledger) ListTransactions() ([]Transaction, error) {
	if l.db != nil {
		return l.listTransactionsDB()
	}
	return l.listTransactionsMemory(), nil
}

// listTransactionsDB читает транзакции из PostgreSQL.
func (l *Ledger) listTransactionsDB() ([]Transaction, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbOpTimeout)
	defer cancel()

	const query = `SELECT id, amount, category, COALESCE(description, ''), date
FROM expenses
ORDER BY date DESC, id DESC`
	rows, err := l.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list transactions: %w", err)
	}
	defer rows.Close()

	result := make([]Transaction, 0)
	for rows.Next() {
		var tx Transaction
		if err := rows.Scan(&tx.ID, &tx.Amount, &tx.Category, &tx.Description, &tx.Date); err != nil {
			return nil, fmt.Errorf("failed to scan transaction: %w", err)
		}
		result = append(result, tx)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate transactions: %w", err)
	}
	return result, nil
}

// listTransactionsMemory возвращает копию in-memory транзакций.
func (l *Ledger) listTransactionsMemory() []Transaction {
	l.mu.RLock()
	defer l.mu.RUnlock()

	result := make([]Transaction, len(l.transactions))
	copy(result, l.transactions)
	return result
}

// invalidateBudgetsCache удаляет закэшированный список бюджетов.
func (l *Ledger) invalidateBudgetsCache() {
	if l.cache == nil {
		return
	}
	if err := l.cache.Del(context.Background(), budgetsCacheKey); err != nil {
		log.Printf("cache del %s failed: %v", budgetsCacheKey, err)
	}
}

// invalidateReportCache удаляет все закэшированные отчёты.
func (l *Ledger) invalidateReportCache() {
	if l.cache == nil {
		return
	}
	if err := l.cache.DeletePrefix(context.Background(), "report:summary:"); err != nil {
		log.Printf("cache flush report prefix failed: %v", err)
	}
}

// GetReportSummary возвращает сводный отчёт по категориям за интервал [from, to].
//
// Ключ кэша: report:summary:<YYYY-MM-DD>:<YYYY-MM-DD>, TTL 30 секунд.
// При попадании в кэш PostgreSQL не запрашивается.
func (l *Ledger) GetReportSummary(ctx context.Context, from, to time.Time) (ReportSummary, error) {
	from = dateOnly(from)
	to = dateOnly(to)
	if to.Before(from) {
		return ReportSummary{}, ErrInvalidDateRange
	}

	key := fmt.Sprintf("report:summary:%s:%s", from.Format(time.DateOnly), to.Format(time.DateOnly))

	if l.cache != nil {
		var cached ReportSummary
		if l.cache.GetJSON(ctx, key, &cached) {
			log.Printf("cache hit: %s", key)
			return cached, nil
		}
	}

	summary, err := l.buildReportSummary(ctx, from, to)
	if err != nil {
		return ReportSummary{}, err
	}

	if l.cache != nil {
		if err := l.cache.SetJSON(ctx, key, summary, reportCacheTTL); err != nil {
			log.Printf("cache set %s failed: %v", key, err)
		} else {
			log.Printf("cache miss -> set: %s", key)
		}
	}

	return summary, nil
}

// buildReportSummary агрегирует расходы в PostgreSQL либо в in-memory хранилище.
func (l *Ledger) buildReportSummary(ctx context.Context, from, to time.Time) (ReportSummary, error) {
	summary := ReportSummary{
		From:       from.Format(time.DateOnly),
		To:         to.Format(time.DateOnly),
		ByCategory: []ReportCategory{},
	}

	if l.db == nil {
		l.mu.RLock()
		totals := make(map[string]float64)
		for _, tx := range l.transactions {
			day := dateOnly(tx.Date)
			if day.Before(from) || day.After(to) {
				continue
			}
			totals[normalizeCategory(tx.Category)] += tx.Amount
		}
		l.mu.RUnlock()

		categories := make([]string, 0, len(totals))
		for category := range totals {
			categories = append(categories, category)
		}
		sort.Strings(categories)
		for _, category := range categories {
			summary.ByCategory = append(summary.ByCategory, ReportCategory{
				Category: category,
				Total:    totals[category],
			})
			summary.Total += totals[category]
		}
		return summary, nil
	}

	const query = `SELECT category, COALESCE(SUM(amount), 0)
FROM expenses
WHERE date >= $1 AND date <= $2
GROUP BY category
ORDER BY category`
	rows, err := l.db.QueryContext(ctx, query, from, to)
	if err != nil {
		return ReportSummary{}, fmt.Errorf("failed to build report summary: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var item ReportCategory
		if err := rows.Scan(&item.Category, &item.Total); err != nil {
			return ReportSummary{}, fmt.Errorf("failed to scan report row: %w", err)
		}
		summary.ByCategory = append(summary.ByCategory, item)
		summary.Total += item.Total
	}
	if err := rows.Err(); err != nil {
		return ReportSummary{}, fmt.Errorf("failed to iterate report rows: %w", err)
	}

	return summary, nil
}

// Глобальный экземпляр по умолчанию для обратной совместимости с функциями уровня пакета.
var defaultLedger = NewLedger()

// InitDB подключает PostgreSQL к глобальному экземпляру по умолчанию.
func InitDB(db *sql.DB) {
	defaultLedger.db = db
}

// InitCache подключает Redis-кэш к глобальному экземпляру по умолчанию.
func InitCache(c *cache.Cache) {
	defaultLedger.cache = c
}

// Reset полностью очищает глобальный экземпляр по умолчанию.
func Reset() error {
	return defaultLedger.Reset()
}

// AddTransaction добавляет транзакцию в глобальный экземпляр по умолчанию.
func AddTransaction(tx Transaction) error {
	return defaultLedger.AddTransaction(tx)
}

// AddTransactionAndGet добавляет транзакцию и возвращает сохранённую запись.
func AddTransactionAndGet(tx Transaction) (Transaction, error) {
	return defaultLedger.AddTransactionAndGet(tx)
}

// ListTransactions возвращает срез всех транзакций из глобального экземпляра.
func ListTransactions() ([]Transaction, error) {
	return defaultLedger.ListTransactions()
}

// SetBudget устанавливает бюджет в глобальном экземпляре по умолчанию.
func SetBudget(b Budget) error {
	return defaultLedger.SetBudget(b)
}

// ListBudgets возвращает список бюджетов из глобального экземпляра по умолчанию.
func ListBudgets() ([]Budget, error) {
	return defaultLedger.ListBudgets()
}

// LoadBudgets загружает бюджеты в глобальный экземпляр по умолчанию.
func LoadBudgets(r io.Reader) error {
	return defaultLedger.LoadBudgets(r)
}

// GetReportSummary строит сводный отчёт на глобальном экземпляре по умолчанию.
func GetReportSummary(ctx context.Context, from, to time.Time) (ReportSummary, error) {
	return defaultLedger.GetReportSummary(ctx, from, to)
}

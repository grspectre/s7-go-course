package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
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
type Ledger struct {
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

// SetBudget добавляет или обновляет бюджет категории после валидации.
// Если валидация не пройдена, бюджет не сохраняется и возвращается ошибка.
func (l *Ledger) SetBudget(b Budget) error {
	if err := b.Validate(); err != nil {
		return err
	}
	normCategory := strings.ToLower(strings.TrimSpace(b.Category))
	l.budgets[normCategory] = b
	return nil
}

// GetBudget возвращает бюджет для указанной категории (с проверкой без учета регистра).
func (l *Ledger) GetBudget(category string) (Budget, bool) {
	normCategory := strings.ToLower(strings.TrimSpace(category))
	b, ok := l.budgets[normCategory]
	return b, ok
}

// Budgets возвращает копию всех установленных бюджетов.
func (l *Ledger) Budgets() map[string]Budget {
	res := make(map[string]Budget, len(l.budgets))
	for k, v := range l.budgets {
		res[k] = v
	}
	return res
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
	norm := strings.ToLower(strings.TrimSpace(category))
	var total float64
	for _, tx := range l.transactions {
		if strings.ToLower(strings.TrimSpace(tx.Category)) == norm {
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
		return err
	}

	// Проверка бюджета, если задан для данной категории
	normCategory := strings.ToLower(strings.TrimSpace(tx.Category))
	if budget, exists := l.budgets[normCategory]; exists {
		spent := l.CategorySpent(normCategory)
		if spent+tx.Amount > budget.Limit {
			return fmt.Errorf("%w: %w", ErrBudgetExceeded, &BudgetExceededError{
				Category: budget.Category,
				Limit:    budget.Limit,
				Current:  spent,
				Amount:   tx.Amount,
			})
		}
	}

	l.transactions = append(l.transactions, tx)
	return nil
}

// ListTransactions возвращает копию всех транзакций из хранилища.
func (l *Ledger) ListTransactions() []Transaction {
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

// LoadBudgets загружает бюджеты в глобальный экземпляр по умолчанию.
func LoadBudgets(r io.Reader) error {
	return defaultLedger.LoadBudgets(r)
}

func main() {
	fmt.Println("Ledger service started (HW04: OOP, Interfaces & Polymorphism)")
	fmt.Println("================================================================================")

	// Пасхалка из к/ф «Миссия Серенити»
	fmt.Println("🌟 «I am a leaf on the wind, watch how I soar» — система готова к полёту!")
	fmt.Println("--------------------------------------------------------------------------------")

	// 1. Демонстрация полиморфизма через CheckValid(Validatable)
	fmt.Println("\n[1] ДЕМОНСТРАЦИЯ ПОЛИМОРФИЗМА И ИНТЕРФЕЙСА Validatable (функция CheckValid)")
	fmt.Println("--------------------------------------------------------------------------------")

	testCases := []struct {
		name string
		item Validatable
	}{
		{
			name: "Валидная транзакция",
			item: Transaction{Amount: 1500.0, Category: "еда", Date: time.Now()},
		},
		{
			name: "Невалидная транзакция (Amount = 0)",
			item: Transaction{Amount: 0, Category: "транспорт", Date: time.Now()},
		},
		{
			name: "Невалидная транзакция (Amount < 0)",
			item: Transaction{Amount: -250.0, Category: "кафе", Date: time.Now()},
		},
		{
			name: "Невалидная транзакция (пустая Category)",
			item: Transaction{Amount: 400.0, Category: "   ", Date: time.Now()},
		},
		{
			name: "Невалидная транзакция (некорректная Date)",
			item: Transaction{Amount: 100.0, Category: "книги", Date: time.Date(1850, 1, 1, 0, 0, 0, 0, time.UTC)},
		},
		{
			name: "Валидный бюджет",
			item: Budget{Category: "еда", Limit: 5000.0},
		},
		{
			name: "Невалидный бюджет (Limit <= 0)",
			item: Budget{Category: "спорт", Limit: -500.0},
		},
		{
			name: "Невалидный бюджет (пустая Category)",
			item: Budget{Category: "", Limit: 1000.0},
		},
	}

	for _, tc := range testCases {
		err := CheckValid(tc.item)
		if err != nil {
			fmt.Printf("  [-] CheckValid(%s): ОТКЛОНЕНО -> %v\n", tc.name, err)
		} else {
			fmt.Printf("  [+] CheckValid(%s): УСПЕШНО (валидно)\n", tc.name)
		}
	}

	// 2. Инициализация Ledger и загрузка бюджетов
	fmt.Println("\n[2] ИНИЦИАЛИЗАЦИЯ LEDGER И ЗАГРУЗКА БЮДЖЕТОВ")
	fmt.Println("--------------------------------------------------------------------------------")
	ledger := NewLedger()

	budgetFilePath := "budgets.json"
	file, err := os.Open(budgetFilePath)
	if err != nil {
		fmt.Printf("Ошибка при открытии файла %s: %v\n", budgetFilePath, err)
		return
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	if err := ledger.LoadBudgets(reader); err != nil {
		fmt.Printf("Ошибка при загрузке бюджетов: %v\n", err)
		return
	}
	fmt.Println("✓ Бюджеты успешно загружены из budgets.json:")
	for _, b := range ledger.Budgets() {
		fmt.Printf("   - Категория: %-12s | Лимит: %.2f руб.\n", b.Category, b.Limit)
	}

	// 3. Добавление бюджетов через SetBudget: валидный и невалидный
	fmt.Println("\n[3] ПРОВЕРКА ВАЛИДАЦИИ В SetBudget")
	fmt.Println("--------------------------------------------------------------------------------")
	// Валидный бюджет
	if err := ledger.SetBudget(Budget{Category: "книги", Limit: 2000.0}); err != nil {
		fmt.Printf("  [ОШИБКА] Не удалось добавить бюджет 'книги': %v\n", err)
	} else {
		fmt.Println("  [+] Успешно добавлен бюджет 'книги': 2000.00 руб.")
	}

	// Невалидный бюджет (Limit = 0)
	if err := ledger.SetBudget(Budget{Category: "музыка", Limit: 0}); err != nil {
		fmt.Printf("  [-] Отклонён невалидный бюджет 'музыка' (Limit=0): %v\n", err)
	} else {
		fmt.Println("  [!] Ошибка: бюджет с нулевым лимитом не должен был добавиться!")
	}

	// 4. Добавление транзакций в Ledger: валидные, отклонённые валидацией и превышающие бюджет
	fmt.Println("\n[4] ДОБАВЛЕНИЕ ТРАНЗАКЦИЙ В LEDGER (ВАЛИДАЦИЯ + ЛИМИТЫ)")
	fmt.Println("--------------------------------------------------------------------------------")

	demoTransactions := []struct {
		desc string
		tx   Transaction
	}{
		{
			desc: "Валидная транзакция в пределах лимита",
			tx:   Transaction{Amount: 1800.0, Category: "еда", Description: "Супермаркет", Date: time.Now()},
		},
		{
			desc: "Валидная транзакция без явной даты (автозаполнение)",
			tx:   Transaction{Amount: 350.0, Category: "транспорт", Description: "Автобус"},
		},
		{
			desc: "Невалидная транзакция (отрицательная сумма)",
			tx:   Transaction{Amount: -100.0, Category: "еда", Description: "Возврат покупки", Date: time.Now()},
		},
		{
			desc: "Невалидная транзакция (пустая категория)",
			tx:   Transaction{Amount: 500.0, Category: "   ", Description: "Неизвестно", Date: time.Now()},
		},
		{
			desc: "Валидная транзакция в пределах лимита",
			tx:   Transaction{Amount: 600.0, Category: "книги", Description: "Книга по Go", Date: time.Now()},
		},
		{
			desc: "Транзакция с превышением бюджета (категория 'еда', лимит 5000, уже 1800, запрос 4000)",
			tx:   Transaction{Amount: 4000.0, Category: "еда", Description: "Банкет", Date: time.Now()},
		},
	}

	for _, item := range demoTransactions {
		err := ledger.AddTransaction(item.tx)
		if err != nil {
			if errors.Is(err, ErrBudgetExceeded) {
				fmt.Printf("  [-] [ОТКЛОНЕНО: ПРЕВЫШЕН БЮДЖЕТ] %s: %v\n", item.desc, err)
			} else {
				fmt.Printf("  [-] [ОТКЛОНЕНО: ВАЛИДАЦИЯ] %s: %v\n", item.desc, err)
			}
		} else {
			spent := ledger.CategorySpent(item.tx.Category)
			budget, hasBudget := ledger.GetBudget(item.tx.Category)
			limitStr := "без лимита"
			if hasBudget {
				limitStr = fmt.Sprintf("лимит %.2f, израсходовано %.2f", budget.Limit, spent)
			}
			fmt.Printf("  [+] [ДОБАВЛЕНО] %s | Сумма: %.2f руб., Категория: %s (%s)\n",
				item.desc, item.tx.Amount, item.tx.Category, limitStr)
		}
	}

	// 5. Итоговый список транзакций в Ledger
	allTx := ledger.ListTransactions()
	fmt.Println("\n================================================================================")
	fmt.Println("                       ФИНАЛЬНЫЙ СПИСОК ТРАНЗАКЦИЙ                              ")
	fmt.Println("   (Убеждаемся, что отклонённые транзакции не попали в хранилище)              ")
	fmt.Println("================================================================================")
	fmt.Printf("%-4s | %-12s | %-14s | %-30s | %s\n", "ID", "Сумма", "Категория", "Описание", "Дата")
	fmt.Println("-----+--------------+----------------+--------------------------------+-------------------")

	for _, tx := range allTx {
		fmt.Printf("%-4d | %10.2f ₽ | %-14s | %-30s | %s\n",
			tx.ID,
			tx.Amount,
			tx.Category,
			tx.Description,
			tx.Date.Format("2006-01-02 15:04:05"),
		)
	}

	fmt.Println("================================================================================")
	fmt.Printf("Всего транзакций сохранено: %d (ожидалось: 3)\n", len(allTx))
	fmt.Println("Завершено успешно! 🚀")
}

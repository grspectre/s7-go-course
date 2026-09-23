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

// Transaction представляет финансовую транзакцию.
type Transaction struct {
	ID          int       `json:"id"`
	Amount      float64   `json:"amount"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Date        time.Time `json:"date"`
}

// Budget представляет лимит расходов по определенной категории.
type Budget struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
	Period   string  `json:"period,omitempty"`
}

// Ledger управляет хранилищем транзакций и бюджетов.
type Ledger struct {
	transactions []Transaction
	budgets      map[string]Budget
}

var (
	// ErrZeroAmount возвращается, если сумма транзакции равна нулю.
	ErrZeroAmount = errors.New("сумма транзакции не может быть равна 0")
	// ErrEmptyCategory возвращается, если категория транзакции не указана.
	ErrEmptyCategory = errors.New("категория транзакции не может быть пустой")
	// ErrBudgetExceeded базовое значение ошибки превышения лимита бюджета.
	ErrBudgetExceeded = errors.New("budget exceeded")
)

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

// NewLedger создает и инициализирует новый экземпляр Ledger.
func NewLedger() *Ledger {
	return &Ledger{
		transactions: make([]Transaction, 0),
		budgets:      make(map[string]Budget),
	}
}

// SetBudget добавляет или обновляет бюджет для категории b.Category.
func (l *Ledger) SetBudget(b Budget) {
	normCategory := strings.ToLower(strings.TrimSpace(b.Category))
	if normCategory == "" {
		return
	}
	l.budgets[normCategory] = b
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

// LoadBudgets декодирует JSON-массив объектов бюджетов из потока r и сохраняет их.
func (l *Ledger) LoadBudgets(r io.Reader) error {
	var budgets []Budget
	decoder := json.NewDecoder(r)
	if err := decoder.Decode(&budgets); err != nil {
		return fmt.Errorf("failed to load budgets: %w", err)
	}

	for _, b := range budgets {
		l.SetBudget(b)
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
// Возвращает ошибку, если сумма равна 0, категория не указана или превышен бюджет.
func (l *Ledger) AddTransaction(tx Transaction) error {
	if tx.Amount == 0 {
		return ErrZeroAmount
	}

	if strings.TrimSpace(tx.Category) == "" {
		return ErrEmptyCategory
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

	// Автоматическое назначение уникального идентификатора ID
	if tx.ID == 0 {
		tx.ID = len(l.transactions) + 1
	}

	// Установка текущей даты и времени, если дата не передана
	if tx.Date.IsZero() {
		tx.Date = time.Now()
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
func SetBudget(b Budget) {
	defaultLedger.SetBudget(b)
}

// LoadBudgets загружает бюджеты в глобальный экземпляр по умолчанию.
func LoadBudgets(r io.Reader) error {
	return defaultLedger.LoadBudgets(r)
}

func main() {
	fmt.Println("Ledger service started (HW03: Budgets & I/O)")
	fmt.Println("================================================================================")

	// 1. Создание экземпляра Ledger
	ledger := NewLedger()

	// 2. Чтение файла budgets.json через цепочку os.Open -> bufio.NewReader -> ledger.LoadBudgets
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
	fmt.Println("v Бюджеты успешно загружены из budgets.json:")
	for _, b := range ledger.Budgets() {
		fmt.Printf("   - Категория: %-12s | Лимит: %.2f руб.\n", b.Category, b.Limit)
	}
	fmt.Println("--------------------------------------------------------------------------------")

	// 3. Демонстрация работы SetBudget вручную (добавление или изменение лимита)
	fmt.Println("Добавление/изменение бюджета вручную через SetBudget:")
	ledger.SetBudget(Budget{
		Category: "развлечения",
		Limit:    1000.0,
	})
	ledger.SetBudget(Budget{
		Category: "книги",
		Limit:    1500.0,
	})
	fmt.Println("v Обновлен лимит категории 'развлечения': 1000.00 руб.")
	fmt.Println("v Добавлен новый бюджет 'книги': 1500.00 руб.")
	fmt.Println("--------------------------------------------------------------------------------")

	// 4. Успешное добавление транзакций в пределах лимита
	fmt.Println("Добавление транзакций в пределах лимита:")
	validTransactions := []Transaction{
		{
			Amount:      1800.00,
			Category:    "еда",
			Description: "Покупка продуктов в супермаркете",
			Date:        time.Date(2026, 9, 23, 10, 0, 0, 0, time.Local),
		},
		{
			Amount:      1200.00,
			Category:    "еда",
			Description: "Обед в кафе",
			Date:        time.Date(2026, 9, 23, 13, 30, 0, 0, time.Local),
		},
		{
			Amount:      150.00,
			Category:    "транспорт",
			Description: "Поездка на метро",
			Date:        time.Date(2026, 9, 23, 8, 45, 0, 0, time.Local),
		},
		{
			Amount:      800.00,
			Category:    "развлечения",
			Description: "Билет в кинотеатр",
			Date:        time.Date(2026, 9, 23, 18, 0, 0, 0, time.Local),
		},
	}

	for _, tx := range validTransactions {
		if err := ledger.AddTransaction(tx); err != nil {
			fmt.Printf("  [ОШИБКА] Не удалось добавить транзакцию %q: %v\n", tx.Description, err)
		} else {
			spent := ledger.CategorySpent(tx.Category)
			budget, _ := ledger.GetBudget(tx.Category)
			fmt.Printf("  [OK] Транзакция добавлена: %s (%.2f руб., категория: %s | израсходовано: %.2f / %.2f)\n",
				tx.Description, tx.Amount, tx.Category, spent, budget.Limit)
		}
	}
	fmt.Println("--------------------------------------------------------------------------------")

	// 5. Попытка добавления транзакции, превышающей бюджет
	fmt.Println("Попытка добавления транзакций с превышением бюджета:")
	exceedingTransactions := []Transaction{
		{
			Amount:      3000.00,
			Category:    "еда",
			Description: "Праздничный банкет",
			Date:        time.Date(2026, 9, 23, 19, 0, 0, 0, time.Local),
		},
		{
			Amount:      500.00,
			Category:    "развлечения",
			Description: "Аттракционы",
			Date:        time.Date(2026, 9, 23, 20, 0, 0, 0, time.Local),
		},
	}

	for _, tx := range exceedingTransactions {
		err := ledger.AddTransaction(tx)
		if errors.Is(err, ErrBudgetExceeded) {
			fmt.Printf("  [ОТКЛОНЕНО (ErrBudgetExceeded)]: %v\n", err)
		} else if err != nil {
			fmt.Printf("  [ДРУГАЯ ОШИБКА]: %v\n", err)
		} else {
			fmt.Printf("  [ОШИБКА]: транзакция %q не должна была пройти!\n", tx.Description)
		}
	}

	// 6. Финальный вывод всех транзакций Ledger
	allTx := ledger.ListTransactions()
	fmt.Println("\n================================================================================")
	fmt.Println("                       ФИНАЛЬНЫЙ СПИСОК ТРАНЗАКЦИЙ                              ")
	fmt.Println("   (Убеждаемся, что отклонённые транзакции не попали в историю)                 ")
	fmt.Println("================================================================================")
	fmt.Printf("%-4s | %-12s | %-14s | %-35s | %s\n", "ID", "Сумма", "Категория", "Описание", "Дата")
	fmt.Println("-----+--------------+----------------+-------------------------------------+-------------------")

	for _, tx := range allTx {
		fmt.Printf("%-4d | %10.2f ₽ | %-14s | %-35s | %s\n",
			tx.ID,
			tx.Amount,
			tx.Category,
			tx.Description,
			tx.Date.Format("2006-01-02 15:04:05"),
		)
	}

	fmt.Println("================================================================================")
	fmt.Printf("Всего транзакций сохранено: %d (ожидалось: 4)\n", len(allTx))
}

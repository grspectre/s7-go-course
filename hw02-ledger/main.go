package main

import (
	"errors"
	"fmt"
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

var (
	// ErrZeroAmount возвращается, если сумма транзакции равна нулю.
	ErrZeroAmount = errors.New("сумма транзакции не может быть равна 0")
	// ErrEmptyCategory возвращается, если категория транзакции не указана.
	ErrEmptyCategory = errors.New("категория транзакции не может быть пустой")
)

// Хранилище транзакций в оперативной памяти.
var storage []Transaction

// initStorage инициализирует пустое хранилище транзакций.
func initStorage() {
	storage = make([]Transaction, 0)
}

// AddTransaction добавляет транзакцию в хранилище.
// Возвращает ошибку, если сумма транзакции равна нулю или не указана категория.
func AddTransaction(tx Transaction) error {
	if tx.Amount == 0 {
		return ErrZeroAmount
	}

	if strings.TrimSpace(tx.Category) == "" {
		return ErrEmptyCategory
	}

	// Автоматическое назначение уникального идентификатора ID
	if tx.ID == 0 {
		tx.ID = len(storage) + 1
	}

	// Установка текущей даты и времени, если дата не передана
	if tx.Date.IsZero() {
		tx.Date = time.Now()
	}

	storage = append(storage, tx)
	return nil
}

// ListTransactions возвращает копию всех транзакций из хранилища.
func ListTransactions() []Transaction {
	result := make([]Transaction, len(storage))
	copy(result, storage)
	return result
}

func main() {
	// Сообщение о запуске сервиса Ledger
	fmt.Println("Ledger service started")
	fmt.Println("================================================================================")

	// Инициализация пустого хранилища при запуске
	initStorage()

	// Тестовые транзакции для добавления
	testTransactions := []Transaction{
		{
			Amount:      1450.50,
			Category:    "Продукты",
			Description: "Покупка продуктов в супермаркете",
			Date:        time.Date(2026, 9, 15, 12, 30, 0, 0, time.Local),
		},
		{
			Amount:      120000.00,
			Category:    "Зарплата",
			Description: "Выплата заработной платы за месяц",
			Date:        time.Date(2026, 9, 18, 10, 0, 0, 0, time.Local),
		},
		{
			Amount:      65.00,
			Category:    "Транспорт",
			Description: "Поездка на общественном транспорте",
			Date:        time.Date(2026, 9, 19, 8, 45, 0, 0, time.Local),
		},
	}

	fmt.Println("Добавление транзакций в хранилище:")
	for _, tx := range testTransactions {
		if err := AddTransaction(tx); err != nil {
			fmt.Printf("  [ОШИБКА] Не удалось добавить транзакцию %q: %v\n", tx.Description, err)
		} else {
			fmt.Printf("  [OK] Транзакция добавлена: %s (%.2f руб.)\n", tx.Description, tx.Amount)
		}
	}

	// Тестирование обработки ошибки (сумма равна 0)
	fmt.Println("\nТест валидации (попытка добавить транзакцию с нулевой суммой):")
	invalidTx := Transaction{
		Amount:      0,
		Category:    "Тест",
		Description: "Некорректная транзакция с суммой 0",
	}
	if err := AddTransaction(invalidTx); err != nil {
		fmt.Printf("  [Ожидаемая ошибка]: %v\n", err)
	} else {
		fmt.Println("  [ОШИБКА]: транзакция с суммой 0 была ошибочно добавлена!")
	}

	// Получение списка всех транзакций
	transactions := ListTransactions()

	// Форматированный вывод сохранённых транзакций
	fmt.Println("\n================================================================================")
	fmt.Println("                       СПИСОК СОХРАНЁННЫХ ТРАНЗАКЦИЙ                            ")
	fmt.Println("================================================================================")
	fmt.Printf("%-4s | %-12s | %-12s | %-35s | %s\n", "ID", "Сумма", "Категория", "Описание", "Дата")
	fmt.Println("-----+--------------+--------------+-------------------------------------+-------------------")

	for _, tx := range transactions {
		fmt.Printf("%-4d | %10.2f ₽ | %-12s | %-35s | %s\n",
			tx.ID,
			tx.Amount,
			tx.Category,
			tx.Description,
			tx.Date.Format("2006-01-02 15:04:05"),
		)
	}

	fmt.Println("================================================================================")
	fmt.Printf("Всего транзакций в хранилище: %d\n", len(transactions))
}

// Command ledger демонстрирует бизнес-логику пакета ledger:
// полиморфную валидацию, работу с бюджетами и проверку превышения лимита.
//
// В ДЗ 5 этот пакет используется как библиотека сервисом-шлюзом hw05-gateway,
// поэтому серверная часть вынесена в отдельный модуль (internal/api).
package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	ledger "hw05-ledger"
)

// budgetFileCandidates — возможные пути к файлу бюджетов в зависимости от рабочей директории.
var budgetFileCandidates = []string{
	"budgets.json",
	filepath.Join("..", "..", "budgets.json"),
	filepath.Join("hw05-ledger", "budgets.json"),
}

// loadBudgets читает бюджеты из первого найденного файла-кандидата.
func loadBudgets(store *ledger.Ledger) error {
	for _, path := range budgetFileCandidates {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		defer file.Close()

		if err := store.LoadBudgets(bufio.NewReader(file)); err != nil {
			return fmt.Errorf("ошибка загрузки бюджетов из %s: %w", path, err)
		}
		fmt.Printf("✓ Бюджеты загружены из %s\n", path)
		return nil
	}
	return fmt.Errorf("файл budgets.json не найден (проверены пути: %s)", strings.Join(budgetFileCandidates, ", "))
}

// seedDefaults заполняет хранилище бюджетами по умолчанию (аналог содержимого budgets.json).
func seedDefaults(store *ledger.Ledger) {
	defaults := []ledger.Budget{
		{Category: "еда", Limit: 5000.0},
		{Category: "транспорт", Limit: 2500.0},
		{Category: "развлечения", Limit: 3000.0},
	}
	for _, b := range defaults {
		if err := store.SetBudget(b); err != nil {
			fmt.Printf("  [-] Не удалось установить бюджет %q: %v\n", b.Category, err)
		}
	}
}

func main() {
	fmt.Println("Ledger library demo (HW05: business logic for hw05-gateway)")
	fmt.Println("================================================================================")

	store := ledger.NewLedger()

	// 1. Демонстрация полиморфизма через интерфейс Validatable.
	fmt.Println("\n[1] ПОЛИМОРФНАЯ ВАЛИДАЦИЯ (CheckValid + Validatable)")
	fmt.Println("--------------------------------------------------------------------------------")
	items := []struct {
		name string
		item ledger.Validatable
	}{
		{"валидная транзакция", ledger.Transaction{Amount: 1500.0, Category: "еда", Date: time.Now()}},
		{"транзакция с нулевой суммой", ledger.Transaction{Amount: 0, Category: "транспорт"}},
		{"транзакция с пустой категорией", ledger.Transaction{Amount: 400.0, Category: "   "}},
		{"валидный бюджет", ledger.Budget{Category: "еда", Limit: 5000.0}},
		{"бюджет с отрицательным лимитом", ledger.Budget{Category: "спорт", Limit: -500.0}},
	}
	for _, item := range items {
		if err := ledger.CheckValid(item.item); err != nil {
			fmt.Printf("  [-] %-32s ОТКЛОНЕНО: %v\n", item.name, err)
		} else {
			fmt.Printf("  [+] %-32s УСПЕШНО (валидно)\n", item.name)
		}
	}

	// 2. Загрузка бюджетов.
	fmt.Println("\n[2] ИНИЦИАЛИЗАЦИЯ БЮДЖЕТОВ")
	fmt.Println("--------------------------------------------------------------------------------")
	if err := loadBudgets(store); err != nil {
		fmt.Printf("  [!] %v — использую бюджеты по умолчанию\n", err)
		seedDefaults(store)
	}
	if err := store.SetBudget(ledger.Budget{Category: "книги", Limit: 2000.0}); err != nil {
		fmt.Printf("  [-] Не удалось добавить бюджет 'книги': %v\n", err)
	} else {
		fmt.Println("  [+] Добавлен бюджет 'книги': 2000.00 руб.")
	}
	if err := store.SetBudget(ledger.Budget{Category: "музыка", Limit: 0}); err != nil {
		fmt.Printf("  [+] Ожидаемо отклонён бюджет 'музыка' (Limit=0): %v\n", err)
	}

	// 3. Добавление транзакций: валидные, невалидные и превышающие лимит.
	fmt.Println("\n[3] ДОБАВЛЕНИЕ ТРАНЗАКЦИЙ (ВАЛИДАЦИЯ + ЛИМИТЫ)")
	fmt.Println("--------------------------------------------------------------------------------")
	transactions := []struct {
		desc string
		tx   ledger.Transaction
	}{
		{"в пределах лимита", ledger.Transaction{Amount: 1800.0, Category: "еда", Description: "Супермаркет", Date: time.Now()}},
		{"без явной даты (автозаполнение)", ledger.Transaction{Amount: 350.0, Category: "транспорт", Description: "Автобус"}},
		{"невалидная сумма", ledger.Transaction{Amount: -100.0, Category: "еда", Description: "Возврат покупки"}},
		{"невалидная категория", ledger.Transaction{Amount: 500.0, Category: "   ", Description: "Неизвестно"}},
		{"в пределах лимита", ledger.Transaction{Amount: 600.0, Category: "книги", Description: "Книга по Go"}},
		{"превышение бюджета (еда: лимит 5000, уже 1800, запрос 4000)", ledger.Transaction{Amount: 4000.0, Category: "еда", Description: "Банкет"}},
	}

	for _, item := range transactions {
		saved, err := store.AddTransactionAndGet(item.tx)
		switch {
		case errors.Is(err, ledger.ErrBudgetExceeded):
			fmt.Printf("  [-] [ПРЕВЫШЕН БЮДЖЕТ] %s: %v\n", item.desc, err)
		case err != nil:
			fmt.Printf("  [-] [ОШИБКА ВАЛИДАЦИИ] %s: %v\n", item.desc, err)
		default:
			fmt.Printf("  [+] [ДОБАВЛЕНО] %s | ID=%d, %.2f руб., категория: %s, дата: %s\n",
				item.desc, saved.ID, saved.Amount, saved.Category, saved.Date.Format("2006-01-02 15:04:05"))
		}
	}

	// 4. Итоговые списки: ListTransactions() и ListBudgets().
	fmt.Println("\n[4] ИТОГОВОЕ СОСТОЯНИЕ ХРАНИЛИЩА")
	fmt.Println("--------------------------------------------------------------------------------")
	fmt.Printf("%-4s | %-12s | %-14s | %-20s | %s\n", "ID", "Сумма", "Категория", "Описание", "Дата")
	fmt.Println("-----+--------------+----------------+----------------------+-------------------")
	for _, tx := range store.ListTransactions() {
		fmt.Printf("%-4d | %10.2f ₽ | %-14s | %-20s | %s\n",
			tx.ID, tx.Amount, tx.Category, tx.Description, tx.Date.Format("2006-01-02 15:04:05"))
	}

	fmt.Println("\nБюджеты (ledger.ListBudgets / (*Ledger).ListBudgets):")
	for _, b := range store.ListBudgets() {
		fmt.Printf("  - %-14s лимит: %.2f руб., израсходовано: %.2f руб.\n",
			b.Category, b.Limit, store.CategorySpent(b.Category))
	}

	fmt.Println("================================================================================")
	fmt.Printf("Транзакций сохранено: %d, бюджетов: %d\n", len(store.ListTransactions()), len(store.ListBudgets()))
	fmt.Println("Завершено успешно! 🚀")
}

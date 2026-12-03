package ledger

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// resetStorage очищает глобальное хранилище перед тестом,
// работающим с функциями уровня пакета (defaultLedger).
func resetStorage(t *testing.T) {
	t.Helper()
	if err := Reset(); err != nil {
		t.Fatalf("Reset() error = %v", err)
	}
}

// TestReset проверяет, что Reset() полностью очищает глобальное хранилище:
// удаляются и транзакции, и бюджеты.
func TestReset(t *testing.T) {
	resetStorage(t)
	t.Cleanup(func() { _ = Reset() })

	if err := SetBudget(Budget{Category: "еда", Limit: 5000}); err != nil {
		t.Fatalf("SetBudget() error = %v", err)
	}
	if err := AddTransaction(Transaction{Amount: 100, Category: "еда"}); err != nil {
		t.Fatalf("AddTransaction() error = %v", err)
	}

	if got, err := ListTransactions(); err != nil || len(got) != 1 {
		t.Fatalf("перед сбросом ожидалась 1 транзакция, получено %d (err=%v)", len(got), err)
	}
	if got, err := ListBudgets(); err != nil || len(got) != 1 {
		t.Fatalf("перед сбросом ожидался 1 бюджет, получено %d (err=%v)", len(got), err)
	}

	if err := Reset(); err != nil {
		t.Fatalf("Reset() error = %v", err)
	}

	if got, err := ListTransactions(); err != nil || len(got) != 0 {
		t.Errorf("после Reset() ожидалось 0 транзакций, получено %d (err=%v)", len(got), err)
	}
	if got, err := ListBudgets(); err != nil || len(got) != 0 {
		t.Errorf("после Reset() ожидалось 0 бюджетов, получено %d (err=%v)", len(got), err)
	}
}

// TestLedgerReset проверяет сброс отдельного экземпляра Ledger.
func TestLedgerReset(t *testing.T) {
	t.Parallel()

	l := NewLedger()
	if err := l.SetBudget(Budget{Category: "еда", Limit: 5000}); err != nil {
		t.Fatalf("SetBudget() error = %v", err)
	}
	if err := l.AddTransaction(Transaction{Amount: 100, Category: "еда"}); err != nil {
		t.Fatalf("AddTransaction() error = %v", err)
	}

	if err := l.Reset(); err != nil {
		t.Fatalf("Reset() error = %v", err)
	}

	if got, err := l.ListTransactions(); err != nil || len(got) != 0 {
		t.Errorf("после Reset() ожидалось 0 транзакций, получено %d (err=%v)", len(got), err)
	}
	if got, err := l.ListBudgets(); err != nil || len(got) != 0 {
		t.Errorf("после Reset() ожидалось 0 бюджетов, получено %d (err=%v)", len(got), err)
	}
}

func TestSetBudget(t *testing.T) {
	t.Parallel()

	l := NewLedger()

	if err := l.SetBudget(Budget{Category: "Еда", Limit: 1000.0}); err != nil {
		t.Fatalf("SetBudget() error = %v", err)
	}

	b, exists := l.GetBudget("Еда")
	if !exists {
		t.Fatalf("ожидалось наличие бюджета для 'Еда'")
	}
	if b.Limit != 1000.0 {
		t.Errorf("ожидался лимит 1000.0, получено %f", b.Limit)
	}
	if b.Category != "еда" {
		t.Errorf("категория должна нормализоваться в 'еда', получено %q", b.Category)
	}

	bCase, existsCase := l.GetBudget("  еДа ")
	if !existsCase {
		t.Fatalf("ожидался поиск бюджета без учета регистра")
	}
	if bCase.Limit != 1000.0 {
		t.Errorf("ожидался лимит 1000.0, получено %f", bCase.Limit)
	}

	if err := l.SetBudget(Budget{Category: "еда", Limit: 2500.0}); err != nil {
		t.Fatalf("SetBudget() error = %v", err)
	}

	bUpdated, existsUpdated := l.GetBudget("еда")
	if !existsUpdated {
		t.Fatalf("ожидалось наличие обновленного бюджета")
	}
	if bUpdated.Limit != 2500.0 {
		t.Errorf("ожидался обновленный лимит 2500.0, получено %f", bUpdated.Limit)
	}

	_ = l.SetBudget(Budget{Category: "   ", Limit: 500.0})
	if budgets := l.Budgets(); len(budgets) != 1 {
		t.Errorf("бюджет с пустой категорией не должен добавляться, сейчас бюджетов: %d", len(budgets))
	}
}

func TestAddTransaction(t *testing.T) {
	resetStorage(t)
	t.Cleanup(func() { _ = Reset() })

	t.Run("успешное добавление транзакции с автоназначением ID и даты", func(t *testing.T) {
		tx := Transaction{Amount: 500.0, Category: "Еда", Description: "Обед в кафе"}

		if err := AddTransaction(tx); err != nil {
			t.Fatalf("ожидался nil, получена ошибка: %v", err)
		}

		items, err := ListTransactions()
		if err != nil {
			t.Fatalf("ListTransactions() error = %v", err)
		}
		if len(items) != 1 {
			t.Fatalf("ожидалась 1 транзакция, получено %d", len(items))
		}

		saved := items[0]
		if saved.ID != 1 {
			t.Errorf("ожидался ID=1, получен %d", saved.ID)
		}
		if saved.Amount != 500.0 {
			t.Errorf("ожидалась сумма 500.0, получено %f", saved.Amount)
		}
		if saved.Category != "еда" {
			t.Errorf("ожидалась нормализованная категория 'еда', получено %s", saved.Category)
		}
		if saved.Date.IsZero() {
			t.Errorf("дата не должна быть нулевой")
		}
	})

	t.Run("автоинкремент ID для последующих транзакций", func(t *testing.T) {
		if err := AddTransaction(Transaction{Amount: 1000.0, Category: "Техника", Description: "Мышь"}); err != nil {
			t.Fatalf("ожидался nil, получена ошибка: %v", err)
		}

		items, _ := ListTransactions()
		if len(items) != 2 {
			t.Fatalf("ожидалось 2 транзакции, получено %d", len(items))
		}
		if items[0].ID != 1 || items[1].ID != 2 {
			t.Errorf("ожидались ID 1 и 2, получено %d и %d", items[0].ID, items[1].ID)
		}
	})

	t.Run("ошибка при сумме равной нулю", func(t *testing.T) {
		err := AddTransaction(Transaction{Amount: 0, Category: "Тест", Description: "Нулевая сумма"})
		if !errors.Is(err, ErrZeroAmount) {
			t.Fatalf("ожидалась ошибка ErrZeroAmount, получено: %v", err)
		}
	})

	t.Run("ошибка при пустой категории", func(t *testing.T) {
		err := AddTransaction(Transaction{Amount: 100, Category: "   ", Description: "Без категории"})
		if !errors.Is(err, ErrEmptyCategory) {
			t.Fatalf("ожидалась ошибка ErrEmptyCategory, получено: %v", err)
		}
	})
}

// TestBudgetExceededBusinessRule проверяет ключевое бизнес-правило:
// суммарные траты по категории не должны превышать установленный лимит.
func TestBudgetExceededBusinessRule(t *testing.T) {
	resetStorage(t)
	t.Cleanup(func() { _ = Reset() })

	if err := SetBudget(Budget{Category: "еда", Limit: 5000}); err != nil {
		t.Fatalf("SetBudget() error = %v", err)
	}

	if err := AddTransaction(Transaction{Amount: 3000, Category: "еда", Description: "Супермаркет"}); err != nil {
		t.Fatalf("транзакция в пределах лимита отклонена: %v", err)
	}
	if items, _ := ListTransactions(); len(items) != 1 {
		t.Fatalf("ожидалась 1 транзакция, получено %d", len(items))
	}

	err := AddTransaction(Transaction{Amount: 2500, Category: "еда", Description: "Банкет"})
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("ожидалась ошибка ErrBudgetExceeded, получено: %v", err)
	}
	if items, _ := ListTransactions(); len(items) != 1 {
		t.Errorf("отклонённая транзакция не должна сохраняться: ожидалась 1, получено %d", len(items))
	}
}

func TestAddTransactionWithBudget(t *testing.T) {
	t.Parallel()

	l := NewLedger()
	if err := l.SetBudget(Budget{Category: "Кафе", Limit: 1000.0}); err != nil {
		t.Fatalf("SetBudget() error = %v", err)
	}

	if err := l.AddTransaction(Transaction{Amount: 600.0, Category: "Кафе", Description: "Обед"}); err != nil {
		t.Fatalf("ожидался успешный ввод транзакции, получено: %v", err)
	}

	if items, _ := l.ListTransactions(); len(items) != 1 {
		t.Fatalf("ожидалась 1 сохраненная транзакция, получено %d", len(items))
	}

	if err := l.AddTransaction(Transaction{Amount: 400.0, Category: "кафе", Description: "Кофе"}); err != nil {
		t.Fatalf("транзакция ровно на границе лимита должна быть успешной, получено: %v", err)
	}
	if items, _ := l.ListTransactions(); len(items) != 2 {
		t.Fatalf("ожидалось 2 сохраненные транзакции, получено %d", len(items))
	}

	err := l.AddTransaction(Transaction{Amount: 1.0, Category: "КАФЕ", Description: "Печенье"})
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("ожидалось совпадение с ErrBudgetExceeded через errors.Is, получено: %v", err)
	}

	var detailedErr *BudgetExceededError
	if !errors.As(err, &detailedErr) {
		t.Fatalf("ожидалось приведение к *BudgetExceededError, получено: %v", err)
	}
	if detailedErr.Limit != 1000.0 || detailedErr.Current != 1000.0 || detailedErr.Amount != 1.0 {
		t.Errorf("неверные данные в детальной ошибке: %+v", detailedErr)
	}

	if items, _ := l.ListTransactions(); len(items) != 2 {
		t.Fatalf("транзакция не должна была сохраниться, количество: %d", len(items))
	}

	if err := l.AddTransaction(Transaction{Amount: 50000.0, Category: "Разное", Description: "Без лимита"}); err != nil {
		t.Fatalf("транзакция по категории без лимита должна успешно добавляться, получено: %v", err)
	}
}

func TestLoadBudgets(t *testing.T) {
	t.Parallel()

	t.Run("успешная загрузка валидного JSON", func(t *testing.T) {
		t.Parallel()

		l := NewLedger()
		validJSON := `[
			{"category": "еда", "limit": 4500.5},
			{"category": "спорт", "limit": 3000.0}
		]`

		if err := l.LoadBudgets(strings.NewReader(validJSON)); err != nil {
			t.Fatalf("ожидалась успешная загрузка, получена ошибка: %v", err)
		}

		foodBudget, exists := l.GetBudget("еда")
		if !exists || foodBudget.Limit != 4500.5 {
			t.Errorf("бюджет 'еда' некорректен: %+v", foodBudget)
		}
		sportBudget, exists := l.GetBudget("спорт")
		if !exists || sportBudget.Limit != 3000.0 {
			t.Errorf("бюджет 'спорт' некорректен: %+v", sportBudget)
		}
	})

	t.Run("ошибка при поврежденном JSON", func(t *testing.T) {
		t.Parallel()

		l := NewLedger()
		invalidJSON := `[ {"category": "еда", "limit": `

		err := l.LoadBudgets(strings.NewReader(invalidJSON))
		if err == nil {
			t.Fatalf("ожидалась ошибка при чтении битого JSON, получен nil")
		}
		if !strings.Contains(err.Error(), "failed to load budgets") {
			t.Errorf("сообщение об ошибке должно содержать 'failed to load budgets', получено: %v", err)
		}
	})
}

func TestListTransactions(t *testing.T) {
	resetStorage(t)
	t.Cleanup(func() { _ = Reset() })

	items, err := ListTransactions()
	if err != nil {
		t.Fatalf("ListTransactions() error = %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("ожидался пустой список, получено %d элементов", len(items))
	}

	now := time.Now()
	if err := AddTransaction(Transaction{
		ID:          10,
		Amount:      300,
		Category:    "Книги",
		Description: "Книга по Go",
		Date:        now,
	}); err != nil {
		t.Fatalf("не удалось добавить: %v", err)
	}

	items, _ = ListTransactions()
	if len(items) != 1 {
		t.Fatalf("ожидался 1 элемент, получено %d", len(items))
	}

	items[0].Amount = 999999
	freshItems, _ := ListTransactions()
	if freshItems[0].Amount == 999999 {
		t.Errorf("ListTransactions вернул ссылку на внутренний срез вместо копии")
	}
}

func TestTransactionValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		tx      Transaction
		wantErr error
	}{
		{
			name:    "валидная транзакция с датой",
			tx:      Transaction{Amount: 100.50, Category: "еда", Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
			wantErr: nil,
		},
		{
			name:    "валидная транзакция без даты",
			tx:      Transaction{Amount: 50.0, Category: "транспорт"},
			wantErr: nil,
		},
		{
			name:    "ошибка: нулевая сумма",
			tx:      Transaction{Amount: 0, Category: "еда"},
			wantErr: ErrInvalidAmount,
		},
		{
			name:    "ошибка: отрицательная сумма",
			tx:      Transaction{Amount: -15.0, Category: "еда"},
			wantErr: ErrInvalidAmount,
		},
		{
			name:    "ошибка: пустая категория",
			tx:      Transaction{Amount: 100.0, Category: ""},
			wantErr: ErrEmptyCategory,
		},
		{
			name:    "ошибка: категория только из пробелов",
			tx:      Transaction{Amount: 100.0, Category: "   \t\n"},
			wantErr: ErrEmptyCategory,
		},
		{
			name:    "ошибка: год раньше 1970",
			tx:      Transaction{Amount: 100.0, Category: "еда", Date: time.Date(1969, 12, 31, 23, 59, 59, 0, time.UTC)},
			wantErr: ErrInvalidDate,
		},
		{
			name:    "ошибка: год позже 2100",
			tx:      Transaction{Amount: 100.0, Category: "еда", Date: time.Date(2101, 1, 1, 0, 0, 0, 0, time.UTC)},
			wantErr: ErrInvalidDate,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := tt.tx.Validate(); !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestBudgetValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		b       Budget
		wantErr error
	}{
		{name: "валидный бюджет", b: Budget{Category: "еда", Limit: 1000.0}, wantErr: nil},
		{name: "ошибка: пустая категория", b: Budget{Category: "", Limit: 500.0}, wantErr: ErrEmptyCategory},
		{name: "ошибка: категория из пробелов", b: Budget{Category: "   ", Limit: 500.0}, wantErr: ErrEmptyCategory},
		{name: "ошибка: нулевой лимит", b: Budget{Category: "спорт", Limit: 0}, wantErr: ErrInvalidLimit},
		{name: "ошибка: отрицательный лимит", b: Budget{Category: "спорт", Limit: -100.0}, wantErr: ErrInvalidLimit},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := tt.b.Validate(); !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestCheckValidPolymorphism(t *testing.T) {
	t.Parallel()

	validables := []struct {
		name    string
		v       Validatable
		wantErr error
	}{
		{name: "Transaction валидная", v: Transaction{Amount: 200.0, Category: "книги"}, wantErr: nil},
		{name: "Transaction невалидная", v: Transaction{Amount: -50.0, Category: "книги"}, wantErr: ErrInvalidAmount},
		{name: "Budget валидный", v: Budget{Category: "книги", Limit: 1500.0}, wantErr: nil},
		{name: "Budget невалидный", v: Budget{Category: "книги", Limit: -100.0}, wantErr: ErrInvalidLimit},
	}

	for _, tt := range validables {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := CheckValid(tt.v); !errors.Is(err, tt.wantErr) {
				t.Errorf("CheckValid(%s) error = %v, wantErr = %v", tt.name, err, tt.wantErr)
			}
		})
	}
}

func TestLedgerValidationIntegration(t *testing.T) {
	t.Parallel()

	l := NewLedger()

	t.Run("SetBudget с невалидным лимитом возвращает ошибку и не сохраняет бюджет", func(t *testing.T) {
		err := l.SetBudget(Budget{Category: "игры", Limit: -500})
		if !errors.Is(err, ErrInvalidLimit) {
			t.Fatalf("ожидалась ошибка ErrInvalidLimit, получено: %v", err)
		}
		if _, exists := l.GetBudget("игры"); exists {
			t.Errorf("невалидный бюджет не должен быть сохранен")
		}
	})

	t.Run("SetBudget с пустой категорией возвращает ErrEmptyCategory", func(t *testing.T) {
		if err := l.SetBudget(Budget{Category: "   ", Limit: 1000}); !errors.Is(err, ErrEmptyCategory) {
			t.Fatalf("ожидалась ошибка ErrEmptyCategory, получено: %v", err)
		}
	})

	t.Run("AddTransaction с невалидной датой отклоняется и не сохраняется", func(t *testing.T) {
		err := l.AddTransaction(Transaction{
			Amount:   100,
			Category: "еда",
			Date:     time.Date(1800, 1, 1, 0, 0, 0, 0, time.UTC),
		})
		if !errors.Is(err, ErrInvalidDate) {
			t.Fatalf("ожидалась ошибка ErrInvalidDate, получено: %v", err)
		}
		if items, _ := l.ListTransactions(); len(items) != 0 {
			t.Errorf("отклоненная транзакция не должна быть добавлена")
		}
	})

	t.Run("LoadBudgets отклоняет поток с невалидным бюджетом", func(t *testing.T) {
		badJSON := `[{"category": "валидная", "limit": 1000}, {"category": "", "limit": 2000}]`
		err := l.LoadBudgets(strings.NewReader(badJSON))
		if err == nil {
			t.Fatalf("ожидалась ошибка при валидации бюджетов в LoadBudgets, получен nil")
		}
		if !errors.Is(err, ErrEmptyCategory) {
			t.Errorf("ожидалось оборачивание ErrEmptyCategory, получено: %v", err)
		}
	})
}

func TestAddTransactionAndGet(t *testing.T) {
	t.Parallel()

	l := NewLedger()

	saved, err := l.AddTransactionAndGet(Transaction{Amount: 100, Category: "еда"})
	if err != nil {
		t.Fatalf("ожидался nil, получена ошибка: %v", err)
	}
	if saved.ID != 1 {
		t.Errorf("ожидался ID=1, получен %d", saved.ID)
	}
	if saved.Date.IsZero() {
		t.Error("дата должна быть назначена автоматически")
	}

	t.Run("превышение лимита не сохраняет транзакцию", func(t *testing.T) {
		if err := l.SetBudget(Budget{Category: "еда", Limit: 100}); err != nil {
			t.Fatalf("SetBudget() error = %v", err)
		}

		if _, err := l.AddTransactionAndGet(Transaction{Amount: 1, Category: "еда"}); !errors.Is(err, ErrBudgetExceeded) {
			t.Fatalf("ожидалась ошибка ErrBudgetExceeded, получено: %v", err)
		}
		if items, _ := l.ListTransactions(); len(items) != 1 {
			t.Errorf("ожидалась 1 транзакция, получено %d", len(items))
		}
	})
}

func TestListBudgets(t *testing.T) {
	t.Parallel()

	l := NewLedger()

	if got, err := l.ListBudgets(); err != nil || len(got) != 0 {
		t.Fatalf("ожидался пустой список бюджетов, получено %d (err=%v)", len(got), err)
	}

	for _, b := range []Budget{
		{Category: "транспорт", Limit: 2500},
		{Category: "еда", Limit: 5000},
		{Category: "развлечения", Limit: 3000},
	} {
		if err := l.SetBudget(b); err != nil {
			t.Fatalf("SetBudget(%q) error = %v", b.Category, err)
		}
	}

	got, err := l.ListBudgets()
	if err != nil {
		t.Fatalf("ListBudgets() error = %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("ожидалось 3 бюджета, получено %d", len(got))
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Category > got[i].Category {
			t.Errorf("список не отсортирован: %q > %q", got[i-1].Category, got[i].Category)
		}
	}

	got[0].Limit = 1
	if stored, _ := l.GetBudget(got[0].Category); stored.Limit == 1 {
		t.Error("ListBudgets должен возвращать копию данных хранилища")
	}
}

func TestListBudgetsPackageLevel(t *testing.T) {
	resetStorage(t)
	t.Cleanup(func() { _ = Reset() })

	if err := SetBudget(Budget{Category: "еда", Limit: 1000}); err != nil {
		t.Fatalf("SetBudget() error = %v", err)
	}

	got, err := ListBudgets()
	if err != nil {
		t.Fatalf("ListBudgets() error = %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("ожидался 1 бюджет, получено %d", len(got))
	}
	if got[0].Category != "еда" || got[0].Limit != 1000 {
		t.Errorf("неожиданный бюджет: %+v", got[0])
	}
}

// TestGetReportSummaryMemory проверяет отчёт на in-memory хранилище (без БД и Redis).
func TestGetReportSummaryMemory(t *testing.T) {
	t.Parallel()

	l := NewLedger()
	ctx := context.Background()

	mustAdd := func(tx Transaction) {
		t.Helper()
		if err := l.AddTransaction(tx); err != nil {
			t.Fatalf("AddTransaction() error = %v", err)
		}
	}

	mustAdd(Transaction{Amount: 100, Category: "еда", Date: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)})
	mustAdd(Transaction{Amount: 250, Category: "Еда", Date: time.Date(2026, 5, 2, 0, 0, 0, 0, time.UTC)})
	mustAdd(Transaction{Amount: 300, Category: "транспорт", Date: time.Date(2026, 5, 2, 0, 0, 0, 0, time.UTC)})
	mustAdd(Transaction{Amount: 999, Category: "еда", Date: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})

	summary, err := l.GetReportSummary(ctx,
		time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 5, 31, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReportSummary() error = %v", err)
	}

	if summary.From != "2026-05-01" || summary.To != "2026-05-31" {
		t.Errorf("неверные границы отчёта: %+v", summary)
	}
	if len(summary.ByCategory) != 2 {
		t.Fatalf("ожидалось 2 категории, получено %d: %+v", len(summary.ByCategory), summary.ByCategory)
	}
	if summary.ByCategory[0].Category != "еда" || summary.ByCategory[0].Total != 350 {
		t.Errorf("неверная агрегация по 'еда': %+v", summary.ByCategory[0])
	}
	if summary.ByCategory[1].Category != "транспорт" || summary.ByCategory[1].Total != 300 {
		t.Errorf("неверная агрегация по 'транспорт': %+v", summary.ByCategory[1])
	}
	if summary.Total != 650 {
		t.Errorf("неверная общая сумма: %v", summary.Total)
	}

	if _, err := l.GetReportSummary(ctx,
		time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)); !errors.Is(err, ErrInvalidDateRange) {
		t.Errorf("ожидалась ErrInvalidDateRange, получено: %v", err)
	}
}

// testDB возвращает пул PostgreSQL, если задан DATABASE_URL и БД доступна,
// иначе пропускает тест. Интеграционные тесты не требуются для базового прогона.
func testDB(t *testing.T) *Ledger {
	t.Helper()

	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL не задан: интеграционный тест PostgreSQL пропущен")
	}

	database, err := openTestDB()
	if err != nil {
		t.Skipf("PostgreSQL недоступен: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	l := NewLedgerWithDB(database)
	if err := l.Reset(); err != nil {
		t.Fatalf("Reset() error = %v", err)
	}
	t.Cleanup(func() { _ = l.Reset() })
	return l
}

// TestPostgresLedger — интеграционный тест хранилища на PostgreSQL.
func TestPostgresLedger(t *testing.T) {
	l := testDB(t)

	if err := l.SetBudget(Budget{Category: "Еда", Limit: 5000}); err != nil {
		t.Fatalf("SetBudget() error = %v", err)
	}

	saved, err := l.AddTransactionAndGet(Transaction{Amount: 1500.5, Category: "еда", Description: "Супермаркет"})
	if err != nil {
		t.Fatalf("AddTransactionAndGet() error = %v", err)
	}
	if saved.ID == 0 {
		t.Error("ожидался назначенный ID из PostgreSQL")
	}

	if _, err := l.AddTransactionAndGet(Transaction{Amount: 4000, Category: "еда"}); !errors.Is(err, ErrBudgetExceeded) {
		t.Errorf("ожидалась ErrBudgetExceeded, получено: %v", err)
	}

	txs, err := l.ListTransactions()
	if err != nil {
		t.Fatalf("ListTransactions() error = %v", err)
	}
	if len(txs) != 1 || txs[0].Amount != 1500.5 {
		t.Errorf("неожиданный список транзакций: %+v", txs)
	}

	budgets, err := l.ListBudgets()
	if err != nil {
		t.Fatalf("ListBudgets() error = %v", err)
	}
	if len(budgets) != 1 || budgets[0].Category != "еда" || budgets[0].Limit != 5000 {
		t.Errorf("неожиданный список бюджетов: %+v", budgets)
	}
}

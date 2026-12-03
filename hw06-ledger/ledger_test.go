package ledger

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// resetStorage очищает глобальное хранилище перед тестом,
// работающим с функциями уровня пакета (defaultLedger).
func resetStorage() {
	Reset()
}

// TestReset проверяет, что Reset() полностью очищает глобальное хранилище:
// удаляются и транзакции, и бюджеты.
func TestReset(t *testing.T) {
	resetStorage()
	t.Cleanup(resetStorage)

	if err := SetBudget(Budget{Category: "еда", Limit: 5000}); err != nil {
		t.Fatalf("SetBudget() error = %v", err)
	}
	if err := AddTransaction(Transaction{Amount: 100, Category: "еда"}); err != nil {
		t.Fatalf("AddTransaction() error = %v", err)
	}

	if got := len(ListTransactions()); got != 1 {
		t.Fatalf("перед сбросом ожидалась 1 транзакция, получено %d", got)
	}
	if got := len(ListBudgets()); got != 1 {
		t.Fatalf("перед сбросом ожидался 1 бюджет, получено %d", got)
	}

	Reset()

	if got := len(ListTransactions()); got != 0 {
		t.Errorf("после Reset() ожидалось 0 транзакций, получено %d", got)
	}
	if got := len(ListBudgets()); got != 0 {
		t.Errorf("после Reset() ожидалось 0 бюджетов, получено %d", got)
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

	l.Reset()

	if got := len(l.ListTransactions()); got != 0 {
		t.Errorf("после Reset() ожидалось 0 транзакций, получено %d", got)
	}
	if got := len(l.ListBudgets()); got != 0 {
		t.Errorf("после Reset() ожидалось 0 бюджетов, получено %d", got)
	}
}

func TestSetBudget(t *testing.T) {
	t.Parallel()

	l := NewLedger()

	// Установка нового бюджета
	l.SetBudget(Budget{
		Category: "Еда",
		Limit:    1000.0,
	})

	b, exists := l.GetBudget("Еда")
	if !exists {
		t.Fatalf("ожидалось наличие бюджета для 'Еда'")
	}
	if b.Limit != 1000.0 {
		t.Errorf("ожидался лимит 1000.0, получено %f", b.Limit)
	}

	// Проверка нечувствительности к регистру и пробелам
	bCase, existsCase := l.GetBudget("  еДа ")
	if !existsCase {
		t.Fatalf("ожидался поиск бюджета без учета регистра")
	}
	if bCase.Limit != 1000.0 {
		t.Errorf("ожидался лимит 1000.0, получено %f", bCase.Limit)
	}

	// Переопределение лимита
	l.SetBudget(Budget{
		Category: "еда",
		Limit:    2500.0,
	})

	bUpdated, existsUpdated := l.GetBudget("еда")
	if !existsUpdated {
		t.Fatalf("ожидалось наличие обновленного бюджета")
	}
	if bUpdated.Limit != 2500.0 {
		t.Errorf("ожидался обновленный лимит 2500.0, получено %f", bUpdated.Limit)
	}

	// Игнорирование пустой категории
	l.SetBudget(Budget{
		Category: "   ",
		Limit:    500.0,
	})
	if len(l.Budgets()) != 1 {
		t.Errorf("бюджет с пустой категорией не должен добавляться, сейчас бюджетов: %d", len(l.Budgets()))
	}
}

func TestAddTransaction(t *testing.T) {
	resetStorage()
	t.Cleanup(resetStorage)

	t.Run("успешное добавление транзакции с автоназначением ID и даты", func(t *testing.T) {
		tx := Transaction{
			Amount:      500.0,
			Category:    "Еда",
			Description: "Обед в кафе",
		}

		err := AddTransaction(tx)
		if err != nil {
			t.Fatalf("ожидался nil, получена ошибка: %v", err)
		}

		items := ListTransactions()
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
		if saved.Category != "Еда" {
			t.Errorf("ожидалась категория 'Еда', получено %s", saved.Category)
		}
		if saved.Date.IsZero() {
			t.Errorf("дата не должна быть нулевой")
		}
	})

	t.Run("автоинкремент ID для последующих транзакций", func(t *testing.T) {
		tx2 := Transaction{
			Amount:      1000.0,
			Category:    "Техника",
			Description: "Мышь",
		}
		err := AddTransaction(tx2)
		if err != nil {
			t.Fatalf("ожидался nil, получена ошибка: %v", err)
		}

		items := ListTransactions()
		if len(items) != 2 {
			t.Fatalf("ожидалось 2 транзакции, получено %d", len(items))
		}
		if items[1].ID != 2 {
			t.Errorf("ожидался ID=2, получен %d", items[1].ID)
		}
	})

	t.Run("ошибка при сумме равной нулю", func(t *testing.T) {
		tx := Transaction{
			Amount:      0,
			Category:    "Тест",
			Description: "Нулевая сумма",
		}

		err := AddTransaction(tx)
		if !errors.Is(err, ErrZeroAmount) {
			t.Fatalf("ожидалась ошибка ErrZeroAmount, получено: %v", err)
		}
	})

	t.Run("ошибка при пустой категории", func(t *testing.T) {
		tx := Transaction{
			Amount:      100,
			Category:    "   ",
			Description: "Без категории",
		}

		err := AddTransaction(tx)
		if !errors.Is(err, ErrEmptyCategory) {
			t.Fatalf("ожидалась ошибка ErrEmptyCategory, получено: %v", err)
		}
	})
}

// TestBudgetExceededBusinessRule проверяет ключевое бизнес-правило:
// суммарные траты по категории не должны превышать установленный лимит.
func TestBudgetExceededBusinessRule(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	if err := SetBudget(Budget{Category: "еда", Limit: 5000}); err != nil {
		t.Fatalf("SetBudget() error = %v", err)
	}

	// 3000 <= 5000 — транзакция в пределах лимита.
	if err := AddTransaction(Transaction{
		Amount:      3000,
		Category:    "еда",
		Description: "Супермаркет",
	}); err != nil {
		t.Fatalf("транзакция в пределах лимита отклонена: %v", err)
	}

	if got := len(ListTransactions()); got != 1 {
		t.Fatalf("ожидалась 1 транзакция, получено %d", got)
	}

	// 3000 + 2500 = 5500 > 5000 — превышение лимита.
	err := AddTransaction(Transaction{
		Amount:      2500,
		Category:    "еда",
		Description: "Банкет",
	})
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("ожидалась ошибка ErrBudgetExceeded, получено: %v", err)
	}

	if got := len(ListTransactions()); got != 1 {
		t.Errorf("отклонённая транзакция не должна сохраняться: ожидалась 1, получено %d", got)
	}
}

func TestAddTransactionWithBudget(t *testing.T) {
	t.Parallel()

	l := NewLedger()
	l.SetBudget(Budget{
		Category: "Кафе",
		Limit:    1000.0,
	})

	// 1. Успешное добавление в пределах лимита
	err := l.AddTransaction(Transaction{
		Amount:      600.0,
		Category:    "Кафе",
		Description: "Обед",
	})
	if err != nil {
		t.Fatalf("ожидался успешный ввод транзакции, получено: %v", err)
	}

	if len(l.ListTransactions()) != 1 {
		t.Fatalf("ожидалась 1 сохраненная транзакция, получено %d", len(l.ListTransactions()))
	}

	// 2. Успешное добавление еще одной транзакции ровно до лимита
	err = l.AddTransaction(Transaction{
		Amount:      400.0,
		Category:    "кафе",
		Description: "Кофе",
	})
	if err != nil {
		t.Fatalf("транзакция ровно на границе лимита должна быть успешной, получено: %v", err)
	}
	if len(l.ListTransactions()) != 2 {
		t.Fatalf("ожидалось 2 сохраненные транзакции, получено %d", len(l.ListTransactions()))
	}

	// 3. Превышение лимита
	err = l.AddTransaction(Transaction{
		Amount:      1.0,
		Category:    "КАФЕ",
		Description: "Печенье",
	})
	if err == nil {
		t.Fatalf("ожидалась ошибка превышения бюджета, получен nil")
	}

	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("ожидалось совпадение с ErrBudgetExceeded через errors.Is, получено: %v", err)
	}

	// Проверяем детальную ошибку
	var detailedErr *BudgetExceededError
	if !errors.As(err, &detailedErr) {
		t.Fatalf("ожидалось приведение к *BudgetExceededError, получено: %v", err)
	}
	if detailedErr.Limit != 1000.0 || detailedErr.Current != 1000.0 || detailedErr.Amount != 1.0 {
		t.Errorf("неверные данные в детальной ошибке: %+v", detailedErr)
	}

	// Проверяем, что отклонённая транзакция НЕ попала в хранилище
	if len(l.ListTransactions()) != 2 {
		t.Fatalf("транзакция не должна была сохраниться, количество: %d", len(l.ListTransactions()))
	}

	// 4. Транзакция без установленного лимита должна успешно проходить
	err = l.AddTransaction(Transaction{
		Amount:      50000.0,
		Category:    "Разное",
		Description: "Большая покупка без лимита",
	})
	if err != nil {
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

		err := l.LoadBudgets(strings.NewReader(validJSON))
		if err != nil {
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
		invalidJSON := `[ {"category": "еда", "limit": ` // битый JSON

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
	resetStorage()
	t.Cleanup(resetStorage)

	// Пустое хранилище
	items := ListTransactions()
	if len(items) != 0 {
		t.Fatalf("ожидался пустой список, получено %d элементов", len(items))
	}

	// Добавим транзакцию
	now := time.Now()
	err := AddTransaction(Transaction{
		ID:          10,
		Amount:      300,
		Category:    "Книги",
		Description: "Книга по Go",
		Date:        now,
	})
	if err != nil {
		t.Fatalf("не удалось добавить: %v", err)
	}

	items = ListTransactions()
	if len(items) != 1 {
		t.Fatalf("ожидался 1 элемент, получено %d", len(items))
	}

	// Проверяем, что возврат является копией (изменение возвращенного слайса не портит хранилище)
	items[0].Amount = 999999
	freshItems := ListTransactions()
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
			name: "валидная транзакция с датой",
			tx: Transaction{
				Amount:   100.50,
				Category: "еда",
				Date:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			},
			wantErr: nil,
		},
		{
			name: "валидная транзакция без даты (нулевое время)",
			tx: Transaction{
				Amount:   50.0,
				Category: "транспорт",
			},
			wantErr: nil,
		},
		{
			name: "ошибка: нулевая сумма",
			tx: Transaction{
				Amount:   0,
				Category: "еда",
			},
			wantErr: ErrInvalidAmount,
		},
		{
			name: "ошибка: отрицательная сумма",
			tx: Transaction{
				Amount:   -15.0,
				Category: "еда",
			},
			wantErr: ErrInvalidAmount,
		},
		{
			name: "ошибка: пустая категория",
			tx: Transaction{
				Amount:   100.0,
				Category: "",
			},
			wantErr: ErrEmptyCategory,
		},
		{
			name: "ошибка: категория только из пробелов",
			tx: Transaction{
				Amount:   100.0,
				Category: "   \t\n",
			},
			wantErr: ErrEmptyCategory,
		},
		{
			name: "ошибка: год раньше 1970",
			tx: Transaction{
				Amount:   100.0,
				Category: "еда",
				Date:     time.Date(1969, 12, 31, 23, 59, 59, 0, time.UTC),
			},
			wantErr: ErrInvalidDate,
		},
		{
			name: "ошибка: год позже 2100",
			tx: Transaction{
				Amount:   100.0,
				Category: "еда",
				Date:     time.Date(2101, 1, 1, 0, 0, 0, 0, time.UTC),
			},
			wantErr: ErrInvalidDate,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.tx.Validate()
			if !errors.Is(err, tt.wantErr) {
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
		{
			name: "валидный бюджет",
			b: Budget{
				Category: "еда",
				Limit:    1000.0,
			},
			wantErr: nil,
		},
		{
			name: "ошибка: пустая категория",
			b: Budget{
				Category: "",
				Limit:    500.0,
			},
			wantErr: ErrEmptyCategory,
		},
		{
			name: "ошибка: категория из пробелов",
			b: Budget{
				Category: "   ",
				Limit:    500.0,
			},
			wantErr: ErrEmptyCategory,
		},
		{
			name: "ошибка: нулевой лимит",
			b: Budget{
				Category: "спорт",
				Limit:    0,
			},
			wantErr: ErrInvalidLimit,
		},
		{
			name: "ошибка: отрицательный лимит",
			b: Budget{
				Category: "спорт",
				Limit:    -100.0,
			},
			wantErr: ErrInvalidLimit,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.b.Validate()
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestCheckValidPolymorphism(t *testing.T) {
	t.Parallel()

	var validables = []struct {
		name    string
		v       Validatable
		wantErr error
	}{
		{
			name: "Transaction валидная",
			v: Transaction{
				Amount:   200.0,
				Category: "книги",
			},
			wantErr: nil,
		},
		{
			name: "Transaction невалидная",
			v: Transaction{
				Amount:   -50.0,
				Category: "книги",
			},
			wantErr: ErrInvalidAmount,
		},
		{
			name: "Budget валидный",
			v: Budget{
				Category: "книги",
				Limit:    1500.0,
			},
			wantErr: nil,
		},
		{
			name: "Budget невалидный",
			v: Budget{
				Category: "книги",
				Limit:    -100.0,
			},
			wantErr: ErrInvalidLimit,
		},
	}

	for _, tt := range validables {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := CheckValid(tt.v)
			if !errors.Is(err, tt.wantErr) {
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
		err := l.SetBudget(Budget{Category: "   ", Limit: 1000})
		if !errors.Is(err, ErrEmptyCategory) {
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
		if len(l.ListTransactions()) != 0 {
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
		if got := len(l.ListTransactions()); got != 1 {
			t.Errorf("ожидалась 1 транзакция, получено %d", got)
		}
	})
}

func TestListBudgets(t *testing.T) {
	t.Parallel()

	l := NewLedger()

	if got := l.ListBudgets(); len(got) != 0 {
		t.Fatalf("ожидался пустой список бюджетов, получено %d", len(got))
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

	got := l.ListBudgets()
	if len(got) != 3 {
		t.Fatalf("ожидалось 3 бюджета, получено %d", len(got))
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Category > got[i].Category {
			t.Errorf("список не отсортирован: %q > %q", got[i-1].Category, got[i].Category)
		}
	}

	// Возвращается копия: изменение результата не затрагивает хранилище.
	got[0].Limit = 1
	if stored, _ := l.GetBudget(got[0].Category); stored.Limit == 1 {
		t.Error("ListBudgets должен возвращать копию данных хранилища")
	}
}

func TestListBudgetsPackageLevel(t *testing.T) {
	resetStorage()
	t.Cleanup(resetStorage)

	if err := SetBudget(Budget{Category: "еда", Limit: 1000}); err != nil {
		t.Fatalf("SetBudget() error = %v", err)
	}

	got := ListBudgets()
	if len(got) != 1 {
		t.Fatalf("ожидался 1 бюджет, получено %d", len(got))
	}
	if got[0].Category != "еда" || got[0].Limit != 1000 {
		t.Errorf("неожиданный бюджет: %+v", got[0])
	}
}

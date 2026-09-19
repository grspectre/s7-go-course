package main

import (
	"errors"
	"testing"
	"time"
)

func resetStorage() {
	initStorage()
}

func TestAddTransaction(t *testing.T) {
	resetStorage()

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

func TestListTransactions(t *testing.T) {
	resetStorage()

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

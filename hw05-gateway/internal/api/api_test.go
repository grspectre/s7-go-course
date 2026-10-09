package api

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	ledger "hw05-ledger"
)

func TestMain(m *testing.M) {
	// Логирование HTTP-запросов в тестах не нужно.
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

// newTestHandler создаёт HTTP-слой с чистым хранилищем Ledger.
func newTestHandler() http.Handler {
	return NewHandler(ledger.NewLedger())
}

// doRequest выполняет запрос к handler'у и возвращает записанный ответ.
func doRequest(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}

	req := httptest.NewRequest(method, target, reader)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// decodeError извлекает текст ошибки из JSON-ответа единого формата.
func decodeError(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()

	var payload errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("не удалось декодировать тело ответа %q: %v", rec.Body.String(), err)
	}
	return payload.Error
}

func TestContentTypeJSONMiddleware(t *testing.T) {
	rec := doRequest(newTestHandler(), http.MethodGet, "/api/transactions", "")

	if got, want := rec.Header().Get("Content-Type"), "application/json; charset=utf-8"; got != want {
		t.Errorf("Content-Type = %q, ожидалось %q", got, want)
	}
}

func TestCreateTransactionSuccess(t *testing.T) {
	rec := doRequest(newTestHandler(), http.MethodPost, "/api/transactions",
		`{"amount":1500.5,"category":"еда","description":"Супермаркет","date":"2026-10-09T12:30:00Z"}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var resp TransactionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("не удалось декодировать ответ: %v", err)
	}

	if resp.ID != 1 {
		t.Errorf("ID = %d, ожидался 1", resp.ID)
	}
	if resp.Amount != 1500.5 {
		t.Errorf("Amount = %v, ожидалось 1500.5", resp.Amount)
	}
	if resp.Category != "еда" || resp.Description != "Супермаркет" {
		t.Errorf("неожиданные поля ответа: %+v", resp)
	}
	if want := time.Date(2026, 10, 9, 12, 30, 0, 0, time.UTC); !resp.Date.Equal(want) {
		t.Errorf("Date = %v, ожидалось %v", resp.Date, want)
	}
}

func TestCreateTransactionWithoutDate(t *testing.T) {
	rec := doRequest(newTestHandler(), http.MethodPost, "/api/transactions",
		`{"amount":350,"category":"транспорт","description":"Автобус"}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var resp TransactionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("не удалось декодировать ответ: %v", err)
	}
	if resp.Date.IsZero() {
		t.Error("дата должна быть проставлена автоматически")
	}
}

func TestCreateTransactionBadRequests(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{
			name:        "нулевая сумма",
			body:        `{"amount":0,"category":"еда","description":"Обед"}`,
			wantMessage: "сумма транзакции должна быть строго больше нуля",
		},
		{
			name:        "отрицательная сумма",
			body:        `{"amount":-100,"category":"еда","description":"Возврат"}`,
			wantMessage: "сумма транзакции должна быть строго больше нуля",
		},
		{
			name:        "пустая категория",
			body:        `{"amount":100,"category":"   ","description":"Без категории"}`,
			wantMessage: "категория не может быть пустой",
		},
		{
			name:        "некорректная дата",
			body:        `{"amount":100,"category":"еда","date":"1800-01-01T00:00:00Z"}`,
			wantMessage: "некорректная дата транзакции",
		},
		{
			name:        "невалидный JSON",
			body:        `{"amount":`,
			wantMessage: "invalid JSON body",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(newTestHandler(), http.MethodPost, "/api/transactions", tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			if got := decodeError(t, rec); !strings.Contains(got, tt.wantMessage) {
				t.Errorf("текст ошибки = %q, ожидалось вхождение %q", got, tt.wantMessage)
			}
		})
	}
}

func TestCreateTransactionBudgetExceeded(t *testing.T) {
	h := newTestHandler()

	budgetRec := doRequest(h, http.MethodPost, "/api/budgets", `{"category":"еда","limit":1000}`)
	if budgetRec.Code != http.StatusCreated {
		t.Fatalf("бюджет не создан: статус = %d (%s)", budgetRec.Code, budgetRec.Body.String())
	}

	firstRec := doRequest(h, http.MethodPost, "/api/transactions", `{"amount":600,"category":"еда","description":"Супермаркет"}`)
	if firstRec.Code != http.StatusCreated {
		t.Fatalf("первая транзакция отклонена: статус = %d (%s)", firstRec.Code, firstRec.Body.String())
	}

	// 600 + 600 = 1200 > лимита 1000 -> 409 Conflict.
	rec := doRequest(h, http.MethodPost, "/api/transactions", `{"amount":600,"category":"еда","description":"Банкет"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusConflict, rec.Body.String())
	}
	if got := decodeError(t, rec); got != "budget exceeded" {
		t.Errorf("текст ошибки = %q, ожидалось %q", got, "budget exceeded")
	}

	// Отклонённая транзакция не должна попасть в хранилище.
	listRec := doRequest(h, http.MethodGet, "/api/transactions", "")
	var list []TransactionResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
		t.Fatalf("не удалось декодировать список: %v", err)
	}
	if len(list) != 1 {
		t.Errorf("в хранилище %d транзакций, ожидалась 1", len(list))
	}
}

func TestListTransactionsEmptyArray(t *testing.T) {
	rec := doRequest(newTestHandler(), http.MethodGet, "/api/transactions", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("статус = %d, ожидался %d", rec.Code, http.StatusOK)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Errorf("тело ответа = %q, ожидалось %q", got, "[]")
	}
}

func TestCreateAndListBudgets(t *testing.T) {
	h := newTestHandler()

	rec := doRequest(h, http.MethodPost, "/api/budgets", `{"category":"еда","limit":5000}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var created BudgetResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("не удалось декодировать ответ: %v", err)
	}
	if created.Category != "еда" || created.Limit != 5000 {
		t.Errorf("неожиданный ответ: %+v", created)
	}

	listRec := doRequest(h, http.MethodGet, "/api/budgets", "")
	if listRec.Code != http.StatusOK {
		t.Fatalf("статус = %d, ожидался %d", listRec.Code, http.StatusOK)
	}

	var list []BudgetResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
		t.Fatalf("не удалось декодировать список: %v", err)
	}
	if len(list) != 1 || list[0].Limit != 5000 {
		t.Errorf("неожиданный список бюджетов: %+v", list)
	}
}

func TestListBudgetsEmptyArray(t *testing.T) {
	rec := doRequest(newTestHandler(), http.MethodGet, "/api/budgets", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("статус = %d, ожидался %d", rec.Code, http.StatusOK)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Errorf("тело ответа = %q, ожидалось %q", got, "[]")
	}
}

func TestCreateBudgetBadRequests(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{
			name:        "пустая категория",
			body:        `{"category":"","limit":100}`,
			wantMessage: "категория не может быть пустой",
		},
		{
			name:        "нулевой лимит",
			body:        `{"category":"еда","limit":0}`,
			wantMessage: "лимит бюджета должен быть строго больше нуля",
		},
		{
			name:        "невалидный JSON",
			body:        `{"category":`,
			wantMessage: "invalid JSON body",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(newTestHandler(), http.MethodPost, "/api/budgets", tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			if got := decodeError(t, rec); !strings.Contains(got, tt.wantMessage) {
				t.Errorf("текст ошибки = %q, ожидалось вхождение %q", got, tt.wantMessage)
			}
		})
	}
}

func TestMethodNotAllowed(t *testing.T) {
	rec := doRequest(newTestHandler(), http.MethodPut, "/api/budgets", `{}`)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("статус = %d, ожидался %d", rec.Code, http.StatusMethodNotAllowed)
	}
	if got, want := rec.Header().Get("Allow"), "GET, POST"; got != want {
		t.Errorf("Allow = %q, ожидалось %q", got, want)
	}
	if got := decodeError(t, rec); got != "method not allowed" {
		t.Errorf("текст ошибки = %q, ожидалось %q", got, "method not allowed")
	}
}

func TestNotFound(t *testing.T) {
	rec := doRequest(newTestHandler(), http.MethodGet, "/api/unknown", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("статус = %d, ожидался %d", rec.Code, http.StatusNotFound)
	}
	if got := decodeError(t, rec); got != "not found" {
		t.Errorf("текст ошибки = %q, ожидалось %q", got, "not found")
	}
}

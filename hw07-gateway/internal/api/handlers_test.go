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

	ledger "hw07-ledger"
)

// testStore — общее хранилище HTTP-тестов (in-memory режим, без PostgreSQL).
// Каждый тест/подтест изолируется вызовом resetState.
var testStore = ledger.NewLedger()

func TestMain(m *testing.M) {
	// Логирование HTTP-запросов в тестах не нужно.
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

// resetState полностью очищает общее состояние ledger.
func resetState(t *testing.T) {
	t.Helper()

	if err := ledger.Reset(); err != nil {
		t.Fatalf("ledger.Reset() error = %v", err)
	}
	if err := testStore.Reset(); err != nil {
		t.Fatalf("store.Reset() error = %v", err)
	}
	t.Cleanup(func() {
		_ = ledger.Reset()
		_ = testStore.Reset()
	})
}

// newTestHandler создаёт HTTP-слой поверх общего тестового хранилища.
func newTestHandler() http.Handler {
	return NewHandler(testStore)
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

// requireContentType проверяет единый Content-Type JSON-ответов.
func requireContentType(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	if got, want := rec.Header().Get("Content-Type"), "application/json; charset=utf-8"; got != want {
		t.Errorf("Content-Type = %q, ожидалось %q", got, want)
	}
}

func TestContentTypeJSONMiddleware(t *testing.T) {
	resetState(t)

	rec := doRequest(newTestHandler(), http.MethodGet, "/api/transactions", "")
	requireContentType(t, rec)
}

// TestBudgets проверяет эндпоинты /api/budgets (POST и GET).
func TestBudgets(t *testing.T) {
	resetState(t)

	h := newTestHandler()

	t.Run("ok", func(t *testing.T) {
		resetState(t)

		rec := doRequest(h, http.MethodPost, "/api/budgets", `{"category":"еда","limit":5000}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusCreated, rec.Body.String())
		}
		requireContentType(t, rec)

		var created BudgetResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatalf("не удалось декодировать ответ: %v", err)
		}
		if created.Category != "еда" || created.Limit != 5000 {
			t.Errorf("неожиданный ответ: %+v", created)
		}

		listRec := doRequest(h, http.MethodGet, "/api/budgets", "")
		if listRec.Code != http.StatusOK {
			t.Fatalf("статус = %d, ожидался %d (%s)", listRec.Code, http.StatusOK, listRec.Body.String())
		}
		requireContentType(t, listRec)

		var list []BudgetResponse
		if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
			t.Fatalf("не удалось декодировать список: %v", err)
		}
		if len(list) != 1 || list[0].Category != "еда" || list[0].Limit != 5000 {
			t.Errorf("неожиданный список бюджетов: %+v", list)
		}
	})

	t.Run("invalid_json", func(t *testing.T) {
		resetState(t)

		rec := doRequest(h, http.MethodPost, "/api/budgets", `{"category":`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusBadRequest, rec.Body.String())
		}
		requireContentType(t, rec)
		if got := decodeError(t, rec); !strings.Contains(got, "invalid JSON body") {
			t.Errorf("текст ошибки = %q, ожидалось вхождение %q", got, "invalid JSON body")
		}
	})

	t.Run("invalid_limit", func(t *testing.T) {
		cases := []string{
			`{"category":"еда","limit":0}`,
			`{"category":"еда","limit":-100}`,
		}
		for _, body := range cases {
			resetState(t)

			rec := doRequest(h, http.MethodPost, "/api/budgets", body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("тело %s: статус = %d, ожидался %d (%s)", body, rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			requireContentType(t, rec)
			if got := decodeError(t, rec); !strings.Contains(got, "лимит бюджета должен быть строго больше нуля") {
				t.Errorf("тело %s: текст ошибки = %q", body, got)
			}
		}
	})

	t.Run("empty_category", func(t *testing.T) {
		cases := []string{
			`{"category":"","limit":100}`,
			`{"category":"   ","limit":100}`,
		}
		for _, body := range cases {
			resetState(t)

			rec := doRequest(h, http.MethodPost, "/api/budgets", body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("тело %s: статус = %d, ожидался %d (%s)", body, rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			requireContentType(t, rec)
			if got := decodeError(t, rec); !strings.Contains(got, "категория не может быть пустой") {
				t.Errorf("тело %s: текст ошибки = %q", body, got)
			}
		}
	})
}

// TestTransactions проверяет эндпоинты /api/transactions (POST и GET).
func TestTransactions(t *testing.T) {
	resetState(t)

	h := newTestHandler()

	createFoodBudget := func(t *testing.T) {
		t.Helper()

		rec := doRequest(h, http.MethodPost, "/api/budgets", `{"category":"еда","limit":5000}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("бюджет не создан: статус = %d (%s)", rec.Code, rec.Body.String())
		}
	}

	t.Run("ok", func(t *testing.T) {
		resetState(t)
		createFoodBudget(t)

		rec := doRequest(h, http.MethodPost, "/api/transactions",
			`{"amount":1500.5,"category":"еда","description":"Супермаркет","date":"2026-05-01"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusCreated, rec.Body.String())
		}
		requireContentType(t, rec)

		var created TransactionResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatalf("не удалось декодировать ответ: %v", err)
		}
		if created.ID != 1 {
			t.Errorf("ID = %d, ожидался 1", created.ID)
		}
		if created.Amount != 1500.5 || created.Category != "еда" || created.Description != "Супермаркет" {
			t.Errorf("неожиданные поля ответа: %+v", created)
		}
		if want := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC); !created.Date.Equal(want) {
			t.Errorf("Date = %v, ожидалось %v", created.Date, want)
		}

		listRec := doRequest(h, http.MethodGet, "/api/transactions", "")
		if listRec.Code != http.StatusOK {
			t.Fatalf("статус = %d, ожидался %d (%s)", listRec.Code, http.StatusOK, listRec.Body.String())
		}
		requireContentType(t, listRec)

		var list []TransactionResponse
		if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
			t.Fatalf("не удалось декодировать список: %v", err)
		}
		if len(list) != 1 {
			t.Fatalf("в списке %d транзакций, ожидалась 1", len(list))
		}
		if list[0].ID != 1 || list[0].Amount != 1500.5 || list[0].Category != "еда" {
			t.Errorf("неожиданная транзакция в списке: %+v", list[0])
		}
	})

	t.Run("ok_without_date", func(t *testing.T) {
		resetState(t)

		rec := doRequest(h, http.MethodPost, "/api/transactions",
			`{"amount":350,"category":"транспорт","description":"Автобус"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusCreated, rec.Body.String())
		}

		var created TransactionResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatalf("не удалось декодировать ответ: %v", err)
		}
		if created.Date.IsZero() {
			t.Error("дата должна быть проставлена автоматически")
		}
	})

	t.Run("exceeded", func(t *testing.T) {
		resetState(t)
		createFoodBudget(t)

		firstRec := doRequest(h, http.MethodPost, "/api/transactions",
			`{"amount":3000,"category":"еда","description":"Супермаркет","date":"2026-05-01"}`)
		if firstRec.Code != http.StatusCreated {
			t.Fatalf("первая транзакция отклонена: статус = %d (%s)", firstRec.Code, firstRec.Body.String())
		}

		rec := doRequest(h, http.MethodPost, "/api/transactions",
			`{"amount":2500,"category":"еда","description":"Банкет","date":"2026-05-02"}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusConflict, rec.Body.String())
		}
		requireContentType(t, rec)
		if got := decodeError(t, rec); got != "budget exceeded" {
			t.Errorf("текст ошибки = %q, ожидалось %q", got, "budget exceeded")
		}

		listRec := doRequest(h, http.MethodGet, "/api/transactions", "")
		var list []TransactionResponse
		if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
			t.Fatalf("не удалось декодировать список: %v", err)
		}
		if len(list) != 1 {
			t.Errorf("в хранилище %d транзакций, ожидалась 1", len(list))
		}
	})

	t.Run("invalid_json", func(t *testing.T) {
		resetState(t)

		rec := doRequest(h, http.MethodPost, "/api/transactions", `{"amount":`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusBadRequest, rec.Body.String())
		}
		requireContentType(t, rec)
		if got := decodeError(t, rec); !strings.Contains(got, "invalid JSON body") {
			t.Errorf("текст ошибки = %q, ожидалось вхождение %q", got, "invalid JSON body")
		}
	})

	t.Run("invalid_fields", func(t *testing.T) {
		cases := []struct {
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
		}
		for _, tt := range cases {
			resetState(t)

			rec := doRequest(h, http.MethodPost, "/api/transactions", tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s: статус = %d, ожидался %d (%s)", tt.name, rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			requireContentType(t, rec)
			if got := decodeError(t, rec); !strings.Contains(got, tt.wantMessage) {
				t.Errorf("%s: текст ошибки = %q, ожидалось вхождение %q", tt.name, got, tt.wantMessage)
			}
		}
	})
}

// TestReportsSummary проверяет GET /api/reports/summary.
func TestReportsSummary(t *testing.T) {
	resetState(t)

	h := newTestHandler()

	t.Run("ok", func(t *testing.T) {
		resetState(t)

		for _, body := range []string{
			`{"amount":100,"category":"еда","description":"Обед","date":"2026-05-01"}`,
			`{"amount":250,"category":"еда","description":"Ужин","date":"2026-05-02"}`,
			`{"amount":300,"category":"транспорт","description":"Такси","date":"2026-05-03"}`,
			`{"amount":900,"category":"еда","description":"Вне интервала","date":"2026-06-01"}`,
		} {
			rec := doRequest(h, http.MethodPost, "/api/transactions", body)
			if rec.Code != http.StatusCreated {
				t.Fatalf("транзакция не создана: статус = %d (%s)", rec.Code, rec.Body.String())
			}
		}

		rec := doRequest(h, http.MethodGet, "/api/reports/summary?from=2026-05-01&to=2026-05-31", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusOK, rec.Body.String())
		}
		requireContentType(t, rec)

		var summary ReportSummaryResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
			t.Fatalf("не удалось декодировать отчёт: %v", err)
		}
		if summary.From != "2026-05-01" || summary.To != "2026-05-31" {
			t.Errorf("неверные границы: %+v", summary)
		}
		if summary.Total != 650 {
			t.Errorf("Total = %v, ожидалось 650", summary.Total)
		}
		if len(summary.ByCategory) != 2 {
			t.Fatalf("категорий = %d, ожидалось 2: %+v", len(summary.ByCategory), summary.ByCategory)
		}
		if summary.ByCategory[0].Category != "еда" || summary.ByCategory[0].Total != 350 {
			t.Errorf("неверная агрегация по 'еда': %+v", summary.ByCategory[0])
		}
		if summary.ByCategory[1].Category != "транспорт" || summary.ByCategory[1].Total != 300 {
			t.Errorf("неверная агрегация по 'транспорт': %+v", summary.ByCategory[1])
		}
	})

	t.Run("empty_range", func(t *testing.T) {
		resetState(t)

		rec := doRequest(h, http.MethodGet, "/api/reports/summary?from=2026-05-01&to=2026-05-31", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("статус = %d, ожидался %d (%s)", rec.Code, http.StatusOK, rec.Body.String())
		}
		requireContentType(t, rec)
		if got := strings.TrimSpace(rec.Body.String()); !strings.Contains(got, `"by_category":[]`) {
			t.Errorf("пустой отчёт должен содержать [], получено: %s", got)
		}
	})

	t.Run("invalid_params", func(t *testing.T) {
		cases := []string{
			"/api/reports/summary",
			"/api/reports/summary?from=2026-05-01",
			"/api/reports/summary?from=01.05.2026&to=2026-05-31",
			"/api/reports/summary?from=2026-05-31&to=2026-05-01",
		}
		for _, target := range cases {
			resetState(t)

			rec := doRequest(h, http.MethodGet, target, "")
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s: статус = %d, ожидался %d (%s)", target, rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			requireContentType(t, rec)
		}
	})
}

// TestListEmptyArrays проверяет, что пустые списки сериализуются как [].
func TestListEmptyArrays(t *testing.T) {
	resetState(t)

	cases := []struct {
		name   string
		target string
	}{
		{name: "transactions", target: "/api/transactions"},
		{name: "budgets", target: "/api/budgets"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			resetState(t)

			rec := doRequest(newTestHandler(), http.MethodGet, tt.target, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("статус = %d, ожидался %d", rec.Code, http.StatusOK)
			}
			requireContentType(t, rec)
			if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
				t.Errorf("тело ответа = %q, ожидалось %q", got, "[]")
			}
		})
	}
}

func TestMethodNotAllowed(t *testing.T) {
	resetState(t)

	rec := doRequest(newTestHandler(), http.MethodPut, "/api/budgets", `{}`)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("статус = %d, ожидался %d", rec.Code, http.StatusMethodNotAllowed)
	}
	requireContentType(t, rec)
	if got, want := rec.Header().Get("Allow"), "GET, POST"; got != want {
		t.Errorf("Allow = %q, ожидалось %q", got, want)
	}
	if got := decodeError(t, rec); got != "method not allowed" {
		t.Errorf("текст ошибки = %q, ожидалось %q", got, "method not allowed")
	}
}

func TestNotFound(t *testing.T) {
	resetState(t)

	rec := doRequest(newTestHandler(), http.MethodGet, "/api/unknown", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("статус = %d, ожидался %d", rec.Code, http.StatusNotFound)
	}
	requireContentType(t, rec)
	if got := decodeError(t, rec); got != "not found" {
		t.Errorf("текст ошибки = %q, ожидалось %q", got, "not found")
	}
}

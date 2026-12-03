package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	ledger "hw07-ledger"
)

// Тексты ошибок единого формата ответа.
const (
	errBudgetExceeded   = "budget exceeded"
	errInternal         = "internal server error"
	errNotFound         = "not found"
	errMethodNotAllowed = "method not allowed"
)

// knownRoutes сопоставляет путь маршрута и список допустимых HTTP-методов
// (используется для корректной выдачи 405 Method Not Allowed в JSON-формате).
var knownRoutes = map[string]string{
	"/api/transactions":    http.MethodGet + ", " + http.MethodPost,
	"/api/budgets":         http.MethodGet + ", " + http.MethodPost,
	"/api/reports/summary": http.MethodGet,
}

// API — HTTP-обработчики сервиса-шлюза поверх хранилища Ledger.
type API struct {
	ledger *ledger.Ledger
}

// New создаёт HTTP-слой поверх переданного хранилища Ledger.
func New(store *ledger.Ledger) *API {
	return &API{ledger: store}
}

// NewHandler создаёт HTTP-слой и сразу возвращает готовый http.Handler
// с зарегистрированными маршрутами и middleware.
func NewHandler(store *ledger.Ledger) http.Handler {
	return New(store).Handler()
}

// Handler регистрирует маршруты /api/... и оборачивает их в middleware.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/transactions", a.createTransaction)
	mux.HandleFunc("GET /api/transactions", a.listTransactions)
	mux.HandleFunc("POST /api/budgets", a.createBudget)
	mux.HandleFunc("GET /api/budgets", a.listBudgets)
	mux.HandleFunc("GET /api/reports/summary", a.reportSummary)

	// Заглушка для остальных маршрутов: единый JSON-формат ошибок (404/405).
	mux.HandleFunc("/", a.notFound)

	return Chain(mux, ContentTypeJSON, Logging)
}

// createTransaction обрабатывает POST /api/transactions.
//
//	201 Created — транзакция добавлена;
//	400 Bad Request — некорректный JSON или ошибка валидации;
//	409 Conflict — превышение лимита бюджета ({"error": "budget exceeded"});
//	500 Internal Server Error — прочие ошибки.
func (a *API) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}

	tx := req.ToDomain()
	if err := tx.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	saved, err := a.ledger.AddTransactionAndGet(tx)
	if err != nil {
		if errors.Is(err, ledger.ErrBudgetExceeded) {
			writeError(w, http.StatusConflict, errBudgetExceeded)
			return
		}
		if errors.Is(err, ledger.ErrInvalidAmount) || errors.Is(err, ledger.ErrEmptyCategory) || errors.Is(err, ledger.ErrInvalidDate) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("createTransaction failed: %v", err)
		writeError(w, http.StatusInternalServerError, errInternal)
		return
	}

	writeJSON(w, http.StatusCreated, NewTransactionResponse(saved))
}

// listTransactions обрабатывает GET /api/transactions.
// Возвращает 200 OK и массив транзакций (пустой список — как []).
func (a *API) listTransactions(w http.ResponseWriter, r *http.Request) {
	transactions, err := a.ledger.ListTransactions()
	if err != nil {
		log.Printf("listTransactions failed: %v", err)
		writeError(w, http.StatusInternalServerError, errInternal)
		return
	}
	writeJSON(w, http.StatusOK, NewTransactionResponses(transactions))
}

// createBudget обрабатывает POST /api/budgets.
//
//	201 Created — бюджет сохранён;
//	400 Bad Request — некорректный JSON или ошибка валидации;
//	500 Internal Server Error — прочие ошибки.
func (a *API) createBudget(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}

	budget := req.ToDomain()
	if err := budget.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := a.ledger.SetBudget(budget); err != nil {
		if errors.Is(err, ledger.ErrInvalidLimit) || errors.Is(err, ledger.ErrEmptyCategory) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("createBudget failed: %v", err)
		writeError(w, http.StatusInternalServerError, errInternal)
		return
	}

	writeJSON(w, http.StatusCreated, NewBudgetResponse(budget))
}

// listBudgets обрабатывает GET /api/budgets.
// Возвращает 200 OK и массив бюджетов (пустой список — как []).
func (a *API) listBudgets(w http.ResponseWriter, r *http.Request) {
	budgets, err := a.ledger.ListBudgets()
	if err != nil {
		log.Printf("listBudgets failed: %v", err)
		writeError(w, http.StatusInternalServerError, errInternal)
		return
	}
	writeJSON(w, http.StatusOK, NewBudgetResponses(budgets))
}

// reportSummary обрабатывает GET /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD.
//
//	200 OK — сводный отчёт по категориям;
//	400 Bad Request — отсутствующие/некорректные параметры from/to или from > to;
//	500 Internal Server Error — ошибка PostgreSQL.
func (a *API) reportSummary(w http.ResponseWriter, r *http.Request) {
	from, to, err := parseDateRange(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	summary, err := a.ledger.GetReportSummary(r.Context(), from, to)
	if err != nil {
		if errors.Is(err, ledger.ErrInvalidDateRange) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("reportSummary failed: %v", err)
		writeError(w, http.StatusInternalServerError, errInternal)
		return
	}

	writeJSON(w, http.StatusOK, NewReportSummaryResponse(summary))
}

// notFound обслуживает неизвестные маршруты: 405 для известного пути
// с неподдерживаемым методом и 404 для всех остальных случаев.
func (a *API) notFound(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	if allowed, ok := knownRoutes[path]; ok {
		w.Header().Set("Allow", allowed)
		writeError(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		return
	}

	writeError(w, http.StatusNotFound, errNotFound)
}

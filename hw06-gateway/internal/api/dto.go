// Package api реализует HTTP-слой сервиса-шлюза (hw06-gateway):
// DTO запросов и ответов, мапперы к доменным моделям пакета ledger,
// middleware и HTTP-обработчики.
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	ledger "hw06-ledger"
)

// TransactionDate — дата транзакции во входящем запросе.
//
// Принимает как полный RFC3339 (например, "2026-10-09T12:30:00Z"),
// так и дату без времени ("2026-05-01"). Пустое значение оставляет дату
// нулевой — тогда бизнес-логика подставляет текущее время.
type TransactionDate struct {
	time.Time
}

// UnmarshalJSON реализует гибкий разбор даты из JSON-строки.
func (d *TransactionDate) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		d.Time = time.Time{}
		return nil
	}

	value := strings.Trim(raw, `"`)
	for _, layout := range []string{time.RFC3339, time.DateOnly} {
		if parsed, err := time.Parse(layout, value); err == nil {
			d.Time = parsed
			return nil
		}
	}
	return fmt.Errorf("некорректная дата транзакции: %q", value)
}

// CreateTransactionRequest — DTO входящего запроса на создание транзакции.
//
// Поле date принимает RFC3339 или дату без времени; если его не передать,
// дата проставляется текущим временем на уровне бизнес-логики.
type CreateTransactionRequest struct {
	Amount      float64         `json:"amount"`
	Category    string          `json:"category"`
	Description string          `json:"description"`
	Date        TransactionDate `json:"date"`
}

// TransactionResponse — DTO транзакции, отдаваемой наружу.
type TransactionResponse struct {
	ID          int       `json:"id"`
	Amount      float64   `json:"amount"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Date        time.Time `json:"date"`
}

// CreateBudgetRequest — DTO входящего запроса на создание (обновление) бюджета.
type CreateBudgetRequest struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
	Period   string  `json:"period,omitempty"`
}

// BudgetResponse — DTO бюджета, отдаваемого наружу.
type BudgetResponse struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
	Period   string  `json:"period,omitempty"`
}

// errorResponse — единый формат ответа об ошибке: {"error": "текст ошибки"}.
type errorResponse struct {
	Error string `json:"error"`
}

// ToDomain конвертирует DTO запроса в доменную модель ledger.Transaction.
func (r CreateTransactionRequest) ToDomain() ledger.Transaction {
	return ledger.Transaction{
		Amount:      r.Amount,
		Category:    r.Category,
		Description: r.Description,
		Date:        r.Date.Time,
	}
}

// NewTransactionResponse конвертирует доменную модель в DTO ответа.
func NewTransactionResponse(tx ledger.Transaction) TransactionResponse {
	return TransactionResponse{
		ID:          tx.ID,
		Amount:      tx.Amount,
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date,
	}
}

// NewTransactionResponses конвертирует список транзакций.
// Возвращается не-nil срез, поэтому пустой список сериализуется как [] (а не null).
func NewTransactionResponses(txs []ledger.Transaction) []TransactionResponse {
	result := make([]TransactionResponse, 0, len(txs))
	for _, tx := range txs {
		result = append(result, NewTransactionResponse(tx))
	}
	return result
}

// ToDomain конвертирует DTO запроса в доменную модель ledger.Budget.
func (r CreateBudgetRequest) ToDomain() ledger.Budget {
	return ledger.Budget{
		Category: r.Category,
		Limit:    r.Limit,
		Period:   r.Period,
	}
}

// NewBudgetResponse конвертирует доменную модель бюджета в DTO ответа.
func NewBudgetResponse(b ledger.Budget) BudgetResponse {
	return BudgetResponse{
		Category: b.Category,
		Limit:    b.Limit,
		Period:   b.Period,
	}
}

// NewBudgetResponses конвертирует список бюджетов,
// возвращая не-nil срез (пустой список сериализуется как []).
func NewBudgetResponses(budgets []ledger.Budget) []BudgetResponse {
	result := make([]BudgetResponse, 0, len(budgets))
	for _, b := range budgets {
		result = append(result, NewBudgetResponse(b))
	}
	return result
}

// writeJSON сериализует v в JSON и отправляет ответ с указанным HTTP-статусом.
// Заголовок Content-Type выставляется middleware ContentTypeJSON.
func writeJSON(w http.ResponseWriter, status int, v any) {
	buf := new(bytes.Buffer)
	if err := json.NewEncoder(buf).Encode(v); err != nil {
		http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// writeError отправляет ошибку единого формата: {"error": "текст ошибки"}.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

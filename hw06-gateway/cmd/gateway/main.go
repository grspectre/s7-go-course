// Command gateway запускает HTTP-шлюз сервиса учёта финансовых транзакций
// (hw06-gateway) поверх библиотеки бизнес-логики hw06-ledger.
package main

import (
	"errors"
	"log"
	"net/http"
	"os"

	"hw06-gateway/internal/api"
	ledger "hw06-ledger"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	// Хранилище бизнес-логики в оперативной памяти.
	store := ledger.NewLedger()

	// HTTP-слой: маршруты /api/... обёрнуты в middleware (Content-Type + логирование).
	handler := api.NewHandler(store)

	log.Printf("Gateway service started on http://localhost%s", addr)
	log.Printf("Endpoints: POST|GET /api/transactions, POST|GET /api/budgets")

	if err := http.ListenAndServe(addr, handler); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("gateway server failed to start: %v", err)
	}
}

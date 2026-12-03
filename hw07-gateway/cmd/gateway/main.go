// Command gateway запускает HTTP-шлюз сервиса учёта финансовых транзакций
// (hw07-gateway) поверх библиотеки бизнес-логики hw07-ledger.
//
// Данные хранятся в PostgreSQL, агрегированные отчёты кэшируются в Redis.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"

	"hw07-gateway/internal/api"
	ledger "hw07-ledger"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	// Подключение к PostgreSQL (обязательно) и Redis (опционально).
	store, err := ledger.New(context.Background())
	if err != nil {
		log.Fatalf("failed to initialize ledger storage: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("failed to close storage: %v", err)
		}
	}()

	// HTTP-слой: маршруты /api/... обёрнуты в middleware (Content-Type + логирование).
	handler := api.NewHandler(store)

	log.Printf("Gateway service started on http://localhost%s", addr)
	log.Printf("Endpoints: POST|GET /api/transactions, POST|GET /api/budgets, GET /api/reports/summary")

	if err := http.ListenAndServe(addr, handler); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("gateway server failed to start: %v", err)
	}
}

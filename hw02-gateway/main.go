package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

// pingHandler обрабатывает GET-запросы на /ping и возвращает "pong".
func pingHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/ping" {
		http.NotFound(w, r)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, "pong")
}

// setupRouter настраивает маршруты HTTP-сервера.
func setupRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", pingHandler)
	return mux
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	handler := setupRouter()

	fmt.Printf("Gateway service started on http://localhost%s\n", addr)
	if err := http.ListenAndServe(addr, handler); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Gateway server failed to start: %v\n", err)
	}
}

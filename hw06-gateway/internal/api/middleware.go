package api

import (
	"log"
	"net/http"
	"time"
)

// Middleware — функция, оборачивающая http.Handler дополнительным поведением.
type Middleware func(http.Handler) http.Handler

// Chain применяет middleware к handler в порядке перечисления:
// Chain(h, A, B) эквивалентен A(B(h)).
func Chain(handler http.Handler, middlewares ...Middleware) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		handler = middlewares[i](handler)
	}
	return handler
}

// ContentTypeJSON проставляет заголовок Content-Type: application/json; charset=utf-8
// для всех ответов сервиса.
func ContentTypeJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		next.ServeHTTP(w, r)
	})
}

// Logging логирует HTTP-метод, URL-путь и длительность обработки запроса.
func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		next.ServeHTTP(w, r)

		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

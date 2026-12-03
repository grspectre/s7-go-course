package ledger

import (
	"context"
	"database/sql"

	"hw07-ledger/internal/db"
)

// openTestDB открывает пул соединений PostgreSQL для интеграционных тестов.
func openTestDB() (*sql.DB, error) {
	return db.Open(context.Background())
}

// Package db отвечает за подключение к PostgreSQL и настройку пула
// соединений для сервиса hw07-ledger.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"time"

	// Регистрирует драйвер "pgx" для database/sql.
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Параметры пула соединений и проверки доступности БД.
const (
	maxOpenConns    = 10
	maxIdleConns    = 5
	connMaxLifetime = 30 * time.Minute
	pingTimeout     = 5 * time.Second
)

// Config — параметры подключения к PostgreSQL.
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
}

// ConfigFromEnv собирает конфигурацию из переменных окружения DB_*.
// Значения по умолчанию: localhost:5432, postgres/postgres, база cashapp.
func ConfigFromEnv() Config {
	return Config{
		Host:     getenv("DB_HOST", "localhost"),
		Port:     getenv("DB_PORT", "5432"),
		User:     getenv("DB_USER", "postgres"),
		Password: getenv("DB_PASS", "postgres"),
		Name:     getenv("DB_NAME", "cashapp"),
		SSLMode:  getenv("DB_SSLMODE", "disable"),
	}
}

// DSN возвращает строку подключения к PostgreSQL.
func (c Config) DSN() string {
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, c.Password),
		Host:   c.Host + ":" + c.Port,
		Path:   "/" + c.Name,
	}
	q := u.Query()
	q.Set("sslmode", c.SSLMode)
	u.RawQuery = q.Encode()
	return u.String()
}

// DSNFromEnv возвращает DATABASE_URL, если она задана, иначе собирает DSN
// из переменных DB_*.
func DSNFromEnv() string {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn
	}
	return ConfigFromEnv().DSN()
}

// Open открывает пул соединений с PostgreSQL, настраивает его и проверяет
// доступность БД через PingContext с таймаутом 5 секунд.
func Open(ctx context.Context) (*sql.DB, error) {
	dsn := DSNFromEnv()

	database, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	database.SetMaxOpenConns(maxOpenConns)
	database.SetMaxIdleConns(maxIdleConns)
	database.SetConnMaxLifetime(connMaxLifetime)

	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()

	if err := database.PingContext(pingCtx); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("failed to ping PostgreSQL: %w", err)
	}

	return database, nil
}

// getenv возвращает значение переменной окружения или значение по умолчанию.
func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

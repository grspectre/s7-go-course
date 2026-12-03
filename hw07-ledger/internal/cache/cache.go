// Package cache реализует тонкую обёртку над Redis для кэширования
// списка бюджетов и агрегированных отчётов (Тема 7: Базы данных).
//
// Клиент создаётся из переменных окружения REDIS_ADDR, REDIS_DB и
// REDIS_PASSWORD. Если Redis недоступен, приложение продолжает работать
// без кэша: все операции Cache становятся no-op.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Параметры подключения по умолчанию.
const (
	defaultAddr = "localhost:6379"
	pingTimeout = 5 * time.Second
)

// Cache оборачивает клиент Redis. nil-значение *Cache безопасно:
// все методы проверяют получателя и работают как no-op.
type Cache struct {
	rdb *redis.Client
}

// Config — конфигурация подключения к Redis.
type Config struct {
	Addr     string
	DB       int
	Password string
}

// ConfigFromEnv читает конфигурацию Redis из переменных окружения.
func ConfigFromEnv() Config {
	cfg := Config{
		Addr:     getenv("REDIS_ADDR", defaultAddr),
		Password: os.Getenv("REDIS_PASSWORD"),
	}
	if raw := os.Getenv("REDIS_DB"); raw != "" {
		if db, err := strconv.Atoi(raw); err == nil {
			cfg.DB = db
		} else {
			log.Printf("invalid REDIS_DB %q, using 0: %v", raw, err)
		}
	}
	return cfg
}

// New создаёт клиент Redis и проверяет соединение через Ping.
// При недоступном Redis возвращается ошибка, а вызывающая сторона может
// продолжить работу без кэша.
func New(ctx context.Context, cfg Config) (*Cache, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()

	if err := rdb.Ping(pingCtx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("redis ping failed (%s): %w", cfg.Addr, err)
	}

	log.Printf("Connected to Redis at %s (db=%d)", cfg.Addr, cfg.DB)
	return &Cache{rdb: rdb}, nil
}

// NewFromEnv читает конфигурацию из окружения и создаёт клиент Redis.
func NewFromEnv(ctx context.Context) (*Cache, error) {
	return New(ctx, ConfigFromEnv())
}

// Close закрывает соединение с Redis.
func (c *Cache) Close() error {
	if c == nil || c.rdb == nil {
		return nil
	}
	return c.rdb.Close()
}

// Client возвращает нижележащий клиент Redis (может быть nil).
func (c *Cache) Client() *redis.Client {
	if c == nil {
		return nil
	}
	return c.rdb
}

// GetJSON читает ключ и десериализует JSON-значение.
// Возвращает true только при успешном попадании в кэш.
func (c *Cache) GetJSON(ctx context.Context, key string, dst any) bool {
	if c == nil || c.rdb == nil {
		return false
	}

	raw, err := c.rdb.Get(ctx, key).Bytes()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Printf("cache get %s failed: %v", key, err)
		}
		return false
	}

	if err := json.Unmarshal(raw, dst); err != nil {
		log.Printf("cache decode %s failed: %v", key, err)
		_ = c.rdb.Del(ctx, key).Err()
		return false
	}
	return true
}

// SetJSON сериализует значение в JSON и сохраняет его с TTL.
func (c *Cache) SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return nil
	}

	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("cache marshal %s: %w", key, err)
	}
	if err := c.rdb.Set(ctx, key, raw, ttl).Err(); err != nil {
		return fmt.Errorf("cache set %s: %w", key, err)
	}
	return nil
}

// Del удаляет ключ из кэша.
func (c *Cache) Del(ctx context.Context, keys ...string) error {
	if c == nil || c.rdb == nil {
		return nil
	}
	if err := c.rdb.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("cache del: %w", err)
	}
	return nil
}

// DeletePrefix удаляет все ключи с указанным префиксом (через SCAN + DEL).
func (c *Cache) DeletePrefix(ctx context.Context, prefix string) error {
	if c == nil || c.rdb == nil {
		return nil
	}

	var cursor uint64
	for {
		keys, next, err := c.rdb.Scan(ctx, cursor, prefix+"*", 100).Result()
		if err != nil {
			return fmt.Errorf("cache scan %s*: %w", prefix, err)
		}
		if len(keys) > 0 {
			if err := c.rdb.Del(ctx, keys...).Err(); err != nil {
				return fmt.Errorf("cache del prefix %s*: %w", prefix, err)
			}
		}
		cursor = next
		if cursor == 0 {
			return nil
		}
	}
}

// Ping проверяет доступность Redis.
func (c *Cache) Ping(ctx context.Context) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis cache is not initialized")
	}
	return c.rdb.Ping(ctx).Err()
}

// getenv возвращает значение переменной окружения или значение по умолчанию.
func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

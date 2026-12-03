# AGENTS.md

Course homework repo (`s7-go-course`). Each `hwNN-*` directory is a self-contained Go module showing one homework step; they are snapshots, not one evolving app. Do not refactor earlier `hwNN` dirs while working on a later one.

## Toolchain
- Go 1.27.0 (declared in `go.work` and every `go.mod`).
- Root `go.work` lists all 9 modules; it is **gitignored** (`.gitignore`) but present locally. Recreate it if missing for workspace-wide commands.
- `hw05-gateway`/`hw06-gateway` resolve their ledger module through their own `replace` directive, so they build even with `GOWORK=off`; the two are independent mechanisms.

## Commands (root-command gotcha)
`go build ./...` / `go test ./...` from the repo root **fails** with `directory prefix . does not contain modules listed in go.work`. Use explicit module patterns or `cd` into the module.

```bash
# All tests (full set; root README omits hw03/hw04):
go test ./hw01/... ./hw02-gateway/... ./hw02-ledger/... ./hw03-ledger/... ./hw04-ledger/... ./hw05-ledger/... ./hw05-gateway/... ./hw06-ledger/... ./hw06-gateway/...

# One test:
go test ./hw05-ledger -run TestAddTransaction -v
go test ./hw06-gateway/internal/api -run TestTransactions -v

# Per-module verification order (from the module dir):
cd hw06-ledger && go build ./... && go vet ./... && go test ./...
```

## Layout / entrypoints
- `hw01`–`hw04-ledger`: single-file `package main` demos (`go run ./hwNN`).
- `hw05-ledger`: reusable library, package `ledger` (`ledger.go`), plus demo `cmd/ledger/main.go`. `hw05-gateway` imports it as `ledger "hw05-ledger"` via `replace hw05-ledger => ../hw05-ledger` in `hw05-gateway/go.mod`.
- `hw05-gateway`: entrypoint `cmd/gateway/main.go`; HTTP layer in `internal/api` (`api.go` handlers, `dto.go` mappings, `middleware.go` `Chain`/`ContentTypeJSON`/`Logging`).
- `hw06-ledger`: copy of `hw05-ledger` for HW6, adds exported `Reset()`/`(*Ledger).Reset()` for test isolation.
- `hw06-gateway`: copy of `hw05-gateway` for HW6 (imports `hw06-ledger`); integration tests in `internal/api/handlers_test.go`; `dto.go` accepts both RFC3339 and `YYYY-MM-DD` dates.
- `hw07-ledger`: copy of `hw06-ledger` for HW7, PostgreSQL-backed storage (pgx via `database/sql`), `internal/db` (pool), `internal/cache` (Redis), Goose migrations in `migrations/`, `docker-compose.yml`. Keeps in-memory fallback when `*sql.DB` is nil (unit tests need no Docker). Read APIs return `([]T, error)`; `Reset()` returns `error`. Adds `GetReportSummary` with Redis caching.
- `hw07-gateway`: copy of `hw06-gateway` for HW7 (imports `hw07-ledger`); adds `GET /api/reports/summary`; `main` calls `ledger.New(ctx)` to open PostgreSQL (required) + Redis (optional) and `defer store.Close()`.
- Tests live beside code (`*_test.go`); HTTP tests use `httptest` with no external services.

## Runtime
- All gateways default to port `8080`, overridable with `PORT`; do not run two gateways simultaneously.
- `hw02-gateway`: `GET /ping` -> `pong`. `hw05-gateway`/`hw06-gateway`: REST `POST|GET /api/transactions`, `POST|GET /api/budgets`, JSON errors `{"error": "..."}`.
- `hw05-ledger/cmd/ledger`/`hw06-ledger/cmd/ledger` search several `budgets.json` paths (`budgets.json`, `../../budgets.json`, `hwNN-ledger/budgets.json`), so they run from either the module or repo root.

## Domain conventions
- Category keys are normalized with `normalizeCategory` (lowercase + trim); lookups are case-insensitive.
- Package-level funcs (`AddTransaction`, `SetBudget`, `LoadBudgets`, ...) share the global `defaultLedger`; tests reset it via `initStorage()`/`resetStorage()` (hw05) or exported `Reset()` (hw06).
- Budget check happens at insert: `spent + amount > limit` returns a wrapped `*BudgetExceededError`; match with `errors.Is(err, ledger.ErrBudgetExceeded)`.
- `ErrZeroAmount` is an alias of `ErrInvalidAmount` (hw03 back-compat).
- Empty API lists must serialize as `[]`, not `null` (mappers pre-allocate non-nil slices).

## Style gotchas
- Prose, comments, and test names are in Russian; keep new ones consistent. API error strings are also Russian except `budget exceeded`, `not found`, `method not allowed`.
- `hw01` and `hw02-*` sources use CRLF and are reported by `gofmt -l`; running `gofmt -w` on them rewrites the whole file (line endings). `hw03+` are LF (though `hw04-ledger/main_test.go` has stray blank lines that `gofmt -l` also flags). Reformat only files you actually change.

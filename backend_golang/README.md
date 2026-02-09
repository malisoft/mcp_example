# Go Backend (CRUD AI MVP)

Go backend with:
- SQLite + automatic migrations
- `users` CRUD
- OpenAI-compatible chat
- MCP for DB tools

## Structure
- `cmd/server` HTTP API
- `cmd/mcp-db` users MCP server
- `internal/*` modules
- `migrations/` SQL
- `docs/` step-by-step tutorial

## Quick Start
```bash
cd /Users/merlo/Projects/CRUD_AI/backend_golang
export GOCACHE=/tmp/go-build

go run ./cmd/server
```

## Documentation
Read `docs/01_setup.md` through `docs/07_run.md`.

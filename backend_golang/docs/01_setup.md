# Step 1 — Go Backend Setup

## Requirements
- Go installed (1.22+ recommended)
- Embedded SQLite (using `modernc.org/sqlite`, CGO not required)

## Base structure
- `cmd/server` => HTTP API
- `cmd/mcp-db` => MCP for users CRUD
- `internal/*` => internal modules
- `migrations/` => SQL migrations

## Environment variables
If you use MCP tokens (e.g., `GITHUB_TOKEN`), export them:

```bash
export GITHUB_TOKEN="..."
```

# Step 7 — Run

## Go Backend (API)
```bash
cd /Users/merlo/Projects/CRUD_AI/backend_golang
go run ./cmd/server
```

## MCP DB (auto-starts)
The backend starts `cmd/mcp-db` over stdio. To run it standalone:

```bash
go run ./cmd/mcp-db
```

## Go cache note
If `~/Library/Caches` is blocked, use a local cache:

```bash
export GOCACHE=/tmp/go-build
```

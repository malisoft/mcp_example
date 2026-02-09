# CRUD_AI — Tauri + Vue + Bun/Go + MCP + SQLite

Minimal desktop MVP with chat + CRUD on a local SQLite DB, AI tool-calling via MCP, and NDJSON streaming.

## Stack
- Frontend: Tauri v2, Vue 3, TypeScript, Tailwind v4 (`/Users/merlo/Projects/CRUD_AI/frontend`)
- Backend (default): Bun + TypeScript (`/Users/merlo/Projects/CRUD_AI/backend`)
- Backend (alt): Go (`/Users/merlo/Projects/CRUD_AI/backend_golang`)
- DB: SQLite with auto-migrations
- AI: OpenAI-compatible / Anthropic / Ollama; local LLMs via OpenAI-compatible endpoints
- MCP: stdio servers (DB + optional GitHub issues)

## Config
- Bun config: `/Users/merlo/Projects/CRUD_AI/backend/config.toml`
- Go config: `/Users/merlo/Projects/CRUD_AI/backend_golang/config.toml`
- Secrets: use `env:VAR` in TOML; export the env vars before running.
- System prompt lives in TOML (`ai.system_prompt`) and is injected server-side.

## MCP tools (DB server)
Tool IDs are prefixed with serverId (`db::...`):
- `db::users.list`
- `db::users.get`
- `db::users.create`
- `db::users.update`
- `db::users.delete`

## Run — Bun backend + frontend (default)
```bash
cd /Users/merlo/Projects/CRUD_AI/backend
bun install
bun run dev   # serves API + starts MCP stdio servers
```
In another shell:
```bash
cd /Users/merlo/Projects/CRUD_AI/frontend
bun install
bun run tauri dev   # desktop app
```
Env:
- `VITE_BACKEND_URL` (frontend) default `http://127.0.0.1:8787`
- `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, etc. as needed
- For GitHub MCP sample: `GITHUB_TOKEN`

## Run — Go backend (alternative)
```bash
cd /Users/merlo/Projects/CRUD_AI/backend_golang
export GOCACHE=/tmp/go-build
go build -o bin/server ./cmd/server
go build -o bin/mcp-db ./cmd/mcp-db
./bin/server
```
Frontend points to the same port (`8787`) unless changed in config.

## Streaming protocol
- Endpoint: `POST /api/chat/stream`
- Format: NDJSON lines with `type` = `token | tool_call | tool_result | db_changed | done | error`
- Cancel: client uses `AbortController`; backend aborts upstream request.

## DB
- Schema: `users (id, name, email, created_at)`
- Migrations auto-run on start. If schema mismatches, delete the SQLite file:
  - Bun: `/Users/merlo/Projects/CRUD_AI/backend/data/app.db`
  - Go: `/Users/merlo/Projects/CRUD_AI/backend_golang/data/app.db`

## Useful endpoints
- `GET /health`
- `GET /api/users`
- `POST /api/users` (name, email)
- `POST /api/chat` (non-stream) / `POST /api/chat/stream` (stream)
- `GET /api/mcp/tools`
- `POST /api/mcp/call` (toolId, arguments)

## Notes
- Frontend auto-scrolls chat, renders Markdown safely (marked + DOMPurify), and reloads users on `db_changed`.
- Tool names are dotted for readability; if you prefer underscores, adjust in `backend/src/mcp-db-server.ts` and `backend_golang/cmd/mcp-db/main.go` and rebuild.

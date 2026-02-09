# CRUD AI MVP (Tauri v2 + Vue + Bun)

Desktop MVP with:
- Tauri v2 frontend (Vue + TypeScript + Tailwind v4)
- Separate Bun backend (TypeScript)
- SQLite with automatic migrations
- Chat with configurable AI provider
- MCP ready via TypeScript SDK

## Requirements
- Bun >= 1.2
- Rust + Tauri v2 toolchain

## Structure
- `src/` frontend
- `src-tauri/` Tauri shell
- `backend/` local API (SQLite, MCP, AI)

## Configuration (TOML)
Edit `backend/config.toml`:
- `server.port`: backend port
- `db.path`: sqlite path
- `ai.provider`: `openai`, `anthropic`, `ollama`, `openai_compat`
- `ai.providers.*`: per-provider credentials
- `mcp.servers`: list of MCP servers (stdio or streamable_http)

If you need secrets, use `env:VAR` and export the env var.

## Run in Development
1) Backend (Bun)
```bash
cd backend
bun install
bun run dev
```

2) Frontend (Tauri)
```bash
cd ..
bun install
bun run tauri dev
```

Frontend uses `VITE_BACKEND_URL` (default `http://127.0.0.1:8787`).

## MCP
Backend uses `@modelcontextprotocol/sdk` and supports:
- `stdio` (spawns a local MCP process)
- `streamable_http` (remote MCP server)

Useful endpoints:
- `GET /api/mcp/tools`
- `POST /api/mcp/call`

## MVP Notes
- Enable MCP with `mcp.enabled = true` and configure `mcp.servers`.
- MCP tool calling is active for OpenAI-compatible providers.
- Anthropic and Ollama work for basic chat.

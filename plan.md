# Implementation Plan

## Summary
Build a desktop app with Tauri (web frontend + Rust backend) that uses SQLite for CRUD over the `users` table, automatically creates the database and runs migrations on startup, and integrates an AI provider (local or remote) with flexible configuration. The AI must be able to use MCP and the app must include a chat UI.

## Proposed Technical Decisions
- Desktop: Tauri v2 (Rust backend + web UI)
- Frontend: Vite + React (or Svelte/Vue if you prefer)
- DB: Local SQLite
- Migrations: `sqlx` with migrations in `migrations/`
- CRUD: Tauri commands calling a Rust data-access module
- AI:
  - Remote provider: OpenAI/Anthropic/etc via HTTP
  - Local provider: local server (e.g., LM Studio/ollama) via HTTP
  - Config: `config.toml` or `config.json` in the app data directory
- MCP: MCP client in Rust (or sidecar process) bridged from chat

## High-Level Architecture
1. App boots
2. Initialize data directory
3. Check if `app.db` exists
4. If missing, create DB and run migrations
5. Register Tauri commands for CRUD and chat
6. Chat sends messages to AI provider based on config
7. AI can invoke MCP tools via a local adapter

## Suggested Structure
- `/src` (frontend)
- `/src-tauri` (backend Rust)
- `/src-tauri/migrations` (SQL)
- `/src-tauri/src/db` (data access layer)
- `/src-tauri/src/ai` (AI client + MCP)

## Migrations (Example)
- `001_create_users.sql`
```sql
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  email TEXT UNIQUE NOT NULL,
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
```

## CRUD Flow
- Frontend
  - Create/edit user form
  - Users list
  - Delete button
- Backend (Tauri commands)
  - `create_user`
  - `list_users`
  - `get_user`
  - `update_user`
  - `delete_user`

## Chat + AI + MCP Flow
- Chat UI with local history
- Backend routes messages to the AI provider
- If the AI returns an MCP tool call, backend executes the tool and returns results to the AI
- Final response goes back to the frontend

## Execution Steps
1. Initialize Tauri + Vite/React project
2. Configure SQLite + sqlx
3. Add migrations and auto-run on startup
4. Implement CRUD in Rust
5. Connect frontend to Tauri commands
6. Add AI layer with configuration
7. Integrate MCP in the backend
8. Build chat UI
9. Test and package

## Open Questions
- Preferred frontend framework (React, Svelte, Vue)
- Main AI provider (OpenAI, Anthropic, local ollama/LM Studio)
- Tauri version (v1 vs v2)
- Config format (TOML or JSON)

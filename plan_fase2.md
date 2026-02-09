# Phase 2 Plan — Streaming + Event Bus without WebSockets

## Goals
- Keep token-by-token AI streaming.
- Send tool events and DB change events in real time.
- Avoid WebSockets and avoid EventSource when custom headers are required.
- Support request cancellation to stop token usage.

## Approach
Use **HTTP streaming with fetch** (ReadableStream) and **NDJSON** (JSON per line). This enables:
- Auth via headers.
- A single channel for tokens and events.
- Simple frontend parsing (line-by-line).

## Event Protocol (NDJSON)
Each line is JSON:
- `{"type":"token","data":"text"}`
- `{"type":"tool_call","data":{...}}`
- `{"type":"tool_result","data":{...}}`
- `{"type":"db_changed","data":{"reason":"create|update|delete"}}`
- `{"type":"done"}`
- `{"type":"error","data":"message"}`

## Backend (Go/Bun)
1. Single endpoint `POST /api/chat/stream` that:
   - Starts model streaming.
   - Emits `token` in real time.
   - When a tool call appears, pause streaming, execute MCP, emit `tool_call` + `tool_result`.
   - If the tool modifies the DB, emit `db_changed`.
   - Continue final streaming.
2. Cancellation:
   - If the client closes the connection, cancel the context and abort the model request.
3. Auth:
   - Use normal `Authorization` header or cookies (no EventSource required).

## Frontend
1. Use `fetch` + `ReadableStream` instead of SSE/EventSource.
2. NDJSON parser (buffer and split by line).
3. On events:
   - `token`: append to assistant message.
   - `db_changed`: call `loadUsers()`.
   - `done`: close stream.
4. Cancellation:
   - Use `AbortController` to abort the fetch and stop tokens.

## Cancellation (Tokens)
- “Stop” button that calls `controller.abort()`.
- Backend watches `ctx.Done()` and aborts the model request.

## Provider Research (Public)
Summary of documented behavior:
- OpenAI: API streaming uses **Server‑Sent Events (SSE)** when `stream=true` (Responses). Realtime API uses **WebSocket** (server-to-server) and **WebRTC** (clients).
- Anthropic: message streaming uses **SSE** when `stream=true` (Messages API).

Implication: to avoid WebSockets and keep auth headers, NDJSON over `fetch` streaming aligns with provider HTTP streaming patterns without depending on EventSource.

## Minimal Tests
- Basic streaming without tools.
- Streaming with tool call + `db_changed`.
- Cancellation stops tokens.
- Safe retries if the stream drops.

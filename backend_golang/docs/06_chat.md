# Step 6 — Chat + Tool Calling

Endpoints:
- `POST /api/chat` (respuesta completa)
- `POST /api/chat/stream` (streaming)

Example:

```bash
curl -X POST http://127.0.0.1:8787/api/chat \
  -H "Content-Type: application/json" \
  -d '{"messages":[{"role":"user","content":"list users"}]}'
```

If `ai.use_mcp_tools = true`, the backend attaches MCP tools to the model and executes tool calls automatically.

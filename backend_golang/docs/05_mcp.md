# Step 5 — MCP (Model Context Protocol)

This backend exposes users tools via a local MCP (`cmd/mcp-db`).

Available tools:
- `users.list`
- `users.get`
- `users.create`
- `users.update`
- `users.delete`

The main backend connects to MCP via `stdio`:

```toml
[[mcp.servers]]
id = "db"
transport = "stdio"
command = "go"
args = ["run", "./cmd/mcp-db"]
```

List tools:

```bash
curl http://127.0.0.1:8787/api/mcp/tools
```

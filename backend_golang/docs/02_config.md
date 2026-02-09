# Step 2 — TOML Configuration

Edit `config.toml`:

```toml
[server]
port = 8787
cors_origin = "http://localhost:1420,http://127.0.0.1:1420,tauri://localhost"

[db]
path = "./data/app.db"

[ai]
provider = "openai_compat"
model = "Qwen2.5-Coder-7B-Instruct-Q4_K_M.gguf"
base_url = "http://localhost:8080/v1"
request_timeout_ms = 60000
use_mcp_tools = true

[mcp]
enabled = true

[[mcp.servers]]
id = "db"
transport = "stdio"
command = "go"
args = ["run", "./cmd/mcp-db"]
```

## Secrets
You can use `env:VAR` to read environment variables:

```toml
[mcp.servers.env]
GITHUB_TOKEN = "env:GITHUB_TOKEN"
```

import { Client } from "@modelcontextprotocol/sdk/client";
import { StdioClientTransport, getDefaultEnvironment } from "@modelcontextprotocol/sdk/client/stdio.js";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js";
import { resolveSecret, type AppConfig } from "./config";

export type McpTool = {
  id: string;
  serverId: string;
  name: string;
  description?: string;
  inputSchema?: Record<string, unknown>;
};

type ClientEntry = {
  serverId: string;
  client: Client;
};

export class McpManager {
  private clients: ClientEntry[] = [];

  async connectAll(config: AppConfig) {
    if (!config.mcp.enabled) return;

    for (const server of config.mcp.servers) {
      const client = new Client({ name: "crud-ai-backend", version: "0.1.0" });
      if (server.transport === "stdio") {
        if (!server.command) {
          throw new Error(`MCP stdio server '${server.id}' missing command`);
        }
        const resolvedEnv = server.env
          ? Object.fromEntries(
              Object.entries(server.env)
                .map(([key, value]) => [key, resolveSecret(value) ?? ""])
                .filter(([, value]) => value.length > 0)
            )
          : undefined;
        const transport = new StdioClientTransport({
          command: server.command,
          args: server.args ?? [],
          env: resolvedEnv ? { ...getDefaultEnvironment(), ...resolvedEnv } : undefined,
        });
        await client.connect(transport);
      } else {
        if (!server.url) {
          throw new Error(`MCP HTTP server '${server.id}' missing url`);
        }
        const transport = new StreamableHTTPClientTransport(new URL(server.url));
        await client.connect(transport);
      }
      this.clients.push({ serverId: server.id, client });
    }
  }

  async listTools(): Promise<McpTool[]> {
    const all: McpTool[] = [];
    for (const entry of this.clients) {
      const response = await entry.client.listTools();
      for (const tool of response.tools ?? []) {
        all.push({
          id: `${entry.serverId}::${tool.name}`,
          serverId: entry.serverId,
          name: tool.name,
          description: tool.description,
          inputSchema: tool.inputSchema as Record<string, unknown> | undefined,
        });
      }
    }
    return all;
  }

  async callTool(toolId: string, args: Record<string, unknown>) {
    const [serverId, toolName] = toolId.split("::");
    if (!serverId || !toolName) {
      throw new Error("Invalid toolId. Use format serverId::toolName");
    }
    const entry = this.clients.find((client) => client.serverId === serverId);
    if (!entry) {
      throw new Error(`MCP server not found: ${serverId}`);
    }
    return entry.client.callTool({ name: toolName, arguments: args });
  }
}

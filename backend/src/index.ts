import path from "node:path";
import { initDb, listUsers, getUser, createUser, updateUser, deleteUser } from "./db";
import { loadConfig } from "./config";
import { McpManager } from "./mcp";
import { sendChat, streamChat, type ChatMessage } from "./ai";

const config = loadConfig();
const db = initDb(config.db.path, path.resolve(process.cwd(), "migrations"));
const mcp = new McpManager();

await mcp.connectAll(config);

const server = Bun.serve({
  port: config.server.port,
  async fetch(req) {
    const url = new URL(req.url);
    const originHeader = req.headers.get("origin") ?? "";

    try {
      if (req.method === "OPTIONS") {
        return new Response(null, {
          status: 204,
          headers: corsHeaders(config.server.cors_origin, originHeader),
        });
      }

      if (url.pathname === "/health") {
        return json({ ok: true }, 200, originHeader);
      }

      if (url.pathname === "/api/users" && req.method === "GET") {
        return json(listUsers(db), 200, originHeader);
      }

      if (url.pathname === "/api/users" && req.method === "POST") {
        const body = await readJson(req);
        const user = createUser(db, {
          name: body.name,
          email: body.email,
        });
        return json(user, 201, originHeader);
      }

      if (url.pathname.startsWith("/api/users/") && req.method === "GET") {
        const id = Number(url.pathname.split("/").pop());
        const user = getUser(db, id);
        if (!user) return json({ error: "Not found" }, 404, originHeader);
        return json(user, 200, originHeader);
      }

      if (url.pathname.startsWith("/api/users/") && req.method === "PUT") {
        const id = Number(url.pathname.split("/").pop());
        const body = await readJson(req);
        const user = updateUser(db, id, {
          name: body.name,
          email: body.email,
        });
        if (!user) return json({ error: "Not found" }, 404, originHeader);
        return json(user, 200, originHeader);
      }

      if (url.pathname.startsWith("/api/users/") && req.method === "DELETE") {
        const id = Number(url.pathname.split("/").pop());
        deleteUser(db, id);
        return json({ ok: true }, 200, originHeader);
      }

      if (url.pathname === "/api/chat" && req.method === "POST") {
        const body = await readJson(req);
        const messages = withSystemPrompt(config.ai.system_prompt, body.messages as ChatMessage[]);
        const response = await sendChat(config, messages, mcp);
        return json(response, 200, originHeader);
      }

      if (url.pathname === "/api/chat/stream" && req.method === "POST") {
        const body = await readJson(req);
        const messages = withSystemPrompt(config.ai.system_prompt, body.messages as ChatMessage[]);
        const generator = streamChat(config, messages, mcp, req.signal);
        const encoder = new TextEncoder();
        const stream = new ReadableStream<Uint8Array>({
          async start(controller) {
            try {
              for await (const event of generator) {
                controller.enqueue(encoder.encode(JSON.stringify(event) + "\n"));
              }
              controller.enqueue(encoder.encode(JSON.stringify({ type: "done" }) + "\n"));
            } catch (error) {
              const message = error instanceof Error ? error.message : "Internal error";
              controller.enqueue(encoder.encode(JSON.stringify({ type: "error", data: message }) + "\n"));
            } finally {
              controller.close();
            }
          },
        });

        return new Response(stream, {
          status: 200,
          headers: {
            "Content-Type": "application/x-ndjson; charset=utf-8",
            "Cache-Control": "no-cache",
            ...corsHeaders(config.server.cors_origin, originHeader),
          },
        });
      }

      if (url.pathname === "/api/mcp/tools" && req.method === "GET") {
        const tools = await mcp.listTools();
        return json(tools, 200, originHeader);
      }

      if (url.pathname === "/api/mcp/call" && req.method === "POST") {
        const body = await readJson(req);
        const result = await mcp.callTool(body.toolId, body.arguments ?? {});
        return json(result, 200, originHeader);
      }

      return json({ error: "Route not found" }, 404, originHeader);
    } catch (error) {
      const message = error instanceof Error ? error.message : "Internal error";
      return json({ error: message }, 500, originHeader);
    }
  },
});

function resolveAllowedOrigin(configValue: string, requestOrigin: string) {
  if (configValue === "*") return "*";
  const allowed = configValue
    .split(",")
    .map((item) => item.trim())
    .filter(Boolean);
  if (allowed.length === 0) return configValue;
  if (allowed.includes(requestOrigin)) return requestOrigin;
  return allowed[0] ?? configValue;
}

function corsHeaders(configValue: string, requestOrigin: string) {
  const allowedOrigin = resolveAllowedOrigin(configValue, requestOrigin);
  return {
    "Access-Control-Allow-Origin": allowedOrigin,
    "Access-Control-Allow-Methods": "GET,POST,PUT,DELETE,OPTIONS",
    "Access-Control-Allow-Headers": "Content-Type,Authorization",
  } as Record<string, string>;
}

function json(data: unknown, status = 200, requestOrigin = "") {
  return new Response(JSON.stringify(data), {
    status,
    headers: {
      "Content-Type": "application/json",
      ...corsHeaders(config.server.cors_origin, requestOrigin),
    },
  });
}

function withSystemPrompt(systemPrompt: string | undefined, messages: ChatMessage[]) {
  const cleaned = Array.isArray(messages)
    ? messages.filter((msg) => msg.role !== "system")
    : [];
  if (!systemPrompt) return cleaned;
  return [{ role: "system", content: systemPrompt }, ...cleaned];
}

async function readJson(req: Request) {
  try {
    return await req.json();
  } catch {
    return {};
  }
}

console.log(`Backend ready at http://localhost:${server.port}`);

import path from "node:path";
import { z } from "zod";
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { initDb, listUsers, getUser, createUser, updateUser, deleteUser } from "./db";
import { loadConfig } from "./config";

const config = loadConfig();
const db = initDb(config.db.path, path.resolve(process.cwd(), "migrations"));

const server = new McpServer({
  name: "crud-ai-db",
  version: "0.1.0",
});

server.registerTool(
  "users.list",
  {
    title: "List users",
    description: "List all users in the database",
    inputSchema: {},
  },
  async () => {
    const data = listUsers(db);
    return {
      content: [{ type: "text", text: JSON.stringify(data) }],
      structuredContent: { data },
    };
  }
);

server.registerTool(
  "users.get",
  {
    title: "Get user",
    description: "Get a user by id",
    inputSchema: {
      id: z.number().int().describe("User ID"),
    },
  },
  async ({ id }) => {
    const user = getUser(db, Number(id));
    return {
      content: [{ type: "text", text: JSON.stringify(user) }],
      structuredContent: { user },
    };
  }
);

server.registerTool(
  "users.create",
  {
    title: "Create user",
    description: "Create a user with name and email",
    inputSchema: {
      name: z.string().min(1).describe("User name"),
      email: z.string().email().describe("User email"),
    },
  },
  async ({ name, email }) => {
    const user = createUser(db, { name, email });
    return {
      content: [{ type: "text", text: JSON.stringify(user) }],
      structuredContent: { user },
    };
  }
);

server.registerTool(
  "users.update",
  {
    title: "Update user",
    description: "Update a user's name and email",
    inputSchema: {
      id: z.number().int().describe("User ID"),
      name: z.string().min(1).describe("User name"),
      email: z.string().email().describe("User email"),
    },
  },
  async ({ id, name, email }) => {
    const user = updateUser(db, Number(id), { name, email });
    return {
      content: [{ type: "text", text: JSON.stringify(user) }],
      structuredContent: { user },
    };
  }
);

server.registerTool(
  "users.delete",
  {
    title: "Delete user",
    description: "Delete a user by id",
    inputSchema: {
      id: z.number().int().describe("User ID"),
    },
  },
  async ({ id }) => {
    deleteUser(db, Number(id));
    return {
      content: [{ type: "text", text: JSON.stringify({ ok: true }) }],
      structuredContent: { ok: true },
    };
  }
);

const transport = new StdioServerTransport();
await server.connect(transport);

console.error("MCP DB server ready (stdio)");

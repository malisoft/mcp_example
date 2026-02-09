import fs from "node:fs";
import path from "node:path";
import { z } from "zod";
import toml from "@iarna/toml";

const ProviderSchema = z.object({
  base_url: z.string().url().optional(),
  api_key: z.string().optional(),
  model: z.string().optional(),
});

const ConfigSchema = z.object({
  server: z
    .object({
      port: z.number().int().positive().default(8787),
      cors_origin: z.string().default("http://localhost:1420"),
    })
    .default({}),
  db: z
    .object({
      path: z.string().default("./data/app.db"),
    })
    .default({}),
  ai: z
    .object({
      provider: z.string().default("ollama"),
      model: z.string().default("llama3.1"),
      base_url: z.string().url().optional(),
      api_key: z.string().optional(),
      request_timeout_ms: z.number().int().positive().default(60000),
      use_mcp_tools: z.boolean().default(true),
      system_prompt: z.string().default("You are an assistant called Eliana, that helps to manage users using tools we provided you, try always to use the tools as possible."),
      providers: z
        .object({
          openai: ProviderSchema.optional(),
          anthropic: ProviderSchema.optional(),
          ollama: ProviderSchema.optional(),
          openai_compat: ProviderSchema.optional(),
        })
        .default({}),
    })
    .default({}),
  mcp: z
    .object({
      enabled: z.boolean().default(false),
      servers: z
        .array(
          z.object({
            id: z.string().min(1),
            transport: z.enum(["stdio", "streamable_http"]),
            command: z.string().optional(),
            args: z.array(z.string()).optional(),
            env: z.record(z.string()).optional(),
            url: z.string().url().optional(),
          })
        )
        .default([]),
    })
    .default({}),
});

export type AppConfig = z.infer<typeof ConfigSchema>;

function resolveConfigPath() {
  const envPath = process.env.CRUD_AI_CONFIG;
  if (envPath) {
    return envPath;
  }
  return path.resolve(process.cwd(), "config.toml");
}

export function loadConfig(): AppConfig {
  const configPath = resolveConfigPath();
  if (!fs.existsSync(configPath)) {
    throw new Error(`config.toml not found at ${configPath}`);
  }

  const raw = fs.readFileSync(configPath, "utf-8");
  const parsed = toml.parse(raw) as unknown;
  return ConfigSchema.parse(parsed);
}

export function resolveSecret(value?: string): string | undefined {
  if (!value) return undefined;
  if (value.startsWith("env:")) {
    const key = value.slice("env:".length);
    return process.env[key];
  }
  return value;
}

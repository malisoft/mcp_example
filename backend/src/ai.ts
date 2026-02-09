import type { AppConfig } from "./config";
import { resolveSecret } from "./config";
import type { McpManager, McpTool } from "./mcp";

export type ChatMessage = {
  role: "system" | "user" | "assistant" | "tool";
  content: string;
  name?: string;
  tool_call_id?: string;
  tool_calls?: Array<{
    id: string;
    type: "function";
    function: {
      name: string;
      arguments: string;
    };
  }>;
};

export type ChatResponse = {
  content: string;
  raw?: unknown;
};

export type StreamEvent =
  | { type: "token"; data: string }
  | { type: "tool_call"; data: unknown }
  | { type: "tool_result"; data: unknown }
  | { type: "db_changed"; data: { reason: "create" | "update" | "delete" } }
  | { type: "done" }
  | { type: "error"; data: string };

async function* parseSseStream(stream: ReadableStream<Uint8Array>) {
  const decoder = new TextDecoder();
  let buffer = "";
  const reader = stream.getReader();

  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });

    let idx = buffer.indexOf("\n\n");
    while (idx !== -1) {
      const eventBlock = buffer.slice(0, idx);
      buffer = buffer.slice(idx + 2);
      const lines = eventBlock.split("\n");
      for (const line of lines) {
        if (!line.startsWith("data:")) continue;
        const data = line.slice(5).trim();
        if (!data) continue;
        if (data === "[DONE]") return;
        yield data;
      }
      idx = buffer.indexOf("\n\n");
    }
  }
}

async function* parseNdjsonStream(stream: ReadableStream<Uint8Array>) {
  const decoder = new TextDecoder();
  let buffer = "";
  const reader = stream.getReader();

  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });

    let idx = buffer.indexOf("\n");
    while (idx !== -1) {
      const line = buffer.slice(0, idx).trim();
      buffer = buffer.slice(idx + 1);
      if (line) {
        yield line;
      }
      idx = buffer.indexOf("\n");
    }
  }
}

async function* streamOpenAICompatibleChat(
  config: AppConfig,
  messages: ChatMessage[],
  mcp?: McpManager,
  signal?: AbortSignal
): AsyncGenerator<StreamEvent> {
  const providerName = config.ai.provider;
  const providerConfig =
    providerName === "openai"
      ? config.ai.providers.openai
      : providerName === "openai_compat"
      ? config.ai.providers.openai_compat
      : config.ai.providers.openai;

  const baseUrl = providerConfig?.base_url ?? config.ai.base_url ?? "https://api.openai.com/v1";
  const apiKey = resolveSecret(providerConfig?.api_key ?? config.ai.api_key);
  const model = providerConfig?.model ?? config.ai.model;

  if (!apiKey && baseUrl.includes("api.openai.com")) {
    throw new Error("Missing OPENAI_API_KEY in configuration");
  }

  const tools = mcp && config.ai.use_mcp_tools ? await mcp.listTools() : [];
  const toolCallMap = new Map<
    number,
    { id?: string; name?: string; arguments: string }
  >();

  const response = await fetch(`${baseUrl}/chat/completions`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      ...(apiKey ? { Authorization: `Bearer ${apiKey}` } : {}),
    },
    body: JSON.stringify({
      model,
      messages,
      ...(tools.length > 0 ? { tools: toOpenAITools(tools) } : {}),
      stream: true,
    }),
    signal,
  });

  if (!response.ok) {
    throw new Error(`OpenAI-compatible error: ${response.status} ${await response.text()}`);
  }

  if (!response.body) {
    throw new Error("Missing stream body");
  }

  for await (const data of parseSseStream(response.body)) {
    let parsed: any;
    try {
      parsed = JSON.parse(data);
    } catch {
      continue;
    }
    const choice = parsed?.choices?.[0];
    const delta = choice?.delta;
    if (delta?.content) {
      yield { type: "token", data: delta.content as string };
    }
    if (Array.isArray(delta?.tool_calls)) {
      for (const call of delta.tool_calls) {
        const index = typeof call.index === "number" ? call.index : 0;
        const entry = toolCallMap.get(index) ?? { arguments: "" };
        if (call.id) entry.id = call.id;
        if (call.function?.name) entry.name = call.function.name;
        if (call.function?.arguments) entry.arguments += call.function.arguments;
        toolCallMap.set(index, entry);
      }
    }
  }

  if (toolCallMap.size > 0 && mcp) {
    const toolCalls = Array.from(toolCallMap.values()).map((call, idx) => ({
      id: call.id ?? `call_${idx}`,
      type: "function" as const,
      function: {
        name: call.name ?? "",
        arguments: call.arguments ?? "",
      },
    }));

    yield { type: "tool_call", data: toolCalls };

    const toolMessages: ChatMessage[] = [];
    for (const call of toolCalls) {
      let args: Record<string, unknown> = {};
      if (call.function.arguments) {
        try {
          args = JSON.parse(call.function.arguments);
        } catch {
          args = {};
        }
      }
      const result = await mcp.callTool(call.function.name, args);
      yield { type: "tool_result", data: { tool: call.function.name, result } };
      const reason = dbChangeReason(call.function.name);
      if (reason) {
        yield { type: "db_changed", data: { reason } };
      }
      toolMessages.push({
        role: "tool",
        content: JSON.stringify(result),
        tool_call_id: call.id,
      });
    }

    const followUp = await fetch(`${baseUrl}/chat/completions`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        ...(apiKey ? { Authorization: `Bearer ${apiKey}` } : {}),
      },
      body: JSON.stringify({
        model,
        messages: [
          ...messages,
          { role: "assistant", content: "", tool_calls: toolCalls },
          ...toolMessages,
        ],
        stream: true,
      }),
      signal,
    });

    if (!followUp.ok) {
      throw new Error(`OpenAI-compatible error (tools): ${followUp.status} ${await followUp.text()}`);
    }

    if (!followUp.body) {
      throw new Error("Missing stream body (tools)");
    }

    for await (const data of parseSseStream(followUp.body)) {
      let parsed: any;
      try {
        parsed = JSON.parse(data);
      } catch {
        continue;
      }
      const delta = parsed?.choices?.[0]?.delta?.content ?? "";
      if (delta) yield { type: "token", data: delta };
    }
  }
}

async function* streamOllamaChat(
  config: AppConfig,
  messages: ChatMessage[],
  signal?: AbortSignal
) {
  const providerConfig = config.ai.providers.ollama;
  const baseUrl = providerConfig?.base_url ?? config.ai.base_url ?? "http://localhost:11434";
  const model = providerConfig?.model ?? config.ai.model;

  const response = await fetch(`${baseUrl}/api/chat`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      model,
      messages,
      stream: true,
    }),
    signal,
  });

  if (!response.ok) {
    throw new Error(`Ollama error: ${response.status} ${await response.text()}`);
  }

  if (!response.body) {
    throw new Error("Missing stream body");
  }

  for await (const line of parseNdjsonStream(response.body)) {
    let parsed: any;
    try {
      parsed = JSON.parse(line);
    } catch {
      continue;
    }
    if (parsed?.message?.content) {
      yield { type: "token", data: parsed.message.content as string };
    }
    if (parsed?.done) {
      break;
    }
  }
}

function toOpenAITools(tools: McpTool[]) {
  return tools.map((tool) => ({
    type: "function",
    function: {
      name: tool.id,
      description: tool.description ?? "",
      parameters: tool.inputSchema ?? { type: "object", properties: {} },
    },
  }));
}

async function openaiCompatibleChat(
  config: AppConfig,
  messages: ChatMessage[],
  mcp?: McpManager
): Promise<ChatResponse> {
  const providerName = config.ai.provider;
  const providerConfig =
    providerName === "openai"
      ? config.ai.providers.openai
      : providerName === "openai_compat"
      ? config.ai.providers.openai_compat
      : config.ai.providers.openai;

  const baseUrl = providerConfig?.base_url ?? config.ai.base_url ?? "https://api.openai.com/v1";
  const apiKey = resolveSecret(providerConfig?.api_key ?? config.ai.api_key);
  const model = providerConfig?.model ?? config.ai.model;

  if (!apiKey && baseUrl.includes("api.openai.com")) {
    throw new Error("Missing OPENAI_API_KEY in configuration");
  }

  const tools = mcp && config.ai.use_mcp_tools ? await mcp.listTools() : [];
  const payload: Record<string, unknown> = {
    model,
    messages,
  };
  if (tools.length > 0) {
    payload.tools = toOpenAITools(tools);
  }

  const response = await fetch(`${baseUrl}/chat/completions`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      ...(apiKey ? { Authorization: `Bearer ${apiKey}` } : {}),
    },
    body: JSON.stringify(payload),
  });

  if (!response.ok) {
    throw new Error(`OpenAI-compatible error: ${response.status} ${await response.text()}`);
  }

  const data = await response.json();
  const message = data.choices?.[0]?.message;
  const toolCalls = message?.tool_calls ?? [];

  if (toolCalls.length > 0 && mcp) {
    const toolResults: ChatMessage[] = [];
    for (const call of toolCalls) {
      const toolName = call.function?.name;
      let args: Record<string, unknown> = {};
      if (call.function?.arguments) {
        try {
          args = JSON.parse(call.function.arguments);
        } catch {
          args = {};
        }
      }
      const result = await mcp.callTool(toolName, args);
      toolResults.push({
        role: "tool",
        content: JSON.stringify(result),
        tool_call_id: call.id,
      });
    }

    const followUp = await fetch(`${baseUrl}/chat/completions`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        ...(apiKey ? { Authorization: `Bearer ${apiKey}` } : {}),
      },
      body: JSON.stringify({
        model,
        messages: [...messages, message, ...toolResults],
      }),
    });

    if (!followUp.ok) {
      throw new Error(`OpenAI-compatible error (tools): ${followUp.status} ${await followUp.text()}`);
    }

    const followData = await followUp.json();
    return {
      content: followData.choices?.[0]?.message?.content ?? "",
      raw: followData,
    };
  }

  return {
    content: message?.content ?? "",
    raw: data,
  };
}

async function anthropicChat(config: AppConfig, messages: ChatMessage[]): Promise<ChatResponse> {
  const providerConfig = config.ai.providers.anthropic;
  const baseUrl = providerConfig?.base_url ?? "https://api.anthropic.com";
  const apiKey = resolveSecret(providerConfig?.api_key ?? config.ai.api_key);
  const model = providerConfig?.model ?? config.ai.model;

  if (!apiKey) {
    throw new Error("Missing ANTHROPIC_API_KEY in configuration");
  }

  const system = messages.find((m) => m.role === "system")?.content;
  const userMessages = messages.filter((m) => m.role !== "system");

  const response = await fetch(`${baseUrl}/v1/messages`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "x-api-key": apiKey,
      "anthropic-version": "2023-06-01",
    },
    body: JSON.stringify({
      model,
      max_tokens: 1024,
      system,
      messages: userMessages.map((m) => ({ role: m.role, content: m.content })),
    }),
  });

  if (!response.ok) {
    throw new Error(`Anthropic error: ${response.status} ${await response.text()}`);
  }

  const data = await response.json();
  const content = data.content?.[0]?.text ?? "";
  return { content, raw: data };
}

async function ollamaChat(config: AppConfig, messages: ChatMessage[]): Promise<ChatResponse> {
  const providerConfig = config.ai.providers.ollama;
  const baseUrl = providerConfig?.base_url ?? config.ai.base_url ?? "http://localhost:11434";
  const model = providerConfig?.model ?? config.ai.model;

  const response = await fetch(`${baseUrl}/api/chat`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      model,
      messages,
      stream: false,
    }),
  });

  if (!response.ok) {
    throw new Error(`Ollama error: ${response.status} ${await response.text()}`);
  }

  const data = await response.json();
  return { content: data.message?.content ?? "", raw: data };
}

export async function sendChat(
  config: AppConfig,
  messages: ChatMessage[],
  mcp?: McpManager
): Promise<ChatResponse> {
  if (config.ai.provider === "anthropic") {
    return anthropicChat(config, messages);
  }
  if (config.ai.provider === "ollama") {
    return ollamaChat(config, messages);
  }
  if (config.ai.provider === "openai" || config.ai.provider === "openai_compat") {
    return openaiCompatibleChat(config, messages, mcp);
  }
  throw new Error(`Unsupported provider: ${config.ai.provider}`);
}

export function streamChat(
  config: AppConfig,
  messages: ChatMessage[],
  mcp?: McpManager,
  signal?: AbortSignal
) {
  if (config.ai.provider === "ollama") {
    return streamOllamaChat(config, messages, signal);
  }
  if (config.ai.provider === "openai" || config.ai.provider === "openai_compat") {
    return streamOpenAICompatibleChat(config, messages, mcp, signal);
  }
  throw new Error(`Streaming not supported for ${config.ai.provider}`);
}

function dbChangeReason(toolName?: string) {
  if (!toolName) return null;
  if (toolName.endsWith("::users.create")) return "create" as const;
  if (toolName.endsWith("::users.update")) return "update" as const;
  if (toolName.endsWith("::users.delete")) return "delete" as const;
  return null;
}

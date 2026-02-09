package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"crud-ai-backend/internal/config"
	"crud-ai-backend/internal/mcp"
)

type ChatMessage struct {
	Role       string      `json:"role"`
	Content    string      `json:"content"`
	Name       string      `json:"name,omitempty"`
	ToolCallID string      `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall  `json:"tool_calls,omitempty"`
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type ChatResponse struct {
	Content string          `json:"content"`
	Raw     json.RawMessage `json:"raw,omitempty"`
}

type StreamEvent struct {
	Type string `json:"type"`
	Data any    `json:"data,omitempty"`
}

type openaiTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string                 `json:"name"`
		Description string                 `json:"description,omitempty"`
		Parameters  map[string]any         `json:"parameters"`
	} `json:"function"`
}

type openaiChatRequest struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
	Tools    []openaiTool  `json:"tools,omitempty"`
	Stream   bool          `json:"stream,omitempty"`
}

type openaiChatResponse struct {
	Choices []struct {
		Message ChatMessage `json:"message"`
	} `json:"choices"`
}

type openaiStreamChunk struct {
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
}

func SendChat(ctx context.Context, cfg config.Config, messages []ChatMessage, mcpManager *mcp.Manager) (ChatResponse, error) {
	if cfg.AI.Provider != "openai" && cfg.AI.Provider != "openai_compat" {
		return ChatResponse{}, fmt.Errorf("unsupported provider: %s", cfg.AI.Provider)
	}
	return openAICompatibleChat(ctx, cfg, messages, mcpManager)
}

func StreamChat(ctx context.Context, cfg config.Config, messages []ChatMessage, mcpManager *mcp.Manager, emit func(StreamEvent) error) error {
	if cfg.AI.Provider != "openai" && cfg.AI.Provider != "openai_compat" {
		return fmt.Errorf("streaming not supported: %s", cfg.AI.Provider)
	}
	return streamOpenAICompatibleChat(ctx, cfg, messages, mcpManager, emit)
}

func openAICompatibleChat(ctx context.Context, cfg config.Config, messages []ChatMessage, mcpManager *mcp.Manager) (ChatResponse, error) {
	provider := cfg.AI.Providers.OpenAICompat
	baseURL := provider.BaseURL
	model := provider.Model
	apiKey := config.ResolveSecret(provider.APIKey)
	if baseURL == "" {
		baseURL = cfg.AI.BaseURL
	}
	if model == "" {
		model = cfg.AI.Model
	}

	reqPayload := openaiChatRequest{Model: model, Messages: messages}
	if mcpManager != nil && cfg.AI.UseMCPTools {
		tools, err := mcpManager.ListTools(ctx)
		if err != nil {
			return ChatResponse{}, err
		}
		reqPayload.Tools = toOpenAITools(tools)
	}

	data, err := doOpenAIRequest(ctx, baseURL, apiKey, reqPayload, cfg.AI.RequestTimeoutMs)
	if err != nil {
		return ChatResponse{}, err
	}

	var resp openaiChatResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return ChatResponse{}, err
	}
	if len(resp.Choices) == 0 {
		return ChatResponse{Content: "", Raw: data}, nil
	}
	message := resp.Choices[0].Message
	if len(message.ToolCalls) == 0 || mcpManager == nil || !cfg.AI.UseMCPTools {
		return ChatResponse{Content: message.Content, Raw: data}, nil
	}

	toolMessages, err := executeToolCalls(ctx, mcpManager, message.ToolCalls)
	if err != nil {
		return ChatResponse{}, err
	}

	followUpReq := openaiChatRequest{
		Model:    model,
		Messages: append(append(messages, message), toolMessages...),
	}
	followData, err := doOpenAIRequest(ctx, baseURL, apiKey, followUpReq, cfg.AI.RequestTimeoutMs)
	if err != nil {
		return ChatResponse{}, err
	}
	if err := json.Unmarshal(followData, &resp); err != nil {
		return ChatResponse{}, err
	}
	if len(resp.Choices) == 0 {
		return ChatResponse{Content: "", Raw: followData}, nil
	}
	return ChatResponse{Content: resp.Choices[0].Message.Content, Raw: followData}, nil
}

func streamOpenAICompatibleChat(ctx context.Context, cfg config.Config, messages []ChatMessage, mcpManager *mcp.Manager, emit func(StreamEvent) error) error {
	provider := cfg.AI.Providers.OpenAICompat
	baseURL := provider.BaseURL
	model := provider.Model
	apiKey := config.ResolveSecret(provider.APIKey)
	if baseURL == "" {
		baseURL = cfg.AI.BaseURL
	}
	if model == "" {
		model = cfg.AI.Model
	}

	var tools []openaiTool
	if mcpManager != nil && cfg.AI.UseMCPTools {
		list, err := mcpManager.ListTools(ctx)
		if err != nil {
			return err
		}
		tools = toOpenAITools(list)
	}

	reqPayload := openaiChatRequest{Model: model, Messages: messages, Stream: true}
	if len(tools) > 0 {
		reqPayload.Tools = tools
	}

	toolCalls, err := streamOpenAIRequest(ctx, baseURL, apiKey, reqPayload, func(token string) error {
		return emit(StreamEvent{Type: "token", Data: token})
	})
	if err != nil {
		return err
	}

	if len(toolCalls) == 0 || mcpManager == nil || !cfg.AI.UseMCPTools {
		return nil
	}

	if err := emit(StreamEvent{Type: "tool_call", Data: toolCalls}); err != nil {
		return err
	}

	var toolMessages []ChatMessage
	for _, call := range toolCalls {
		args := map[string]any{}
		if call.Function.Arguments != "" {
			if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err != nil {
				args = map[string]any{}
			}
		}
		result, err := mcpManager.CallTool(ctx, call.Function.Name, args)
		if err != nil {
			return err
		}
		if err := emit(StreamEvent{Type: "tool_result", Data: map[string]any{
			"tool":   call.Function.Name,
			"result": result,
		}}); err != nil {
			return err
		}
		if reason := dbChangeReason(call.Function.Name); reason != "" {
			if err := emit(StreamEvent{Type: "db_changed", Data: map[string]any{"reason": reason}}); err != nil {
				return err
			}
		}
		payload, _ := json.Marshal(result)
		toolMessages = append(toolMessages, ChatMessage{
			Role:       "tool",
			Content:    string(payload),
			ToolCallID: call.ID,
		})
	}

	followUpReq := openaiChatRequest{
		Model: model,
		Messages: append(
			append(messages, ChatMessage{Role: "assistant", Content: "", ToolCalls: toolCalls}),
			toolMessages...,),
		Stream: true,
	}
	_, err = streamOpenAIRequest(ctx, baseURL, apiKey, followUpReq, func(token string) error {
		return emit(StreamEvent{Type: "token", Data: token})
	})
	return err
}

func streamOpenAIRequest(ctx context.Context, baseURL, apiKey string, payload openaiChatRequest, write func(string) error) ([]ToolCall, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		data, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("openai error: %s", strings.TrimSpace(string(data)))
	}

	toolCallMap := map[int]*ToolCall{}
	reader := bufio.NewReader(resp.Body)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk openaiStreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		delta := chunk.Choices[0].Delta
		if delta.Content != "" {
			if err := write(delta.Content); err != nil {
				return nil, err
			}
		}
		if len(delta.ToolCalls) > 0 {
			for _, tc := range delta.ToolCalls {
				entry, ok := toolCallMap[tc.Index]
				if !ok {
					entry = &ToolCall{Type: tc.Type, Function: ToolFunction{}}
					toolCallMap[tc.Index] = entry
				}
				if tc.ID != "" {
					entry.ID = tc.ID
				}
				if tc.Function.Name != "" {
					entry.Function.Name = tc.Function.Name
				}
				if tc.Function.Arguments != "" {
					entry.Function.Arguments += tc.Function.Arguments
				}
			}
		}
	}

	var toolCalls []ToolCall
	if len(toolCallMap) > 0 {
		indexes := make([]int, 0, len(toolCallMap))
		for idx := range toolCallMap {
			indexes = append(indexes, idx)
		}
		sort.Ints(indexes)
		for _, idx := range indexes {
			toolCalls = append(toolCalls, *toolCallMap[idx])
		}
	}

	return toolCalls, nil
}

func doOpenAIRequest(ctx context.Context, baseURL, apiKey string, payload openaiChatRequest, timeoutMs int) (json.RawMessage, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	if timeoutMs <= 0 {
		timeoutMs = 60000
	}
	client := &http.Client{Timeout: time.Duration(timeoutMs) * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		data, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("openai error: %s", strings.TrimSpace(string(data)))
	}
	return io.ReadAll(resp.Body)
}

func toOpenAITools(tools []mcp.Tool) []openaiTool {
	out := make([]openaiTool, 0, len(tools))
	for _, tool := range tools {
		var entry openaiTool
		entry.Type = "function"
		entry.Function.Name = tool.ID
		entry.Function.Description = tool.Description
		entry.Function.Parameters = tool.InputSchema
		if entry.Function.Parameters == nil {
			entry.Function.Parameters = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		out = append(out, entry)
	}
	return out
}

func executeToolCalls(ctx context.Context, mcpManager *mcp.Manager, calls []ToolCall) ([]ChatMessage, error) {
	var messages []ChatMessage
	for _, call := range calls {
		args := map[string]any{}
		if call.Function.Arguments != "" {
			if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err != nil {
				args = map[string]any{}
			}
		}
		result, err := mcpManager.CallTool(ctx, call.Function.Name, args)
		if err != nil {
			return nil, err
		}
		payload, _ := json.Marshal(result)
		messages = append(messages, ChatMessage{
			Role:       "tool",
			Content:    string(payload),
			ToolCallID: call.ID,
		})
	}
	return messages, nil
}

func dbChangeReason(toolName string) string {
	if strings.HasSuffix(toolName, "::users.create") {
		return "create"
	}
	if strings.HasSuffix(toolName, "::users.update") {
		return "update"
	}
	if strings.HasSuffix(toolName, "::users.delete") {
		return "delete"
	}
	return ""
}

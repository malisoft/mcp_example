package mcp

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"crud-ai-backend/internal/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Tool struct {
	ID          string         `json:"id"`
	ServerID    string         `json:"serverId"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"inputSchema,omitempty"`
}

type Manager struct {
	clients map[string]*mcp.Client
	sessions map[string]*mcp.ClientSession
}

func NewManager() *Manager {
	return &Manager{
		clients:  make(map[string]*mcp.Client),
		sessions: make(map[string]*mcp.ClientSession),
	}
}

func (m *Manager) ConnectAll(ctx context.Context, cfg config.Config) error {
	if !cfg.MCP.Enabled {
		return nil
	}
	for _, server := range cfg.MCP.Servers {
		if server.Transport != "stdio" {
			return fmt.Errorf("unsupported transport: %s", server.Transport)
		}
		if server.Command == "" {
			return fmt.Errorf("mcp server '%s' missing command", server.ID)
		}

		cmd := exec.Command(server.Command, server.Args...)
		cmd.Env = buildEnv(server.Env)
		transport := &mcp.CommandTransport{Command: cmd}
		client := mcp.NewClient(&mcp.Implementation{Name: "crud-ai-backend", Version: "0.1.0"}, nil)
		session, err := client.Connect(ctx, transport, nil)
		if err != nil {
			return err
		}
		m.clients[server.ID] = client
		m.sessions[server.ID] = session
	}
	return nil
}

func (m *Manager) ListTools(ctx context.Context) ([]Tool, error) {
	var all []Tool
	for serverID, session := range m.sessions {
		resp, err := session.ListTools(ctx, &mcp.ListToolsParams{})
		if err != nil {
			return nil, err
		}
		for _, tool := range resp.Tools {
			if tool == nil {
				continue
			}
			entry := Tool{
				ID:          fmt.Sprintf("%s::%s", serverID, tool.Name),
				ServerID:    serverID,
				Name:        tool.Name,
				Description: tool.Description,
			}
			if tool.InputSchema != nil {
				if schema, ok := tool.InputSchema.(map[string]any); ok {
					entry.InputSchema = schema
				}
			}
			all = append(all, entry)
		}
	}
	return all, nil
}

func (m *Manager) CallTool(ctx context.Context, toolID string, args map[string]any) (*mcp.CallToolResult, error) {
	parts := strings.SplitN(toolID, "::", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid toolId: %s", toolID)
	}
	serverID, toolName := parts[0], parts[1]
	session, ok := m.sessions[serverID]
	if !ok {
		return nil, fmt.Errorf("mcp server not found: %s", serverID)
	}
	params := &mcp.CallToolParams{
		Name:      toolName,
		Arguments: args,
	}
	res, err := session.CallTool(ctx, params)
	if err != nil {
		return nil, err
	}
	return res, nil
}

func buildEnv(overrides map[string]string) []string {
	base := os.Environ()
	if len(overrides) == 0 {
		return base
	}
	resolved := make(map[string]string)
	for _, entry := range base {
		parts := strings.SplitN(entry, "=", 2)
		if len(parts) == 2 {
			resolved[parts[0]] = parts[1]
		}
	}
	for key, value := range overrides {
		resolved[key] = config.ResolveSecret(value)
	}
	final := make([]string, 0, len(resolved))
	for key, value := range resolved {
		final = append(final, key+"="+value)
	}
	return final
}

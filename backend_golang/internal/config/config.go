package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Server ServerConfig `toml:"server"`
	DB     DBConfig     `toml:"db"`
	AI     AIConfig     `toml:"ai"`
	MCP    MCPConfig    `toml:"mcp"`
}

type ServerConfig struct {
	Port       int    `toml:"port"`
	CorsOrigin string `toml:"cors_origin"`
}

type DBConfig struct {
	Path string `toml:"path"`
}

type AIConfig struct {
	Provider         string             `toml:"provider"`
	Model            string             `toml:"model"`
	BaseURL          string             `toml:"base_url"`
	APIKey           string             `toml:"api_key"`
	RequestTimeoutMs int                `toml:"request_timeout_ms"`
	UseMCPTools      bool               `toml:"use_mcp_tools"`
	SystemPrompt     string             `toml:"system_prompt"`
	Providers        AIProvidersConfig  `toml:"providers"`
}

type AIProvidersConfig struct {
	OpenAICompat ProviderConfig `toml:"openai_compat"`
}

type ProviderConfig struct {
	BaseURL string `toml:"base_url"`
	APIKey  string `toml:"api_key"`
	Model   string `toml:"model"`
}

type MCPConfig struct {
	Enabled bool        `toml:"enabled"`
	Servers []MCPServer `toml:"servers"`
}

type MCPServer struct {
	ID        string            `toml:"id"`
	Transport string            `toml:"transport"`
	Command   string            `toml:"command"`
	Args      []string          `toml:"args"`
	Env       map[string]string `toml:"env"`
	URL       string            `toml:"url"`
}

func Load() (Config, error) {
	path := os.Getenv("CRUD_AI_CONFIG")
	if path == "" {
		path = filepath.Join(".", "config.toml")
	}
	var cfg Config
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return Config{}, err
	}
	applyDefaults(&cfg)
	if cfg.Server.Port == 0 {
		return Config{}, errors.New("server.port requerido")
	}
	return cfg, nil
}

func applyDefaults(cfg *Config) {
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8787
	}
	if cfg.Server.CorsOrigin == "" {
		cfg.Server.CorsOrigin = "http://localhost:1420"
	}
	if cfg.DB.Path == "" {
		cfg.DB.Path = "./data/app.db"
	}
	if cfg.AI.Provider == "" {
		cfg.AI.Provider = "openai_compat"
	}
	if cfg.AI.Model == "" {
		cfg.AI.Model = "local-model"
	}
	if cfg.AI.BaseURL == "" {
		cfg.AI.BaseURL = "http://localhost:8080/v1"
	}
	if cfg.AI.RequestTimeoutMs == 0 {
		cfg.AI.RequestTimeoutMs = 60000
	}
	if cfg.AI.SystemPrompt == "" {
		cfg.AI.SystemPrompt = "You are an assistant called Eliana, that helps to manage users using tools we provided you, try always to use the tools as possible."
	}
	if cfg.AI.Providers.OpenAICompat.BaseURL == "" {
		cfg.AI.Providers.OpenAICompat.BaseURL = cfg.AI.BaseURL
	}
	if cfg.AI.Providers.OpenAICompat.Model == "" {
		cfg.AI.Providers.OpenAICompat.Model = cfg.AI.Model
	}
}

func ResolveSecret(value string) string {
	if strings.HasPrefix(value, "env:") {
		key := strings.TrimPrefix(value, "env:")
		return os.Getenv(key)
	}
	return value
}

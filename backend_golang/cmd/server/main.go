package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"crud-ai-backend/internal/ai"
	"crud-ai-backend/internal/config"
	"crud-ai-backend/internal/db"
	"crud-ai-backend/internal/mcp"
)

type chatRequest struct {
	Messages []ai.ChatMessage `json:"messages"`
}

type toolCallRequest struct {
	ToolID    string         `json:"toolId"`
	Arguments map[string]any `json:"arguments"`
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	database, err := db.Open(cfg.DB.Path, filepath.Join(".", "migrations"))
	if err != nil {
		log.Fatal(err)
	}

	mcpManager := mcp.NewManager()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := mcpManager.ConnectAll(ctx, cfg); err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, cfg, r, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/users", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			users, err := db.ListUsers(database)
			if err != nil {
				writeError(w, cfg, r, err)
				return
			}
			writeJSON(w, cfg, r, http.StatusOK, users)
		case http.MethodPost:
			var body struct {
				Name  string `json:"name"`
				Email string `json:"email"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeJSON(w, cfg, r, http.StatusBadRequest, map[string]any{"error": "Invalid JSON"})
				return
			}
			user, err := db.CreateUser(database, body.Name, body.Email)
			if err != nil {
				writeError(w, cfg, r, err)
				return
			}
			writeJSON(w, cfg, r, http.StatusCreated, user)
		default:
			writeJSON(w, cfg, r, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		}
	})

	mux.HandleFunc("/api/users/", func(w http.ResponseWriter, r *http.Request) {
		idStr := strings.TrimPrefix(r.URL.Path, "/api/users/")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			writeJSON(w, cfg, r, http.StatusBadRequest, map[string]any{"error": "Invalid ID"})
			return
		}
		switch r.Method {
		case http.MethodGet:
			user, err := db.GetUser(database, id)
			if err != nil {
				writeError(w, cfg, r, err)
				return
			}
			if user == nil {
				writeJSON(w, cfg, r, http.StatusNotFound, map[string]any{"error": "Not found"})
				return
			}
			writeJSON(w, cfg, r, http.StatusOK, user)
		case http.MethodPut:
			var body struct {
				Name  string `json:"name"`
				Email string `json:"email"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeJSON(w, cfg, r, http.StatusBadRequest, map[string]any{"error": "Invalid JSON"})
				return
			}
			user, err := db.UpdateUser(database, id, body.Name, body.Email)
			if err != nil {
				writeError(w, cfg, r, err)
				return
			}
			if user == nil {
				writeJSON(w, cfg, r, http.StatusNotFound, map[string]any{"error": "Not found"})
				return
			}
			writeJSON(w, cfg, r, http.StatusOK, user)
		case http.MethodDelete:
			if err := db.DeleteUser(database, id); err != nil {
				writeError(w, cfg, r, err)
				return
			}
			writeJSON(w, cfg, r, http.StatusOK, map[string]any{"ok": true})
		default:
			writeJSON(w, cfg, r, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		}
	})

	mux.HandleFunc("/api/chat", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, cfg, r, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
			return
		}
		var body chatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, cfg, r, http.StatusBadRequest, map[string]any{"error": "Invalid JSON"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Duration(cfg.AI.RequestTimeoutMs)*time.Millisecond)
		defer cancel()
		resp, err := ai.SendChat(ctx, cfg, withSystemPrompt(cfg.AI.SystemPrompt, body.Messages), mcpManager)
		if err != nil {
			writeError(w, cfg, r, err)
			return
		}
		writeJSON(w, cfg, r, http.StatusOK, resp)
	})

	mux.HandleFunc("/api/chat/stream", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, cfg, r, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
			return
		}
		var body chatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, cfg, r, http.StatusBadRequest, map[string]any{"error": "Invalid JSON"})
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		applyCORS(w, cfg, r)

		flusher, ok := w.(http.Flusher)
		if !ok {
			writeJSON(w, cfg, r, http.StatusInternalServerError, map[string]any{"error": "Streaming not supported"})
			return
		}
		ctx := r.Context()
		emit := func(event ai.StreamEvent) error {
			payload, _ := json.Marshal(event)
			payload = append(payload, '\n')
			_, writeErr := w.Write(payload)
			if writeErr != nil {
				return writeErr
			}
			flusher.Flush()
			return nil
		}
		err := ai.StreamChat(ctx, cfg, withSystemPrompt(cfg.AI.SystemPrompt, body.Messages), mcpManager, emit)
		if err != nil {
			_ = emit(ai.StreamEvent{Type: "error", Data: err.Error()})
			flusher.Flush()
			return
		}
		_ = emit(ai.StreamEvent{Type: "done"})
	})

	mux.HandleFunc("/api/mcp/tools", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, cfg, r, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
			return
		}
		tools, err := mcpManager.ListTools(r.Context())
		if err != nil {
			writeError(w, cfg, r, err)
			return
		}
		writeJSON(w, cfg, r, http.StatusOK, tools)
	})

	mux.HandleFunc("/api/mcp/call", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, cfg, r, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
			return
		}
		var body toolCallRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, cfg, r, http.StatusBadRequest, map[string]any{"error": "Invalid JSON"})
			return
		}
		if body.ToolID == "" {
			writeJSON(w, cfg, r, http.StatusBadRequest, map[string]any{"error": "toolId required"})
			return
		}
		res, err := mcpManager.CallTool(r.Context(), body.ToolID, body.Arguments)
		if err != nil {
			writeError(w, cfg, r, err)
			return
		}
		writeJSON(w, cfg, r, http.StatusOK, res)
	})

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Server.Port),
		Handler: withCORS(cfg, mux),
	}

	log.Printf("Go backend ready at http://localhost:%d", cfg.Server.Port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func withSystemPrompt(systemPrompt string, messages []ai.ChatMessage) []ai.ChatMessage {
	cleaned := make([]ai.ChatMessage, 0, len(messages))
	for _, msg := range messages {
		if msg.Role == "system" {
			continue
		}
		cleaned = append(cleaned, msg)
	}
	if systemPrompt == "" {
		return cleaned
	}
	return append([]ai.ChatMessage{{Role: "system", Content: systemPrompt}}, cleaned...)
}

func withCORS(cfg config.Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			applyCORS(w, cfg, r)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		applyCORS(w, cfg, r)
		next.ServeHTTP(w, r)
	})
}

func applyCORS(w http.ResponseWriter, cfg config.Config, r *http.Request) {
	origin := r.Header.Get("Origin")
	allowed := resolveAllowedOrigin(cfg.Server.CorsOrigin, origin)
	w.Header().Set("Access-Control-Allow-Origin", allowed)
	w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type,Authorization")
}

func resolveAllowedOrigin(configValue, requestOrigin string) string {
	if configValue == "*" {
		return "*"
	}
	parts := strings.Split(configValue, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	for _, item := range parts {
		if item == requestOrigin {
			return requestOrigin
		}
	}
	if len(parts) > 0 {
		return parts[0]
	}
	return configValue
}

func writeJSON(w http.ResponseWriter, cfg config.Config, r *http.Request, status int, data any) {
	applyCORS(w, cfg, r)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, cfg config.Config, r *http.Request, err error) {
	writeJSON(w, cfg, r, http.StatusInternalServerError, map[string]any{"error": err.Error()})
}

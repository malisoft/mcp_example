package main

import (
	"context"
	"log"
	"path/filepath"

	"crud-ai-backend/internal/config"
	"crud-ai-backend/internal/db"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type emptyArgs struct{}

type usersListOutput struct {
	Data []db.User `json:"data"`
}

type userIDArgs struct {
	ID int64 `json:"id" jsonschema:"User ID"`
}

type userCreateArgs struct {
	Name  string `json:"name" jsonschema:"User name"`
	Email string `json:"email" jsonschema:"User email"`
}

type userUpdateArgs struct {
	ID    int64  `json:"id" jsonschema:"User ID"`
	Name  string `json:"name" jsonschema:"User name"`
	Email string `json:"email" jsonschema:"User email"`
}

type userOutput struct {
	User *db.User `json:"user"`
}

type okOutput struct {
	OK bool `json:"ok"`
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

	server := mcp.NewServer(&mcp.Implementation{Name: "crud-ai-db", Version: "0.1.0"}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "users.list",
		Description: "List all users in the database",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ emptyArgs) (*mcp.CallToolResult, usersListOutput, error) {
		users, err := db.ListUsers(database)
		if err != nil {
			return nil, usersListOutput{}, err
		}
		return nil, usersListOutput{Data: users}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "users.get",
		Description: "Get a user by ID",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args userIDArgs) (*mcp.CallToolResult, userOutput, error) {
		user, err := db.GetUser(database, args.ID)
		if err != nil {
			return nil, userOutput{}, err
		}
		return nil, userOutput{User: user}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "users.create",
		Description: "Create a user with name and email",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args userCreateArgs) (*mcp.CallToolResult, userOutput, error) {
		user, err := db.CreateUser(database, args.Name, args.Email)
		if err != nil {
			return nil, userOutput{}, err
		}
		return nil, userOutput{User: user}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "users.update",
		Description: "Update a user",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args userUpdateArgs) (*mcp.CallToolResult, userOutput, error) {
		user, err := db.UpdateUser(database, args.ID, args.Name, args.Email)
		if err != nil {
			return nil, userOutput{}, err
		}
		return nil, userOutput{User: user}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "users.delete",
		Description: "Delete a user",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args userIDArgs) (*mcp.CallToolResult, okOutput, error) {
		if err := db.DeleteUser(database, args.ID); err != nil {
			return nil, okOutput{}, err
		}
		return nil, okOutput{OK: true}, nil
	})

	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}

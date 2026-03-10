package main

import (
	"context"
	"fmt"
	"log"
	"os"

	ghclient "github-mcp-server/internal/github"
	mcpserver "github-mcp-server/internal/mcp"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	// Логируем в stderr — stdout занят MCP-протоколом
	logger := log.New(os.Stderr, "[github-mcp-server] ", log.LstdFlags)

	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		fmt.Fprintln(os.Stderr, "Error: GITHUB_TOKEN environment variable is not set")
		os.Exit(1)
	}

	gh, err := ghclient.NewClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to create GitHub client: %v\n", err)
		os.Exit(1)
	}

	server := mcpserver.NewServer(gh)
	logger.Println("Starting github-mcp-server on stdio transport...")

	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
		os.Exit(1)
	}
}

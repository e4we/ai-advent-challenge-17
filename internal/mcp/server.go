package mcp

import (
	ghclient "github-mcp-server/internal/github"
	"github-mcp-server/internal/tools"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewServer создаёт MCP-сервер и регистрирует все 5 инструментов.
func NewServer(gh ghclient.GitHubClient) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{
		Name:    "github-mcp-server",
		Version: "0.1.0",
	}, nil)

	tools.RegisterRepoTools(s, gh)
	tools.RegisterCodeTools(s, gh)

	return s
}

package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	ghclient "github-mcp-server/internal/github"

	"github.com/google/go-github/v69/github"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// codeSearchResult — один элемент результата поиска по коду.
type codeSearchResult struct {
	Repository  string       `json:"repository"`
	Path        string       `json:"path"`
	URL         string       `json:"url"`
	TextMatches []textMatch  `json:"text_matches,omitempty"`
}

type textMatch struct {
	Fragment string `json:"fragment"`
}

// RegisterCodeTools регистрирует инструменты для работы с кодом на сервере.
func RegisterCodeTools(s *mcp.Server, gh ghclient.GitHubClient) {
	// --- get_file_content ---

	type getFileContentInput struct {
		Owner string `json:"owner" jsonschema:"GitHub username or organization name"`
		Repo  string `json:"repo" jsonschema:"Repository name"`
		Path  string `json:"path" jsonschema:"File path relative to repository root"`
	}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_file_content",
		Description: "Get the content of a file from a GitHub repository",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input getFileContentInput) (*mcp.CallToolResult, any, error) {
		content, err := gh.GetFileContent(ctx, input.Owner, input.Repo, input.Path)
		if err != nil {
			var errResp *github.ErrorResponse
			if errors.As(err, &errResp) && errResp.Response.StatusCode == 404 {
				return errorResult(fmt.Sprintf("File not found: %s", input.Path)), nil, nil
			}
			return errorResult(fmt.Sprintf("Failed to get file %q: %v", input.Path, err)), nil, nil
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: content}},
		}, nil, nil
	})

	// --- search_code ---

	type searchCodeInput struct {
		Query string `json:"query" jsonschema:"Code search query. Use qualifiers like repo:owner/name to narrow scope"`
	}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_code",
		Description: "Search code on GitHub (returns up to 10 results). Use qualifiers like 'repo:owner/name' to narrow scope",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input searchCodeInput) (*mcp.CallToolResult, any, error) {
		results, err := gh.SearchCode(ctx, input.Query)
		if err != nil {
			return errorResult(fmt.Sprintf("Failed to search code with query %q: %v", input.Query, err)), nil, nil
		}

		items := make([]codeSearchResult, 0, len(results))
		for _, r := range results {
			item := codeSearchResult{
				Repository: r.GetRepository().GetFullName(),
				Path:       r.GetPath(),
				URL:        r.GetHTMLURL(),
			}
			for _, tm := range r.TextMatches {
				item.TextMatches = append(item.TextMatches, textMatch{
					Fragment: tm.GetFragment(),
				})
			}
			items = append(items, item)
		}

		data, err := json.MarshalIndent(items, "", "  ")
		if err != nil {
			return errorResult(fmt.Sprintf("Failed to serialize results: %v", err)), nil, nil
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: string(data)}},
		}, nil, nil
	})
}

package tools

import (
	"context"
	"encoding/json"
	"fmt"

	ghclient "github-mcp-server/internal/github"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// repoSummary — сжатое представление репозитория для list_repos и search_repos.
type repoSummary struct {
	Name        string `json:"name"`
	FullName    string `json:"full_name,omitempty"`
	Description string `json:"description,omitempty"`
	Language    string `json:"language,omitempty"`
	StarsCount  int    `json:"stars_count"`
	URL         string `json:"url,omitempty"`
}

// repoDetail — полная информация о репозитории для get_repo.
type repoDetail struct {
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	Description   string `json:"description"`
	Language      string `json:"language"`
	Stars         int    `json:"stars"`
	Forks         int    `json:"forks"`
	OpenIssues    int    `json:"open_issues"`
	DefaultBranch string `json:"default_branch"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	URL           string `json:"url"`
}

// --- list_repos ---

type listReposInput struct {
	Owner string `json:"owner" jsonschema:"GitHub username or organization name"`
}

// RegisterRepoTools регистрирует все инструменты для работы с репозиториями на сервере.
func RegisterRepoTools(s *mcp.Server, gh ghclient.GitHubClient) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_repos",
		Description: "List repositories for a GitHub user or organization",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input listReposInput) (*mcp.CallToolResult, any, error) {
		repos, err := gh.ListRepos(ctx, input.Owner)
		if err != nil {
			return errorResult(fmt.Sprintf("Failed to list repos for %q: %v", input.Owner, err)), nil, nil
		}

		summaries := make([]repoSummary, 0, len(repos))
		for _, r := range repos {
			summaries = append(summaries, repoSummary{
				Name:        r.GetName(),
				Description: r.GetDescription(),
				Language:    r.GetLanguage(),
				StarsCount:  r.GetStargazersCount(),
				URL:         r.GetHTMLURL(),
			})
		}
		return jsonResult(summaries)
	})

	// --- get_repo ---

	type getRepoInput struct {
		Owner string `json:"owner" jsonschema:"GitHub username or organization name"`
		Repo  string `json:"repo" jsonschema:"Repository name"`
	}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_repo",
		Description: "Get detailed information about a GitHub repository",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input getRepoInput) (*mcp.CallToolResult, any, error) {
		r, err := gh.GetRepo(ctx, input.Owner, input.Repo)
		if err != nil {
			return errorResult(fmt.Sprintf("Failed to get repo %q/%q: %v", input.Owner, input.Repo, err)), nil, nil
		}

		detail := repoDetail{
			Name:          r.GetName(),
			FullName:      r.GetFullName(),
			Description:   r.GetDescription(),
			Language:      r.GetLanguage(),
			Stars:         r.GetStargazersCount(),
			Forks:         r.GetForksCount(),
			OpenIssues:    r.GetOpenIssuesCount(),
			DefaultBranch: r.GetDefaultBranch(),
			URL:           r.GetHTMLURL(),
		}
		if r.CreatedAt != nil {
			detail.CreatedAt = r.CreatedAt.String()
		}
		if r.UpdatedAt != nil {
			detail.UpdatedAt = r.UpdatedAt.String()
		}
		return jsonResult(detail)
	})

	// --- search_repos ---

	type searchReposInput struct {
		Query string `json:"query" jsonschema:"Search query using GitHub search syntax"`
	}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_repos",
		Description: "Search GitHub repositories using GitHub search syntax (returns up to 10 results)",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input searchReposInput) (*mcp.CallToolResult, any, error) {
		repos, err := gh.SearchRepos(ctx, input.Query)
		if err != nil {
			return errorResult(fmt.Sprintf("Failed to search repos with query %q: %v", input.Query, err)), nil, nil
		}

		summaries := make([]repoSummary, 0, len(repos))
		for _, r := range repos {
			summaries = append(summaries, repoSummary{
				Name:        r.GetName(),
				FullName:    r.GetFullName(),
				Description: r.GetDescription(),
				Language:    r.GetLanguage(),
				StarsCount:  r.GetStargazersCount(),
				URL:         r.GetHTMLURL(),
			})
		}
		return jsonResult(summaries)
	})
}

// jsonResult сериализует значение в JSON и оборачивает в TextContent.
func jsonResult(v any) (*mcp.CallToolResult, any, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return errorResult(fmt.Sprintf("Failed to serialize result: %v", err)), nil, nil
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(data)}},
	}, nil, nil
}

// errorResult возвращает результат с признаком ошибки.
func errorResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}
}

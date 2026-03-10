package tools_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-github/v69/github"
	ghclient "github-mcp-server/internal/github"
	"github-mcp-server/internal/tools"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mockGitHubClient реализует ghclient.GitHubClient для тестов.
type mockGitHubClient struct {
	listReposFunc      func(ctx context.Context, owner string) ([]*github.Repository, error)
	getRepoFunc        func(ctx context.Context, owner, repo string) (*github.Repository, error)
	searchReposFunc    func(ctx context.Context, query string) ([]*github.Repository, error)
	getFileContentFunc func(ctx context.Context, owner, repo, path string) (string, error)
	searchCodeFunc     func(ctx context.Context, query string) ([]*github.CodeResult, error)
}

func (m *mockGitHubClient) ListRepos(ctx context.Context, owner string) ([]*github.Repository, error) {
	return m.listReposFunc(ctx, owner)
}
func (m *mockGitHubClient) GetRepo(ctx context.Context, owner, repo string) (*github.Repository, error) {
	return m.getRepoFunc(ctx, owner, repo)
}
func (m *mockGitHubClient) SearchRepos(ctx context.Context, query string) ([]*github.Repository, error) {
	return m.searchReposFunc(ctx, query)
}
func (m *mockGitHubClient) GetFileContent(ctx context.Context, owner, repo, path string) (string, error) {
	return m.getFileContentFunc(ctx, owner, repo, path)
}
func (m *mockGitHubClient) SearchCode(ctx context.Context, query string) ([]*github.CodeResult, error) {
	return m.searchCodeFunc(ctx, query)
}

// Проверяем что mockGitHubClient реализует интерфейс
var _ ghclient.GitHubClient = (*mockGitHubClient)(nil)

// callTool вызывает инструмент с именем name и JSON-аргументами через MCP in-memory transport.
func callTool(t *testing.T, s *mcp.Server, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	ctx := context.Background()
	t1, t2 := mcp.NewInMemoryTransports()

	if _, err := s.Connect(ctx, t1, nil); err != nil {
		t.Fatalf("server Connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.1"}, nil)
	session, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client Connect: %v", err)
	}
	defer session.Close()

	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool %q: %v", name, err)
	}
	return result
}

// extractText собирает текст из Content результата.
func extractText(result *mcp.CallToolResult) string {
	var sb strings.Builder
	for _, c := range result.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String()
}

// --- list_repos ---

func TestListRepos_Success(t *testing.T) {
	mock := &mockGitHubClient{
		listReposFunc: func(ctx context.Context, owner string) ([]*github.Repository, error) {
			return []*github.Repository{
				{Name: strPtr("repo1"), Description: strPtr("desc"), Language: strPtr("Go"), StargazersCount: intPtr(10), HTMLURL: strPtr("https://github.com/owner/repo1")},
			}, nil
		},
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.1"}, nil)
	tools.RegisterRepoTools(s, mock)

	result := callTool(t, s, "list_repos", map[string]any{"owner": "owner"})

	if result.IsError {
		t.Fatalf("expected success, got error: %s", extractText(result))
	}
	text := extractText(result)
	var repos []map[string]any
	if err := json.Unmarshal([]byte(text), &repos); err != nil {
		t.Fatalf("invalid JSON: %v\ntext: %s", err, text)
	}
	if len(repos) != 1 {
		t.Errorf("expected 1 repo, got %d", len(repos))
	}
	if repos[0]["name"] != "repo1" {
		t.Errorf("expected name=repo1, got %v", repos[0]["name"])
	}
}

func TestListRepos_Error(t *testing.T) {
	mock := &mockGitHubClient{
		listReposFunc: func(ctx context.Context, owner string) ([]*github.Repository, error) {
			return nil, &github.ErrorResponse{
				Response: &http.Response{StatusCode: 404},
				Message:  "Not Found",
			}
		},
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.1"}, nil)
	tools.RegisterRepoTools(s, mock)

	result := callTool(t, s, "list_repos", map[string]any{"owner": "nobody"})

	if !result.IsError {
		t.Fatal("expected isError=true")
	}
	text := extractText(result)
	if !strings.Contains(text, "Failed to list repos") {
		t.Errorf("unexpected error message: %s", text)
	}
}

// --- get_repo ---

func TestGetRepo_Success(t *testing.T) {
	mock := &mockGitHubClient{
		getRepoFunc: func(ctx context.Context, owner, repo string) (*github.Repository, error) {
			return &github.Repository{
				Name:            strPtr("my-repo"),
				FullName:        strPtr("owner/my-repo"),
				Description:     strPtr("test"),
				Language:        strPtr("Go"),
				StargazersCount: intPtr(99),
				ForksCount:      intPtr(10),
				HTMLURL:         strPtr("https://github.com/owner/my-repo"),
				DefaultBranch:   strPtr("main"),
			}, nil
		},
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.1"}, nil)
	tools.RegisterRepoTools(s, mock)

	result := callTool(t, s, "get_repo", map[string]any{"owner": "owner", "repo": "my-repo"})

	if result.IsError {
		t.Fatalf("expected success, got error: %s", extractText(result))
	}
	text := extractText(result)
	var detail map[string]any
	if err := json.Unmarshal([]byte(text), &detail); err != nil {
		t.Fatalf("invalid JSON: %v\ntext: %s", err, text)
	}
	if detail["name"] != "my-repo" {
		t.Errorf("expected name=my-repo, got %v", detail["name"])
	}
	// stars приходит как float64 из JSON
	if int(detail["stars"].(float64)) != 99 {
		t.Errorf("expected stars=99, got %v", detail["stars"])
	}
}

func TestGetRepo_Error(t *testing.T) {
	mock := &mockGitHubClient{
		getRepoFunc: func(ctx context.Context, owner, repo string) (*github.Repository, error) {
			return nil, &github.ErrorResponse{
				Response: &http.Response{StatusCode: 404},
				Message:  "Not Found",
			}
		},
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.1"}, nil)
	tools.RegisterRepoTools(s, mock)

	result := callTool(t, s, "get_repo", map[string]any{"owner": "owner", "repo": "missing"})

	if !result.IsError {
		t.Fatal("expected isError=true")
	}
}

// --- search_repos ---

func TestSearchRepos_Success(t *testing.T) {
	mock := &mockGitHubClient{
		searchReposFunc: func(ctx context.Context, query string) ([]*github.Repository, error) {
			return []*github.Repository{
				{Name: strPtr("r1"), FullName: strPtr("owner/r1")},
				{Name: strPtr("r2"), FullName: strPtr("owner/r2")},
			}, nil
		},
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.1"}, nil)
	tools.RegisterRepoTools(s, mock)

	result := callTool(t, s, "search_repos", map[string]any{"query": "language:go"})

	if result.IsError {
		t.Fatalf("expected success, got error: %s", extractText(result))
	}
	var repos []map[string]any
	if err := json.Unmarshal([]byte(extractText(result)), &repos); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(repos) != 2 {
		t.Errorf("expected 2 repos, got %d", len(repos))
	}
}

// --- get_file_content ---

func TestGetFileContent_Success(t *testing.T) {
	expected := "package main\n\nfunc main() {}\n"
	mock := &mockGitHubClient{
		getFileContentFunc: func(ctx context.Context, owner, repo, path string) (string, error) {
			return expected, nil
		},
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.1"}, nil)
	tools.RegisterCodeTools(s, mock)

	result := callTool(t, s, "get_file_content", map[string]any{
		"owner": "owner", "repo": "repo", "path": "main.go",
	})

	if result.IsError {
		t.Fatalf("expected success, got error: %s", extractText(result))
	}
	if extractText(result) != expected {
		t.Errorf("expected %q, got %q", expected, extractText(result))
	}
}

func TestGetFileContent_NotFound(t *testing.T) {
	mock := &mockGitHubClient{
		getFileContentFunc: func(ctx context.Context, owner, repo, path string) (string, error) {
			return "", &github.ErrorResponse{
				Response: &http.Response{StatusCode: 404},
				Message:  "Not Found",
			}
		},
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.1"}, nil)
	tools.RegisterCodeTools(s, mock)

	result := callTool(t, s, "get_file_content", map[string]any{
		"owner": "owner", "repo": "repo", "path": "missing.go",
	})

	if !result.IsError {
		t.Fatal("expected isError=true")
	}
	text := extractText(result)
	if !strings.Contains(text, "File not found") {
		t.Errorf("expected 'File not found' message, got: %s", text)
	}
}

// --- search_code ---

func TestSearchCode_Success(t *testing.T) {
	mock := &mockGitHubClient{
		searchCodeFunc: func(ctx context.Context, query string) ([]*github.CodeResult, error) {
			return []*github.CodeResult{
				{
					Path:       strPtr("cmd/main.go"),
					HTMLURL:    strPtr("https://github.com/owner/repo/blob/main/cmd/main.go"),
					Repository: &github.Repository{FullName: strPtr("owner/repo")},
				},
			}, nil
		},
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.1"}, nil)
	tools.RegisterCodeTools(s, mock)

	result := callTool(t, s, "search_code", map[string]any{"query": "func main repo:owner/repo"})

	if result.IsError {
		t.Fatalf("expected success, got error: %s", extractText(result))
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(extractText(result)), &items); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(items) != 1 {
		t.Errorf("expected 1 item, got %d", len(items))
	}
	if items[0]["repository"] != "owner/repo" {
		t.Errorf("expected repository=owner/repo, got %v", items[0]["repository"])
	}
}

func TestSearchCode_Error(t *testing.T) {
	mock := &mockGitHubClient{
		searchCodeFunc: func(ctx context.Context, query string) ([]*github.CodeResult, error) {
			return nil, &github.ErrorResponse{
				Response: &http.Response{StatusCode: 422},
				Message:  "Validation Failed",
			}
		},
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.1"}, nil)
	tools.RegisterCodeTools(s, mock)

	result := callTool(t, s, "search_code", map[string]any{"query": ""})

	if !result.IsError {
		t.Fatal("expected isError=true")
	}
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

package github_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-github/v69/github"
	ghclient "github-mcp-server/internal/github"
)

// newTestClient создаёт Client, указывающий на тестовый сервер.
func newTestClient(t *testing.T, srv *httptest.Server) *ghclient.Client {
	t.Helper()
	c, err := ghclient.NewClientWithToken("test-token")
	if err != nil {
		t.Fatalf("NewClientWithToken: %v", err)
	}
	if err := c.SetBaseURL(srv.URL); err != nil {
		t.Fatalf("SetBaseURL: %v", err)
	}
	return c
}

func TestNewClient_NoToken(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "")
	_, err := ghclient.NewClient()
	if err == nil {
		t.Fatal("expected error when GITHUB_TOKEN is empty, got nil")
	}
	if !strings.Contains(err.Error(), "GITHUB_TOKEN") {
		t.Errorf("expected error to mention GITHUB_TOKEN, got: %v", err)
	}
}

func TestNewClientWithToken_EmptyToken(t *testing.T) {
	_, err := ghclient.NewClientWithToken("")
	if err == nil {
		t.Fatal("expected error for empty token, got nil")
	}
}

func TestListRepos(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/users/testuser/repos") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		repos := []*github.Repository{
			{Name: strPtr("repo1"), Description: strPtr("desc1"), StargazersCount: intPtr(10)},
			{Name: strPtr("repo2"), Description: strPtr("desc2"), StargazersCount: intPtr(5)},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(repos)
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	repos, err := c.ListRepos(context.Background(), "testuser")
	if err != nil {
		t.Fatalf("ListRepos error: %v", err)
	}
	if len(repos) != 2 {
		t.Errorf("expected 2 repos, got %d", len(repos))
	}
	if repos[0].GetName() != "repo1" {
		t.Errorf("expected repo1, got %s", repos[0].GetName())
	}
}

func TestListRepos_Error(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"message": "Not Found"})
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	_, err := c.ListRepos(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected error for 404 response, got nil")
	}
}

func TestGetRepo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		repo := &github.Repository{
			Name:            strPtr("my-repo"),
			FullName:        strPtr("owner/my-repo"),
			Description:     strPtr("a test repo"),
			StargazersCount: intPtr(42),
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(repo)
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	repo, err := c.GetRepo(context.Background(), "owner", "my-repo")
	if err != nil {
		t.Fatalf("GetRepo error: %v", err)
	}
	if repo.GetName() != "my-repo" {
		t.Errorf("expected my-repo, got %s", repo.GetName())
	}
	if repo.GetStargazersCount() != 42 {
		t.Errorf("expected 42 stars, got %d", repo.GetStargazersCount())
	}
}

func TestGetRepo_Error(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"message": "Not Found"})
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	_, err := c.GetRepo(context.Background(), "owner", "nonexistent")
	if err == nil {
		t.Fatal("expected error for 404 response, got nil")
	}
}

func TestSearchRepos(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "search/repositories") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		result := github.RepositoriesSearchResult{
			Total: intPtr(1),
			Repositories: []*github.Repository{
				{Name: strPtr("found-repo"), FullName: strPtr("owner/found-repo")},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	repos, err := c.SearchRepos(context.Background(), "test query")
	if err != nil {
		t.Fatalf("SearchRepos error: %v", err)
	}
	if len(repos) != 1 {
		t.Errorf("expected 1 repo, got %d", len(repos))
	}
}

func TestGetFileContent(t *testing.T) {
	expected := "package main\n\nfunc main() {}\n"
	encoded := base64.StdEncoding.EncodeToString([]byte(expected))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fc := github.RepositoryContent{
			Name:     strPtr("main.go"),
			Path:     strPtr("main.go"),
			Encoding: strPtr("base64"),
			Content:  strPtr(encoded),
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(fc)
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	content, err := c.GetFileContent(context.Background(), "owner", "repo", "main.go")
	if err != nil {
		t.Fatalf("GetFileContent error: %v", err)
	}
	if content != expected {
		t.Errorf("expected %q, got %q", expected, content)
	}
}

func TestGetFileContent_NotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"message": "Not Found"})
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	_, err := c.GetFileContent(context.Background(), "owner", "repo", "nonexistent.go")
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

func TestSearchCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "search/code") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		result := github.CodeSearchResult{
			Total: intPtr(1),
			CodeResults: []*github.CodeResult{
				{
					Name: strPtr("main.go"),
					Path: strPtr("cmd/main.go"),
					Repository: &github.Repository{
						FullName: strPtr("owner/repo"),
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	results, err := c.SearchCode(context.Background(), "func main")
	if err != nil {
		t.Fatalf("SearchCode error: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("expected 1 result, got %d", len(results))
	}
	if results[0].GetPath() != "cmd/main.go" {
		t.Errorf("expected cmd/main.go, got %s", results[0].GetPath())
	}
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

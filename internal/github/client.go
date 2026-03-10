package github

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/google/go-github/v69/github"
	"golang.org/x/oauth2"
)

// GitHubClient — интерфейс для мокирования в тестах.
type GitHubClient interface {
	ListRepos(ctx context.Context, owner string) ([]*github.Repository, error)
	GetRepo(ctx context.Context, owner, repo string) (*github.Repository, error)
	SearchRepos(ctx context.Context, query string) ([]*github.Repository, error)
	GetFileContent(ctx context.Context, owner, repo, path string) (string, error)
	SearchCode(ctx context.Context, query string) ([]*github.CodeResult, error)
}

// Client — обёртка над github.Client с методами для всех нужных операций.
type Client struct {
	gh *github.Client
}

// Убеждаемся что Client реализует GitHubClient
var _ GitHubClient = (*Client)(nil)

// SetBaseURL подменяет базовый URL GitHub API — используется в тестах с httptest.
// Ожидает URL вида "http://host:port" (без trailing slash).
// go-github добавляет "/api/v3/" к URL если хост не содержит "api.".
// Чтобы избежать этого, передаём baseURL+"/api/v3/" и используем его напрямую.
func (c *Client) SetBaseURL(baseURL string) error {
	apiURL := baseURL + "/api/v3/"
	newGH, err := c.gh.WithEnterpriseURLs(apiURL, apiURL)
	if err != nil {
		return err
	}
	c.gh = newGH
	return nil
}

// NewClient создаёт аутентифицированный GitHub-клиент.
// Токен читается из переменной окружения GITHUB_TOKEN.
// Если токен пустой — возвращает ошибку.
func NewClient() (*Client, error) {
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		return nil, errors.New("GITHUB_TOKEN environment variable is not set")
	}
	ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	tc := oauth2.NewClient(context.Background(), ts)
	return &Client{gh: github.NewClient(tc)}, nil
}

// NewClientWithToken создаёт клиент с явно переданным токеном (используется в тестах).
func NewClientWithToken(token string) (*Client, error) {
	if token == "" {
		return nil, errors.New("GitHub token is empty")
	}
	ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	tc := oauth2.NewClient(context.Background(), ts)
	return &Client{gh: github.NewClient(tc)}, nil
}

// ListRepos возвращает список репозиториев пользователя или организации.
func (c *Client) ListRepos(ctx context.Context, owner string) ([]*github.Repository, error) {
	opts := &github.RepositoryListByUserOptions{
		ListOptions: github.ListOptions{PerPage: 100},
	}
	repos, _, err := c.gh.Repositories.ListByUser(ctx, owner, opts)
	if err != nil {
		return nil, wrapGitHubError(err)
	}
	return repos, nil
}

// GetRepo возвращает детальную информацию о репозитории.
func (c *Client) GetRepo(ctx context.Context, owner, repo string) (*github.Repository, error) {
	r, _, err := c.gh.Repositories.Get(ctx, owner, repo)
	if err != nil {
		return nil, wrapGitHubError(err)
	}
	return r, nil
}

// SearchRepos выполняет поиск репозиториев и возвращает первые 10 результатов.
func (c *Client) SearchRepos(ctx context.Context, query string) ([]*github.Repository, error) {
	opts := &github.SearchOptions{
		ListOptions: github.ListOptions{PerPage: 10},
	}
	result, _, err := c.gh.Search.Repositories(ctx, query, opts)
	if err != nil {
		return nil, wrapGitHubError(err)
	}
	return result.Repositories, nil
}

// GetFileContent возвращает содержимое файла в репозитории.
// SDK автоматически декодирует base64.
func (c *Client) GetFileContent(ctx context.Context, owner, repo, path string) (string, error) {
	fileContent, _, _, err := c.gh.Repositories.GetContents(ctx, owner, repo, path, nil)
	if err != nil {
		return "", wrapGitHubError(err)
	}
	if fileContent == nil {
		return "", fmt.Errorf("path %q is a directory, not a file", path)
	}
	content, err := fileContent.GetContent()
	if err != nil {
		return "", fmt.Errorf("failed to decode file content: %w", err)
	}
	return content, nil
}

// SearchCode выполняет поиск по коду и возвращает первые 10 результатов.
func (c *Client) SearchCode(ctx context.Context, query string) ([]*github.CodeResult, error) {
	opts := &github.SearchOptions{
		ListOptions: github.ListOptions{PerPage: 10},
		TextMatch:   true,
	}
	result, _, err := c.gh.Search.Code(ctx, query, opts)
	if err != nil {
		return nil, wrapGitHubError(err)
	}
	return result.CodeResults, nil
}

// wrapGitHubError преобразует ошибки GitHub API в понятные сообщения.
func wrapGitHubError(err error) error {
	var rateLimitErr *github.RateLimitError
	if errors.As(err, &rateLimitErr) {
		return fmt.Errorf("GitHub API rate limit exceeded, retry after %v", rateLimitErr.Rate.Reset.Time)
	}
	var abuseErr *github.AbuseRateLimitError
	if errors.As(err, &abuseErr) {
		retryAfter := "unknown"
		if abuseErr.RetryAfter != nil {
			retryAfter = abuseErr.RetryAfter.String()
		}
		return fmt.Errorf("GitHub API abuse rate limit triggered, retry after %s", retryAfter)
	}
	var errResp *github.ErrorResponse
	if errors.As(err, &errResp) {
		return fmt.Errorf("GitHub API error %d: %s: %w", errResp.Response.StatusCode, errResp.Message, err)
	}
	return err
}

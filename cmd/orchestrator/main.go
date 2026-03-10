package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	anthropicAPIURL    = "https://api.anthropic.com/v1/messages"
	anthropicModel     = "claude-haiku-4-5-20251001"
	maxTokens          = 4096
	maxAgentIterations = 10
)

// --- Anthropic API types ---

type anthropicTool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema any    `json:"input_schema"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"` // string or []anthropicContentBlock
}

type anthropicContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	// tool_use fields
	ID    string `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Input any    `json:"input,omitempty"`
	// tool_result fields
	ToolUseID string `json:"tool_use_id,omitempty"`
	Content   any    `json:"content,omitempty"`
	IsError   bool   `json:"is_error,omitempty"`
}

type anthropicRequest struct {
	Model     string             `json:"model"`
	MaxTokens int                `json:"max_tokens"`
	Tools     []anthropicTool    `json:"tools,omitempty"`
	Messages  []anthropicMessage `json:"messages"`
}

type anthropicResponse struct {
	ID         string                  `json:"id"`
	Type       string                  `json:"type"`
	Role       string                  `json:"role"`
	Content    []anthropicContentBlock `json:"content"`
	StopReason string                  `json:"stop_reason"`
	Error      *anthropicError         `json:"error,omitempty"`
}

type anthropicError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

func main() {
	logger := log.New(os.Stderr, "[orchestrator] ", log.LstdFlags)

	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		fmt.Fprintln(os.Stderr, "Error: ANTHROPIC_API_KEY environment variable is not set")
		os.Exit(1)
	}

	// Найти бинарник сервера
	serverBin, err := findServerBinary()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\nBuild the server first: go build -o github-mcp-server ./cmd/server\n", err)
		os.Exit(1)
	}
	logger.Printf("Using server binary: %s", serverBin)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Запустить MCP-сервер как дочерний процесс
	var serverStderr bytes.Buffer
	cmd := exec.CommandContext(ctx, serverBin)
	cmd.Env = os.Environ() // передаём GITHUB_TOKEN и прочие env
	cmd.Stderr = io.MultiWriter(os.Stderr, &serverStderr)

	transport := &mcp.CommandTransport{Command: cmd}
	client := mcp.NewClient(&mcp.Implementation{Name: "orchestrator", Version: "0.1.0"}, nil)

	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		if captured := strings.TrimSpace(serverStderr.String()); captured != "" {
			fmt.Fprintf(os.Stderr, "Error: MCP server failed to start: %s\n", captured)
		} else {
			fmt.Fprintf(os.Stderr, "Error: failed to connect to MCP server: %v\n", err)
		}
		os.Exit(1)
	}
	defer session.Close()
	logger.Println("Connected to MCP server")

	// Получить список инструментов
	toolsResult, err := session.ListTools(ctx, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to list tools: %v\n", err)
		os.Exit(1)
	}

	anthropicTools := mcpToolsToAnthropic(toolsResult.Tools)
	logger.Printf("Loaded %d tools: %v", len(anthropicTools), toolNames(anthropicTools))

	// Основной цикл
	scanner := bufio.NewScanner(os.Stdin)
	var messages []anthropicMessage

	fmt.Println("GitHub MCP Orchestrator ready. Type your question or 'exit' to quit.")
	fmt.Println("Available tools:", toolNames(anthropicTools))
	fmt.Println()

	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			break
		}
		userInput := strings.TrimSpace(scanner.Text())
		if userInput == "" {
			continue
		}
		if strings.ToLower(userInput) == "exit" {
			fmt.Println("Bye!")
			break
		}

		messages = append(messages, anthropicMessage{
			Role:    "user",
			Content: userInput,
		})

		// Agentic loop
		response, updatedMessages, err := runAgenticLoop(ctx, apiKey, anthropicTools, messages, session, logger)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			// Не ломаем цикл — позволяем пользователю продолжить
			messages = messages[:len(messages)-1] // откатить последнее сообщение
			continue
		}
		messages = updatedMessages

		fmt.Println()
		fmt.Println(response)
		fmt.Println()
	}
}

// runAgenticLoop выполняет agentic цикл: API -> tool_use -> MCP -> tool_result -> ... -> ответ.
func runAgenticLoop(
	ctx context.Context,
	apiKey string,
	tools []anthropicTool,
	messages []anthropicMessage,
	session *mcp.ClientSession,
	logger *log.Logger,
) (string, []anthropicMessage, error) {
	messages = slices.Clone(messages)
	for iteration := 0; ; iteration++ {
		if iteration >= maxAgentIterations {
			return "", messages, fmt.Errorf("agentic loop exceeded %d iterations, stopping to prevent runaway API usage", maxAgentIterations)
		}
		resp, err := callAnthropicAPI(ctx, apiKey, tools, messages)
		if err != nil {
			return "", messages, fmt.Errorf("Anthropic API error: %w", err)
		}

		if resp.StopReason == "tool_use" {
			// Добавляем ответ ассистента в историю
			messages = append(messages, anthropicMessage{
				Role:    "assistant",
				Content: resp.Content,
			})

			// Выполняем все tool_use блоки
			var toolResults []anthropicContentBlock
			for _, block := range resp.Content {
				if block.Type != "tool_use" {
					continue
				}
				logger.Printf("Calling tool %q with input: %v", block.Name, block.Input)

				result, callErr := callMCPTool(ctx, session, block.Name, block.Input)
				if callErr != nil {
					logger.Printf("Tool %q error: %v", block.Name, callErr)
					toolResults = append(toolResults, anthropicContentBlock{
						Type:      "tool_result",
						ToolUseID: block.ID,
						Content:   callErr.Error(),
						IsError:   true,
					})
					continue
				}

				toolResults = append(toolResults, anthropicContentBlock{
					Type:      "tool_result",
					ToolUseID: block.ID,
					Content:   result,
				})
			}

			// Добавляем tool_results в историю
			messages = append(messages, anthropicMessage{
				Role:    "user",
				Content: toolResults,
			})
			// Продолжаем цикл
			continue
		}

		// Финальный ответ — собираем текст
		messages = append(messages, anthropicMessage{
			Role:    "assistant",
			Content: resp.Content,
		})

		var sb strings.Builder
		for _, block := range resp.Content {
			if block.Type == "text" {
				sb.WriteString(block.Text)
			}
		}
		return sb.String(), messages, nil
	}
}

// callAnthropicAPI отправляет запрос к Anthropic API.
func callAnthropicAPI(ctx context.Context, apiKey string, tools []anthropicTool, messages []anthropicMessage) (*anthropicResponse, error) {
	reqBody := anthropicRequest{
		Model:     anthropicModel,
		MaxTokens: maxTokens,
		Tools:     tools,
		Messages:  messages,
	}

	data, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", anthropicAPIURL, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	httpResp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer httpResp.Body.Close()

	body, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var resp anthropicResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse response (status %d): %w\nbody: %s", httpResp.StatusCode, err, body)
	}

	if httpResp.StatusCode != http.StatusOK {
		errMsg := "unknown error"
		if resp.Error != nil {
			errMsg = resp.Error.Message
		}
		return nil, fmt.Errorf("API returned status %d: %s", httpResp.StatusCode, errMsg)
	}

	return &resp, nil
}

// callMCPTool вызывает инструмент через MCP и возвращает результат как строку.
func callMCPTool(ctx context.Context, session *mcp.ClientSession, name string, input any) (string, error) {
	// Конвертируем input в map[string]any через JSON
	inputData, err := json.Marshal(input)
	if err != nil {
		return "", fmt.Errorf("failed to marshal tool input: %w", err)
	}
	var args map[string]any
	if err := json.Unmarshal(inputData, &args); err != nil {
		return "", fmt.Errorf("failed to unmarshal tool input: %w", err)
	}

	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	if err != nil {
		return "", fmt.Errorf("MCP call error: %w", err)
	}

	// Собираем текст из Content
	var sb strings.Builder
	for _, c := range result.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	if result.IsError {
		return "", fmt.Errorf("tool error: %s", sb.String())
	}
	return sb.String(), nil
}

// mcpToolsToAnthropic конвертирует MCP tools в формат Anthropic API.
func mcpToolsToAnthropic(mcpTools []*mcp.Tool) []anthropicTool {
	result := make([]anthropicTool, 0, len(mcpTools))
	for _, t := range mcpTools {
		result = append(result, anthropicTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}
	return result
}

// toolNames возвращает имена инструментов для отображения.
func toolNames(tools []anthropicTool) []string {
	names := make([]string, len(tools))
	for i, t := range tools {
		names[i] = t.Name
	}
	return names
}

// findServerBinary ищет бинарник сервера.
func findServerBinary() (string, error) {
	// Проверяем ./github-mcp-server и ./github-mcp-server.exe
	candidates := []string{
		"./github-mcp-server",
		"./github-mcp-server.exe",
		"github-mcp-server",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	// Попробуем найти в PATH
	if path, err := exec.LookPath("github-mcp-server"); err == nil {
		return path, nil
	}
	return "", fmt.Errorf("server binary 'github-mcp-server' not found. Build it with: go build -o github-mcp-server ./cmd/server")
}

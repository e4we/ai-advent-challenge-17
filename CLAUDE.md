# CLAUDE.md

Этот файл содержит инструкции для Claude Code (claude.ai/code) при работе с данным репозиторием.

## Команды

```bash
# Сборка
go build -o github-mcp-server ./cmd/server
go build -o orchestrator ./cmd/orchestrator

# Тесты
go test ./...
go test ./internal/github/... -v       # только тесты github-клиента
go test ./internal/tools/... -v        # только тесты инструментов
go test ./internal/github/... -run TestListRepos  # один конкретный тест

# Проверка компиляции
go build ./...
```

## Архитектура

Два бинарника с чётким разделением ответственности:

**`cmd/server`** — MCP-сервер. Читает `GITHUB_TOKEN` из env, создаёт GitHub-клиент и MCP-сервер, запускает на `&mcp.StdioTransport{}`. Обменивается данными через stdin/stdout (JSON-RPC); всё логирование идёт в stderr.

**`cmd/orchestrator`** — Интерактивный CLI. Запускает `cmd/server` как дочерний процесс через `mcp.CommandTransport`, подключается к нему как MCP-клиент, затем выполняет agentic loop: ввод пользователя → Anthropic API (claude-haiku-4-5-20251001, прямой HTTP, без SDK) → tool_use → MCP → tool_result → ответ.

**`internal/github`** — Обёртка над `go-github/v69`. Предоставляет интерфейс `GitHubClient` (используется для мокирования в тестах) и конкретный `Client`. Для продакшена — `NewClient()` (читает `GITHUB_TOKEN`), для тестов с `httptest.Server` — `NewClientWithToken(token)` + `c.SetBaseURL(srv.URL)`.

**`internal/tools`** — Обработчики MCP-инструментов. `RegisterRepoTools` и `RegisterCodeTools` принимают интерфейс `ghclient.GitHubClient`. Инструменты регистрируются через дженерик `mcp.AddTool[In, Out]` с типизированными структурами входных параметров. Теги `jsonschema` содержат только строку описания (например, `jsonschema:"GitHub username"`), без формата `key=value` — SDK паникует на тегах с префиксом `WORD=`.

**`internal/mcp`** — `NewServer(gh GitHubClient)` собирает всё вместе: создаёт `mcp.Server` с метаданными реализации и регистрирует все 5 инструментов.

## Важные ограничения

- Теги `jsonschema` должны быть просто строкой описания: `jsonschema:"описание"` — никогда не `jsonschema:"key=value,..."` (паника в рантайме)
- Сигнатура обработчика MCP-инструмента: `func(ctx, *mcp.CallToolRequest, InputStruct) (*mcp.CallToolResult, OutputType, error)` — ошибка в третьем возвращаемом значении автоматически становится `isError: true` в результате
- Ошибки инструментов возвращать через `errorResult(msg)` (устанавливает `IsError: true` + `TextContent`), а не как Go-ошибки — иначе это ошибка уровня протокола
- Тесты инструментов используют реальный MCP in-memory transport (`mcp.NewInMemoryTransports()`), а не моки MCP-слоя

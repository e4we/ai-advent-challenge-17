# github-mcp-server

MCP-сервер для работы с GitHub через Claude. Предоставляет 5 инструментов для поиска репозиториев, получения информации и чтения файлов.

## Требования

- Go 1.23+
- `GITHUB_TOKEN` — Personal Access Token GitHub
- `ANTHROPIC_API_KEY` — API-ключ Anthropic (только для оркестратора)

## Установка и сборка

```bash
# Сборка MCP-сервера (для Claude Desktop / Claude Code)
go build -o github-mcp-server ./cmd/server

# Сборка оркестратора (интерактивный CLI)
go build -o orchestrator ./cmd/orchestrator
```

## Запуск MCP-сервера (standalone)

Для использования с Claude Desktop или Claude Code:

```bash
export GITHUB_TOKEN=your_token_here
./github-mcp-server
```

Сервер использует stdio transport — обменивается JSON-RPC сообщениями через stdin/stdout.

## Запуск оркестратора (интерактивный CLI)

```bash
export GITHUB_TOKEN=your_token_here
export ANTHROPIC_API_KEY=your_api_key_here

# Сначала собрать сервер (оркестратор запускает его как дочерний процесс)
go build -o github-mcp-server ./cmd/server

./orchestrator
```

Оркестратор запускает MCP-сервер автоматически и предоставляет интерактивный чат с Claude, который использует GitHub инструменты.

## Конфигурация Claude Desktop

Добавьте в `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "github": {
      "command": "/path/to/github-mcp-server",
      "env": {
        "GITHUB_TOKEN": "your_token_here"
      }
    }
  }
}
```

Файл находится по адресам:
- macOS: `~/Library/Application Support/Claude/claude_desktop_config.json`
- Windows: `%APPDATA%\Claude\claude_desktop_config.json`

## Доступные инструменты

### `list_repos`
Список репозиториев пользователя или организации.

| Параметр | Тип    | Описание                              |
|----------|--------|---------------------------------------|
| `owner`  | string | GitHub username или название организации |

**Пример:** "покажи репозитории golang"

---

### `get_repo`
Детальная информация о репозитории.

| Параметр | Тип    | Описание             |
|----------|--------|----------------------|
| `owner`  | string | Владелец репозитория |
| `repo`   | string | Название репозитория |

**Возвращает:** name, description, language, stars, forks, open_issues, default_branch, created_at, updated_at, url

---

### `search_repos`
Поиск репозиториев (до 10 результатов). Поддерживает [GitHub search syntax](https://docs.github.com/en/search-github/searching-on-github/searching-for-repositories).

| Параметр | Тип    | Описание                       |
|----------|--------|--------------------------------|
| `query`  | string | Поисковый запрос GitHub search |

**Примеры:** `language:go stars:>1000`, `topic:machine-learning`

---

### `get_file_content`
Содержимое файла из репозитория.

| Параметр | Тип    | Описание                             |
|----------|--------|--------------------------------------|
| `owner`  | string | Владелец репозитория                 |
| `repo`   | string | Название репозитория                 |
| `path`   | string | Путь к файлу относительно корня репо |

---

### `search_code`
Поиск по коду на GitHub (до 10 результатов).

| Параметр | Тип    | Описание                                                      |
|----------|--------|---------------------------------------------------------------|
| `query`  | string | Поисковый запрос. Используй `repo:owner/name` для сужения поиска |

**Пример:** `func main repo:golang/go`

## Тестирование

```bash
go test ./...
```

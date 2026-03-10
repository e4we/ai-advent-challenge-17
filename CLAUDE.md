# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
# Build
go build -o github-mcp-server ./cmd/server
go build -o orchestrator ./cmd/orchestrator

# Tests
go test ./...
go test ./internal/github/... -v       # github client tests only
go test ./internal/tools/... -v        # tools tests only
go test ./internal/github/... -run TestListRepos  # single test

# Check compilation
go build ./...
```

## Architecture

Two binaries with a clear separation:

**`cmd/server`** — MCP server binary. Reads `GITHUB_TOKEN` from env, creates a GitHub client and MCP server, runs on `&mcp.StdioTransport{}`. Communicates over stdin/stdout (JSON-RPC); all logging goes to stderr.

**`cmd/orchestrator`** — Interactive CLI. Launches `cmd/server` as a subprocess via `mcp.CommandTransport`, connects to it as an MCP client, then runs an agentic loop: user input → Anthropic API (claude-haiku-4-5-20251001, direct HTTP, no SDK) → tool_use → MCP → tool_result → response.

**`internal/github`** — Wraps `go-github/v69`. Exposes `GitHubClient` interface (used for mocking in tests) and concrete `Client`. Use `NewClient()` for production (reads `GITHUB_TOKEN`), `NewClientWithToken(token)` + `c.SetBaseURL(srv.URL)` for tests with `httptest.Server`.

**`internal/tools`** — MCP tool handlers. `RegisterRepoTools` and `RegisterCodeTools` take a `ghclient.GitHubClient` interface. Tools are registered via the generic `mcp.AddTool[In, Out]` with typed input structs. `jsonschema` struct tags use plain description strings (e.g. `jsonschema:"GitHub username"`), not `key=value` format — the SDK panics on `WORD=` prefixed tags.

**`internal/mcp`** — `NewServer(gh GitHubClient)` wires everything: creates `mcp.Server` with implementation metadata and registers all 5 tools.

## Key constraints

- `jsonschema` tags must be plain description strings: `jsonschema:"some description"` — never `jsonschema:"key=value,..."` (panics at runtime)
- MCP tool handler signature: `func(ctx, *mcp.CallToolRequest, InputStruct) (*mcp.CallToolResult, OutputType, error)` — errors returned as the third value become `isError: true` in the result automatically
- Tool errors should be returned as `errorResult(msg)` (sets `IsError: true` + `TextContent`), not as Go errors, to avoid protocol-level errors
- Tests for tools use real MCP in-memory transport (`mcp.NewInMemoryTransports()`), not mocks of the MCP layer

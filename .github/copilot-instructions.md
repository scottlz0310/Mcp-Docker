# Mcp-Docker Project Guidelines

## Architecture

```
CLI clients (Claude CLI / GitHub Copilot CLI / Codex CLI / Antigravity CLI)
  ↓ HTTP/HTTPS (port 8080)
Docker: ghcr.io/scottlz0310/mcp-gateway:latest  ← OAuth 2.0 ゲートウェイ（compose デフォルト）
  ↓ /mcp/review-raven   ↓ /mcp/thread-owl
review-raven            thread-owl
  ↓
GitHub API (REST v3 + GraphQL v4)
```

## Build & Test Commands

```bash
# Service lifecycle (mcp-docker CLI)
mcp-docker check-config [--main]   # 資格情報と Compose 定義を検証（秘密値を表示しない）
mcp-docker start [--main]          # サービス起動（--main は pull なしローカル開発版起動）
mcp-docker stop                    # 全サービス停止（旧構成の孤立コンテナ含む）
mcp-docker restart [--main]        # 検証後に停止・再起動
mcp-docker pull [--main]           # イメージ取得
mcp-docker rotate-secret [--main]  # config.yaml のみ削除（tokens.db 保持）して再起動
mcp-docker setup-tls               # ローカル HTTPS (TLS) セットアップ（Windows / pwsh）

# Container inspection (docker compose)
docker compose ps
docker compose logs -f mcp-gateway

# Validation & registration
mcp-docker conformance --all                  # 実routeのMCP 2026-07-28契約を確認（MCP_E2E_BEARER_TOKENが必要）
mcp-docker register --agent all --dry-run

# Development & testing
go build ./cmd/mcp-docker                     # Go CLI ビルド
go test ./...                                 # Go テスト
golangci-lint run ./...                       # Go 静的解析
bash scripts/lint-shell.sh                    # シェルスクリプト lint (shellcheck)
bats tests/shell/*.bats                       # BATS シェルテスト (tests/shell/)
```

## Conventions

- **GitHub MCP は撤去済み**: gateway の `/mcp/github` route と `github-mcp` サービスは無い。gateway は GitHub App の installation token を使わないので、`GITHUB_APP_*`・`GITHUB_APP_PRIVATE_KEY_B64`・`MCP_GATEWAY_INTERNAL_SECRET` を gateway へ渡さない。GPAT を構成や各コンテナへ渡さない。
- **Port**: CLI clients connect to `mcp-gateway` on port `8080` (`MCP_GATEWAY_PORT`). `review-raven` runs on internal port `8083` (`REVIEW_RAVEN_PORT`, also not exposed to host; reachable only via the gateway).
- **Image override**: Set `GITHUB_MCP_GATEWAY_IMAGE` to swap the default `mcp-gateway` image.
- **Documentation language**: User-facing docs, CLI help output, and messages are written in Japanese.
- **Registration**: Use `mcp-docker register` for Claude CLI, GitHub Copilot CLI, Codex CLI, and Antigravity CLI.

## Key Files

| File | Role |
|------|------|
| `docker-compose.yml` | Primary compose (official image, resource limits, log rotation) |
| `cmd/mcp-docker/` | CLI entrypoint (stack lifecycle, register, skill, instruction, reviewgate, conformance) |
| `internal/stack/` | Safe `.env` loader, credential check, stack lifecycle, secret rotation, TLS setup |
| `internal/conformance/` | MCP 2026-07-28 HTTP/SSE conformance client and tests |

## Gotchas

- **Timeout**: default HTTP timeout is 30 s. Complex operations may need `--timeout` tuning.

## Further Reading

- [README.md](../README.md) — Quick start, token setup, CLI registration steps
- [SECURITY.md](../SECURITY.md) — Token scope requirements, fine-grained PAT guidance
- [docs/SECURITY_PATCHES.md](../docs/SECURITY_PATCHES.md) — CVE mitigation, Trivy scanning, digest pinning
- [docs/archives/](../docs/archives/) — Historical design notes and verification logs
- [CHANGELOG.md](../CHANGELOG.md) — Release history and breaking changes

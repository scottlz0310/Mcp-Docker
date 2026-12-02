# mcp-docker CLI E2E テストランブック

`mcp-docker register` コマンドが各 CLI の MCP 設定ファイルに正しく書き込まれることを手動で確認する手順書。

---

## 前提条件

| 項目 | 確認コマンド |
|------|------------|
| `mcp-docker` バイナリ（ビルド済み） | Linux/macOS: `./bin/mcp-docker --version`<br>Windows: `.\bin\mcp-docker.exe --version` |
| Docker Compose スタック起動済み | `docker compose ps` |
| 確認したい CLI のインストール | 各セクション参照 |

> **登録されるサーバーについて**: 現行の標準 Compose には `review-raven` と `thread-owl` の 2 route のみが定義されている（`github-mcp` は #436、`playwright-mcp` は #456 で撤去済み）。以降の記述にある `github` / `playwright` は撤去前の履歴例であり、現行構成では `review-raven`・`thread-owl` と読み替える。`--server` を指定しない場合の agent ごとの登録先は、`config/mcp-profiles.yml` の宣言に従う。

---

## ステップ 0: バイナリビルド

```bash
# Linux/macOS/Git Bash
go build -trimpath -o ./bin/mcp-docker ./cmd/mcp-docker
```

```powershell
# Windows PowerShell/cmd.exe
go build -trimpath -o .\bin\mcp-docker.exe .\cmd\mcp-docker
```

Linux/macOS または Git Bash で確認する場合：

```bash
./bin/mcp-docker --version
./bin/mcp-docker --help
```

Windows のネイティブシェルで確認する場合：

```powershell
.\bin\mcp-docker.exe --version
.\bin\mcp-docker.exe --help
```

以降の `./bin/mcp-docker` は Linux/macOS または Git Bash 向けの表記。Windows の PowerShell/cmd.exe では `.\bin\mcp-docker.exe` に読み替える。

dry-run で登録対象を確認する場合：

```powershell
.\bin\mcp-docker.exe register --agent all --dry-run
.\bin\mcp-docker.exe register --agent claude --dry-run
```

**期待出力（バージョン）:**

チェックアウト状態（Git タグ・ビルド時埋め込み情報）により出力が変わります（空文字やエラーにならず `mcp-docker <バージョン>` が表示されることを確認）：

- タグ情報を持たない状態やビルド情報がない環境でローカルビルドした場合: `mcp-docker dev`
- Git タグを含む通常の clone で `go build` / `go install` した場合: Go モジュールビルド情報由来の疑似バージョン（例: `mcp-docker 2.46.1-0.20261202061702-7b1ae825e14c`）
- `-ldflags="-X main.version=<VERSION>"` を指定してビルドした場合や GitHub Release バイナリの場合: 指定したバージョン（例: `mcp-docker 2.46.0`）

**期待出力（ヘルプ）:**
```
mcp-docker は MCP Docker のスタック運用と補助ワークフローを管理します。

使い方:
  mcp-docker check-config  [--main] [--compose-file path] [--env-file path]
  mcp-docker start         [--main] [--compose-file path] [--env-file path]
  mcp-docker stop                   [--compose-file path] [--env-file path]
  mcp-docker restart       [--main] [--compose-file path] [--env-file path]
  mcp-docker pull          [--main] [--compose-file path] [--env-file path]
  mcp-docker rotate-secret [--main] [--compose-file path] [--env-file path]
  mcp-docker setup-tls
  mcp-docker register [--agent <csv>|all] [--server <csv>|all] [--compose path] [--env-file path] [--external path] [--profile path] [--interactive] [--yes] [--dry-run] [--prune]
  mcp-docker skill <list|status|install|uninstall> [--agent <csv>|all] [--skill <csv>|all] [--dry-run] [--yes] [--force]
  mcp-docker instruction <configure|status|link|repair> [options]
  mcp-docker reviewgate validate --record <path> --repo <owner/repository> --pr <number> --head-sha <sha>
  mcp-docker conformance (--all [--env-file path] | --url <MCP endpoint>) [--token-env <環境変数名>] [--resource-uri <URI>] [--wait-for-update] [--require-no-buffering]
  mcp-docker version
  mcp-docker --version
  mcp-docker -v

register に何も引数を指定せず TTY から実行した場合は対話モードで起動します
（agent と MCP サーバーを番号入力で複数選択できます）。
```

---

## ステップ 1: dry-run で登録計画を確認

```bash
./bin/mcp-docker register --dry-run
```

**期待出力例（サーバーが 3 件の場合）:**
```
claude の dry-run 計画:
- 既存登録確認: claude mcp list
- review-raven:
  - 既存登録があれば削除: claude mcp remove --scope user review-raven
  - 追加: claude mcp add --transport http --scope user review-raven http://127.0.0.1:8080/mcp/review-raven
- playwright:
  - 既存登録があれば削除: claude mcp remove --scope user playwright
  - 追加: claude mcp add --transport http --scope user playwright http://127.0.0.1:8080/mcp/playwright
copilot の dry-run 計画:
...
codex の dry-run 計画:
...
antigravity の dry-run 計画:
...
```

**確認ポイント:**
- [ ] 各エージェントの計画が出力される
- [ ] `--compose docker-compose.yml` からサーバー一覧が正しく読み込まれる
- [ ] URL が `http://127.0.0.1:8080/mcp/<name>` 形式になっている

---

## ステップ 2: Claude Code への登録確認

> **前提:** `claude` CLI がインストールされていること (`claude --version`)

### 2-1. 登録前の状態確認

```bash
claude mcp list
```

**記録:** 登録前のサーバー一覧をメモしておく。

### 2-2. 登録実行

```bash
./bin/mcp-docker register --agent claude --yes
```

**期待動作:**
- 既存の同名サーバーがあれば削除してから追加
- エラーなく完了する

### 2-3. 登録後の確認

```bash
claude mcp list
```

**確認ポイント:**
- [ ] `github`、`review-raven`、`playwright` が一覧に表示される
- [ ] `transport: http` で登録されている

### 2-4. Claude Code で実際に MCP 接続確認

```
Claude Code を起動 → /mcp または Tools メニューで MCP サーバー一覧を確認
```

**確認ポイント:**
- [ ] `github` サーバーが緑（接続済み）で表示される
- [ ] `review-raven` サーバーが緑で表示される

---

## ステップ 3: GitHub Copilot CLI への登録確認

> **前提:** `gh` CLI + `gh copilot` 拡張がインストールされていること

### 3-1. 登録前の状態確認

```bash
gh copilot -- mcp list
```

### 3-2. 登録実行

```bash
./bin/mcp-docker register --agent copilot --yes
```

### 3-3. 登録後の確認

```bash
gh copilot -- mcp list
```

**確認ポイント:**
- [ ] `github`、`review-raven`、`playwright` が一覧に表示される

---

## ステップ 4: Codex への登録確認

> **前提:** `codex` CLI がインストールされていること (`codex --version`)

### 4-1. 登録前の状態確認

```bash
codex mcp list
```

### 4-2. 登録実行

```bash
./bin/mcp-docker register --agent codex --yes
```

### 4-3. 登録後の確認

```bash
codex mcp list
```

**確認ポイント:**
- [ ] `github`、`review-raven`、`playwright` が一覧に表示される

---

## ステップ 5: Antigravity CLI への登録確認

> **前提:** `agy` CLI がインストールされていること (`agy --version`)。`agy mcp` サブコマンド対応のため **v1.1.16 以降** が必要です。

### 5-1. 登録前の状態確認

```bash
agy mcp list
```

**記録:** 登録前のサーバー一覧をメモしておく（未登録時は `No MCP servers configured.`）。

### 5-2. 登録実行

```bash
./bin/mcp-docker register --agent antigravity --yes
```

### 5-3. 登録後の確認

```bash
agy mcp list
```

または `cat ~/.gemini/config/mcp_config.json` で直接ファイルを確認するか、`agy` 起動後に `/mcp` コマンドで確認する。

**確認ポイント:**
- [ ] `github`、`review-raven`、`playwright` が一覧に表示される

---

## ステップ 6: 全エージェントまとめて登録

```bash
./bin/mcp-docker register --yes
```

**確認ポイント:**
- [ ] claude・copilot・codex・antigravity すべてにエラーなく登録される
- [ ] 重複登録しても正常終了する（冪等性）

---

## ステップ 7: external サーバーの追加確認

`config/mcp-external.yml` にサーバーを追記して動作確認する。

```yaml
# config/mcp-external.yml 追記例
servers:
  - name: my-custom-server
    url: http://127.0.0.1:9090/mcp
```

```bash
./bin/mcp-docker register --dry-run
```

**確認ポイント:**
- [ ] `my-custom-server` が dry-run 計画に含まれる

---

## エラーケース確認

| シナリオ | 実行コマンド | 期待動作 |
|---------|------------|---------|
| docker-compose.yml が存在しない | `./bin/mcp-docker register --compose missing.yml --yes` | エラーで終了 |
| 不明なエージェント | `./bin/mcp-docker register --agent unknown --yes` | エラーで終了 |
| サーバー名の重複 | docker-compose と external に同名サーバーを設定 | エラーで終了 |

---

## チェックリスト（最終確認）

- [ ] ステップ 0: バイナリビルド成功
- [ ] ステップ 1: dry-run 出力が正しい
- [ ] ステップ 2: Claude Code に登録・接続確認
- [ ] ステップ 3: Copilot CLI に登録確認
- [ ] ステップ 4: Codex に登録確認（任意）
- [ ] ステップ 5: Antigravity CLI に登録確認
- [ ] ステップ 6: 全エージェント一括登録・冪等性確認
- [ ] ステップ 7: external サーバー追加確認（任意）

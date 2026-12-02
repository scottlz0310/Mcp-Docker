# Mcp-Docker — MCP Server Docker 統合環境

review-raven・thread-owl をはじめとする複数の MCP サーバーを Docker で常駐させ、OAuth 2.0 認証を一元化して各 CLI から統一的に利用する環境。

## アーキテクチャ

```
CLI（Claude CLI / GitHub Copilot CLI / Codex CLI / Antigravity CLI）
  ↓ HTTP  127.0.0.1:8080
mcp-gateway  ← OAuth 2.0 認証・ルーティング
  ├── /mcp/review-raven    → review-raven        [OAuth 必須]
  └── /mcp/thread-owl      → thread-owl          [OAuth 必須]
```

### 設計思想：認証の一元化

各 CLI の MCP 設定にはトークン値ではなく `http://127.0.0.1:8080/<path>` という URL のみを書く。
OAuth フローは mcp-gateway コンテナ内で完結するため、CLI の起動方法に関わらず認証が安定する。

## サービス構成

| サービス | イメージ | ポート | 説明 |
|---|---|---|---|
| `mcp-gateway` | `ghcr.io/scottlz0310/mcp-gateway:latest` | 8080（ホスト公開） | OAuth ゲートウェイ |
| `review-raven` | `ghcr.io/scottlz0310/review-raven:main` | 8083（内部のみ） | 専用App名義のレビュー対応（reviewed-side） |
| `thread-owl` | `ghcr.io/scottlz0310/thread-owl:latest` | 3000（内部のみ） | PR レビューキュー・レビュー投稿（reviewer-side） |

`review-raven`・`thread-owl` はホストに直接公開されません。
すべて mcp-gateway（ポート 8080）経由でアクセスします。


## クイックスタート

### 前提条件

- Docker 20.10+
- 対象 owner にインストール済みの GitHub App
- GitHub App の Client ID / Client Secret / Installation ID / 秘密鍵

### セットアップ

```bash
# 1. リポジトリクローン
git clone https://github.com/scottlz0310/Mcp-Docker.git
cd Mcp-Docker

# 2. 環境ファイル作成（秘密を含まない PC 固有の設定用）
cp .env.template .env

# 3. 資格情報を環境変数で渡す（推奨。環境変数を使わない場合に限り、同じ変数名で .env に書いても動きます）:
#   OAUTH_CLIENT_ID                  (ユーザー認可用 GitHub App Client ID)
#   OAUTH_CLIENT_SECRET              (ユーザー認可用 GitHub App Client Secret)
#   REVIEW_RAVEN_GITHUB_APP_ID / REVIEW_RAVEN_GITHUB_APP_INSTALLATION_ID / REVIEW_RAVEN_GITHUB_APP_OWNER
#   REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64 / REVIEW_RAVEN_PROXY_SECRET（必ず保管庫から環境変数へ注入）
# 例: Bitwarden に env:<変数名> の項目（カスタムフィールド value に値）を作り、dsx-env で注入する
# 置き場の考え方は docs/github-app-setup.md の「資格情報の置き場」を参照
# ※ review-raven の App 秘密鍵・proxy 共有鍵は、.env から mcp-docker へ読みません。未設定なら停止・起動前に検証で失敗します。
# ※ review-raven では OAuth を mcp-gateway が一元管理します。
# ※ GITHUB_CLIENT_ID / GITHUB_CLIENT_SECRET の個別設定は不要です。
# ※ 新規設定には canonical 名の OAUTH_* を使用してください。

# 4. mcp-docker CLI をインストール（または go build -o ./bin/mcp-docker ./cmd/mcp-docker）
go install github.com/scottlz0310/mcp-docker/v3/cmd/mcp-docker@latest

# 5. 全サービス起動
mcp-docker start
```

### GitHub App 登録

review-ravenは標準Composeで専用Appを使います。[専用Appの資格情報・運用](docs/review-raven-app-auth.md)を参照してください。`COMPOSE_FILE`の手動指定は不要です。`mcp-docker`は既定で標準Composeを選択し、設定検証後に起動・再起動します。review-ravenの既定イメージは専用App対応を公開済みの`:main`です。

2026-11-01の利用者決定により、認証付き内部連携は廃案とし専用route・設定・token発行手順を撤去しました。各GitHub Appの投稿者検証、Squirrelの同一PC公開JSON、既存queue/review statusを使う現行運用を維持します。

mcp-gateway 経由で接続するには GitHub App が必要です。要点：

- Homepage URL / Callback URL のベースは gateway の公開 URL と一致させる（解決順: `MCP_GATEWAY_PUBLIC_URL` → 旧名 `MCP_GATEWAY_BASE_URL` → 既定 `http://127.0.0.1:8080`）
- Callback URL は `<PUBLIC_URL>/callback` と `<PUBLIC_URL>/device_callback` の 2 本を登録する
- 作成後に Client secret を生成し、環境変数の `OAUTH_CLIENT_ID` / `OAUTH_CLIENT_SECRET` に設定する（推奨。環境変数を使わない場合に限り、`.env` に同じ変数名で書いても動く）

`github-mcp` と gateway の `/mcp/github` route は撤去した（reviewed rev44・reviewer rev30 は GitHub MCP に依存しない）。この App は、ログイン（ユーザー認可）にだけ使うので、Installation ID・秘密鍵・`GITHUB_APP_ID` は gateway に渡しません。

画面遷移・入力フィールド・Permissions の詳細は **[docs/github-app-setup.md](docs/github-app-setup.md)** を参照してください。

> GitHub OAuth App から移行する場合は、環境変数の `OAUTH_CLIENT_ID` / `OAUTH_CLIENT_SECRET` を GitHub App の値に置き換えます（`.env` に旧い値が残っていれば、削除します。環境変数が入っていない実行で、旧い値が使われるため）。既存 `.env` の旧 `GITHUB_MCP_CLIENT_ID` / `GITHUB_MCP_CLIENT_SECRET` は `mcp-docker` 実行時の移行フォールバックとしてのみ読み取られ、gateway へ旧名のまま渡されません。

### ローカル HTTPS (TLS)

`mcp-docker setup-tls`（Windows）で mkcert による証明書生成と `.env` の自動構成（`MCP_GATEWAY_PUBLIC_URL` / TLS 証明書パス / `NODE_EXTRA_CA_CERTS`）を行い、gateway を HTTPS で公開できます。

切替後は **GitHub App の Homepage URL / Callback URL の更新（GitHub Web UI での手作業）** と `mcp-docker restart` / `mcp-docker register --agent all --yes` が必要です。手順は [docs/github-app-setup.md](docs/github-app-setup.md) を参照してください。


## CLI 統合

### Primary: CLI 登録（推奨）

CLI 登録に対応しているエージェント（Claude CLI / GitHub Copilot CLI / Codex CLI / Antigravity CLI）は、`mcp-docker register` で mcp-gateway の HTTP エンドポイントを直接登録できます。

> **前提条件:**
> 対象エージェントの CLI コマンド（`claude`, `gh`, `codex`, `agy`）が実行環境の PATH に配置されている必要があります。
> 特に Antigravity CLI は `agy mcp` コマンドが追加された **v1.1.16 以降** が必要です（旧バージョンでは直接設定ファイル I/O へのフォールバックは行われません）。

MCP `2026-07-28` 未対応の agy から modern upstream に接続する場合は、既定無効の `GATEWAY_LEGACY_ADAPTER_ENABLED` を使用します。有効化の前提・登録・撤去手順は [agy 向け過渡期アダプタ](docs/agy-legacy-adapter.md) を参照してください。

```bash
# 事前に mcp-docker start で mcp-gateway を起動

# 対話的に agent / MCP サーバーを選択（TTY 環境）
mcp-docker register

# 個別の CLI へ登録
mcp-docker register --agent claude      --yes
mcp-docker register --agent copilot     --yes
mcp-docker register --agent codex       --yes
mcp-docker register --agent antigravity --yes

# 4 種類まとめて登録
mcp-docker register --agent all         --yes
```

`mcp-docker register` を引数なしで実行すると、TTY であれば agent と MCP サーバーを番号入力で複数選択できます。`--interactive`, `--agent`, `--server`, `--profile`, `--yes`, `--dry-run` のいずれかを渡した場合は **暗黙的な対話モードには入らず**、フラグの内容に従って実行します（`--interactive` 明示時はそのまま対話モードに入ります）。`.env` の `MCP_GATEWAY_PUBLIC_URL` / `MCP_GATEWAY_BASE_URL` / `MCP_GATEWAY_PORT` も実環境変数のフォールバックとして参照されます（`--env-file` で明示指定可）。

```bash
# 例: claude と antigravity に review-raven / thread-owl だけ登録（非対話）
mcp-docker register --agent claude,antigravity --server review-raven,thread-owl --yes
```

#### 登録プロファイル（agent ごとに登録するサーバーを宣言する）

MCP サーバーは、登録数が増えるほど攻撃面が広がり、tool 定義を常時ロードする CLI ではコンテキストも消費します。役割（reviewer / reviewed など）ごとに、必要な MCP だけを載せるために、[`config/mcp-profiles.yml`](config/mcp-profiles.yml) で、agent ごとに登録するサーバーを宣言できます。手作業で外した登録が、次の `mcp-docker register --agent all --yes` で戻ることもなくなります。

```yaml
version: 1
agents:
  claude: [review-raven, thread-owl]
  copilot: [review-raven, thread-owl]
  codex: [review-raven, thread-owl]
  antigravity: [review-raven, thread-owl]
```

既定の宣言は、どの CLI も実装役・レビュー役を取り替えられる設計のため、全 CLI を同一の最小構成（review-raven + thread-owl）にしています。github は載せません（汎用の git / repo 操作は gh CLI と git で行います）。

| 場面 | 動作 |
|---|---|
| `--server` を指定しない（`mcp-docker register --agent all --yes` など） | 宣言のある agent には、**宣言されたサーバーだけ**を登録する。宣言のない agent は、従来どおり定義の全サーバー |
| `--server` を指定する、または対話モードで選ぶ | その指定が優先され、プロファイルは使わない（全 agent に同じサーバーを登録する） |
| プロファイルのファイルが無い | 従来どおり（全 agent × 全サーバー）。`--profile <path>` で明示したファイルが無い場合はエラー |
| 定義にない名前、不明な agent 名、形式の誤り | 登録や prune の前に、エラーで止まる（誤記で、意図しない登録や削除をしないため） |

サーバー名は、定義（`docker-compose.yml` の `ROUTE_<NAME>` を小文字にしたもの、`config/mcp-external.yml` の `name`）にある名前を指定します。何も登録しない agent は `<agent>: []` と書きます（値を空にしただけの `<agent>:` はエラーです）。`--profile <path>` で、別のファイルを使えます。

```bash
# プロファイルどおりの登録計画を確認（実行しない）
mcp-docker register --agent all --dry-run
```

#### stale エントリの削除（prune）

route の削除や `${VAR:+...}` の変数未設定スキップなどで定義ファイル（compose/external）から外れたエントリは、登録だけでは agent 設定に残り続けます。`--prune` を指定すると、**gateway 配下（`http://127.0.0.1:<port>/...` または `MCP_GATEWAY_PUBLIC_URL` 配下）の URL を持ち、かつ定義ファイル（compose/external）に含まれない**既存登録を削除候補として提示・削除します。なお、`--server` で特定のサーバーのみに絞り込んで登録を実行した場合でも、定義ファイルに存在するサーバーであれば削除候補にはなりません（誤削除を防ぐための安全側の設計です）。gateway 配下以外の URL や URL を特定できないエントリ（mcp-docker 管理外の可能性があるもの）は候補に含めません。

**プロファイルに宣言された agent** では、`--prune` の候補が広がります。**gateway 配下で、プロファイルにない登録**（定義にはあるが、その agent には載せないと宣言したサーバーを含む）も、削除候補になります。今回の実行で登録するサーバー（`--server` の指定）は、同じ実行の prune で消しません。宣言のない agent と、プロファイルが無い場合は、従来どおりです。gateway 配下ではない登録（stdio のサーバー、claude.ai のコネクタ、他の URL）は、どの場合も削除せず、`--dry-run` で「管理対象外の登録」として**名前だけ**一覧します（URL は、認証情報を含み得るため、表示しません）。

```bash
# 候補の確認だけ（削除しない）
mcp-docker register --agent claude --dry-run --prune

# 候補一覧を表示し y/N 確認のうえ削除
mcp-docker register --agent claude --prune

# 確認なしで削除（自動化向け）
mcp-docker register --agent all --yes --prune
```

対話モード（`mcp-docker register`）では `--prune` の指定がなくても、登録後に削除候補があれば番号選択で提示します。既定（Enter）は「削除しない」で、削除実行前には必ず対象一覧つきの最終確認が入ります。

リポジトリから直接ビルド・実行する場合：

```bash
# Linux/macOS/Git Bash
go build -trimpath -o ./bin/mcp-docker ./cmd/mcp-docker
./bin/mcp-docker --version
./bin/mcp-docker register --dry-run
./bin/mcp-docker register --agent all --yes
```

Windows のネイティブシェルで実行する場合：

```powershell
go build -trimpath -o .\bin\mcp-docker.exe .\cmd\mcp-docker
.\bin\mcp-docker.exe --version
.\bin\mcp-docker.exe register --dry-run
.\bin\mcp-docker.exe register --agent all --yes
```

ビルド済みバイナリを残したくない場合は `go run` でも同じ登録フローを実行できます：

```bash
go run ./cmd/mcp-docker --version
go run ./cmd/mcp-docker register --dry-run
go run ./cmd/mcp-docker register --agent all --yes
```

`go install` でグローバルツールとしてインストールすることもできます：

```bash
go install github.com/scottlz0310/mcp-docker/v3/cmd/mcp-docker@latest
mcp-docker --version
mcp-docker register --agent all --yes
```

`go install` は GitHub Release のビルド済み成果物ではなく、指定した Go module をローカルでビルドします。バージョン表示は module build info から取得するため、リリース版を指定した場合はそのタグのバージョンが表示されます。GitHub Release の成果物を使う場合は、Release ページから対象 OS のアーカイブを手動でダウンロード・配置してください。

安定版は GitHub Actions の「Prepare Release」で版を指定し、Release bot が作る準備 PR のレビュー・公開許可後にマージします。共通 workflow が同一 SHA のタグ・draft を作り、5種類のクロスビルドと成果物の再取得検証後に公開します。手順は [リリース手順](docs/release-automation.md) を参照してください。従来のタグ push・`tag` / `source_ref` による直接公開は使用しません。

登録対象は以下から読み取ります：

- `docker-compose.yml` の `mcp-gateway.environment.ROUTE_*`
- `config/mcp-external.yml` の外部 MCP サーバー定義

`ROUTE_THREAD_OWL` は `thread-owl`、`ROUTE_REVIEW_RAVEN` は `review-raven` のようにサーバー名へ変換されます。`--yes` を外すと、検出した名前を対話的に変更できます。

### skill の配置（`mcp-docker skill`）

レビュー基盤の skill（`review-raven-thread-owl-cycle` / `thread-owl-pr-reviewer`）は本リポジトリの `skills/` に収蔵し、`mcp-docker` バイナリへ埋め込んでいます。各 CLI エージェントの skill ディレクトリへの配置は `mcp-docker skill` が行うため、手動コピーは不要です。

| クライアント | 配置先 |
|---|---|
| Claude CLI | `~/.claude/skills/` |
| GitHub Copilot CLI | `~/.copilot/skills/` |
| Codex CLI | `~/.codex/skills/` |
| Antigravity CLI | `~/.gemini/config/skills/` |

```bash
# 収蔵している skill の一覧
mcp-docker skill list

# 配置計画の確認（何も書き込まない）
mcp-docker skill install --dry-run

# 全クライアントへ配置（冪等・再実行可）
mcp-docker skill install --yes

# 配置済みが最新かどうかの確認
mcp-docker skill status

# 対象を絞る
mcp-docker skill install --agent claude,codex --skill thread-owl-pr-reviewer --yes
```

配置先には `.mcp-docker-skill.json`（source ハッシュ・配置時の mcp-docker バージョン・カタログ revision・配置日時）を書き出します。`mcp-docker skill status` はこれと skill 本体のハッシュ・revision を突き合わせ、次のいずれかを報告します。

| 状態 | 意味 |
|---|---|
| `最新` | 収蔵内容と一致 |
| `古い` | mcp-docker が配置したが、その後 `skills/` が更新された |
| `バイナリが古い` | 配置済みのほうが新しい。実行中バイナリの埋め込みが古いため、install すると巻き戻る |
| `ローカル改変あり` | 配置後に配置先で編集された |
| `管理外` | `.mcp-docker-skill.json` がない（手動コピー等）。上書きには確認が入る |
| `未配置` | まだ配置されていない |

`管理外` の配置を上書きする場合、`バイナリが古い` 配置を巻き戻す場合、`skill uninstall` で削除する場合は確認プロンプトが入ります（`--yes` で省略）。

#### skill の revision

`skills/catalog.json` が skill ごとの revision を持ちます。内容ハッシュは一致するかしか答えられないため、**配置済みと実行中バイナリのどちらが新しいかはこの revision で判定します**。

```json
{
  "skills": {
    "review-raven-thread-owl-cycle": { "revision": 1 }
  }
}
```

`skills/<name>/` を変更したら `catalog.json` の revision も上げてください。更新忘れは CI（`scripts/check-skill-revision.sh`）が検出して落とします。revision を記録していない古い配置（revision 導入前）は方向を判定できないため、従来どおり `古い` として扱います。

配置先にユーザーが置いたファイルは mcp-docker の管理対象外として扱い、更新でも削除でも残します（隠しファイル・隠しディレクトリを含む）。

- `skill install`: カタログのファイルのみを書き込み、マニフェストに記録した旧ファイルのみを削除します。ユーザーファイルがあっても `最新` 判定は変わらず、再実行はスキップされます
- `skill uninstall`: マニフェスト記録ファイルのみを削除し、ユーザーファイルが残る場合はディレクトリごと残します。ディレクトリごと削除するには `--force` を指定してください
- `skill uninstall` は既定では `管理外` の配置を削除しません（`--force` が必要）

skill 本体を変更する場合は `skills/<name>/SKILL.md` を編集し、`skills/catalog.json` の revision を上げてから、`mcp-docker skill install --yes` で再配置してください。

#### reviewed-side 完了記録の検証

レビュー完了後の `review-raven-thread-owl-cycle` は、固定したPR・HEAD・skill revision・required checksを含む完了記録を作成し、次のコマンドで検証します。`--head-sha` には直前に再取得した現在のPR HEADを渡してください。これはマージ操作を行わず、記録と埋め込みskillの整合性だけを検証します。

```bash
mcp-docker reviewgate validate \
  --record <completion-record.json> \
  --repo <owner/repository> \
  --pr <number> \
  --head-sha <sha>
```

### ユーザー instruction source の配置（`mcp-docker instruction`）

各 CLI に共通の instruction 本文は、リポジトリへコピーせずユーザー管理の source of truth から参照できます。`mcp-docker instruction` は source のパスと `symlink` 方式だけをユーザー設定へ保存し、各 CLI のユーザー単位の入口へリンクします。

| クライアント | instruction 入口 |
|---|---|
| Claude CLI | `~/.claude/CLAUDE.md` |
| GitHub Copilot CLI | `~/.copilot/copilot-instructions.md` |
| Codex CLI | `~/.codex/AGENTS.md` |
| Antigravity / Gemini CLI | `~/.gemini/GEMINI.md` |

```bash
# source を設定（本文は読み込まず、パスだけを保存）
mcp-docker instruction configure --source "C:\path\to\user-instructions.md"

# 配置計画を確認してからリンクを作成
mcp-docker instruction link --dry-run
mcp-docker instruction link --yes

# 状態確認と修復
mcp-docker instruction status
mcp-docker instruction repair --yes
```

`status` は source の正規化済みパス、source の存在状態、配置先の状態、`symlink` などの link type、symlink の target を表示します。source が移動・削除されても、`status` は `[見つかりません]` として配置状態を確認できます。`link` は、異なる symlink、壊れた symlink、通常ファイルが既にある場合に、確認後 `<配置先>.mcp-docker-backup-<UTC timestamp>` へバックアップを作成し、配置先を staging へ移して実体を再確認してから作成専用の symlink を作成します。置換直前または staging 後に配置先が別の通常ファイル・symlink・ディレクトリへ変化した場合は置換せず、競合した配置を復元または staging に保全します。同一リンクは冪等にスキップし、source と配置先が symlink / ハードリンク経由で同じ実体を指す場合は拒否します。`repair` は壊れた symlink または別 source への symlink だけを修復し、通常ファイルや未配置の入口は保護します。`--dry-run` はファイルを書き換えません。symlink 作成に失敗した場合の通常ファイルへのコピー・フォールバックも行いません。source へ追加するレビュー完了待機ルールと責務分担は [docs/instruction-source.md](docs/instruction-source.md) を参照してください。

## サービス操作

### `mcp-docker` CLI コマンド

| コマンド | 説明 |
|---|---|
| `mcp-docker check-config [--main]` | 資格情報と Compose 定義を検証（秘密値を表示しない） |
| `mcp-docker start [--main]` | 全サービス起動（`--main` は取得済み開発版イメージを pull なしで起動） |
| `mcp-docker stop` | 全サービス停止（旧構成の孤立コンテナ・非アクティブ profile 含む） |
| `mcp-docker restart [--main]` | 事前検証後に停止・再起動 |
| `mcp-docker pull [--main]` | 全サービスイメージ取得（`--main` は `:main` イメージ取得） |
| `mcp-docker rotate-secret [--main]` | 事前検証後に停止し、`config.yaml` のみ削除（`tokens.db` 保持）して再起動 |
| `mcp-docker setup-tls` | Windows ホスト上に TLS 証明書と CA をセットアップし、`.env` を更新 |
| `mcp-docker conformance --all` | thread-owl / review-raven route の MCP `2026-07-28` conformance 一括検証 |
| `mcp-docker register` | 対話的またはフラグ指定で IDE/CLI へ MCP サーバーを登録 |
| `mcp-docker skill <list\|status\|install\|uninstall>` | 収蔵 skill の一覧・状態確認・各 CLI への配置・削除 |
| `mcp-docker instruction <configure\|status\|link\|repair>` | ユーザー管理 instruction source の設定・リンク配置・状態確認・修復 |
| `mcp-docker reviewgate validate` | reviewed-side 完了記録のローカル契約検証 |

コンテナ状態確認・ログ閲覧・開発用コマンドは標準ツールを直接実行します：

| コマンド | 説明 |
|---|---|
| `docker compose ps` | 全コンテナ状態一覧 |
| `docker compose logs -f mcp-gateway` | mcp-gateway ログ表示 |
| `go test ./...` | Go CLI テスト |
| `golangci-lint run ./...` | Go 静的解析 |
| `bash scripts/lint-shell.sh` | シェルスクリプト Lint（shellcheck） |
| `bats tests/shell/*.bats` | シェルスクリプトテスト（BATS） |

### HTTP エンドポイント

| URL | サービス | 認証 |
|---|---|---|
| `http://127.0.0.1:8080/mcp/review-raven` | review-raven | OAuth 必須 |
| `http://127.0.0.1:8080/mcp/thread-owl` | thread-owl | OAuth 必須 |
| `http://127.0.0.1:8080/health` | mcp-gateway | なし |

疎通確認：

```bash
docker compose ps
curl -i http://127.0.0.1:8080/health
```

MCP `2026-07-28` の protocol negotiation と実 route を検証する場合は、gateway-issued Bearer token を
環境変数へ設定して conformance suite を実行する。token 値を command line へ渡さないこと。

```powershell
$env:MCP_E2E_BEARER_TOKEN = "<gateway-issued bearer token>"
mcp-docker conformance --all
```

legacy `initialize` の拒否、subscription notification、resource-bridge-cli / squirrel-notifier の
実機受け入れ手順は [MCP 2026-07-28 conformance 検証](docs/mcp-2026-07-28-conformance.md) を参照。

ポートを変更する場合：

```bash
# .env または環境変数で設定
MCP_GATEWAY_PORT=18080 mcp-docker start
```

## Cloudflare Remote MCP（直接接続）

Cloudflare MCP（`https://mcp.cloudflare.com/mcp`）は自身で OAuth AS を持つ公開エンドポイントです。
MCP クライアントが直接 OAuth 認可を行うため、gateway 経由にする必要はありません。

### セットアップ

`config/mcp-external.yml` のコメントを解除して `mcp-docker register` で登録できます：

```yaml
servers:
  - name: cloudflare
    url: https://mcp.cloudflare.com/mcp
    # tokenEnv: CLOUDFLARE_API_TOKEN  # Codex のみ: 静的 API トークンを使う場合に追加
```

> **注意**: `tokenEnv` を含むエントリは Claude / Copilot / Antigravity CLI では登録がスキップされます（シークレットをヘッダーとして保存しない設計のため）。これらのクライアントは `tokenEnv` なしの URL のみを登録し、OAuth フローで直接認証します。

または各 IDE / CLI に直接 URL を設定します：

```json
{
  "mcpServers": {
    "cloudflare": { "url": "https://mcp.cloudflare.com/mcp" }
  }
}
```

初回アクセス時に MCP クライアントが Cloudflare の OAuth 認可フローを開始します。

## イメージのカスタマイズ

| 環境変数 | 既定値 | 説明 |
|---|---|---|
| `GITHUB_MCP_GATEWAY_IMAGE` | `ghcr.io/scottlz0310/mcp-gateway:latest` | ゲートウェイイメージ |
| `REVIEW_RAVEN_IMAGE` | `ghcr.io/scottlz0310/review-raven:main` | 専用App認証対応のreview-raven イメージ |
| `THREAD_OWL_IMAGE` | `ghcr.io/scottlz0310/thread-owl:latest` | thread-owl イメージ |

```bash
REVIEW_RAVEN_IMAGE=ghcr.io/scottlz0310/review-raven:v0.12.0 mcp-docker start
```

## トラブルシューティング

### コンテナが起動しない

```bash
docker compose ps                # コンテナ状態確認
docker compose logs mcp-gateway  # mcp-gateway ログ
```


### CLI から接続できない

1. mcp-gateway が起動しているか確認（`docker compose ps`）
2. ポート確認（デフォルト 8080）
3. CLI の MCP サーバー設定 URL が `http://127.0.0.1:8080/mcp/review-raven` 等になっているか確認
4. OAuth フローが完了しているか確認（ブラウザで `http://127.0.0.1:8080/health` にアクセス可能か）

### タイムアウト

デフォルトの HTTP タイムアウトは 30 秒。複雑な操作では `--timeout` の調整が必要な場合があります。

### 撤去した github-mcp の残り

`github-mcp` を撤去する前のスタックには、`mcp-github` コンテナと `mcp-docker_github-mcp-cache` ボリュームが残ることがある。コンテナは `mcp-docker start`（`--remove-orphans`）で除去される。ボリュームは次で手動削除する：

```bash
docker volume rm mcp-docker_github-mcp-cache
```

コンテナと実 route の疎通確認には `docker compose ps` および `mcp-docker conformance --all` を使用してください。

### mcp-gateway トークンストア / 監査ログボリューム（`mcp-gateway-data`）

`mcp-gateway` はブラウザ認証後に取得した OAuth トークンを `/data/tokens.db` に永続化します。
OAuth 監査ログは `/data/logs/auth-audit.jsonl` に JSON Lines 形式で保存します。
どちらも `mcp-gateway-data` volume 配下に置かれるため、コンテナ再作成後も保持されます。
このファイルは **検証済み OAuth トークンのキャッシュ**であり、GitHub 認証情報（PAT）そのものではありません。

ボリューム情報確認（Mountpoint 等のメタデータ）：

> ボリューム名のプレフィックスは Compose プロジェクト名（デフォルト: ディレクトリ名）に依存します。
> まず `docker volume ls | grep mcp-gateway-data` で実際のボリューム名を確認してください。

```bash
# 実際のボリューム名を確認
docker volume ls | grep mcp-gateway-data

# メタデータを表示（上記で確認した名前を使用）
docker volume inspect <実際のボリューム名>
```

認証状態のリセット（再認証が必要な場合）：

```bash
# 実際のボリューム名を確認してから削除
docker compose down
docker volume ls | grep mcp-gateway-data
docker volume rm <実際のボリューム名>
docker compose up -d
```

**セキュリティ注意事項**:
- `mcp-gateway-data` ボリュームは `mcp-gateway` コンテナ専用です。他のサービスには公開しないでください。
- ボリュームパスやトークンファイルの内容を CLI 設定に含めないでください。CLI へは `http://127.0.0.1:8080/mcp/review-raven` 等の URL のみを記載します。

## ディレクトリ構成

```
Mcp-Docker/
├── cmd/
│   └── mcp-docker/             # CLI エントリポイント（スタック運用・登録・skill・instruction・conformance）
├── internal/
│   ├── compose/                # docker-compose.yml の ROUTE_* 抽出
│   ├── conformance/            # MCP 2026-07-28 実route検証
│   ├── external/               # config/mcp-external.yml 読み込み
│   ├── instruction/            # instruction source リンク管理
│   ├── profile/                # config/mcp-profiles.yml 解析
│   ├── register/               # Claude / Copilot / Codex / Antigravity adapter
│   ├── reviewgate/             # reviewed-side 完了記録の契約検証
│   ├── skill/                  # skill カタログと各 CLI への配置
│   └── stack/                  # 安全な .env ローダー・スタック運用・rotate-secret・setup-tls
├── skills/                     # skill の収蔵先（バイナリへ埋め込み）
│   ├── review-raven-thread-owl-cycle/
│   └── thread-owl-pr-reviewer/
├── docker-compose.yml          # メインの Compose 定義
├── config/
│   ├── mcp-external.yml        # 外部 MCP サーバー定義
│   └── mcp-profiles.yml        # agent ごとの登録プロファイル
├── scripts/
│   ├── setup-tls.ps1           # Windows ローカル HTTPS (TLS) セットアップ
│   ├── check-skill-revision.sh # skill revision 更新チェック（CI）
│   ├── lint-shell.sh           # シェルスクリプト Lint（shellcheck）
│   └── verify-release-assets.sh # リリース成果物検証（CI）
├── docs/
│   ├── SECURITY_PATCHES.md     # セキュリティ対応履歴
│   ├── e2e-runbook-mcp-docker-cli.md  # CLI E2E 確認手順
│   ├── mcp-2026-07-28-conformance.md   # 横断protocol conformance手順
│   └── archives/               # 旧設計メモ・検証ログ
├── tests/
│   ├── powershell/             # Pester テスト
│   └── shell/                  # BATS シェルテスト
```

## セキュリティ

- 資格情報（Client Secret・App ID など）はコンテナ外の環境変数で管理することを推奨します（例: Bitwarden と dsx-env）。環境変数を使わない場合に限り、`.env` に書いても動きます（環境変数が優先されます。両方に書くと、環境変数が入っていない実行で `.env` の旧い値が使われるので、避けてください）
- `.env` ファイルは `.gitignore` で除外済みです
- `.env` をコミットしないでください
- トークンスコープ要件・Fine-grained PAT の詳細は [SECURITY.md](SECURITY.md) を参照
- セキュリティパッチ・CVE 対応履歴は [docs/SECURITY_PATCHES.md](docs/SECURITY_PATCHES.md) を参照

## 関連リソース

- [docs/architecture-review-platform.md](docs/architecture-review-platform.md) — review platform における Mcp-Docker の責務・責務境界
- [mcp-gateway](https://github.com/scottlz0310/mcp-gateway) — OAuth ゲートウェイ
- [review-raven](https://github.com/scottlz0310/review-raven) — レビュー対応自動化 MCP（reviewed-side）
- [CHANGELOG.md](CHANGELOG.md) — リリース履歴・破壊的変更

## ライセンス

MIT License — see [LICENSE](LICENSE)

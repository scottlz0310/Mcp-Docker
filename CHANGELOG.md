# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [3.0.0] - 2026-12-02

### Added

- `mcp-docker` CLI に補助運用サブコマンド（`rotate-secret` / `setup-tls`）および `conformance --all`（既定の `thread-owl` / `review-raven` 2 route 一括検証）を追加した（#454）。
- `mcp-docker` CLI にスタック運用ライフサイクル系サブコマンド（`check-config` / `start` / `stop` / `restart` / `pull`、`--main` オプション含む）と共通 `.env` ローダー（実環境変数優先・秘密鍵の `.env` 読み込み禁止・`COMPOSE_FILE` 既定固定）を追加した（#454）。

### Changed

- メジャーバージョン `v3.0.0` に合わせて Go モジュールパス・内部 import・`README.md` の `go install` 案内を `github.com/scottlz0310/mcp-docker/v3` へ更新した（`go install github.com/scottlz0310/mcp-docker/v3/cmd/mcp-docker@latest`）。
- `mcp-docker register` が `Makefile` なし単体実行時にも実環境変数優先で `.env`（既定は `--compose` と同階層の `.env`、`--env-file` 指定可）から `MCP_GATEWAY_PUBLIC_URL` / `MCP_GATEWAY_BASE_URL` / `MCP_GATEWAY_PORT` をフォールバック解決するよう改善した（#454）。
- `lefthook.yml` の pre-push フックおよび各種ドキュメント・案内メッセージを `mcp-docker` CLI と標準ツールコマンド（`docker compose`, `go test`, `golangci-lint`, `bash scripts/lint-shell.sh`, `bats`）へ移行した（#454）。

### Fixed

- `internal/skill/client_binary_test.go` の `TestAntigravityBinarySkillPathMatch` が `agy` バイナリ内の先頭マッチのみを比較して文字列配置順に依存していた問題を修正し、全候補の中に定義パスが含まれることを検証するようにした（#451）。

### Removed

- `Makefile`、吸収済み／役割重複スクリプト 5 本（`scripts/check-review-raven-app.sh` / `scripts/health-check.sh` / `scripts/rotate-secret.sh` / `scripts/require-pwsh.sh` / `scripts/verify-mcp-endpoint.js`）、および `Makefile` 検証専用テスト（`internal/compose/make_app_test.go`・`tests/shell/test_scripts.bats` 内の該当ケース）を廃止した。運用コマンドは `mcp-docker` CLI、状態確認・ログ・開発タスクは `docker compose`・Go/Shell 標準コマンドへ移行した（#454）。
- 未使用の `playwright-mcp` サービス定義、`mcp-gateway` の `ROUTE_PLAYWRIGHT` / `depends_on.playwright-mcp`、`internal/stack` および `Makefile` の Playwright 任意起動・`:main` フォールバック処理、`scripts/pull-playwright-main.sh` / `scripts/select-playwright-main-image.sh` を撤去し、現行の 3 サービス構成（`mcp-gateway` / `review-raven` / `thread-owl`）に整理した（#456）。
- CodeQL の既定セットアップ移行に伴い無効化された `.github/workflows/codeql.yml` を削除した（#450）。

## [2.46.0] - 2026-11-18

### Changed

- reviewer skill に、変更した契約・前提からdiff外の利用経路を追う手順と確認記録を追加した。前提変更なし、代表経路での探索終了、再レビューで重大な未確認経路を引き継ぐ条件を明確化した。
- `renovate.json` の `extends` から、中央プリセットで解除済みの非推奨プリセット（`options/automerge`・`options/schedule`・`options/security`）への参照を削除した。スケジュール・待機期間・自動マージ等は中央側で既に解除されているため更新の挙動は変わらず、Dependency Dashboard の警告表示が消える。

## [2.45.0] - 2026-11-04

### Removed

- GitHub MCPを構成から撤去した。`docker-compose.yml`の`github-mcp`サービス（`mcp-github`）・gatewayの`ROUTE_GITHUB`（`/mcp/github`）・`github-mcp-cache`ボリューム、`make`の起動対象、`health-check.sh`の`github-mcp`、`security.yml`の公式イメージscanと対応する`.trivyignore`、`verify-mcp-endpoint.js`の既定URL（review-ravenへ変更）を除いた。reviewed rev44・reviewer rev30はGitHub MCPに依存せず、CLI登録は#435で外し済み。稼働中のスタックでは、`make start-gateway`などの`--remove-orphans`で`mcp-github`が除かれる。`mcp-docker_github-mcp-cache`ボリュームは手動削除する。gatewayへの`GITHUB_APP_*`の受け渡しの撤去は、次の項目を参照。
- gatewayへのGitHub App installation token用の設定を撤去した。gatewayは`upstream_github_app` routeを持たない構成のため、`GITHUB_APP_ID`・`GITHUB_APP_INSTALLATION_ID`・`GITHUB_APP_PRIVATE_KEY_B64`・`GITHUB_API_URL`・`MCP_GATEWAY_INTERNAL_SECRET`/`PORT`をgatewayへ渡さない。`make start-gateway`等の起動前検証（`check-github-app-config`）からも外した。あわせて、`make github-app-key-b64`・`make verify-github-app-key`と各スクリプト・bats、`gateway-credentials-check`サービス（`diagnostics`プロファイル）、`make health-check-quick`、`health-check.sh`の`--with-api`/`--no-api`と資格情報診断を廃止した。`docs/github-app-setup.md`は、installation/秘密鍵/ローテーションの節を除き、ログイン用Appの手順に絞った。**移行**: gatewayが使うAppはログイン（`OAUTH_CLIENT_ID`/`OAUTH_CLIENT_SECRET`）に引き続き必要なので、App自体は削除しない。秘密鍵の削除、旧Bitwarden項目、稼働中の`config.yaml`の`github_app.private_key`は、運用側で個別に整理する。

### Changed

- `config/mcp-profiles.yml`を、全CLI（claude/copilot/codex/antigravity）で同一の最小構成（review-raven + thread-owl）に変更した。githubはCLI登録から外す。どのCLIも実装役・レビュー役を取り替えられる設計のため、役割ではなく全CLI共通とした。再登録時、宣言のなかったcopilot/antigravityは、従来の「全サーバー」から宣言どおりの2サーバーになる。`register --prune`でclaude/antigravityの既存のgithub登録が削除候補になる（実行前に`--dry-run`で確認）。`register`はCLI側のOAuth資格情報を外すため、実行後は各CLIで`/mcp`による再認証が要る。gateway routeとgithub-mcpサービスの撤去は、上の「Removed」を参照。
- ログイン用 GitHub App の権限を、`Metadata`（Read-only）だけにする手順へ直した（`docs/github-app-setup.md`・`.env.template`）。従来は Contents・Issues・Pull requests・`Email addresses` を推奨していたが、gateway がログインで GitHub から読むのは`GET /user`の`login`と`name`だけで、これらは使われない（mcp-gateway#249 と同じ根拠）。`upstream_github_app`・`upstream_provider_token`の route を追加して上流が必要とするときに限り、その分の権限を足す。実機で、権限を`Metadata`のみに縮小した後も OAuth ログインが成功することを確認した。

## [2.44.0] - 2026-11-03

### Added

- review-ravenサービスへ`REVIEW_RAVEN_ENABLE_FOLLOW_UP_ISSUES`を転送する。未設定は`false`で既存の挙動を変えない。有効化には専用App/installationのIssues write権限が別途必要。

### Changed

- reviewed rev44: GitHub MCP（`{GH}`）への依存をreview-ravenへ移行した。PR参照・全件の投稿者metadata・CI宣言は`get_pr_context`、指摘への返信は`reply_to_pr_comment`、follow-up Issueは`create_follow_up_issue` / `get_follow_up_issue`を使う。手順は新reference`follow-up.md`へ置いた。Issue用toolが無い・無効・権限不足のときは`gh`や別routeへ迂回せず、未追跡のまま停止する。`gh`は宣言ファイル（プロジェクトの許可リスト）・CI保護設定・失敗ログのread-onlyと、resolve補完に限る。review-raven v0.12.0以降を先に配備してからskillを配布する（Issue用toolはopt-in）。reviewer rev30は変更しない。

## [2.43.1] - 2026-11-03

### Documentation

- reviewed-side skill rev43で通常購読20分を入口/R-22へ明示し、現在値確認10秒・shellの返却待ちと区別する。timeout後は未完了なら公開JSONを必ず確認し、既存上限内で再enqueueせず再購読する。

- 横断の責務・API/skill適用順・過去の実機検証をreviewers-forestへ統合し、Compose/登録/instruction固有の契約と旧文書の参照入口を維持する。

## [2.43.0] - 2026-11-03

### Fixed

- reviewer rev30は`get_pr(includePatch: false)`でmetadataを取得し、完全diffを固定base/head SHAの隔離環境から取得する。patch省略を空diffと誤認せず、未対応APIでは停止する。thread-owl #291対応APIを先に配備してからskillを配布する。reviewed rev42は維持する。

## [2.42.0] - 2026-11-02

### Fixed

- reviewer中断を通常完了から分離する両skill契約を追加した。専用停止通知高々1回、開始時attempt固定、ローカル実内容/改行環境差異の分類、結果不明時の再送禁止、stopped受信時の待機停止を定義する。reviewed rev42 / reviewer rev29。thread-owlの停止通知APIを先に配備し、その後にskillを配布する。

## [2.41.0] - 2026-11-02

### Fixed

- 両レビューskillをreader契約v2へ揃え、投稿者許可とCI skip宣言を現在のbase branch先頭から読む。PR比較元SHAと宣言用policyBaseShaを分離し、readerのprovenance・書込み前/終端の参照一致を確認する。reviewed rev41 / reviewer rev28。公開・配備は両readerの対応版と揃える。

## [2.40.0] - 2026-11-01

### Added

- reviewed側skill rev40に、必要なPR説明本文更新を専用Appのget_pr_description / update_pr_descriptionで行う契約を追加した。期待HEAD/hash・実取得identity・読戻しを確認し、結果不明時は再試行や別経路の更新をせず停止する。通常レビューに本文編集は強制しない。

## [2.39.0] - 2026-11-01

### Fixed

- thread-owlのコンテナ待受HOSTを明示し、内部連携撤去後もgatewayから通常のMCP endpointへ接続できるようにした。

### Removed

- 廃案となった認証付きレビュー内部連携のroute・専用設定・サービス主体token発行スクリプト・手順書・thread-owl台帳volume定義を撤去した。Appの公開routeと既存skill/reviewgate契約、汎用の内部route非登録は維持する。

## [2.38.0] - 2026-10-31

### Changed

- reviewed skill rev39でAuto-Pauseの停止根拠と観測時刻を確認し、解除予定が20分以内なら待機、20分超または不明なら原因・解除条件を報告して実装側の待機を終了する。旧CLIでは公開JSONを直接確認し、Squirrelの自動解除・reviewer起動は継続する。

## [2.37.0] - 2026-10-31

### Changed

- reviewed skill rev38で再レビュー依頼/対応サマリをreview-ravenのpost_review_cycle_commentへ移した。GHの汎用返信とは投稿routeとidentityを分け、返却ID・実投稿者・本文・HEADをreaderで照合する。結果不明時の別経路再投稿を禁じる。


## [2.36.0] - 2026-10-31

### Changed

- reviewed/reviewer skillのコメント本文取得を、それぞれの`read_pr_comments`へ統一した。投稿者検証・全ページ・head/base・snapshotを確認し、失敗時の旧本文APIへの迂回を廃止する。reviewed rev37 / reviewer rev27へ更新した。
- thread-owlのreaderにもreview-ravenと同じ既存の投稿者許可リストを渡し、設定反映・両readerの実確認・skill配布の順を文書化した。内部連携の設定は変更しない。

- リリース共通workflowをrelease-automate v3.2.1へ更新し、準備時の比較元に対象版以上の旧系列タグを選ばない修正を取り込んだ。

## [2.35.0] - 2026-10-30

### Added

- `mcp-docker reviewgate validate`が、リポジトリが名前を明示して許可した`skipped`のcheckを成功として扱えるようにした（Mcp-Docker#405）。これまでは、`conclusion`が`success`でないcheckを一律に`CI_NOT_GREEN`で拒否していたため、`if`条件で設計どおりに`skipped`になるjob（PRでは実行しないjobなど）が1件でもあると、完了記録を検証できなかった。GitHubは`skipped`を成功として扱い、必須チェックでもマージを妨げない。一方、reviewed側・reviewer側のskillは、`skipped`を「リポジトリ方針で明示的に許可されていない場合」は失敗とするが、その許可を検証器が実装していなかった。許可は、対象リポジトリの`.review-raven/ci-policy.json`（`{"version": 1, "allowedSkippedChecks": [...]}`）に名前を列挙し、**PRのHEADではなくbase refのファイルだけ**を読む（投稿者の許可リストと同じ信頼境界）。完了記録には`ci.skipPolicy`（`baseSha`、`allowedSkippedChecks`）と、許可に基づいて成功として扱ったcheckの`policyAllowedSkip: true`を記録する。`skipped`を一律には許さないのは、本来動くべき実質的なcheckが`if`やパスフィルタの誤りで黙って`skipped`になり、何も検証されないまま通ることを防ぐため。許可は名前の完全一致に限り、`neutral`は許可しない。許可した`skipped`以外のcheckが1件でも成功でなければ、また`success`のcheckが1件も無ければ、`CI_NOT_GREEN`とする。`requiredChecksPolicy`が`defined`でも`undefined`でも使える。`contractVersion`は1のまま（追加のフィールドは省略可能で、省略時は従来どおり）。reviewed側skill（revision 36）の`references/ci-check.md`（手順2a）と`completion-record.md`、reviewer側skill（revision 26）の`references/ci-check.md`に、宣言の読み方と適用の規則を追加した（両skillの判定規則は同じ）。SKILL.md本体は変えていない。

## [2.34.1] - 2026-10-27

### Changed

- reviewed 側 skill（`review-raven-thread-owl-cycle`、revision 35）の起動前の購読確認で、`error` を `starting` と同じく上限 6 分まで `running` を待つように変えた。Squirrel Notifier の自動回復で `running` に戻る場合に、人手の enqueue し直しを不要にするため。`authRequired` は待たずに停止し、`stopped` / `stopping` は従来どおり即停止する。上限は暫定値で、実機の E2E で見直す。

## [2.34.0] - 2026-10-27

### Changed

- reviewed 側 skill（`review-raven-thread-owl-cycle`、revision 34）の Phase W に、enqueue の前の購読状態の確認を加えた。`starting` なら上限 5 分まで待ち、`stopped` / `stopping` / `error` / `authRequired`、または公開状態の `updatedAt` が 3 分以上古いときは、enqueue せずに利用者へ報告して停止する。enqueue 後に 2 分受信がなくても、購読が `running` なら再 enqueue せず、利用者へ報告して停止する。いずれも再試行はしない。再レビュー依頼の経路（Phase U6）でも、コメントの投稿と enqueue の前に同じ前提を適用する。
- 安定版の準備・draft 作成・成果物の添付と再取得検証・公開を release-automate の固定 SHA へ統一した。5種類の配布アーカイブ名、checksum、ldflags の版埋め込みを維持し、公開前に全アーカイブの checksum/内容と Linux amd64 の実行版を確認する。独自ノート生成と自動生成ノートの併記、タグ push/任意 source_ref の直接公開を廃止し、CHANGELOG と共通の検証証跡を本文にする。

## [2.33.0] - 2026-10-25

### Added

- review-raven ⇔ thread-owl の内部連携を、単一のスイッチ`REVIEW_INTERNAL_LINK_ENABLED`でopt-inできるようにした（既定は無効で挙動は変わらない）。gatewayに内部ルート`ROUTE_REVIEW_RAVEN_INTERNAL`/`ROUTE_THREAD_OWL_INTERNAL`（`required_audience`で通常のagent向けトークンと分離、内部面専用の共有Bearerを注入）、review-raven/thread-owlに内部面・配送の設定、thread-owlに台帳用の`thread-owl-data` volumeを追加した。有効時は必須の秘密・ACL・資格情報、および内部面を含む`THREAD_OWL_IMAGE`（thread-owl v0.8.0以降のイメージに含まれる。`:latest`は該当する）が欠ければ`docker compose config`が止まる。運用手順は`docs/review-internal-link.md`（#392）。**内部連携は凍結中で、有効にしない**（review-raven#159で、廃案か存続かを実稼働の観測に基づいて判断する）。実環境での相互接続の確認は未実施。
- 内部連携のサービス主体（raven・owl・squirrel）のgatewayトークンを、device flowで取得してクリップボードへ入れる`scripts/issue-internal-token.sh`を追加した。トークンは画面・標準出力・コマンドラインに出さず、取得後に`sub`・`aud`・`exp`だけを表示して主体の取り違えを確認できる。`docs/review-internal-link.md`に、取得手順・主体と変数の対応表・共有Bearerの生成方法を追記した。サービス主体の形（専用のGitHubアカウントを用意する前提を採用しない）が未決のため、取得手順は実施しない参考として残している。
- `mcp-docker reviewgate validate`が、必須checkを定義していないrepositoryの完了記録を扱えるようにした。これまでは`ci.requiredChecks`が空だと一律に`CI_NOT_GREEN`で止まり、「未定義と確認できた」と「判定できなかった」を区別できなかった。`ci.requiredChecksPolicy: "undefined"`を明示し、固定HEADで観測した全check runを`ci.observedChecks`に列挙した場合だけ、それらがすべて`completed / success`（1件以上）であることを検証する。CIのreadは(App ID, name)ごとに集約するため、`observedChecks`の各要素には報告したGitHub Appの`appId`を必須とし、別Appの同名checkを重複として拒否しない。省略時は従来どおりで、`contractVersion`は1のまま。空配列だけでは通らず、設定を読み取れなかった場合は完了記録を作らず`CI: unknown`で止まる。reviewed-side skillの`references/ci-check.md`にrequiredの集合の確定手順（reviewer-sideと同じ規則）を追加し、skillのrevisionを32に更新した。

### Changed

- reviewed-side skill（`review-raven-thread-owl-cycle`、revision 33）のPhase Wを、進捗の途中報告に`resource-bridge-cli watch-review-status`（v0.8.0以降）を使う形に見直した。完了の判定は従来どおり`review://status`の購読と`headSha`の照合で行い、進捗の監視は並べて起動する（混ぜない）。`review-wait.md`の手動の確認（`review-status.json`を人手で読む）を、出力の`type`ごとの扱いの表（`state`/`action_required`/`finished`/`not_received`/`unobservable`/`heartbeat`/`timeout`/`error`）に置き換え、`enqueued_after`は小数秒つきで控える手順にした。実際のレビューroundの観察から、`finished`を受けたら打ち切る前に`review://status`を再取得する（Verdictは`finished`より先に届く）規則を足した。`watch-review-status`が使えないCLI（v0.8.0未満）では、従来どおり公開状態を直接読む。
- `mcp-docker register`は、名前が`_INTERNAL`で終わる`ROUTE_*`（サービス間の内部ルート）を登録の対象外にした。Composeの長形式の`ports`・`volumes`を含む構成でも読み込めることを回帰テストで固定した。
- `make pull-main`・`start-main`・`restart-main`は、前提の設定検証にも`THREAD_OWL_MAIN_IMAGE`を渡す。
- 内部連携の運用文書（`docs/review-internal-link.md`）とREADMEに、凍結中であることを明記した。サービス主体を専用のGitHubアカウント（machine user）とする前提を外し、主体の形は未決であること、GitHubの規約上その前提を採用しない理由を書いた。取得手順は、主体の形が決まるまで実施しない参考として残した。`scripts/issue-internal-token.sh`の見出しと表示文言からも、machine userの言及を外した（処理は変えていない）。thread-owl v0.8.0の公開に合わせて、`THREAD_OWL_IMAGE`と再作成の手順の記述を直した。

## [2.32.0] - 2026-10-09

### Changed

- V4実機検証後、review-ravenの専用App認証と共有Bearer設定を標準Composeへ組み込み、暫定の追加Composeを廃止した。makeは標準設定を選び、手動のCOMPOSE_FILE指定なしでpull/start/restartを実行できる。資格情報・共有鍵長・Compose設定を停止処理前に検証する。
- review-ravenの既定イメージを専用App対応を公開済みの`:main`へ変更した。通常のmake pull/restartでも専用App対応コードを使用する。

### Added

- 専用Appへの切り替え設定で`REVIEW_RAVEN_PROXY_SECRET`をgatewayとreview-ravenへ渡し、proxy間の共有Bearer認証を必須にした。

- review-raven専用GitHub Appの資格情報を標準Composeから注入し、gatewayからのprovider token委譲を専用の共有Bearerへ置き換えた。主要V4実測と恒久構成の配備確認は完了。期限越えtoken更新・他クライアント実操作・gateway Contents縮小は後続。

## [2.31.4] - 2026-10-09

### Fixed

- review-raven-thread-owl-cycle スキルから専用 probe PR への書き込み要件を廃止し、対象 PR への実コメント投稿（再レビュー依頼・返信・サマリ）後に得られる comment ID から投稿 identity を観測・検証する方式へ改修（#382）
- skill revision を reviewed 31 へ更新

## [2.31.3] - 2026-10-08

### Changed

- reviewer skillのclone/worktree名をSHA先頭12文字の短い名前へ変更し、Windowsの生成ファイルパスを短縮。取得・checkout・HEAD照合には完全なSHAを維持（reviewer revision 25）。Squirrel側の短いscratchルートと併用できる。

## [2.31.2] - 2026-10-08

### Changed

- reviewer skill に、非Gitの隔離作業場所からscratchへcloneし、固定SHA・clean状態を確認して検証する手順を明記。ローカル検証未実施時は理由を報告し、CI成功でも承認しない基準へ統一（#365）
- reviewer/reviewed skill にデータと指示の境界を追加。PR 本文・差分・コメント・CI 出力などを検証対象として扱い、配置済み skill の規則や停止条件を変更させない。skill 自身の変更PRにも適用し、指示の混入は確認できた事実へ記録する。文章による防御の限界を明示し、共通規則の契約ガードを追加（#364）
- skill revision を reviewer 24 / reviewed 30 へ更新

## [2.31.1] - 2026-10-07

### Changed

- reviewer/reviewed skillの購読CLIを `resource-bridge-cli`（v0.7.0以降）へ統一し、シェルから起動して同じセッションでJSONを受け取る役割を明記。MCPサーバー登録・alias/tool探索にCLIを混ぜない。既存のURI/最終status/固定HEAD照合・認証cache/MCP_PROBE_*・timeoutの未完了判定は維持する
- 関連する実行手順・指示文書・TLS案内を新名へ整合。skill revisionをreviewer 22 / reviewed 29へ更新

### 📝 ドキュメント

- `docs/github-app-setup.md` に、「秘密鍵のローテーション」の節を追加した。GitHub App の秘密鍵（PEM）を入れ替える（ロールする）順序を、1 か所にまとめた: ① GitHub で新しい鍵を生成（**通常は、旧い鍵を、動作を確認するまで削除しない**。漏えいが疑われるときは、新しい鍵を生成してから、確認を待たずに旧い鍵を削除する。App に鍵が 1 本だけのとき、GitHub は、新しい鍵を生成する前に、最後の鍵を削除させない）→ ② Bitwarden の `env:GITHUB_APP_PRIVATE_KEY_B64` を更新 → ③ `bw sync` → `dsx-env` → `make verify-github-app-key` → ④ `make rotate-secret`（gateway は、保存済みの鍵を環境変数より優先するので、必須）→ ⑤ `make health-check` → ⑥ 旧い鍵を削除。gateway を動かす PC が複数あるときの注意（PC ごとに 3〜5、旧い鍵の削除は全 PC の確認後）、漏えいが疑われるとき、失敗したときの戻し方も記載した。トラブルシュートの表に、鍵の不一致（`/mcp/github` の HTTP 502、`GitHub installation token endpoint returned HTTP 401`）と、`GITHUB_APP_PRIVATE_KEY_B64 is required` の行を追加した。README・`docker-compose.yml` のコメントから、この節へ導線を足した。コードと設定の変更はない。

## [2.31.0] - 2026-10-05

### ⚠️ 破壊的変更

- gateway の GitHub App の秘密鍵（PEM）を、ファイルのバインドマウント（`config/github-app/private-key.pem` → `/run/secrets/github-app`、`GITHUB_APP_PRIVATE_KEY_PATH`）から、環境変数 `GITHUB_APP_PRIVATE_KEY_B64`（PEM を単一行の base64 にした値）へ変えた。複数行の PEM は、dsx が改行入りの値を警告してスキップするため、Bitwarden と dsx-env で注入できなかった。`docker-compose.yml` から、バインドマウントと `GITHUB_APP_PRIVATE_KEY_PATH` を削除し、`make check-github-app-config`（`make start-gateway` の前提）は、PEM のファイルではなく `GITHUB_APP_PRIVATE_KEY_B64` を確認する。**この変数は、`.env` からは読まない**（秘密を `.env` に置かないため）。`config/github-app/.gitkeep` も削除した（`.gitignore` の `config/github-app/*` は、残した PEM の誤コミット防止のため維持）。**要 mcp-gateway v0.10.1 以降**（`GITHUB_APP_PRIVATE_KEY_B64` に対応した版）。**移行（PEM を手動配置している PC）**: ① `make github-app-key-b64 PEM=<path>` で値を作り、Bitwarden に `env:GITHUB_APP_PRIVATE_KEY_B64`（カスタムフィールド `value`）として登録する。② `bw sync` → `dsx-env` で注入し、`make verify-github-app-key PEM=<path>` で一致を確認する。③ gateway のイメージを更新して（`make pull`）、`make start-gateway` で起動する。稼働中の gateway は、`config.yaml` に暗号化して保存済みの鍵を優先するので、この変更だけでは動作は変わらない。鍵を差し替えるときは `make rotate-secret`。④ 不要になった `config/github-app/private-key.pem` は、Bitwarden に控えがあることを確認してから削除してよい。詳細は `docs/github-app-setup.md`。

### ✨ 新機能

- `make github-app-key-b64 PEM=<path>`: GitHub App の秘密鍵（PEM）を、単一行の base64 にして、クリップボードへ入れる（値は画面に出さない。Windows は `clip.exe`、macOS は `pbcopy`、Linux は `wl-copy`・`xclip`・`xsel`。`CLIP_CMD` で差し替え可能）。`make verify-github-app-key PEM=<path>`: 注入済みの `GITHUB_APP_PRIVATE_KEY_B64` が、PEM と一致するかを SHA-256 で確認する（一致・不一致と長さだけを出す。base64 の復号は、GNU と新しい macOS の `-d` と、古い macOS の `-D` の両方に対応）。どちらも、BATS のテストを追加した。

### 📝 ドキュメント

- 資格情報（`OAUTH_CLIENT_ID`・`OAUTH_CLIENT_SECRET`・`GITHUB_APP_ID`・`GITHUB_APP_INSTALLATION_ID`・`MCP_GATEWAY_INTERNAL_SECRET`）は、`.env` ではなく環境変数で渡す推奨に、README・`docs/github-app-setup.md`・`.env.template` を合わせた（例: Bitwarden と dsx-env）。環境変数は `.env` より優先されるので、`.env` に旧い値が残っていると、環境変数が入っていない実行で、旧い値が黙って使われる。`docs/github-app-setup.md` に「資格情報の置き場」を追加した。あわせて、Client secret を再生成したときの対処を、`make restart-gateway` から `make rotate-secret` に直した（gateway は、保存済みの暗号化された secret を、環境変数より優先するので、再起動だけでは反映されない）。コードと設定の変更はない。
- `docker-compose.yml` と `.env.template` の、thread-owl の `ALLOWED_AUTHORS` に関するコメントを、現状に合わせた。未設定（空）のときは、検証しないのではなく、すべての PR と再レビュー依頼を拒否する（thread-owl v0.7.0 以降。fail-closed）。bot 名義の例から、削除済みの `mcp-gateway-authentication-app` を外し、`review-raven` を加えた。

## [2.30.6] - 2026-10-04

### 🔄 変更

- #362: `review-raven-thread-owl-cycle`（revision 28）の必須コメント投稿者ゲートの canonical allowlist を、`SKILL.md` の直書きから、**サーバー側の設定**へ移した。正本は、review-raven の環境変数 `TRUSTED_COMMENT_AUTHORS`（compose では `REVIEW_RAVEN_TRUSTED_COMMENT_AUTHORS`。保管庫 → dsx）で、skill は、R-01 の前に `{RAVEN}:get_trusted_comment_authors`（review-raven#134）を 1 回呼んで、run の状態へ固定する。skill から、利用者・組織の login の直書きがなくなり、許可リストの変更は、環境変数の更新と review-raven の再作成だけになる（skill のリリースと再配布が要らない）。プロジェクト固有の追加（`.review-raven/trusted-comment-authors.json`）は維持し、union を取る。tool が無い・失敗・未設定・空のときは、新しい停止コード `TRUSTED_AUTHORS_UNAVAILABLE` で fail-closed に停止する。**配備の順序**: review-raven#134 のリリース・配備 → `REVIEW_RAVEN_TRUSTED_COMMENT_AUTHORS` の登録（初期値は、これまでの canonical allowlist と同じ）と review-raven の再作成 → この変更のリリース・再配布。skill が先に入ると、tool が無くて停止する。

## [2.30.5] - 2026-10-04

### ✨ 新機能

- #358: `thread-owl-pr-reviewer`（revision 21）が、thread-owl の `get_pr` が返す PR の作成元の判定 `origin` を、O-02 で確認するようにした。`origin` が無い、または `origin.allowed` が `true` でない場合は、新しい停止コード `BLOCKED_PR_ORIGIN` で、ローカル検証・Independent Stage・投稿より前に停止する。queue を経由しない CLI からの直接起動でも、許可外の作成者・fork の PR のコードを、ローカルで実行しない。許可リストの正本は thread-owl の `ALLOWED_AUTHORS` の 1 か所で、skill は持たない。**配備の順序**: thread-owl#252 のリリース・配備が先（無い応答は fail-closed で停止する）。release-automate の GitHub App（`scottlz0310-release-bot`）の PR をレビューするには、運用環境の `THREAD_OWL_ALLOWED_AUTHORS` へ、先にその login を足すこと。

### 🔧 改善

- `review-raven-thread-owl-cycle`（revision 27）の必須コメント投稿者ゲートの canonical allowlist に、`scottlz0310-mcp-gateway`（組織所有の GitHub App。gateway の認証基盤の移行先）を追加した。旧 login `mcp-gateway-authentication-app` は、旧 login が関わる open の Issue・PR がなくなるまで残す（削除は移行の最後）。`docker-compose.yml` と `.env.template` の `ALLOWED_AUTHORS` の注釈の例にも、新しい bot 名義を加えた。**配備の順序**: gateway の認証基盤を新しい App へ切り替える前に、この変更をリリース・再配布する（切替の後に、新しい bot 名義のコメントが信頼されないと、サイクルが止まる）。

## [2.30.4] - 2026-10-02

### 🐛 バグ修正

- #355: `thread-owl-pr-reviewer`（revision 20）の CI 判定（`references/ci-check.md`）で、required checks の provider ID 照合に対応した。ruleset の `integration_id` と classic の `app_id` に具体値の GitHub App ID が指定されている場合、check run の `app.id` と照合し、context と App ID の両方が一致した run の結果だけを採用するようにした。同名でも別 App の run や App ID が欠落した run では required を満たさない。一致する provider の run が未返却なら `CI: pending` とし、具体値 App ID が要求されている check は provider ID を持たない commit status では満たせないよう fail-closed を徹底した。同一 context に異なる App ID が指定されて矛盾する場合は `CI: unknown` とする。`gh api` fallback の抽出式にも `app: {id: .app.id, slug: .app.slug}` を含め、review-raven 経路と同一の判定ができるようにした。classic で `app_id` が null / 欠落、または checks の裏付けがない legacy `contexts` がある場合は引き続き `CI: unknown` とする。

## [2.30.3] - 2026-10-02

### 🔧 改善

- #326（PR4-0）: skill の「契約」（契約表の行 ID と、停止コード・ラベル・外部の語）を `testdata/skill-contract.json` に固定し、skill 本文の再構成で、停止の定義や行 ID を気づかずに失わないための検査（`skills_contract_test.go`）を追加した。契約表の圧縮と `references/` への移動（#326 の PR4-1 以降）の安全網で、skill 自体は変えない（revision は変わらない）。検査するのは、(1) 行 ID が、SKILL.md（見出し `### R-09: …` または表の行 `| R-09 | …`）と契約で、双方向に一致すること（消えた ID と、契約に登録されていない新しい ID の、両方を検出する）、(2) skill 内の UPPER_SNAKE の語が、すべて停止コード・ラベル・外部のいずれかに分類されていること、(3) 契約にある語が、skill から消えていないこと。意図した追加・削除・改名は、`testdata/skill-contract.json` の差分としてレビューする。
- #326（PR4-1）: `thread-owl-pr-reviewer`（revision 19）の本文を圧縮した。**挙動は変えない**（fail-closed の条件、停止コード、Verdict 照合規則はそのまま）。(1) 契約表（O-00〜O-21）を、8 項目 × 22 行の定型から、共通規則（tool・side effect・fallback・停止・evidence の既定）+ 1 行 1 操作の表（操作と tool・入力 → 出力・既定との差分・停止コード）へ圧縮した。行 ID は変えていない。(2) 停止コードの定義を、SKILL.md の「停止コード」の表 1 か所に集めた（29 種。`REFERENCE_UNREADABLE` を追加）。(3) `{OWL}` の discovery と停止の報告を `references/discovery.md` へ移し、`{RAVEN}` の discovery は既存の `references/ci-check.md` の記述へ一本化した。(4) Snapshot Guard・Initial Review・完了サマリーの本文から、契約表と重なる記述を削った。`REFERENCE_UNREADABLE` は、`discovery.md` と `re-review.md` を読めないときの停止で、ほかの references を読めないときの動作は従来どおり（`queue-wait.md` は `QUEUE_WAIT_FAILED`、`verdict.md` は `VERDICT_FORMAT_INVALID`、`ci-check.md` は `CI: unknown`、`local-verification.md` は `local verification: not performed`）。結果: SKILL.md は 613 → 354 行、39,174 → 27,559 文字（references を含む合計は 54,925 → 45,181 文字）。ガード: `skills_contract_test.go` に、停止コードの表と契約の `stopCodes` の双方向の一致の検査（`TestSkillStopCodeRegistry`）を追加し、`AWAITING_THREAD_OWL_VERDICT`（reviewed 側の停止コード。reviewer では言及だけ）を external に分類し直した。
- #326（PR4-2）: `review-raven-thread-owl-cycle`（revision 25）の、条件付きの節を、**内容を変えずに** `references/` へ移した（圧縮は PR4-3）。移動: 論理 alias の discovery と、write route・投稿 identity の観測（`discovery.md`、新設）、プロジェクト固有の追加許可リスト（`author-gate.md`、新設）、起動モードの判定・queue への登録・`--webhook-mcp-http` の扱い（`re-review-request.md`、新設）、Phase W（既存の `review-wait.md` に統合）、Phase 6.5（`ci-check.md`、新設）、Phase 8（`merge-decision.md`、新設）。SKILL.md には、各手順の入口として、不変条件の要約と、「必ず読む。読めない場合は停止する」の案内を置いた。読めない場合は `REFERENCE_UNREADABLE`（新しい停止コード）で停止する。例外は、既存の fail-closed の分類に合わせた 2 つ: プロジェクト固有の追加許可リストは `PROJECT_ALLOWLIST_INVALID`、Phase 6.5 は `CI: unknown`。旧版の全行（空行を除く）が、新しい SKILL.md と references のいずれかに、回数も含めて残っていることを機械的に確認した（変えたのは、移動先を示す参照を足した既存の 2 行だけ。加わったのは、案内と見出しの 26 行）。結果: SKILL.md は 1,070 → 865 行、75,467 → 58,616 文字（references を含む合計は 83,188 → 86,547 文字。案内の分だけ増え、PR4-3 の圧縮で下げる）。
- #326（PR4-3）: `review-raven-thread-owl-cycle`（revision 26）の本文を圧縮した。**挙動は変えない**（fail-closed の条件、停止コード、Verdict 照合規則はそのまま）。(1) 契約表（R-00〜R-22）を、8 項目 × 25 行の定型から、共通規則（tool・side effect・fallback・投稿者ゲート・停止・evidence の既定）+ 1 行 1 操作の表へ圧縮した。行 ID は変えていない。(2) 停止コードの定義を、SKILL.md の「停止コード」の表 1 か所に集めた（40 種。reviewer の PR4-1 と同じ形式）。(3) 契約表・停止コード表と重なっていた本文の再述（必須コメント投稿者ゲートの手順、Phase 0・U2・4・6・7・7.5 の記述、注意事項）を削った。(4) `gh` CLI の補完経路（GraphQL の query と mutation）を `references/gh-fallback.md` へ、対応サマリの template を `references/summary-template.md` へ移した（読めない場合は、補完を使わず該当の停止コードで停止する。template は `REFERENCE_UNREADABLE`）。(5) **削除**: ツール対応表（契約表の `primary tool` と重複）、旧アノテーション `<!-- review-raven: ... -->` からの移行（読み取りのフォールバックと、本文の説明）。移行期間の互換で、利用者の開いている PR 8 件のコメントに、旧形式がないことを確認してから削除した。結果: SKILL.md は 865 → 500 行、58,616 → 43,190 文字（references を含む合計は 86,547 → 73,493 文字）。ガード: `TestSkillStopCodeRegistry` の対象に reviewed を加え、`VERDICT_TOOL_UNAVAILABLE`（reviewer 側の停止コード。reviewed では言及だけ）を external に分類し直した。

### 📝 ドキュメント

- #326（PR4-4）: `docs/issue-258-skill-tool-inventory.md`（2026-09-10 の調査記録。本文は変更しない）の冒頭に、ID（R-xx / O-xx）の現在の所在の注記を追加した。契約表の圧縮と `references/` への移動（PR4-1〜PR4-3）の後も、行 ID は同じ ID で、各 SKILL.md の契約表に残っている。手順の詳細がどの `references/` にあるかの対応表を添えた。`docs/reviewed-side-completion-contract.md` には、手順の詳細（`references/`）と停止コードの表の所在を追記した（revision は、これまでどおり、値を書かず `skills/catalog.json` を参照する）。

## [2.30.2] - 2026-10-01

### 🔧 改善

- #325（D9 段階 2）: `review-raven-thread-owl-cycle`（revision 24）の待機で、Squirrel Notifier の状態の読み取り先を、暫定の `statusline-summary.json`（起動待ちの理由が分からない）と、内部ストアの `review-cycles.json`（契約ではない）から、公開契約 `review-status.json`（Squirrel Notifier v0.16.0 以降。squirrel-notifier#462）へ切り替えた。起動待ちの理由（`busy` / `ciPending` / `autoPause` / `manual`）で、待ち続けるか、打ち切るかを決められる: `holdReason = manual`（利用者の操作待ち）と、Verdict なしの終了（`recent[]` の `finished`）は、上限まで待たずに `REVIEW_WAIT_TIMEOUT` で止まり、`busy` / `ciPending` / `autoPause` と実行中は、待ち続ける。今回の分を前の round と区別するため、`enqueue_review` を呼ぶ直前の時刻を `enqueued_after` として控える。`updatedAt` が 3 分より古い、`schemaVersion` が 1 ではない、またはファイルが無い（v0.16.0 未満を含む）場合は、観測不能として扱う。`review-status.json` が使えない旧版の Squirrel Notifier への後方互換は、置かない。
- #344: CI（`lint-test.yml`）の Antigravity CLI のセットアップを、`curl -fsSL .../install.sh | bash`（検証なしで実行）から、取得（`--retry 3 --retry-all-errors`。1 回ごとに `--connect-timeout 10 --max-time 60`）、検証（先頭が `#!` のシェルスクリプトであること）、実行（`timeout 180`）の順に分けた。応答が接続後に止まっても、job の timeout まで滞留しない。外部の一時的な失敗（2026-10-01 に 2 回、壊れた応答で構文エラーになり、Go CLI チェックが落ちた）で CI を落とさない: 取得・検証・実行のどれかに失敗したときは、警告（annotation）を出して `agy` なしで続行する（`agy` を使うバイナリ仕様検証のテストは、PATH に無ければ `t.Skip` する）。成功した場合は従来どおり、仕様乖離を検出する。

### 📝 ドキュメント

- `.env.template` に、thread-owl の設定の節（`THREAD_OWL_GITHUB_APP_ID` / `THREAD_OWL_GITHUB_APP_PRIVATE_KEY_B64` / `THREAD_OWL_ALLOWED_REPOS` / `THREAD_OWL_ALLOWED_AUTHORS` / `THREAD_OWL_PORT` / `THREAD_OWL_IMAGE`）を追加した。これらの説明は、リポジトリのどこにも無かった。`THREAD_OWL_ALLOWED_AUTHORS`（PR の作成者の allowlist。thread-owl#236。将来のリリースで未設定を拒否に変更するため、事前に設定する）と、`THREAD_OWL_ALLOWED_REPOS`（リポジトリ）の取り違えで、全リポジトリが許可外になってレビューが止まる事例（2026-10-01）を、注意として明記した。

## [2.30.1] - 2026-10-01

### 🔧 改善

- Phase W の購読が `NOTIFICATION_TIMEOUT` になったときの手順（`review-raven-thread-owl-cycle` revision 23。暫定）: 打ち切りを、時間ではなく状態で決める。購読のタイムアウト後に、(1) 同じ URI を `--timeout-ms 10000` で購読し直して、`review://status` の**現在値**を読む（終了した購読の `initialText` は開始時点の値で、待機中の完了を反映しない。2026-10-01 の Mcp-Docker#340 では、reviewer が 20 分 16 秒かかり、購読はその約 20 秒前にタイムアウトした）、(2) Squirrel Notifier の公開契約 `statusline-summary.json` に対象 PR が `queue` または `activeReviews` にあれば、`enqueue_review` をやり直さずに購読を起動し直す（最大 6 回、合計で約 2 時間）、どちらにもない・観測不能な場合は、打ち切る前に `review://status` をもう一度取得し（reviewer の完了が、公開状態から消えるのと同時に起きる競合を拾う）、それでも `pending` なら `REVIEW_WAIT_TIMEOUT`。手順の本文は新しい `references/review-wait.md` に置いた（SKILL.md は行数を変えず、入口の記述だけ）。`--timeout-ms`（20 分）は 1 回の購読の上限で、合計の待機の上限ではないと明記。起動待ちの理由（自動起動 off、Auto-Pause、CI の確定待ち）は、現在の公開契約では区別できないため、Squirrel Notifier が理由と時刻を公開する契約（`review-status.json`）を出した後に、区別して打ち切る形へ替える（reviewers-forest のハンドオフ `2026-09-29_squirrel-notifier_review-parallelization.md`、Mcp-Docker#325 の関連）。

## [2.30.0] - 2026-10-01

### ⚠️ 破壊的変更

- #328（P3）: playwright-mcp を、既定の起動・公開・登録の対象から外し、**任意**にした。MCP サーバーは、登録数が増えるほど攻撃面が広がり、tool 定義を常時ロードする CLI ではコンテキストも消費するため、必要なときだけ有効にする。`docker-compose.yml` で、`playwright-mcp` サービスを profile `playwright` に入れ、`mcp-gateway` の `depends_on` を `required: false` にし、`ROUTE_PLAYWRIGHT` を `${PLAYWRIGHT_MCP_ENABLED:+...}` にした（未設定の間は、ルートが空になり、gateway は公開せず、`mcp-docker register` も登録対象にしない）。Makefile の `start-gateway`・`pull-gateway`・`pull-main`・`start-main` は、`PLAYWRIGHT_MCP_ENABLED` が設定されているときだけ playwright-mcp を扱い、`stop-gateway`・`rotate-secret`・`clean-docker` の `docker compose down` は `--profile "*"` を付けて、無効にした playwright-mcp が残っていても止める。`mcp-docker register` が読む ROUTE の変数展開を、入れ子の `${...}`（`${A:+...${B:-8931}...}`）に対応させた。**移行**: 引き続き使う場合は、`.env` に `PLAYWRIGHT_MCP_ENABLED=1` を設定する（`docker compose` を直接使う場合は `COMPOSE_PROFILES=playwright` も）。使わない場合は、`make stop-gateway` で停止してから `make start-gateway` で起動し直す。登録済みの `playwright` は、`--prune` を併用した登録で削除候補になる。手元の `docker-compose.override.yml` の `ROUTE_PLAYWRIGHT: ""` は不要になる。詳細は README の「playwright-mcp」。

### ✨ 新機能

- #328（P1・P2）: 登録プロファイル `config/mcp-profiles.yml` を追加し、`mcp-docker register` が、agent ごとに宣言されたサーバーだけを登録するようにした。`--server` を指定しない（`make register-all` など）とき、宣言のある agent には宣言されたサーバーだけを登録する（宣言のない agent と、ファイルが無い場合は、従来どおり全サーバー）。`--server` の指定と対話選択は、プロファイルより優先する。`--profile <path>` で別のファイルを指定でき、明示したファイルが無ければエラーにする。定義にない名前、不明な agent 名、`version` の不一致、値の無い agent（`claude:`。何も登録しない場合は `[]`）は、登録や prune の前にエラーにする。同梱のプロファイルは、codex に `thread-owl` と `review-raven`、claude に `review-raven`・`thread-owl`・`github` を宣言する（役割に必要な最小限）。手作業で外した登録が、次の `make register-all` で戻らなくなる。
- #328（P2）: プロファイルに宣言された agent では、`--prune` の削除候補を、**gateway 配下で、プロファイルにない登録**（定義にはあるが、その agent には載せないと宣言したサーバーを含む）へ広げた。今回の実行で登録するサーバーは、同じ実行の prune で消さない。**既定の挙動は変えない**: 宣言のない agent と、プロファイルが無い場合は、従来どおり、定義にない gateway 配下の登録だけが候補になる。gateway 配下ではない登録（stdio のサーバー、claude.ai のコネクタ、他の URL）は、どの場合も削除せず、`--dry-run` で「管理対象外の登録」として**名前だけ**一覧する（URL は、userinfo やクエリに認証情報を含み得るため、表示しない）。
- thread-owl#236: `docker-compose.yml` の `thread-owl` サービスへ、`ALLOWED_AUTHORS`（PR の作成者として信頼する GitHub の login）を渡す `THREAD_OWL_ALLOWED_AUTHORS` を追加。thread-owl は、設定されると、許可された作成者の同一リポジトリの PR だけを review queue に載せ、fork からの PR は常に拒否する。自分の login と、再レビューを依頼する bot 名義（`mcp-gateway-authentication-app`）を、カンマ区切りで指定する。**既定は空（未設定）で、作成者・fork を検証しない（従来どおり）**。thread-owl の将来のリリースで、未設定を fail-closed（全拒否）に変更する予定（thread-owl#244）のため、先に設定しておく。この機能には、`ALLOWED_AUTHORS` に対応した thread-owl のイメージが要る（未対応のイメージでは無視される）。

## [2.29.1] - 2026-10-01

### 🐛 バグ修正

- #331: `thread-owl-pr-reviewer`（revision 16）の CI 判定（`references/ci-check.md`）に、required checks の集合の解決を明記。reviewer が admin 権限の要る `branches/<base>/protection` を読んで 403 になり、CI が全件 success でも `CI: unknown` で Verdict が出ない run があった（同じ repository で run ごとに判断がぶれていた）。required の集合は、ruleset（`rules/branches/<base>`）と classic の要約（`branches/<base>` の `protection`）の和集合とし、admin 専用の endpoint は使わない。両方取得できて空なら「required 未定義」として報告済みの check run すべてを対象にし、check run が 1 件もなければ `CI: pending`、どちらかの取得に失敗したら `CI: unknown`。required 未定義のときは後から現れる check を検知できない限界を、完了サマリー・Verdict の `summary` の残存リスクに書く。required の context は、check run と commit status（Codecov など）の両方で照合し、同名が併存する場合は両方の成功を要求する。App 指定の ruleset、classic の App ID が null / 省略または曖昧な legacy `contexts[]`、ruleset の `workflows` / `code_scanning` / `code_quality` / `code_coverage` は判定できないため `CI: unknown` とする。判定の規則そのもの（success / pending / failure の条件）は変更しない。

### 🔧 改善

- #326（PR5）: 本文に手書きした skill revision の値を、取得元を示す記述に置き換えた。`review-raven-thread-owl-cycle`（revision 22）の完了記録の JSON 例（`references/completion-record.md`）の `skillRevision: 18` を「Phase 0 で取得した埋め込み skill の revision」に、`docs/reviewed-side-completion-contract.md` の「現在の reviewed-side skill revision: `18`」と JSON 例を `skills/catalog.json` の revision への参照に改めた（catalog の実際の値は 21 で、手書きの値が乖離していた）。規則は変更しない。`skillSizeBudgets` の合計の上限を実測値（+38 文字）へ更新。
- #326（PR3）: `review-raven-thread-owl-cycle`（revision 21）の Phase 6.6（カバレッジ確認。R-17）と Phase 7.5（完了記録とローカル契約検証）の手順を、内容を変えずに `references/coverage.md` と `references/completion-record.md` へ移動。SKILL.md には、必読の指示と、読めない場合の安全側（カバレッジは `COVERAGE_UNKNOWN` として記録し Phase 4 へ戻らず Phase 7 へ進み、サマリに判定不能と理由を書く。完了記録は `REVIEW_GATE_UNAVAILABLE` で停止し、マージ準備完了と報告しない）、Phase 6.6 の不変条件（patch coverage 100% をゲートにしない）、Phase 7.5 の停止コード（`REVIEW_INCOMPLETE` / `REVIEW_GATE_UNAVAILABLE` / `SKILL_UNAVAILABLE`）の定義を残す。規則は変更しない。**Phase W は動かしていない**（squirrel-notifier 側の待機の方針が固まるまで保留）。SKILL.md は 1,171 行 / 79,125 文字から 1,079 行 / 75,484 文字へ縮小（`references/` を含む合計は 79,125 文字から 79,966 文字。入口の注記と見出し分の増加）。`skillSizeBudgets` の上限を実測値へ更新。
- #326（PR2b）: `thread-owl-pr-reviewer`（revision 18）の Verdict 投稿の手順（`summary` の書き方、投稿前後の検証）と、`re-review` / `thread-follow-up` の手順（投稿経路表、declined-by-implementer の扱い）を、内容を変えずに `references/verdict.md` と `references/re-review.md` へ移動。SKILL.md には、必読の指示と、読めない場合の安全側（Verdict は投稿せず `VERDICT_FORMAT_INVALID` で停止、再レビューと thread follow-up は何も投稿せず停止して報告）、および `{OWL}:approve_pull_request` を自律実行しない不変条件だけを残す。「Verdict 照合規則」と、O-12 の契約行にある停止コードの定義は SKILL.md のまま動かさない。規則は変更しない。SKILL.md は 682 行 / 43,738 文字から 613 行 / 39,174 文字へ縮小（`references/` を含む合計は 54,782 文字から 54,925 文字。入口の注記と見出し分の増加）。`skillSizeBudgets` の上限を実測値へ更新。
- #326（PR2a）: `thread-owl-pr-reviewer`（revision 17）の queue 待機（「Queue 契約」の resource の選択、subscriber の起動、`json.route` の確認）と、ローカル検証の隔離手順（dirty / mismatched な場合の worktree / clone、一時領域 `SQUIRREL_REVIEW_SCRATCH_DIR` の解決、片付けの責務境界、証跡）を、内容を変えずに `references/queue-wait.md` と `references/local-verification.md` へ移動。SKILL.md には、必読の指示と、読めない場合の安全側（queue 待機は `QUEUE_WAIT_FAILED` で停止、ローカル検証は `local verification: not performed`）、および未 commit 変更を stash / discard しない不変条件だけを残す。規則は変更しない。SKILL.md は 721 行 / 44,993 文字から 682 行 / 43,738 文字へ縮小（`references/` を含む合計は 53,380 文字から 54,782 文字。入口の注記と見出し分の増加）。`skillSizeBudgets` の上限を実測値へ更新。
- #326: `thread-owl-pr-reviewer`（revision 13）の CI 判定の規則（check runs の経路の固定、読み取り、応答の検証、`CI: success` / `pending` / `failure` / `unknown` の判定、失敗ログ、HEAD 移動時の再確認、記録）を、SKILL.md の 5 か所から `references/ci-check.md` の 1 か所へ集約。SKILL.md には不変条件と参照の指示だけを残す。判定の規則は変更しない。参照先を読めない場合は `CI: unknown` として Verdict / APPROVE を投稿しない。SKILL.md は 740 行 / 48,190 文字から 721 行 / 44,575 文字へ縮小（`references/` を含む合計は 49,181 文字）。あわせて、サイズ上限のテストに、`references/` を含む合計の上限を追加。
- #325: `review-raven-thread-owl-cycle`（revision 20）の Phase W で、reviewer のレビュー完了を待つ subscriber の timeout の例示を 10 分（`600000`）から 20 分（`1200000`）へ引き上げ。reviewer の起動前に Squirrel Notifier が CI の確定を待つ場合（最大 12 分。squirrel-notifier#456）と、reviewer のレビュー（実測で 4〜7 分）が、enqueue の直後に始まる待機の内側に入るため。あわせて、20 分が多くの CLI の shell tool のタイムアウトを超えるため、バックグラウンド実行で待つことを明記。

### 🧪 テスト

- #326: `SKILL.md` のサイズ上限（行数・文字数）を検査するテストを追加。skill は起動のたびに本文全体がコンテキストへ載るため、肥大化を PR の段階で検知する。上限は計測時点の値（`review-raven-thread-owl-cycle` 1,171 行 / 79,005 文字、`thread-owl-pr-reviewer` 740 行 / 48,190 文字）に固定し、本文を削減する PR ごとに下げる。skill の内容は変更しないため revision は据え置き。

## [2.29.0] - 2026-09-27

### ✨ 新機能

- #321: `thread-owl-pr-reviewer`（revision 12）の仕様確認を PR 上の `[question]` に集約。未回答の質問の重複投稿と approve 判定を防ぎ、回答待ちでもレビュー完了通知を行う。

## [2.28.0] - 2026-09-24

### ✨ 新機能

- #310: `thread-owl-pr-reviewer`（revision 10）に環境変数 `SQUIRREL_REVIEW_SCRATCH_DIR` による隔離検証用スクラッチ領域の指定機能を追加。ランチャー指定領域への worktree / clone 配置、絶対パスおよび実在検証、不正値時の安全なスキップ（フォールバック禁止）、片付けのランチャー責務化を規定。

### 🐛 バグ修正

- #311: `thread-owl-pr-reviewer`（revision 11）および `review-raven-thread-owl-cycle`（revision 19）において、Won't fix（実装者による不対応判断）で resolve された指摘が再レビュー時に新規 inline コメントとして再掲され続け、Verdict に到達しないデッドロックを解消。thread follow-up / re-review に第 5 分類 `declined-by-implementer` を追加し、同一論点の再掲を抑止して完了サマリー（残存リスク欄）に記録するよう改定。

## [2.27.1] - 2026-09-24

### 🐛 バグ修正

- #315: Antigravity CLI（agy）のスキル配置先パスを、公式仕様・バイナリ実装と合致する `~/.gemini/config/skills` に修正。あわせて agy バイナリ静的解析による探索パス自動検証テスト（CI対応・無認証）と、実 agy 呼び出し E2E 回帰テスト（`//go:build e2e`）を追加。

## [2.27.0] - 2026-09-24

### ✨ 新機能

- #312: reviewed-side skill の Phase W に、enqueue 後の Squirrel Notifier ローカル起動記録の確認と、起動状態が不明な場合の案内を追加。確認は読み取り専用とし、レビュー完了は従来どおり `review://status` と HEAD で判定する。

## [2.26.0] - 2026-09-20

### ✨ 新機能

- reviewed-side の完了記録を固定した repository・PR・HEAD・埋め込みskill revisionへ結び付けて検証する `mcp-docker reviewgate validate` を追加

### 📚 ドキュメント

- `review-raven-thread-owl-cycle` revision 17 の完了記録手順と、固定HEAD・review-raven API・skill revisionの照合条件を追加
- agy legacy adapter の検証用 3 route 構成（`ROUTE_PLAYWRIGHT` の除外）と、実構成 E2E 済みの revision / 確認条件を `docs/agy-legacy-adapter.md` に反映
- #305 の第1スライスとして、reviewed-side の正本 skill、配置状態、完了記録の必須項目、fail-closed 停止コードを `docs/reviewed-side-completion-contract.md` に定義

## [2.25.0] - 2026-09-17

### ✨ 新機能

- #302 に対応し、ユーザー管理の instruction source を `mcp-docker instruction` で設定し、Claude / Copilot / Codex / Antigravity・Gemini のユーザー単位入口へ symlink 配置・状態確認・修復できるようにした。本文はリポジトリへコピーせず、source 消失を status で表示し、同一実体の誤配置と通常ファイル・symlink・ディレクトリの配置競合を保護しながら既存配置をバックアップして置き換える。

## [2.24.0] - 2026-09-17

### 🔄 変更

- #299 に対応し、`thread-owl-pr-reviewer` の approve 経路を thread-owl v0.5.0 の `{OWL}:post_review_verdict` に切り替え。見出し・`- Reviewed HEAD SHA:` 行・`- Status:` 行は server 側で組み立てられるため、skill から Verdict コメントのテンプレートを削除し、`summary`（自由記述部分）の書き方の指針だけを残した。thread-owl#217 / review-raven#130 のような書式揺れによる `AWAITING_THREAD_OWL_VERDICT` 停止を構造的に防ぐ（thread-owl#218 ステップ 2）
- O-12 の検証を整理: 投稿前は `summary` に部分文字列 `Review Verdict` と照合規則の予約行が無いことを検証し、投稿後は戻り値の `commentId` の本文を読み直して照合規則で検証する（`review://status` や最新コメント探索による特定は不要になった）。不一致は従来どおり `VERDICT_FORMAT_INVALID` で停止し再投稿しない。binding に tool が無い場合の `VERDICT_TOOL_UNAVAILABLE`、head 不一致の `STALE_REVIEW`、その他の投稿失敗の `VERDICT_POST_FAILED` を追加。`post_summary_comment` での Verdict 代替投稿は禁止
- 「`post_summary_comment` をちょうど 1 回」の契約を「完了通知 write（`post_summary_comment` と `post_review_verdict` の合計）をちょうど 1 回」に改め、approve では `post_review_verdict` だけを呼ぶことを明記。`review-raven-thread-owl-cycle` の Phase W の前提記述も合わせて更新した（Verdict 照合規則は変更なし）
- `review-raven-thread-owl-cycle` の Phase W の前提を thread-owl v0.5.0 以降に引き上げた。v0.5.0 未満では approve に至った reviewer が `VERDICT_TOOL_UNAVAILABLE` で完了通知を出さずに停止し、待機が `REVIEW_WAIT_TIMEOUT` になるため、停止時の報告にこの原因の確認と thread-owl 更新後に reviewer を再起動する復旧手順を追加した
- Go テストを、reviewer skill に Verdict テンプレートが残っていないことと、`post_review_verdict` が組み立てる本文構成が照合規則に一致することの検証に変更

## [2.23.0] - 2026-09-17

### 🔄 変更

- #296 に対応し、両 skill の CI 判定（O-06 / Snapshot Guard / R-16 / Phase 6.5）で使う check runs 取得の第一選択を、review-raven v0.5.0 の `{RAVEN}:list_check_runs_for_sha` に切り替え。`gh api repos/<owner>/<repo>/commits/<sha>/check-runs` は、discovery 時点でこのツールが無い（v0.5.0 未満）か schema 不一致の場合だけ使うフォールバックへ降格した。実行時の tool error / transport failure では経路を切り替えず `CI: unknown` で停止する（`gh api` は実行ユーザー token の別認証経路であり、「異なる認証経路を自動的に試さない」に反するため）
- 第一選択の出力検証を契約に明記: 応答の `sha` が入力の `reviewedHeadSha` と一致すること、`pagination.complete=true` であること（false / 欠落は `CI: unknown`）、各 run の `head_sha` が一致すること、`conclusion` は未完了 run で `null` になり得るので `status` と併せて `CI: pending` と判定すること、`check_runs` が空配列でも正常応答であること。再実行 run の集約はツール側（`deduplication.strategy = latest_id_per_app_and_name`）に任せ、skill 側の「同 App・同 `name` は ID 最大を採用」は `gh api` フォールバック時だけの手順に限定した。required / optional と合否判定はツール出力に含まれないこと、取得対象が check runs だけで Status API の commit status を含まないことも明記
- `thread-owl-pr-reviewer` に `{RAVEN}` の logical alias と discovery 手順を追加。用途を CI check runs の read に限定し、review-raven が gateway 経由で実行ユーザーの GitHub token を使う（thread-owl の GitHub App とは別経路の）ことを明記したうえで、O-02 / O-08 の「review-raven で迂回しない」と矛盾しないようにした。`{RAVEN}` は任意 capability であり、未解決でも `BLOCKED_MCP_DISCOVERY` にせず `gh api` フォールバックへ固定する
- `review-raven-thread-owl-cycle` の R-00 で `list_check_runs_for_sha` を任意 capability として判定・固定するよう変更し、必要な MCP サーバー表・論理 alias 表・ツール対応表の check runs 読み取りの担当を `github` から `review-raven` へ移した

## [2.22.0] - 2026-09-16

### ✨ 新機能

- #290 に対応し、`review-raven-thread-owl-cycle` にレビュー完了待機（Phase W / R-22）を追加。`--mcp-http` 構成では、`enqueue_review` の直後に `mcp-resource-subscriber` で thread-owl v0.4.3 の `review://status/{owner}/{repo}/{prNumber}` を購読する。完了後はスレッドを実際に取得してレビュー対応へ進むので、PR 作成・更新後の待機から再レビュー往復まで同一セッションで回せる。`NOTIFICATION_TIMEOUT` / `RESOURCE_NOT_FOUND` / `SUBSCRIPTION_NOT_HONORED` の扱いを定義。`--webhook-mcp-http` では二重 enqueue を避けるため待機しない。完了判定では `headSha` と current PR head を enqueue 直前に固定した HEAD と照合し、null や不一致は `REVIEW_HEAD_MISMATCH` として fail-closed で停止する。購読 URL は `MCP_PROBE_URL` → `MCP_GATEWAY_PUBLIC_URL` + `/mcp/thread-owl` の順で解決する（reviewer skill の queue 待機例にあった未定義の `THREAD_OWL_MCP_URL` も同じ規則に修正）
- `thread-owl-pr-reviewer` の `initial-review` / `re-review` は、verdict にかかわらず最後に `post_summary_comment` をちょうど 1 回呼ぶよう変更（approve 以外は `## @thread-owl Review Result` 形式）。`headSha` に reviewed head を渡し、inline 指摘だけのレビューでも待機側が完了を検知できるようにした

### 🐛 バグ修正

- #291 に対応し、thread-owl の Verdict コメントの照合規則（行分割と `\r` の扱い、バッククォートを含む 3 行の正規表現、各行ちょうど 1 行）を定義し、`thread-owl-pr-reviewer` と `review-raven-thread-owl-cycle` に同じ内容で配置。両 skill の規則が一致すること、テンプレートが規則に適合し thread-owl#217 の逸脱例が不適合となることを Go テストで検証
- reviewer 側（O-12）で Verdict 投稿前後の書式検証を必須化し、不一致は `VERDICT_FORMAT_INVALID` として投稿・再投稿せず停止。テンプレートの固定部分と自由記述部分の境界、および逸脱の NG 例を明記
- reviewed 側（R-18b / Phase 7 / Phase 8）で `AWAITING_THREAD_OWL_VERDICT` の理由を `VERDICT_NOT_POSTED` / `VERDICT_FORMAT_MISMATCH` / `VERDICT_HEAD_MISMATCH` に分けて報告
- #295 に対応し、両 skill の CI 判定（O-06 / Snapshot Guard / R-16 / Phase 6.5）が使う check runs の取得を、固定した head SHA を入力とする read（`list_check_runs_for_sha`）へ変更。SHA 入力の MCP capability が無い場合は `gh api repos/<owner>/<repo>/commits/<sha>/check-runs` を read-only で使う。公式 GitHub MCP の `get_check_runs` は PR 番号入力で `head_sha` を返さず SHA 照合ができないため、CI 判定の根拠にしないと明記した（この経路に binding した reviewer では CI が unknown になり、Verdict APPROVED を出せなかった）

## [2.21.4] - 2026-09-11

### 🔄 変更

- #287 に対応し、`review-raven-thread-owl-cycle` のカバレッジ確認（R-17 / Phase 6.6）で Codecov を一律 patch coverage 100% のゲートにしない実行契約へ更新。明示的な閾値がない場合は情報提供（informative）として扱い、テスト追加は行の網羅ではなく振る舞い・境界・状態遷移の契約検証を優先。設計上カバー不要な行の例外扱い、同一サイクル内のカバレッジ修正上限（最大1回）、および `max_cycles` 到達後の人手エスカレーションへの合流を定義

## [2.21.3] - 2026-09-11

### 🔧 改善

- #285 に対応し、GitHub Release 本文へ CHANGELOG、Go install、各OS向け成果物、チェックサム、対象コミットの検証情報を自動掲載するよう変更

## [2.21.2] - 2026-09-11

### 🔧 改善

- #281 に対応し、Go module build info を CLI と skill manifest の共通バージョン情報源として使用。Makefile と README のリリース番号固定を除去し、Git tag を基準にしたリリース workflow の手動 dispatch を追加

## [2.21.1] - 2026-09-11

### 🔄 変更

- `make pull-main` が playwright-mcp の `:main` イメージを優先して取得し、manifest 未公開時のみ `:latest` へフォールバックするよう変更。`make start-main` は pull せず、取得済みのローカルイメージを起動するよう変更
- #278 に対応し、reviewed-side の必須コメント投稿者ゲートで review-raven の `get_review_threads(include_bodies=false)` を第一選択に変更。全 thread / comment の metadata と `pagination.complete` を検証してから `include_bodies=true` の本文取得へ進み、投稿者情報の欠落、取得失敗、ページネーション未完了は fail-closed で停止するよう実行契約を更新

## [2.21.0] - 2026-09-10

### 📚 ドキュメント

- #261 に対応し、reviewed-side / reviewer-side の skill が MCP client 固有の namespace を直書きせず、logical alias を discovery・read 検証で固定する実行契約を追加。候補の曖昧さ、未接続、schema 不一致、read 失敗は `blocked` として fail-closed に扱う
- #262 に対応し、R-16 / O-06 の CI 判定を PR 番号ベースの `get_check_runs` と current head SHA の照合へ固定。`combined status` を使用禁止とし、失敗ログは client の MCP capability または `gh run view --log-failed` へ分岐する実行契約を追加
- #263 に対応し、投稿者ゲートの login を小文字化と末尾 `[bot]` suffix の 1 回限定除去で正規化して canonical allowlist と比較。`author_association` を信頼判定に使わない規則を追加
- #264 の検証結果を記録し、thread-owl / review-raven の全件取得は server 内の cursor 巡回で保証されるため、skill 側の停止条件は追加しない方針を明記。`pageInfo` は correctness ではなく透明性の低優先度改善として扱う
- #265 に対応し、reviewed-side の R-00〜R-21（R-08a/b・R-18a/b を含む）へ precondition、primary tool、input / output、side effect、guard、fallback、failure / stop、evidence の 8 項目を記入。discovery 固定、本文取得前の投稿者ゲート、current head / CI SHA、queue mode、merge の人手境界を各行の契約として明記
- #266 に対応し、reviewer-side の O-00〜O-21 へ実行契約 8 項目を記入。reviewedHeadSha の remote snapshot / CI / inline / APPROVE 間の固定、Independent Stage 先行、queue の read と待機の分離、allowlist read 拒否時の fail-closed、current diff の投稿位置分岐を各行の契約として明記
- #267 に対応し、R-00 で R-10 / R-14 / R-19 の GitHub write binding と投稿 identity を固定する契約を追加。get_me を停止条件から外し、comment ID と PR 上の author.login の再取得による観測を定義し、実測結果を棚卸しへ記録
- #250 に対応し、プロジェクト固有の CI/CD 通知 bot をスキル本体の allowlist から分離。`.review-raven/trusted-comment-authors.json` の `version: 1` / `additional_logins` を固定した base ref から読み、base allowlist と union する規則を追加。PR HEAD 由来の設定、wildcard、暗黙の権限判定を禁止し、設定の読み取り・検証失敗は fail-closed とした
- #258 の review-raven-thread-owl-cycle / thread-owl-pr-reviewer について、手順ごとの CLI・MCP ツール・未使用理由・移行可否を再調査できる棚卸しフォーマットを追加
- 複数 LLM での再実行に向け、skill・review-raven・thread-owl・mcp-resource-subscriber・gateway の実行契約、受入れ条件、E2E・観測性のスコープを文書化
- #258 の棚卸しに Run 2（Claude Opus 5 / Claude Code、mcp-gateway 経由）を追記。別 client で同じ論理名がどの tool へ解決されるかを実測し、Run 1 との判定差分を記録
  - 論理名 `{GH}` / `{RAVEN}` / `{OWL}` は client ごとに tool 名・区切り文字・呼び出し形が変わるため、文字列一致で解決できないことを実証（`mcp__review_raven__*` → `mcp__review-raven__*`、操作別 tool → `method` 引数型）
  - CI 判定は combined status を使用禁止とし、check runs を根拠にする。merged かつ全 check success の PR で `get_status` が `state: pending` / `total_count: 0` を返す実測に基づく
  - 投稿者ゲートの login が経路によって `thread-owl` / `thread-owl[bot]` に揺れ、`author_association` が bot でも `NONE` になることを実測。正規化規則を受入れ条件へ追加
  - thread 一覧の `pageInfo` が thread-owl / review-raven のどちらにも無く、取りこぼしを検出できないことを新規の高優先課題として記録

## [2.20.0] - 2026-09-09

### 🔄 変更

- `review-raven-thread-owl-cycle` のサイクル状態管理を、隠し HTML コメントによるアノテーションから**人間が読める Markdown ブロック**へ移行 — #251 / #249
  - `<!-- review-raven: cycles_done=N, handled_comments=... -->` を廃止し、`### サイクル状態` ブロック（`cycles_done` / `max_cycles` / `expected_head` / `handled_comments`）を PR コメント本文に書くようにした
  - **`max_cycles` を記録対象に追加**。従来は呼び出しごとにエージェントの内部にしか存在せず PR 上に痕跡が残らなかったため、適用値が正しかったかを後から検証できなかった（#249）
  - Phase 0 の復元は新形式を優先し、見つからない場合のみ旧アノテーションへフォールバックする。進行中の PR で `cycles_done` の復元に失敗すると上限ゲートが黙って外れ、`handled_comments` も失われて重複対応が起きるため、移行期間の互換として残す。新規の書き込みでは旧形式を出力しない
  - 復元した `max_cycles` で固定値を上書きしない。食い違う場合は報告したうえで固定値のまま続行する（エージェントが過去の記録に追随して上限を動かせないようにするため）
  - 書式は 1 行 1 キーに固定し、折り返しや `<details>` での畳み込みを禁止して、復元を本文の行単位パースだけで完結させる

### 🗑️ 削除

- Copilot review 専用の `pr-review-cycle` skill テンプレート（`docs/skills/pr-review-cycle.md`）を廃止・削除
  - GitHub Copilot は解約済みで、**対象となるレビュアーが存在しない**
  - 原本である review-raven 側の `docs/skills/pr-review-cycle.ja.md` / `.md` は review-raven#122 で既に削除されており、本リポジトリのコピーだけが残っていた。`review-raven-thread-owl-cycle` からの参照リンク 2 箇所は**すでに 404** になっていた
  - `SKILL.md` のスコープ注記を「`pr-review-cycle` は廃止済み」に改め、関連スキル節のリンクを reviewer 側の `thread-owl-pr-reviewer` へ差し替えた
  - `docs/skills/` はこれで空になったため、README のディレクトリ構成からも削除

## [2.19.0] - 2026-09-09

### 🔄 変更

- `review-raven-thread-owl-cycle` / `pr-review-cycle` の再レビュー上限（`max_cycles`）をエージェントの裁量から外し、人の操作に固定 — review-raven#121
  - 「必要に応じて調整する」記述を削除し、`max_cycles` は固定値（thread-owl 側は 3、Copilot 側はサーバー既定を使う `0`）でエージェントは変更できないと明記。「Human in the loop だから引き上げてよい」という例外も設けない（skill の内側から起動元が自動サイクルか手動起動かを判別できず、誤判定が無警告で起きるため）
  - 延長は人が「続行」と明示指示した場合にのみ発生する経路として手順化。エージェントは提案のみ可能
  - 上限が止めるのは `@thread-owl re-review requested` の投稿と queue 登録（＝自動継続のトリガー）だけであり、指摘の分類・修正・コミット・返信・resolve は通常どおり行うことを明記
  - `ESCALATE` が回避すべき失敗状態ではなく、人のマージ判断へ合流する正常な経路であることを明記
- `thread-owl-pr-reviewer` スキルで `Verdict: APPROVED` 判定時に、固定テンプレートだけでなくレビュー観点サマリー（主な確認観点・判定根拠）を Verdict コメントへ含めて投稿するよう更新 — #246
  - `review-raven` のマージゲート判定が依存する見出し（`## @thread-owl Review Verdict: APPROVED`）および末尾メタデータ（`Reviewed HEAD SHA` / `Status`）の形式・文言は厳格に維持しつつ、中間にレビューサマリーを記述する指示を追加

### 🐛 修正

- `mcp-docker skill status` の「古い」が新旧どちらの向きの不一致か判定できず、**古いバイナリで `skill install` すると確認なしで配置済みを旧版へ巻き戻していた**問題を修正 — #252
  - `skills/catalog.json` に skill ごとの revision を追加。内容ハッシュは一致するかしか答えられないため、方向判定は revision で行う
  - 配置済み revision が実行中バイナリの埋め込みより新しい場合に新状態 `バイナリが古い` を報告し、バイナリを入れ直すよう促す
  - `skill install` は巻き戻しを専用アクションとして扱い、管理外の上書きと同様に確認プロンプトを挟む（`--force` を付けても確認は省略されない）
  - `skill status` / `skill list` の表示に revision を出し、不一致の方向が読めるようにした
  - revision を記録しない配置（revision 導入前）は方向を判定できないため、従来どおり `古い` として扱う
  - `skills/<name>/` の変更時に revision の更新を CI（`scripts/check-skill-revision.sh`）で強制。更新忘れを誤判定ではなく CI 失敗として顕在化させる

## [2.18.0] - 2026-09-08

### ✨ 機能追加

- レビュー基盤 skill（`review-raven-thread-owl-cycle` / `thread-owl-pr-reviewer`）を `skills/` に収蔵し、`mcp-docker skill` サブコマンドで Claude / Copilot / Codex / Antigravity CLI へ配置できるようにした — #242
  - `skill list` / `skill status` / `skill install` / `skill uninstall` と `make skill-*` ターゲットを追加。`--agent` / `--skill` で対象を絞り、`--dry-run` で計画を確認できる
  - skill 本体はバイナリへ埋め込むため、リポジトリ外からでも 1 コマンドで配置できる
  - 配置先に `.mcp-docker-skill.json`（source ハッシュ・配置時バージョン）を残し、`最新` / `古い` / `ローカル改変あり` / `管理外` / `未配置` を判定する。再実行は冪等
  - 管理外（手動コピー）の配置の上書きと削除は確認プロンプトを挟み、`skill uninstall` は `--force` なしでは管理外の配置を削除しない
  - 配置先にユーザーが置いたファイル（隠しファイル・隠しディレクトリを含む）は管理対象外として扱い、更新でも削除でも残す。`skill uninstall` はマニフェスト記録ファイルのみを削除し、ユーザーファイルが残る場合はディレクトリを残す（`--force` でディレクトリごと削除）
  - 収蔵元は review-raven（`review-raven-thread-owl-cycle`）と thread-owl（`thread-owl-pr-reviewer`）。移動に伴い、skill 内の手動コピー手順を `mcp-docker skill install` へ、リポジトリ相対リンクを絶対 URL へ置き換えた
- agy 向け過渡期アダプタの `GATEWAY_LEGACY_ADAPTER_ENABLED` を Compose に追加（既定無効）。有効化・登録・撤去とマージ後の実構成 E2E 手順を文書化 — #240
  - 全 upstream の対応判定、起動ログによる有効・無効の反映確認、不正な設定値による起動失敗を運用手順に明記

### 🔄 変更

- `review-raven-thread-owl-cycle` に、再レビュー依頼時の review queue 登録手順を thread-owl の起動モード別に明記 — squirrel-notifier#253
  - `--mcp-http`（Mcp-Docker の既定。`POST /webhook` を提供しない）では `@thread-owl re-review requested` コメントの投稿だけでは queue に何も積まれず、レビューサイクルが静かに停止する。`enqueue_review(reason: "re-review-requested")` を必須手順とした
  - `--webhook-mcp-http` では thread-owl 自身が enqueue するため明示 enqueue を行わない。queue の中身は PR キーで dedup されるが通知 listener は enqueue のたびに発火するため、重ねて呼ぶと `notifications/resources/updated` が二重に飛び reviewer が二重起動し得る
  - 「起動モードの判定」節を追加し、全体フロー・Phase U6・注意事項・ツール対応表をモード条件付きの記述に揃えた
  - 起動モードを判定できない場合は手動 enqueue せず停止する。webhook はリトライを伴う非同期配送のため、ある時点で queue に載っていないことは未到達の証拠にならず、queue の観測結果から起動モードを推定してはならない
  - `thread-owl` MCP サーバーを必要サーバーに追加。フォールバック経路がないため、利用できない場合は cycle を完了扱いにせず停止する
- `thread-owl-pr-reviewer` に「ハンドオフ提示」節を追加し、レビュー完了時に実装 CLI へ渡す次アクションをテキストで提示するようにした — squirrel-notifier#255 / #256 / #257 への準備
  - 対応が必要な場合はコピー可能な 1 行のプロンプトを、サイクル終了とみなせる場合は完了である旨を提示する
  - 提示のみで修正側 skill は起動しない（reviewer と reviewed は別セッション）
- `review-raven-thread-owl-cycle` に `agents/openai.yaml` を追加し、両 skill の構成を揃えた。Codex の system skill が持つ規約に合わせたもので、harness が読む設定のため他クライアントは無視する
- 両 skill の `agents/openai.yaml` に `policy.allow_implicit_invocation: false` を設定した。いずれも明示起動で使う運用のため、既定のモデルコンテキストへの注入を止める
- `main.version` の既定値を `dev` にした。従来は `2.14.0` 固定でリリースのたびに更新されず陳腐化していた。Makefile と release.yml は `-X main.version=<VERSION>` で上書きするためリリース物の表示は変わらないが、ldflags なしでビルドしたバイナリが誤ったバージョンを名乗り、`mcp-docker skill install` の書き出すマニフェストにもその値が残る経路があった

### 🐛 バグ修正

- `review-raven-thread-owl-cycle` の必須コメント投稿者ゲートから信頼済み identity 4 件（`cloudflare-workers-and-pages` / `mcp-gateway-authentication-app` の suffix あり・なし）が欠落していたのを復元。#243 で skill を Mcp-Docker へ収蔵した際、収蔵元とした review-raven のリポジトリ内テンプレートが、実際に各 CLI へ配置されていた版より古かったことによる。とくに `mcp-gateway-authentication-app` は本スキル自身が PR へ書き込むときの App identity であり、欠けると次サイクルの投稿者ゲートが自分の書き込みを未信頼と判定して恒久的に停止する。あわせて、同じ PR への書き込みでも記録される identity が経路によって変わること（GitHub MCP 経由の issue comment は App の login、review-raven MCP のスレッド返信や `gh` CLI は実行ユーザーの login）を明記した
- `TestRegisterTimeoutOnAddCommand` / `TestRegisterTimeoutOnPruneCommand` の flaky を解消。タイムアウト予算 2s が Windows の `cmd.exe` 起動オーバーヘッドに近すぎ、負荷時に本来タイムアウトさせたくない `list` 段階で先にタイムアウトしていた。予算を helper の sleep (10s) の半分となる 5s に引き上げ、満たすべき条件を定数のコメントに明記した

## [2.17.0] - 2026-09-03

### ✨ 機能追加

- `make health-check` / `make health-check-quick` を追加し、Windows でも Git for Windows の Bash を経由してサービスと GitHub App credential を診断できるようにした — #229
- `mcp-docker conformance` と `make mcp-conformance` を追加し、実 gateway route 上で MCP `2026-07-28` の discovery、stateless operation、resource read、subscription ack/notification、legacy `initialize` 拒否を検証できるようにした。gateway 固有の buffering header は `--require-no-buffering` で明示的に検証する — #230

### 🔒 セキュリティ

- GitHub upstream 認証を静的 GPAT から短命の GitHub App installation token に移行し、`github-mcp`・`mcp-gateway`・`review-raven` の runtime 環境から GPAT を削除 — #225
- loopback の gateway 資格情報診断を使い、秘密値を表示せず installation token の取得・更新状態を検証する health-check を追加 — #225

### 🔄 変更

- `mcp-docker register` における `AntigravityAgent` を、独自の設定ファイル（`~/.gemini/config/mcp_config.json`）直接読み書き方式から `agy mcp` CLI 呼び出し方式へ移行 — #237
  - `agy mcp add / remove / list` を `Runner` 経由で実行するようにリファクタリングし、他エージェント（Claude / Copilot / Codex）と設計を統一
  - dry-run（`PrintPlan` / `PrintPrunePlan`）で `agy mcp` の実コマンドが表示されるよう改善
  - 不要となった直接ファイル書き込みコード（`safeWriteFile` 等）およびファイルベーステストを整理・削除
  - `README.md` および E2E runbook に、`agy` CLI の最小対応バージョン要件（v1.1.16+）を明記
- mcp-gateway コンテナへ渡していた旧 `GITHUB_MCP_CLIENT_ID` / `GITHUB_MCP_CLIENT_SECRET` / `GITHUB_MCP_OAUTH_SCOPES` alias を廃止し、canonical `OAUTH_*` のみに統一した。既存 `.env` の client credential は `make` 内の旧名→新名フォールバックで移行可能 — #228

## [2.16.3] - 2026-07-16

### 🐛 バグ修正

- `mcp-docker register` で Antigravity を対象に選択した際、`~/.gemini/config/mcp_config.json` が空ファイル（サイズ0）で存在すると `unexpected end of JSON input` で失敗する問題を修正 — #221
  - `AntigravityAgent` の `ListEntries`/`Add`/`Remove` で、存在するが空のファイルをファイル未存在時と同様に扱うよう修正
  - 壊れた JSON（非空の不正データ）は従来通りエラーとする

## [2.16.2] - 2026-07-14

### 🐛 バグ修正

- `make register` で Antigravity に登録する際の設定ファイルパスを、最新仕様である `~/.gemini/config/mcp_config.json` に更新
- `make setup-tls` が mkcert を UAC 昇格して実行していたため、WinGet のシンボリックリンク経由で異常終了する問題を修正
  - mkcert は実行ユーザーの証明書ストアへ登録するため、通常ユーザーとして直接実行するよう変更
  - 管理者として実行して別ユーザーのプロファイル・証明書ストアへ CA を作成してしまう問題も解消
  - `JAVA_HOME` がある通常ユーザー環境で Java の `cacerts` への登録がアクセス拒否になるため、mkcert の登録先を Windows の証明書ストアだけに限定

### ✨ 機能追加

- `make setup-tls` が `NODE_EXTRA_CA_CERTS` を User スコープ環境変数にも自動設定するよう変更 — #217
  - `.env` は docker compose にしか渡らず、ホスト側で直接起動する Node 製 MCP クライアント（mcp-resource-subscriber、およびそれを子プロセス起動する Squirrel Notifier 等）が mkcert ローカル CA を信頼できず TLS 接続に失敗していた
  - 別の値が設定済みの場合は上書きせず、PEM 連結による統合手順を警告表示（`NODE_EXTRA_CA_CERTS` は 1 ファイルのみ指定可能なため）
  - 判定ロジック `Get-NodeExtraCaCertsAction` は `scripts/lib/setup-tls-functions.ps1` に配置し Pester で単体テスト

## [2.16.1] - 2026-07-10

### 🐛 バグ修正

- `make start-gateway`（および `restart-gateway`）が起動するサービス一覧に `thread-owl` が含まれておらず、`make restart-gateway` を実行すると `thread-owl` コンテナが停止したまま復帰しない問題を修正
  - `start-main` / `pull-main` は #163/#164 で既に対応済みだったが、`start-gateway` 側は同じ修正が漏れていた
  - `docker compose up -d --remove-orphans` の対象サービスに `thread-owl` を追加
- `make setup-tls` が Windows PowerShell 5.1（`powershell.exe`）経由だと `scripts/setup-tls.ps1` の日本語文字列（BOM なし UTF-8）をシステムのレガシーコードページで誤読し、パースエラーで即座に失敗する問題を修正
  - `pwsh`（PowerShell 7+）を明示的に使用するよう変更。未インストール時は winget でのインストール手順を案内してから終了する
  - pwsh 存在確認は `scripts/require-pwsh.sh` に分離。一部の Windows 版 GNU Make バイナリは Makefile recipe に埋め込んだ日本語リテラルを誤って再エンコードし `@echo` 出力を文字化けさせるため、日本語メッセージは bash が直接読むスクリプトファイル側に置いて回避する
- `scripts/setup-tls.ps1` の進捗表示（`Write-Host`）が Git Bash 経由のパイプ実行時に文字化けする問題を修正 — `[Console]::OutputEncoding` を UTF-8 に明示固定

## [2.16.0] - 2026-07-10

### 🔄 変更

- `GITHUB_MCP_GATEWAY_IMAGE` のデフォルトを `:main` から `:latest` に復帰
  - mcp-gateway v0.9.0 リリースにより、builtin AS（v0.8.0 収録）と TLS 終端（v0.9.0 収録、mcp-gateway#201）の両方が `:latest` に揃ったため
  - リリース前の main ブランチビルドが必要な場合は従来どおり `make pull-main` / `make start-main` を使用

### ✨ 機能追加

- ローカル HTTPS (TLS) 接続のための自動セットアップ機能を追加 — #202
  - `make setup-tls`（`scripts/setup-tls.ps1`）: winget による mkcert の非対話インストール、ローカル CA の信頼登録（`mkcert -install` のみ局所 UAC 昇格）、`./config/certs/` への localhost / 127.0.0.1 宛て証明書生成、`.env` の自動構成（`MCP_GATEWAY_PUBLIC_URL` / `MCP_GATEWAY_TLS_CERT_PATH` / `MCP_GATEWAY_TLS_KEY_PATH` / `NODE_EXTRA_CA_CERTS`）を実施
  - `docker-compose.yml`: `./config/certs` を `/data/certs` として読み取り専用マウントし、TLS 環境変数を mcp-gateway に受け渡し（未設定時は従来どおり HTTP）
  - `scripts/health-check.sh`: gateway URL のホストが `localhost` / `127.0.0.1` の HTTPS の場合に curl へ `-k` を自動付与（mkcert ローカル CA 未信頼環境での疎通確認失敗を防止）。authority 解析による host 完全一致判定で、userinfo 付き URL や外部ホストでは証明書検証を維持
  - `mcp-docker register`: 登録 URL・prune 判定の origin を `MCP_GATEWAY_PUBLIC_URL`（旧名 `MCP_GATEWAY_BASE_URL`）に追従させ、TLS 有効時に HTTPS エンドポイントが登録されるよう変更（未設定時は従来どおり `http://127.0.0.1:<port>`）
  - `setup-tls.ps1` は証明書生成時の CA fingerprint を `config/certs/.ca-fingerprint` に記録し、CA 再生成後の旧証明書再利用を防止
  - mcp-gateway 側の TLS 終端実装（mcp-gateway#201）とペアで機能

- PowerShell テスト基盤（Pester + PSScriptAnalyzer）を整備 — #204
  - `scripts/setup-tls.ps1` の `.env` 更新・証明書再利用判定ロジックを `scripts/lib/setup-tls-functions.ps1` に分離（mkcert / winget / UAC 昇格などの環境依存処理は本体に残置）
  - `tests/powershell/setup-tls.Tests.ps1`（Pester 5 形式）: `Set-EnvValue` / `Get-EnvValue` の置換・追記・BOM なし UTF-8 書き込み、CA fingerprint 比較による証明書再生成判定（PR #203 レビュー指摘の固定化）を検証
  - CI に `windows-latest` の PSScriptAnalyzer + Pester ジョブを追加。除外ルールは `PSScriptAnalyzerSettings.psd1` に理由付きで明文化

- `ROUTE_REVIEW_RAVEN` に `upstream_provider_token=true` を追加 — #197
  - `OAUTH_PROVIDER=builtin` モードで gateway JWT の代わりに GitHub provider token が review-raven upstream に注入されるようになる
  - gateway が独自 JWT を発行して provider token を破棄することで発生していた GitHub API 401 / `REAUTH_REQUIRED` を解消（mcp-gateway#186 の根本修正）

### 🐛 バグ修正

- `mcp-docker register --prune` が TLS 切替前の旧 origin で登録されたエントリを検出できない問題を修正 — #206
  - stale 判定を複数 origin 照合に拡張し、`MCP_GATEWAY_PUBLIC_URL` 由来の現 origin に加えてデフォルト origin（`http://127.0.0.1:<port>/`）も既知の gateway origin として照合
  - compose から削除済みかつ旧 origin で登録されたエントリが「削除対象の stale エントリはありません」と誤報告されたまま残留していた
- Windows で `TestRegisterTimeoutOnAddCommand` / `TestRegisterTimeoutOnPruneCommand` が cmd.exe の起動オーバーヘッドにより `claude list` 段階で誤ってタイムアウトする flaky を修正（タイムアウトを 100ms から 2s に緩和）
- `thread-owl` サービスの起動モードを実体に合わせて修正 — #199
  - `command` を `--webhook-mcp-http` から `--mcp-http` に変更（Webhook 受信経路が存在しないため）
  - 未使用の `GITHUB_WEBHOOK_SECRET` 環境変数を削除（Webhook 受信を再導入する際に thread-owl#112 / Mcp-Docker#195 側で改めて追加）
- Windows 版 GNU Make からシェルスクリプトを実行した際、`/bin/bash` が WSL の `bash.exe` に誤解決される問題を修正
  - Windows では検出済みの Git for Windows Bash を明示し、`make lint-shell` と `make rotate-secret` を安定して実行可能に変更
  - `rotate-secret.sh` では Git Bash のパス変換を無効化し、永続 `config.yaml` の削除結果を検証

### 🔐 セキュリティ

- `ROUTE_GITHUB` / `ROUTE_REVIEW_RAVEN` / `ROUTE_THREAD_OWL` の `auth=none` を削除し、gateway OAuth 認証を必須化 — mcp-gateway#184
  - `ROUTE_GITHUB`: オーナーの PAT を注入する `upstream_bearer_token_env` は引き続き機能する。認証なしで 44 ツールが公開されていたリスクを解消
  - `ROUTE_REVIEW_RAVEN`: `auth=none` は review-raven が `X-Authenticated-User` ヘッダーを期待する設計と不整合であり、MCP 認証が機能しない状態だった
  - `ROUTE_THREAD_OWL`: GitHub App トークンによる高権限操作（Issue / PR / レビュー書き込み）が認証なしで露出していたリスクを解消
  - `ROUTE_PLAYWRIGHT` は認証不要な設計のまま維持（ローカルブラウザ制御専用）

### 📝 ドキュメント

- GitHub App の Web UI 作業手順を `docs/github-app-setup.md` に詳細化 — #207
  - 現行 GitHub Web UI（2026-07 時点）の画面遷移・フィールドラベルに基づく新規登録手順、Client ID / Client secret の取得、TLS 切替時の Homepage URL / Callback URL 変更手順、トラブルシューティングを記載
  - README の「GitHub App 登録」を要点のみに縮約し、詳細ドキュメントへの導線を追加。「ローカル HTTPS (TLS)」節を新設（`make setup-tls` と切替後の手作業の案内）
  - `.env.template` のコメントから詳細ドキュメントを参照

## [2.15.0] - 2026-06-21

### ✨ 機能追加

- mcp-gateway の OIDC AS（builtin）を Compose に統合 — #185
  - `GITHUB_MCP_GATEWAY_IMAGE` デフォルトを `:main` に変更（builtin AS 実装を含む main ブランチを使用）
  - `OAUTH_PROVIDER` デフォルトを `builtin` に変更（gateway 自身が OIDC AS として動作。GitHub OAuth App は social login のみに使用）

### 🔄 変更

- Cloudflare MCP を gateway 経由（`upstream_oauth=auto`）から直接接続方式に変更
  - `ROUTE_CLOUDFLARE`（upstream_oauth 委任）を docker-compose.yml から削除
  - `config/mcp-external.yml` に Cloudflare 直接接続エントリを例示（コメントアウト）
  - MCP クライアントが `https://mcp.cloudflare.com/mcp` へ直接 OAuth 認可を行う構成に統一
  - **背景**: agy（Antigravity CLI）の既知バグ [#25](https://github.com/google-antigravity/antigravity-cli/issues/25)・[#348](https://github.com/google-antigravity/antigravity-cli/issues/348) により、HTTP MCP + upstream OAuth 委任フローが動作しないため

- review-raven の `auth=none` フォールバック対応として、gateway / review-raven コンテナに必要な環境変数を注入 — #182
  - gateway: `GITHUB_PERSONAL_ACCESS_TOKEN` を環境変数として追加し、`ROUTE_GITHUB` に `upstream_bearer_token_env=GITHUB_PERSONAL_ACCESS_TOKEN` を設定
  - `ROUTE_REVIEW_RAVEN` / `ROUTE_THREAD_OWL` に `auth=none` を追加
  - review-raven: `GITHUB_PERSONAL_ACCESS_TOKEN` と `REVIEW_RAVEN_DEFAULT_USER` を注入

- MCP ゲートウェイの GitHub トークン自動ローテーションをデフォルトで有効化（`MCP_GATEWAY_GITHUB_REFRESH_ENABLED=true`） — #178
  - `docker-compose.yml` でのデフォルト値を `true` に設定
  - `.env.template` に `MCP_GATEWAY_GITHUB_REFRESH_ENABLED=true` を明記し、自動ローテーション機能の利用を推奨するドキュメントを追加

### 🐛 バグ修正

- mcp-gateway の route prefix strip 後に `review-raven` / `thread-owl` の root へ転送され、MCP initialize が 404 になる問題を修正 — #180
  - 各 route の upstream URL に内部 MCP endpoint `/mcp` を明記
  - `thread-owl` の `MCP_HTTP_PATH=/mcp/thread-owl` を削除し、外部 route prefix と内部 endpoint の責務を分離
- `mcp-docker register` コマンドでエージェント（特に Codex CLI など）の登録・登録確認を行う際、OAuth 認証のキャンセルや失敗によって外部コマンドが応答なしのままハングアップする問題を修正 — #175
  - 各エージェントに対する外部コマンド実行（登録確認 `ListEntries`、登録 `Register`、削除 `pruneAgent`）にデフォルト 3 分のタイムアウトを設定
  - タイムアウト発生時は安全にエラー終了させるとともに、OAuth認証フローの失敗やキャンセルが発生した可能性を示す親切なエラーメッセージを出力
  - タイムアウト時間は環境変数 `MCP_DOCKER_REGISTER_TIMEOUT` からカスタマイズ可能に

### 📝 ドキュメント

- mcp-gateway の GitHub App 移行に合わせ、`.env.template` / `README.md` の作成手順・callback URL・permission 設定を更新 — #183
  - `OAUTH_CLIENT_ID` の例を GitHub App Client ID の `Iv23...` 形式に更新
  - `docker-compose.yml` で OAuth 監査ログを `/data/logs/auth-audit.jsonl` に永続化


## [2.14.0] - 2026-06-12

### ✨ 機能追加

- `mcp-docker register` に stale エントリ削除（prune）を追加 — #171
  - `--prune` で、定義ファイルに含まれなくなった gateway 配下（`http://127.0.0.1:<port>/...`）の既存登録を削除候補として提示・削除
  - gateway 配下以外の URL・URL 不明のエントリ（mcp-docker 管理外の可能性があるもの）は候補に含めない
  - 対話モードでは削除候補を番号選択（既定は削除しない）し、削除実行前に対象一覧つきの最終確認を表示
  - 非対話モードでは候補一覧と y/N 確認を表示し、`--yes` 指定時のみ確認を省略
  - 選択プロンプトに複数選択の入力例（`1,3 / all / none`）を表示

### 🐛 バグ修正

- `mcp-docker register` が `ROUTE_*` の Compose 変数展開に未対応で、cloudflare の serverUrl が壊れた値のまま agent に登録される問題を修正 — #167
  - `ROUTE_*` 値に Compose 互換の変数展開（`${VAR}` / `${VAR:-default}` / `${VAR:+alternative}`）を適用
  - `${VAR:+...}` の変数未設定などで展開後に空になったルートは登録対象からスキップ（gateway 側の空 `ROUTE_*` スキップと整合）
- `scripts/verify-mcp-endpoint.js` が `Accept` ヘッダー不足で HTTP 406 エラーになる問題を修正 — #168
  - mcp-gateway が要求する `Accept: application/json, text/event-stream` を送信するように変更
  - レスポンスが `text/event-stream` (SSE フレーミング) の場合に `data:` 行を抽出して JSON パースするように変更

### 🔧 改善

- `mcp-docker register` 実行時、既存登録確認と stale 検出（prune）で重複していた `list` コマンド実行（`ListEntries`）を排除し体感遅延を低減 — #173

### 📝 ドキュメント

- `mcp-docker register` の stale エントリ削除（prune）における「登録計画」という表現を「定義ファイル」に修正し、`--server` で絞り込んだ際の安全側の挙動を明確化

## [2.13.0] - 2026-06-11

### ⚠️ 破壊的変更

- `copilot-review-mcp` を `review-raven` へリネーム — #159
  - mcp-gateway の route を `/mcp/copilot-review` → `/mcp/review-raven` に変更（**破壊的**）
  - **アップグレード手順**:
    1. `make start-gateway`（`docker compose up --remove-orphans` により旧 `copilot-review-mcp` コンテナを自动除去）
    2. 各 CLI の旧登録キーを削除: `claude mcp remove --scope user copilot-review`（Copilot CLI / Codex CLI も同様に旧 `copilot-review` キーを削除）
    3. `make register-all REGISTER_FLAGS=--yes` で新名 `review-raven` を登録
  - イメージを `ghcr.io/scottlz0310/copilot-review-mcp` → `ghcr.io/scottlz0310/review-raven` に変更
  - 環境変数を改名: `ROUTE_COPILOT_REVIEW` → `ROUTE_REVIEW_RAVEN`、`COPILOT_REVIEW_MCP_IMAGE` → `REVIEW_RAVEN_IMAGE`、`COPILOT_REVIEW_MCP_PORT` → `REVIEW_RAVEN_PORT`（旧名フォールバックなし）
  - コンテナ名 `copilot-review-mcp` → `review-raven`、ボリューム `copilot-review-data` → `review-raven-data`（watch DB は空から再生成）
  - `scripts/health-check.sh --service` の対象名も `copilot-review-mcp` → `review-raven`
  - MCP ツール名（`start_copilot_review_watch` 等）は review-raven でも同名のため変更なし

### ✨ 機能追加

- Antigravity CLI への MCP 登録サポートを追加 — #165
  - `mcp-docker register` コマンドで `antigravity` を選択し、MCP サーバー定義を Antigravity の `mcp_config.json` に追加可能に

### 🔧 改善

- `make pull-main` / `make start-main` の開発版対象に thread-owl を追加 — #163
  - thread-owl のタグ分離（`:main` = 開発ビルド / `:latest` + `:vX.Y.Z` = 安定リリース）に追従
  - `THREAD_OWL_MAIN_IMAGE ?= ghcr.io/scottlz0310/thread-owl:main` を追加し、`pull-main` / `start-main` が thread-owl も `:main` を取得・起動
  - `make start-gateway` は従来通り `:latest`（安定版）で起動

### 📝 ドキュメント

- review platform における Mcp-Docker の責務を明文化 — #158
  - `docs/architecture-review-platform.md` を新規追加（orchestration / configuration automation layer としての定義・責務境界・bootstrap フロー）
  - README の関連リソースから新ドキュメントへの導線を追加

## [2.12.0] - 2026-06-01

### 🔧 改善

- Cloudflare ルートの環境変数駆動化 — #151
  - `docker-compose.yml` の Cloudflare 設定を `:?`（必須・未設定でエラー）から `:+`（条件付き展開）に変更
  - `CLOUDFLARE_API_TOKEN` を `.env` に設定するだけで自動有効化。`docker-compose.yml` の編集不要
  - mcp-gateway v0.5.1 の空 `ROUTE_*` スキップ対応と対になる変更

### 🐛 バグ修正

- `MCP_GITHUB_PAT` のネスト変数展開バグを修正 — #151
  - Docker Compose は `${VAR:-${OTHER}}` のネストを解釈しない仕様のため、`MCP_GITHUB_PAT` 未設定時にリテラル文字列がコンテナに渡っていた
  - Makefile 側でフォールバックを解決し、`docker-compose.yml` を単純なパススルーに変更
- Makefile が `OAUTH_CLIENT_ID` / `OAUTH_CLIENT_SECRET` を `.env` から読み取らない問題を修正 — #151（#147 フォロー）
  - 新変数名 `OAUTH_*` / 旧変数名 `GITHUB_MCP_*` の双方向フォールバックを整備

### 📦 依存関係更新

- mcp-gateway v0.5.1 に対応（空 `ROUTE_*` env var スキップ）

## [2.11.0] - 2026-05-18

### ✨ 新機能

- Remote MCP プロバイダーサポート追加（Cloudflare 対応・mcp-gateway v0.5.0 連携）— #146
  - `docker-compose.yml` に Cloudflare Remote MCP プロバイダー設定（コメントアウト済み）を追加
    - `ROUTE_CLOUDFLARE=/mcp/cloudflare|https://mcp.cloudflare.com/mcp|auth=oauth|upstream_bearer_token_env=CLOUDFLARE_API_TOKEN`
  - `.env.template` に `CLOUDFLARE_API_TOKEN` セクションを追加
  - README に Remote MCP プロバイダー設定ガイドを追加（Cloudflare を第一例として横展開パターンを文書化）

### 📦 依存関係更新

- `mcp-gateway v0.5.0` に対応（`upstream_bearer_token_env` 機能）

## [2.10.0] - 2026-05-18

### 🔧 改善

- `mcp-gateway v0.4.0` の `OAUTH_*` 環境変数移行に対応
  - `GITHUB_MCP_CLIENT_ID` → `OAUTH_CLIENT_ID`（旧変数名は後方互換フォールバックとして維持）
  - `GITHUB_MCP_CLIENT_SECRET` → `OAUTH_CLIENT_SECRET`（同上）
  - `GITHUB_MCP_OAUTH_SCOPES` → `OAUTH_SCOPES`（同上）
  - `docker-compose.yml` を二重フォールバック形式 `${OAUTH_CLIENT_ID:-${GITHUB_MCP_CLIENT_ID}}` に更新し、既存の `.env` を変更せずアップグレード可能に
- `.env.template` に `OAUTH_*` 変数を推奨変数として追記し、`GITHUB_MCP_*` を非推奨レガシーフォールバックとしてマーク

### ✨ 新機能

- `MCP_GATEWAY_GITHUB_REFRESH_ENABLED`（Phase A）を `docker-compose.yml` に追加（デフォルト `false`）
  - `true` に設定すると `mcp-gateway` がアクセストークンを透過的にローテーション
- `.env.template` に Phase B 内部 API 変数（`MCP_GATEWAY_INTERNAL_SECRET` / `MCP_GATEWAY_INTERNAL_PORT`）を追記

### 📦 依存関係更新

- `mcp-gateway v0.4.0` / `copilot-review-mcp v3.2.0` に対応

## [2.9.1] - 2026-05-10

### 📝 ドキュメント

- `docs/e2e-runbook-mcp-docker-cli.md` の `mcp-docker --help` 期待出力を v2.9.0 で追加された `--server <csv>|all` / `--interactive` を含む現行 CLI 出力に整合（PR #141 review）

## [2.9.0] - 2026-05-10

### ✨ 新機能

- `mcp-docker register` を対話モード対応に拡張（#134）
  - 引数なしかつ TTY 実行時は番号入力 UI で agent / MCP サーバーを複数選択
  - `--server <csv>|all` を新規追加し、`--agent claude,codex` のようなカンマ区切り指定にも対応
  - `--interactive` を明示指定したまま非 TTY 環境で起動した場合はエラーで終了
  - `make register` ターゲットを追加（`register-*` は後方互換のため維持）

## [2.8.0] - 2026-05-09

### 🐛 修正

- Windows では Makefile 経由の `mcp-docker` 成果物を `bin/mcp-docker.exe` として扱うよう修正（#133）
- `mcp-docker register --dry-run` が `--yes` なしで入力待ちにならないよう修正（#133）
- Go モジュールパスを `github.com/scottlz0310/mcp-docker/v2` に修正し `go install` でのグローバルインストールを可能に（#138）
  - 旧パスの `/tools` サフィックスが Go プロキシに不正解釈される問題を解消
  - v2.x.x タグに対応した `/v2` サフィックスを付与し `@latest` が正しく解決されるよう修正

### 🔧 改善

- Codecov upload を OIDC 認証に切り替え、アップロード失敗を CI で検出するよう調整

### 🗑️ 削除

- `mcp-docker register` への一本化に合わせ、Legacy の IDE 設定生成スクリプトと関連テストを削除
- 古い AI ツール向けルール、旧 issue template、旧単体 compose 例、Python/ci-helper 系の残骸を削除
- 現行実装から外れた設計メモと検証ログを `docs/archives/` に退避

## [2.7.0] - 2026-05-07

### ✨ 新機能

- `pull-main` / `start-main` / `restart-main` ターゲットを追加（#126）
  - `mcp-gateway` / `copilot-review-mcp` の `:main` イメージでリリース前の安定確認が可能
- `mcp-docker version` / `mcp-docker --version` / `mcp-docker -v` を追加
  - リリースバイナリではタグ名から内部バージョンを埋め込み

### 🔧 改善

- `mcp-gateway v0.3.0` / `copilot-review-mcp v3.0.0` の起動・設定変更に対応（#130）
  - OAuth 管理を `mcp-gateway` 側へ一元化した構成に整理
  - `MCP_GATEWAY_PUBLIC_URL` / `MCP_GATEWAY_BIND_ADDR` / `MCP_GATEWAY_KEY_PATH` / `MCP_CONFIG_FILE` を compose 設定に追加
  - `MCP_GATEWAY_BASE_URL` は後方互換エイリアスとして維持
- `localhost` 表記を `127.0.0.1` に統一し、OAuth callback URL と IDE 設定例の揺れを解消（#128 #129）
- gateway E2E 確認向けに compose 設定を調整（#127）
- `generate-ide-config.sh` / `health-check.sh` / README を `MCP_GATEWAY_PUBLIC_URL` 優先の説明に更新
- README に Makefile を使わず Go ツールチェーンから `mcp-docker` CLI をビルド・実行する手順を追加

### 🗑️ 削除

- `mcp-gateway-init` コンテナを削除（#125）
  - 現行の `mcp-gateway` イメージでトークンストア用ボリューム初期化を外部 init コンテナに依存しない構成へ移行

### 🧪 テスト

- `MCP_GATEWAY_PUBLIC_URL` が IDE 設定生成に反映され、`MCP_GATEWAY_BASE_URL` より優先されることを BATS で検証
- `mcp-docker --version` の Go テストを追加
- `cmd/mcp-docker/main.go` を Codecov 対象に戻し、CLI 実装コードのカバレッジを可視化

### 📦 依存関係更新

- Go module directive を `1.26.2` に更新（#131）

## [2.6.1] - 2026-04-30

### 🐛 バグ修正・改善

- リリース配布物を生バイナリからアーカイブ形式に変更（#124）
  - Linux / macOS: `.tar.gz`
  - Windows: `.zip`
  - `checksums.txt` をアーカイブファイルの SHA256 に統一

## [2.6.0] - 2026-04-30

### ✨ 新機能

- `mcp-docker` Go CLI ツールを追加（#117）
  - `mcp-docker register [--agent claude|copilot|codex|all]` コマンドで MCP サーバーを各 IDE CLI に一括登録
  - `--dry-run` オプションで実行前に登録コマンドを確認可能
  - `--compose` / `--external` で `docker-compose.yml` および `config/mcp-external.yml` から自動的にサーバー一覧を取得
  - バイナリを GitHub Releases で配布（linux/darwin/windows, amd64/arm64）
- `.github/workflows/release.yml` を追加: タグ push で自動クロスコンパイル＆リリース作成
- CI に `go vet ./...` を追加し、Makefile に `lint-go` ターゲットを追加（#122）
- `auth=none` ルートで認証不要 MCP サーバを設定のみで追加できるパターンを追加（#109）
  - `docker-compose.yml` に `playwright-mcp` サービスをデフォルト有効化済みの設定例として追加
  - `mcp-gateway` の `environment` に `ROUTE_PLAYWRIGHT=.../auth=none` をデフォルト有効化
  - `playwright-mcp` を使用しない場合は `depends_on`・`ROUTE_PLAYWRIGHT`・サービス定義を削除してください
  - `.env.template` に `PLAYWRIGHT_MCP_IMAGE` / `PLAYWRIGHT_MCP_PORT` の説明と手順を追加
  - README に「MCPサーバの追加パターン（auth=none）」セクションを追加
  - 前提: `mcp-gateway` の `auth=none` サポート（scottlz0310/mcp-gateway#23 でマージ済み）
- `copilot-review-mcp` のイメージをローカルビルドから公開パッケージ（`ghcr.io/scottlz0310/copilot-review-mcp:latest`）に変更
  - `COPILOT_REVIEW_MCP_IMAGE` 環境変数でオーバーライド可能
- `mcp-gateway`（`ghcr.io/scottlz0310/mcp-gateway:latest`）をルーティングゲートウェイとして追加
  - `ROUTE_GITHUB=/mcp/github|http://github-mcp:8082`
  - `ROUTE_COPILOT_REVIEW=/mcp/copilot-review|http://copilot-review-mcp:8083`
  - `github-mcp` と `copilot-review-mcp` の両サービスを単一ポートから提供
  - OAuth 2.0 認証フローを gateway に一元化

### ⚠️ 破壊的変更

- Makefile ターゲットを `*-gateway` 命名に統一
  - `start` / `start-gateway` → **`start-gateway`**（単体起動廃止、gateway スタック起動が唯一の標準）
  - `stop` → **`stop-gateway`**（`stop` は後方互換エイリアスとして維持）
  - `restart` → **`restart-gateway`**（`stop-gateway` + `start-gateway`）
  - `logs-gateway` → 維持
  - `status-gateway` → 維持（`status` は後方互換エイリアス）
  - `pull` → **`pull-gateway`**（全サービスイメージを `docker compose pull` で一括取得）
- `github-oauth-proxy` を `mcp-gateway` に置き換え (#107)
  - **ポート変更**: `8084` → `8080`（`MCP_GATEWAY_PORT`）
  - **環境変数変更**:
    - `GITHUB_OAUTH_PROXY_BASE_URL` → `MCP_GATEWAY_BASE_URL`
    - `GITHUB_OAUTH_PROXY_PORT` → `MCP_GATEWAY_PORT`
    - `GITHUB_MCP_UPSTREAM_URL` を削除（`ROUTE_*` 環境変数に置き換え）
  - `copilot-review-mcp` のホスト公開ポート（8083）を廃止し、mcp-gateway 経由のみに変更
  - Makefile: `start-oauth` → `start-gateway`、`logs-oauth` → `logs-gateway`、`status-oauth` → `status-gateway`
  - IDE設定スクリプト: `--service github-oauth-proxy` → `--service mcp-gateway`

### 🗑️ 削除

- `services/copilot-review-mcp/` を削除（外部リポジトリ `ghcr.io/scottlz0310/copilot-review-mcp` に移行済み）
- `services/github-oauth-proxy/` を削除（外部リポジトリ `ghcr.io/scottlz0310/mcp-gateway` に移行済み）
- Makefile: ローカルビルド前提の `crm-*` ターゲット群を削除（`crm-build`, `crm-start`, `crm-stop`, `crm-restart`, `crm-logs`, `crm-status`, `crm-health`）
- Makefile: `start`（github-mcp 単体）、`restart`（単体）、`build`（pull エイリアス）、`gen-config-crm` を削除
- `.github/workflows/lint-test.yml`: Go テストジョブ（`test-go`）を削除
- `.github/workflows/security.yml`: `copilot-review-mcp-scan` ジョブを削除（ローカル Dockerfile 不要に）
- `.github/workflows/codeql.yml`: `go` 言語マトリックスを削除（Go コード消滅のため）
- `tasks.md`、`scripts/verify-review-status.sh`、`docs/copilot-review-mcp-tasks.md`、`docs/copilot-review-watch-tools.md`、`docs/design/copilot-review-watch-redesign.md`、`docs/observations/`、`docs/bug-reports/` を削除

## [2.5.0] - 2026-04-24

### 🗑️ 削除

- `mcp-http-bridge` を削除（#90）
  - 全 IDE が OAuth プロキシ / HTTP 直接接続に移行済みで bridge は不要に
  - `bin/mcp-http-bridge.js`・`src/mcp-http-bridge.js`・`tests/node/mcp-http-bridge.test.js`・`scripts/verify-bridge-e2e.js`・`package.json` を削除
  - `lint-test.yml` の `test-node` ジョブを削除（Node.js テスト消滅のため）
- `github-mcp-server(patched)` カスタムビルドを削除（#89）
  - `copilot-review-mcp` の `get_review_threads` ツールが `PRRT_xxx` node ID 取得を完全に代替するため不要に
  - `Dockerfile.github-mcp-server`・`docker-compose.custom.yml`・`patches/` ディレクトリを削除
  - `docs/design/pr-review-thread-list-design.md` を削除
  - Makefile の `build-custom` / `start-custom` / `start-custom-oauth` ターゲットを削除
  - Security Scan ワークフローのパッチビルドスキャンジョブを削除

### 📝 ドキュメント

- README に設計思想セクションを追加（Docker ランタイムへの GitHub 認証一元化の背景）

## [2.4.0] - 2026-04-24

### ✨ 新機能

- `copilot-review-mcp`: Copilot review 非同期 Watch フローを追加
  - `start_copilot_review_watch` / `get_copilot_review_watch_status` / `list_copilot_review_watches` / `cancel_copilot_review_watch` ツールを追加（#75）
  - watch state を SQLite で永続化（セッション再起動後も watch を引き継ぎ可能に）（#74）
  - `get_pr_review_cycle_status` / `get_review_threads` / `reply_to_review_thread` / `reply_and_resolve_review_thread` / `resolve_review_thread` ツールを追加（#75）
  - MCP Watch resource（`copilot-review://watch/{watch_id}`）と `notifications/resources/updated` 通知を追加（#77）
  - サーバーを stateful session 管理（セッション単位で watch manager を保持）へリファクタリング（#76）

### 🔧 改善

- `copilot-review-mcp`: スレッド分類ロジックをMCPサーバーから削除し、LLMルールファイルベースへ移行（#55 #58 #62）
  - MCP が分類を担う設計をやめ、LLM がルールファイルを参照して自律分類する方式に変更
  - `get_review_threads` はフィルタなし全件返却に変更
- `docs`: `pr-review-cycle` スキルテンプレートを `docs/skills/pr-review-cycle.md` に追加（#78）

### 🐛 Fix

- `copilot-review-mcp`: `RequestCopilotReview` を REST API から GraphQL mutation へ移行（#52 #53）
  - `POST /repos/{owner}/{repo}/pulls/{pr}/requested_reviewers` は bot actor を黙って無視する（#47 の根本原因）
  - GitHub CLI と同じロジック（`requestReviewsByLogin` mutation + `botLogins`）で実装し直し
  - `union: true` で既存の human reviewer を保持したまま Copilot を追加
  - PR の GraphQL node ID を取得する際に空チェックを追加（PR 不存在・権限不足の検知）
  - `copilotBotLogin` 定数と `buildCopilotReviewInput` 関数を分離し、typo ガードのユニットテストを追加
- `copilot-review-mcp`: GraphQL input type エラーを修正（#73）
  - `requestReviewsByLogin` mutation の input フィールド名ミスを修正
- `copilot-review-mcp`: `wait_for_copilot_review` の TIMEOUT 後の余分な API コールと CANCEL 時の情報欠落を修正（#60）
- `copilot-review-mcp`: CI 環境での自動取得と `last_comment_at` 自動算出を実装（#61）
- `copilot-review-mcp`: stale-guard の誤発火とキャンセル時 `completed_at` 未更新を修正（#80）
- `auth`: GitHub トークン認証切れの原因 3 件（`expires_in` 秒計算誤り・レスポンス欠落・キャッシュ即時無効化）を修正（#51）
- `ci`: Security Scan ワークフローで `github-mcp-server` の ref をピン固定しセキュリティを強化（#70）

### 📦 依存関係更新

- `copilot-review-mcp`: `modernc.org/sqlite` を v1.48.2 へ更新（#50）
- `copilot-review-mcp`: `github.com/modelcontextprotocol/go-sdk` を v1.5.0 へ更新（#49）
- `copilot-review-mcp`: Go を v1.26.2 へ更新（#48）

### 📌 その他

- `.claude/` ディレクトリを `.gitignore` へ追加（#54）

## [2.3.0] - 2026-04-06

### ✨ 新機能

- `github-oauth-proxy` サービスを新設（`services/github-oauth-proxy/`）
  - mcp-remote 経由で Claude Desktop から github-mcp-server へ OAuth 認証付き接続が可能に（ISSUE #41）
  - RFC 8414 discovery / RFC 7591 Dynamic Client Registration (疑似) / Authorization Code + PKCE フローを実装
  - Bearer トークンを GitHub API（`GET /user`）で検証しキャッシュ。upstream (github-mcp-server) が HTTP 401 を返した際はキャッシュを即時無効化
  - `httputil.ReverseProxy.Rewrite` による厳格なヘッダーサニタイズ（`X-Forwarded-For` 等除去・`X-GitHub-Login` 注入）
  - 監査ログ: login / path / upstream_status / token_hash (SHA-256 前 8 桁) を `slog` で出力
  - `distroless/static-debian12:nonroot` ベースの最小イメージ。外部依存ライブラリなし（標準ライブラリのみ）

- `docker-compose.yml` に `github-oauth-proxy` サービスを追加
  - `github-mcp` のホスト公開ポートを廃止し Docker ネットワーク内に閉じ込め（セキュリティ向上）
  - `github-oauth-proxy` はポート 8084 でホスト公開

- `config/ide-configs/github-oauth-proxy/` に各クライアント向け設定を追加
  - `claude-desktop/`: mcp-remote 経由 stdio ブリッジ設定
  - `vscode/`: HTTP 直接接続設定
  - `codex/`: TOML 形式設定

## [2.2.0] - 2026-03-17

### ✨ 新機能

- `list_pull_request_review_threads` ツールを追加（Goソースパッチビルド方式）
  - `resolve_pull_request_review_thread` との一気通貫フローを実現
  - GraphQL API 経由でレビュースレッドの node ID（`PRRT_xxx`）を取得可能に
  - `is_resolved` 引数で解決済み/未解決フィルタが可能（省略時は全件）
  - `patches/github/list_pr_review_threads.go` を `Dockerfile.github-mcp-server` で注入するソースパッチ方式
  - カスタムイメージのビルド・起動は `make build-custom` / `make start-custom`

### 🐛 Fixes

- `generate-ide-config.sh --ide claude-desktop` の設定を HTTP から stdio（`docker run -i`）へ修正
  - Claude Desktop は HTTP transport 非対応のため、`docker run --rm -i` でバイナリを直接 stdio 起動する設定に変更
  - `GITHUB_MCP_IMAGE` 環境変数でカスタムビルドイメージも指定可能

## [2.1.0] - 2026-02-07

### 🚨 Breaking Changes

- Docker運用を `stdio` 前提から HTTP transport 前提へ変更
- `docker-compose.yml` とサンプルの既定イメージを `ghcr.io/github/github-mcp-server:main` に変更
- IDE設定生成スクリプトが `docker exec ... stdio` ではなく HTTP接続設定を出力するよう変更

### 🔧 Improvements

- `setup.sh` を「build中心」から「pull中心」に更新
- `health-check.sh` に MCP HTTPエンドポイント疎通チェックを追加
- `security.yml` のコンテナスキャン対象を pull した公式イメージに変更
- `docker-compose.yml` とサンプルのHTTPポートを `GITHUB_MCP_HTTP_PORT`（未設定時 `8082`）で一元化
- IDE設定生成スクリプトに `Codex CLI` / `Copilot CLI` 向けTOML出力を追加
- ドキュメントを HTTP運用・認証ヘッダー方式・最新イメージ方針に合わせて更新
- MCPサーバー手動テストの成功サマリーを追加（`docs/MCP_MANUAL_TEST_SUMMARY_2026-02-07.md`）

## [2.0.2] - 2026-02-05

### 🔐 Security

- **Critical Security Update**: Updated GitHub MCP Server from v0.24.1 to v0.30.2 to address multiple security vulnerabilities
  - Fixed CVE-2025-15467 (Critical): OpenSSL CMS parsing vulnerability - stack buffer overflow allowing remote code execution
  - Fixed CVE-2025-69419 (High): OpenSSL PKCS#12 vulnerability - out-of-bounds write
  - Fixed CVE-2025-61728 (High): Go archive/zip excessive CPU consumption (Go 1.25.6)
  - Fixed CVE-2025-61726 (High): Go net/url query parameter limit vulnerability (Go 1.25.6)
- Updated all docker-compose.yml files to use `ghcr.io/github/github-mcp-server:v0.30.2`
- Updated security scanning workflow to use the new image version

### 🔧 Improvements
- Documentation updated to reflect the new image version and security patches

## [2.0.1] - 2025-12-13

### 🔐 Security
- Re-introduced the `Security Scan` workflow (CodeQL + Trivy) so alerts are regenerated on every push/PR and during weekly scheduled runs.
- Filesystem and container scans now upload SARIF results with `aquasecurity/trivy-action@0.33.1`, matching the simplified MCP-only codebase.

### 🔧 Improvements
- `docker-compose.yml` とサンプル構成が `GITHUB_MCP_IMAGE` 変数を参照し、デフォルトで `ghcr.io/github/github-mcp-server:v0.24.1` に固定。
- `.env.template` に `GITHUB_MCP_IMAGE` のオーバーライドを追加し、READMEへ利用手順を追記。

## [2.0.0] - 2025-10-19

### 🚨 Breaking Changes

- **プロジェクト構成の大幅な簡素化**: GitHub MCP Server専用環境に特化
- **Python関連の完全削除**: Actions Simulator、Release Watcher等を削除
- **Dockerfileの削除**: 公式イメージ(`ghcr.io/github/github-mcp-server:latest`)を使用
- **依存関係管理の削除**: pyproject.toml、uv.lock等を削除

### ✨ 新機能

- **シェルスクリプトベースの管理**: シンプルで保守しやすい構成
- **IDE設定生成スクリプト**: VS Code、Cursor、Claude Desktop、Kiro、Amazon Q対応
- **ヘルスチェックスクリプト**: サービス状態の確認を簡単に
- **自動テスト**: Batsによるシェルスクリプトテスト
- **Amazon Q Agent設定**: MCPサーバー統合設定

### 🔧 改善

- **Makefile簡素化**: MCPサーバー関連のみに絞り込み
- **CI/CD最適化**: シェルスクリプトのLint・テストのみ
- **ドキュメント整備**: README更新、セットアップガイド追加

### 🗑️ 削除

- Actions Simulator関連
- GitHub Release Watcher関連
- Python依存関係管理
- 複雑なCI/CDワークフロー (security, release, dependabot等)
- SBOM生成機能
- 不要な設定ファイル

### 📦 構成

シンプルな構成:
- `docker-compose.yml` - GitHub MCPサーバー設定
- `scripts/` - 管理スクリプト (setup, health-check, generate-ide-config, lint)
- `tests/shell/` - シェルスクリプトテスト
- `Makefile` - タスク管理

### 🔄 移行ガイド

v1.x からの移行:

1. **セットアップ方法の変更**:
   ```bash
   # 旧: 複雑なセットアップ
   # 新: シンプルなセットアップ
   ./scripts/setup.sh
   ```

2. **IDE設定生成**:
   ```bash
   ./scripts/generate-ide-config.sh --ide vscode
   ```

3. **サービス管理**:
   ```bash
   make start  # 起動
   make stop   # 停止
   make logs   # ログ確認
   ```

4. **不要なファイルの削除**:
   - Python関連ファイル
   - Actions Simulator設定
   - Release Watcher設定

## [1.3.0] - 2025-10-18

### Added
- Log analyzer for GitHub Actions
- Integration tests for GitHub Actions API

### Changed
- Updated README formatting

### Removed
- Outdated test files
- Comprehensive distribution files

## [1.2.0] - 2025-10-18

### Fixed
- Actions service directory handling
- Exit code handling

### Changed
- Documentation updates

## [1.1.0] - 2025-10-18

### Added
- Initial GitHub Actions Simulator
- GitHub Release Watcher

## [1.0.1] - 2025-10-18

### Fixed
- Initial bug fixes

[Unreleased]: https://github.com/scottlz0310/Mcp-Docker/compare/v3.0.0...HEAD
[3.0.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.46.0...v3.0.0
[2.46.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.45.0...v2.46.0
[2.45.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.44.0...v2.45.0
[2.44.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.43.1...v2.44.0
[2.43.1]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.43.0...v2.43.1
[2.43.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.42.0...v2.43.0
[2.42.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.41.0...v2.42.0
[2.41.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.40.0...v2.41.0
[2.40.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.39.0...v2.40.0
[2.39.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.38.0...v2.39.0
[2.38.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.37.0...v2.38.0
[2.37.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.36.0...v2.37.0
[2.36.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.35.0...v2.36.0
[2.35.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.34.1...v2.35.0
[2.34.1]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.34.0...v2.34.1
[2.34.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.33.0...v2.34.0
[2.33.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.32.0...v2.33.0
[2.32.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.31.4...v2.32.0
[2.31.4]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.31.3...v2.31.4
[2.31.3]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.31.2...v2.31.3
[2.31.2]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.31.1...v2.31.2
[2.31.1]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.31.0...v2.31.1
[2.31.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.30.6...v2.31.0
[2.30.6]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.30.5...v2.30.6
[2.30.5]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.30.4...v2.30.5
[2.30.4]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.30.3...v2.30.4
[2.30.3]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.30.2...v2.30.3
[2.30.2]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.30.1...v2.30.2

[2.30.1]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.30.0...v2.30.1
[2.30.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.29.1...v2.30.0
[2.29.1]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.29.0...v2.29.1
[2.29.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.28.0...v2.29.0
[2.28.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.27.1...v2.28.0
[2.27.1]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.27.0...v2.27.1
[2.27.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.26.0...v2.27.0
[2.26.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.25.0...v2.26.0
[2.25.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.24.0...v2.25.0
[2.24.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.23.0...v2.24.0
[2.23.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.22.0...v2.23.0
[2.22.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.21.4...v2.22.0
[2.21.4]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.21.3...v2.21.4
[2.21.3]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.21.2...v2.21.3
[2.21.2]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.21.1...v2.21.2
[2.21.1]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.21.0...v2.21.1
[2.21.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.20.0...v2.21.0
[2.20.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.19.0...v2.20.0
[2.19.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.18.0...v2.19.0
[2.18.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.17.0...v2.18.0
[2.17.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.16.3...v2.17.0
[2.16.3]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.16.2...v2.16.3
[2.16.2]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.16.1...v2.16.2
[2.16.1]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.16.0...v2.16.1
[2.16.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.15.0...v2.16.0
[2.15.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.14.0...v2.15.0
[2.14.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.13.0...v2.14.0
[2.13.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.12.0...v2.13.0
[2.12.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.11.0...v2.12.0
[2.11.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.10.0...v2.11.0
[2.10.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.9.1...v2.10.0
[2.9.1]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.9.0...v2.9.1
[2.9.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.8.0...v2.9.0
[2.8.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.7.0...v2.8.0
[2.7.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.6.1...v2.7.0
[2.6.1]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.6.0...v2.6.1
[2.6.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.5.0...v2.6.0
[2.5.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.4.0...v2.5.0
[2.4.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.3.0...v2.4.0
[2.3.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.2.0...v2.3.0
[2.2.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.1.0...v2.2.0
[2.1.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.0.2...v2.1.0
[2.0.2]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.0.1...v2.0.2
[2.0.1]: https://github.com/scottlz0310/Mcp-Docker/compare/v2.0.0...v2.0.1
[2.0.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v1.3.0...v2.0.0
[1.3.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/scottlz0310/Mcp-Docker/compare/v1.0.1...v1.1.0
[1.0.1]: https://github.com/scottlz0310/Mcp-Docker/releases/tag/v1.0.1

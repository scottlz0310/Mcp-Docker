#!/usr/bin/env bats
# 検証対象: シェルスクリプト全般
# 目的: 基本的な構文と動作の確認

setup() {
    export PROJECT_ROOT="${BATS_TEST_DIRNAME}/../.."
    export SCRIPTS_DIR="${PROJECT_ROOT}/scripts"
}

create_docker_mock() {
    local mock_path="$1"
    cat >"$mock_path" <<'EOF'
#!/bin/bash
set -euo pipefail

case "$1" in
    compose)
        printf 'name: test-project\n'
        ;;
    volume)
        printf 'test-volume\n'
        ;;
    run)
        printf 'MSYS_NO_PATHCONV=%s\n' "${MSYS_NO_PATHCONV:-}" >"${DOCKER_MOCK_LOG:?}"
        printf 'arg=%s\n' "$@" >>"${DOCKER_MOCK_LOG}"
        exit "${DOCKER_MOCK_RUN_STATUS:-0}"
        ;;
    *)
        printf 'unexpected docker command: %s\n' "$1" >&2
        exit 2
        ;;
esac
EOF
    chmod +x "$mock_path"
}

@test "health-check.sh: スクリプトが存在し実行可能" {
    [ -f "${SCRIPTS_DIR}/health-check.sh" ]
    [ -x "${SCRIPTS_DIR}/health-check.sh" ]
}

@test "health-check.sh: 構文エラーがない" {
    bash -n "${SCRIPTS_DIR}/health-check.sh"
}

@test "health-check.sh: --helpオプションが動作する" {
    run "${SCRIPTS_DIR}/health-check.sh" --help
    [ "$status" -eq 0 ]
    [[ "$output" =~ "使用方法" ]]
}

@test "health-check.sh: -hオプションが動作する" {
    run "${SCRIPTS_DIR}/health-check.sh" -h
    [ "$status" -eq 0 ]
    [[ "$output" =~ "使用方法" ]]
}

@test "health-check.sh: 不明なオプションでエラー終了する" {
    run "${SCRIPTS_DIR}/health-check.sh" --unknown-option
    [ "$status" -eq 1 ]
    [[ "$output" =~ "不明なオプション" ]]
}

@test "health-check.sh: --helpオプションにサービス説明が含まれる" {
    run "${SCRIPTS_DIR}/health-check.sh" --help
    [ "$status" -eq 0 ]
    [[ "$output" =~ "mcp-gateway" ]]
}

@test "Makefile: pull-main は 3 サービスの :main イメージを取得する" {
    run make -C "${PROJECT_ROOT}" -o check-compose-config --dry-run pull-main

    [ "$status" -eq 0 ]
    [[ "$output" == *"docker compose pull mcp-gateway review-raven thread-owl"* ]]
    [[ "$output" != *"playwright"* ]]
}

# check-github-app-config は秘密情報（.env、秘密鍵）を要求するため、-o で再生成の対象から外して dry-run する
@test "Makefile: start-gateway は 3 サービスを起動する" {
    run make -C "${PROJECT_ROOT}" -o check-github-app-config --dry-run start-gateway

    [ "$status" -eq 0 ]
    [[ "$output" == *"up -d --remove-orphans review-raven thread-owl mcp-gateway"* ]]
    [[ "$output" != *"playwright"* ]]
}

@test "Makefile: start-main は pull せず 3 サービスを起動する" {
    run make -C "${PROJECT_ROOT}" -o check-github-app-config --dry-run start-main

    [ "$status" -eq 0 ]
    [[ "$output" == *"--pull never"* ]]
    [[ "$output" == *"review-raven thread-owl mcp-gateway"* ]]
    [[ "$output" != *"playwright"* ]]
}

# 旧構成の孤立コンテナを含めて停止・削除の対象にする
@test "Makefile: stop-gateway・rotate-secret・clean-docker の down は全 profile と孤立コンテナを対象にする" {
    run make -C "${PROJECT_ROOT}" --dry-run stop-gateway

    [ "$status" -eq 0 ]
    [[ "$output" == *'docker compose --profile "*" down --remove-orphans'* ]]

    run sed -n '/^rotate-secret:/,/^\.PHONY/p;/^clean-docker:/,/^\.PHONY/p' "${PROJECT_ROOT}/Makefile"

    [ "$status" -eq 0 ]
    [[ "$output" == *'docker compose --profile "*" down --remove-orphans'* ]]
    [[ "$output" == *'docker compose --profile "*" down -v --remove-orphans'* ]]
    [[ "$output" != *"docker compose down"* ]]
}

@test "health-check.sh: curl_insecure_ok が -k 付与を localhost / 127.0.0.1 に限定する" {
    # スクリプトはトップレベルで即実行されるため、判定関数のみを抽出して読み込む
    source /dev/stdin <<<"$(sed -n '/^curl_insecure_ok()/,/^}/p' "${SCRIPTS_DIR}/health-check.sh")"

    local allow=(
        "https://localhost:8080"
        "https://localhost"
        "https://127.0.0.1:8080"
        "https://127.0.0.1:8080/health"
    )
    local deny=(
        "https://mcp.example.com"
        "https://localhost.evil.com"
        "https://localhost:password@example.com"
        "https://user@localhost:8080"
        "http://localhost:8080"
        "http://127.0.0.1:8080"
    )
    for url in "${allow[@]}"; do
        if ! curl_insecure_ok "$url"; then
            echo "expected -k allowed for: $url"
            return 1
        fi
    done
    for url in "${deny[@]}"; do
        if curl_insecure_ok "$url"; then
            echo "expected -k denied for: $url"
            return 1
        fi
    done
}

@test "Makefile: health-check は Git Bash 経由で health-check.sh を実行する" {
    run make -C "${PROJECT_ROOT}" --dry-run health-check SERVICE=review-raven

    [ "$status" -eq 0 ]
    [[ "$output" == *'./scripts/health-check.sh --service "review-raven"'* ]]
}

@test "lint-shell.sh: スクリプトが存在し実行可能" {
    [ -f "${SCRIPTS_DIR}/lint-shell.sh" ]
    [ -x "${SCRIPTS_DIR}/lint-shell.sh" ]
}

@test "lint-shell.sh: 構文エラーがない" {
    bash -n "${SCRIPTS_DIR}/lint-shell.sh"
}

@test "require-pwsh.sh: スクリプトが存在し実行可能" {
    [ -f "${SCRIPTS_DIR}/require-pwsh.sh" ]
    [ -x "${SCRIPTS_DIR}/require-pwsh.sh" ]
}

@test "require-pwsh.sh: 構文エラーがない" {
    bash -n "${SCRIPTS_DIR}/require-pwsh.sh"
}

@test "require-pwsh.sh: pwsh が PATH にあれば成功する" {
    local bash_bin
    bash_bin="$(command -v bash)"
    local mock_bin="${BATS_TEST_TMPDIR}/bin"
    mkdir -p "$mock_bin"
    printf '#!/usr/bin/env bash\nexit 0\n' > "${mock_bin}/pwsh"
    chmod +x "${mock_bin}/pwsh"

    run env -i PATH="${mock_bin}" "$bash_bin" "${SCRIPTS_DIR}/require-pwsh.sh"

    [ "$status" -eq 0 ]
}

@test "require-pwsh.sh: pwsh が PATH になければ日本語エラーで失敗する" {
    local bash_bin
    bash_bin="$(command -v bash)"
    local empty_path="${BATS_TEST_TMPDIR}/empty-bin"
    mkdir -p "$empty_path"

    run env -i PATH="${empty_path}" "$bash_bin" "${SCRIPTS_DIR}/require-pwsh.sh"

    [ "$status" -eq 1 ]
    [[ "$output" == *"pwsh (PowerShell 7+) が見つかりません"* ]]
    [[ "$output" == *"winget install --id Microsoft.PowerShell --exact"* ]]
}

@test "rotate-secret.sh: Git Bashのパス変換を無効化して削除を検証する" {
    local mock_docker="${BATS_TEST_TMPDIR}/docker"
    local mock_log="${BATS_TEST_TMPDIR}/docker.log"
    create_docker_mock "$mock_docker"

    run env \
        DOCKER_BIN="$mock_docker" \
        DOCKER_MOCK_LOG="$mock_log" \
        "${SCRIPTS_DIR}/rotate-secret.sh"

    [ "$status" -eq 0 ]
    grep -Fx 'MSYS_NO_PATHCONV=1' "$mock_log"
    grep -Fx 'arg=test-volume:/data' "$mock_log"
    grep -Fx "arg=rm -f /data/config.yaml && test ! -e /data/config.yaml" "$mock_log"
    [ "$output" = "config.yaml を削除しました (test-volume)" ]
}

@test "rotate-secret.sh: config削除の検証失敗を伝播する" {
    local mock_docker="${BATS_TEST_TMPDIR}/docker"
    local mock_log="${BATS_TEST_TMPDIR}/docker.log"
    create_docker_mock "$mock_docker"

    run env \
        DOCKER_BIN="$mock_docker" \
        DOCKER_MOCK_LOG="$mock_log" \
        DOCKER_MOCK_RUN_STATUS=1 \
        "${SCRIPTS_DIR}/rotate-secret.sh"

    [ "$status" -eq 1 ]
    [[ "$output" == *"エラー: /data/config.yaml の削除を確認できませんでした (test-volume)"* ]]
    [[ ! "$output" =~ "config.yaml を削除しました" ]]
}

# --- check-skill-revision.sh ---

setup_skill_repo() {
    local repo="$1"
    mkdir -p "${repo}/scripts" "${repo}/skills/alpha"
    cp "${SCRIPTS_DIR}/check-skill-revision.sh" "${repo}/scripts/"
    chmod +x "${repo}/scripts/check-skill-revision.sh"
    cd "${repo}" || return 1
    git init -q -b main
    git config user.email "test@example.com"
    git config user.name "test"
    printf 'v1\n' >skills/alpha/SKILL.md
    printf '{"skills":{"alpha":{"revision":1}}}\n' >skills/catalog.json
    git add -A
    git commit -qm "init"
    git branch base
}

commit_all() {
    git add -A
    git commit -qm "change"
}

@test "check-skill-revision.sh: スクリプトが存在し実行可能" {
    [ -f "${SCRIPTS_DIR}/check-skill-revision.sh" ]
    [ -x "${SCRIPTS_DIR}/check-skill-revision.sh" ]
}

@test "check-skill-revision.sh: skill 未変更なら成功する" {
    setup_skill_repo "${BATS_TEST_TMPDIR}/repo"
    printf 'note\n' >README.md
    commit_all

    run bash scripts/check-skill-revision.sh base
    [ "$status" -eq 0 ]
    [[ "$output" == *"変更なし"* ]]
}

@test "check-skill-revision.sh: 内容変更で revision 据え置きなら失敗する" {
    setup_skill_repo "${BATS_TEST_TMPDIR}/repo"
    printf 'v2\n' >skills/alpha/SKILL.md
    commit_all

    run bash scripts/check-skill-revision.sh base
    [ "$status" -eq 1 ]
    [[ "$output" == *"revision が上がっていません"* ]]
}

@test "check-skill-revision.sh: 内容変更で revision を上げれば成功する" {
    setup_skill_repo "${BATS_TEST_TMPDIR}/repo"
    printf 'v2\n' >skills/alpha/SKILL.md
    printf '{"skills":{"alpha":{"revision":2}}}\n' >skills/catalog.json
    commit_all

    run bash scripts/check-skill-revision.sh base
    [ "$status" -eq 0 ]
    [[ "$output" == *"rev 1 → 2"* ]]
}

@test "check-skill-revision.sh: 新規 skill は revision があれば成功する" {
    setup_skill_repo "${BATS_TEST_TMPDIR}/repo"
    mkdir -p skills/beta
    printf 'beta\n' >skills/beta/SKILL.md
    printf '{"skills":{"alpha":{"revision":1},"beta":{"revision":1}}}\n' >skills/catalog.json
    commit_all

    run bash scripts/check-skill-revision.sh base
    [ "$status" -eq 0 ]
    [[ "$output" == *"新規追加"* ]]
}

@test "check-skill-revision.sh: catalog.json に revision が無ければ失敗する" {
    setup_skill_repo "${BATS_TEST_TMPDIR}/repo"
    printf '{"skills":{}}\n' >skills/catalog.json
    commit_all

    run bash scripts/check-skill-revision.sh base
    [ "$status" -eq 1 ]
    [[ "$output" == *"revision がありません"* ]]
}

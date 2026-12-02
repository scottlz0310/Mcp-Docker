package stack

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	// DefaultComposeFile は標準の Compose 定義ファイル。
	// シェルに検証時の COMPOSE_FILE が残っていても誤って読み込まないよう既定で固定する。
	DefaultComposeFile = "docker-compose.yml"
	DefaultEnvFile     = ".env"
	DefaultGatewayPort = "8080"

	// MinReviewRavenProxySecretLen は review-raven 共有シークレットの最小文字数。
	MinReviewRavenProxySecretLen = 32

	DefaultMainGatewayImage     = "ghcr.io/scottlz0310/mcp-gateway:main"
	DefaultMainReviewRavenImage = "ghcr.io/scottlz0310/review-raven:main"
	DefaultMainThreadOwlImage   = "ghcr.io/scottlz0310/thread-owl:main"
)

// dotEnvFallbackKeys は .env からフォールバック読み込みを許可する非秘密・設定系キー一覧。
// REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64 および REVIEW_RAVEN_PROXY_SECRET は
// 保管庫から実環境変数へ注入する契約のため、意図的に含めない。
var dotEnvFallbackKeys = []string{
	"OAUTH_CLIENT_ID",
	"OAUTH_CLIENT_SECRET",
	"GITHUB_CLIENT_ID",
	"GITHUB_CLIENT_SECRET",
	"GITHUB_MCP_CLIENT_ID",
	"GITHUB_MCP_CLIENT_SECRET",
	"MCP_GATEWAY_PORT",
	"MCP_GATEWAY_PUBLIC_URL",
	"MCP_GATEWAY_BASE_URL",
	"REVIEW_RAVEN_GITHUB_APP_ID",
	"REVIEW_RAVEN_GITHUB_APP_INSTALLATION_ID",
	"REVIEW_RAVEN_GITHUB_APP_OWNER",
}

// exportedKeys は子プロセス（docker compose 等）へ確実に引き渡す解決済みキー一覧。
var exportedKeys = []string{
	"OAUTH_CLIENT_ID",
	"OAUTH_CLIENT_SECRET",
	"GITHUB_CLIENT_ID",
	"GITHUB_CLIENT_SECRET",
	"MCP_GATEWAY_PORT",
	"MCP_GATEWAY_PUBLIC_URL",
	"MCP_GATEWAY_BASE_URL",
	"REVIEW_RAVEN_GITHUB_APP_ID",
	"REVIEW_RAVEN_GITHUB_APP_INSTALLATION_ID",
	"REVIEW_RAVEN_GITHUB_APP_OWNER",
}

// secretProcessOnlyKeys は .env からの補間を禁止し、親プロセス環境のみを入力元とする秘密鍵一覧。
// 親環境に未設定のときは子プロセスへ空文字を明示設定し、docker compose が
// 作業ディレクトリの .env からこれらのキーを自動補間するのを防ぐ。
var secretProcessOnlyKeys = []string{
	"REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64",
	"REVIEW_RAVEN_PROXY_SECRET",
}

// ResolvedEnv は実環境変数と .env フォールバックを統合した設定ビュー。
type ResolvedEnv struct {
	baseEnviron []string
	composeFile string
	values      map[string]string
}

// ParseDotEnv は .env テキストをコマンド実行なしで安全に解析する。
// コメント行・空行を無視し、外側のクォート対（"..." または '...'）のみを除去する。
func ParseDotEnv(data []byte) map[string]string {
	out := make(map[string]string)
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		val = trimOuterQuotes(strings.TrimSpace(val))
		out[key] = val
	}
	return out
}

func trimOuterQuotes(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

// ValidateExplicitEnvFile は明示指定された .env ファイルが存在し、ディレクトリでないことを検証する。
// パスの前後トリム等は行わず、呼び出し・読み込み時と完全に同一のパス文字列を検査する。
func ValidateExplicitEnvFile(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("--env-file には空でないファイルパスを指定してください")
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("--env-file の読み込みに失敗しました (%s): %w", path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("--env-file にディレクトリは指定できません (%s)", path)
	}
	return nil
}

// LoadDotEnvFile は .env ファイルを読み込む。ファイルが存在しない場合は空マップを返す。
func LoadDotEnvFile(path string) (map[string]string, error) {
	return loadDotEnvFile(path, false)
}

func loadDotEnvFile(path string, required bool) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if !required && errors.Is(err, os.ErrNotExist) {
			return map[string]string{}, nil
		}
		if required {
			return nil, fmt.Errorf("--env-file の読み込みに失敗しました (%s): %w", path, err)
		}
		return nil, fmt.Errorf(".env の読み込みに失敗しました (%s): %w", path, err)
	}
	return ParseDotEnv(data), nil
}

// ResolveEnv は親環境変数と .env ファイルからスタック運用用の環境を解決する。
// 実環境変数を優先し、許可された設定キーのみ .env でフォールバックする。
// 秘密鍵・proxy シークレットは .env から読み込まない。
func ResolveEnv(environ []string, envFile, composeFile string) (*ResolvedEnv, error) {
	return ResolveEnvExplicit(environ, envFile, false, composeFile)
}

// ResolveEnvExplicit は親環境変数と .env ファイルから環境を解決する。
// envFileExplicit が true の場合は検証・読み込みともに envFile を加工せず使用し、
// ファイル不在やディレクトリ指定時にエラーを返す。
func ResolveEnvExplicit(environ []string, envFile string, envFileExplicit bool, composeFile string) (*ResolvedEnv, error) {
	if strings.TrimSpace(composeFile) == "" {
		composeFile = DefaultComposeFile
	}

	var dotEnv map[string]string
	if envFileExplicit {
		if err := ValidateExplicitEnvFile(envFile); err != nil {
			return nil, err
		}
		var err error
		dotEnv, err = loadDotEnvFile(envFile, true)
		if err != nil {
			return nil, err
		}
	} else if strings.TrimSpace(envFile) != "" {
		var err error
		dotEnv, err = loadDotEnvFile(envFile, false)
		if err != nil {
			return nil, err
		}
	} else {
		dotEnv = map[string]string{}
	}

	procMap := parseEnviron(environ)
	values := make(map[string]string, len(procMap)+len(dotEnvFallbackKeys))

	// 実環境変数を優先して取り込む（秘密鍵・メインイメージ上書き等も含む）
	for k, v := range procMap {
		values[k] = strings.TrimSpace(v)
	}
	if runtime.GOOS == "windows" {
		// Windows の環境変数名は大小文字非区別のため、既知キーを大文字キーへ正規化する。
		for _, key := range canonicalKnownKeys {
			if values[key] == "" {
				if v := strings.TrimSpace(lookupProcEnv(procMap, key)); v != "" {
					values[key] = v
				}
			}
		}
	}

	// 許可キーのみ、実環境変数が未設定または空のときに .env からフォールバック
	for _, key := range dotEnvFallbackKeys {
		if strings.TrimSpace(values[key]) != "" {
			continue
		}
		if v, ok := dotEnv[key]; ok && strings.TrimSpace(v) != "" {
			values[key] = strings.TrimSpace(v)
		}
	}

	// OAUTH_* -> GITHUB_MCP_* -> GITHUB_* の優先順位でフォールバック解決
	if values["OAUTH_CLIENT_ID"] == "" {
		values["OAUTH_CLIENT_ID"] = firstNonEmpty(values["GITHUB_MCP_CLIENT_ID"], values["GITHUB_CLIENT_ID"])
	}
	if values["OAUTH_CLIENT_SECRET"] == "" {
		values["OAUTH_CLIENT_SECRET"] = firstNonEmpty(values["GITHUB_MCP_CLIENT_SECRET"], values["GITHUB_CLIENT_SECRET"])
	}

	// 秘密鍵・proxy シークレットは実環境変数のみを信頼する（.env 経由の混入を許さない）
	values["REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64"] = strings.TrimSpace(lookupProcEnv(procMap, "REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64"))
	values["REVIEW_RAVEN_PROXY_SECRET"] = strings.TrimSpace(lookupProcEnv(procMap, "REVIEW_RAVEN_PROXY_SECRET"))

	baseCopy := make([]string, len(environ))
	copy(baseCopy, environ)

	return &ResolvedEnv{
		baseEnviron: baseCopy,
		composeFile: composeFile,
		values:      values,
	}, nil
}

// Get は解決済みの環境変数値を返す。
func (r *ResolvedEnv) Get(key string) string {
	return r.values[key]
}

// Lookup は解決済みの環境変数を os.LookupEnv 互換のシグネチャで返す。
// 実環境変数を優先し、許可済み設定キーのみ .env フォールバック値を返す。
func (r *ResolvedEnv) Lookup(key string) (string, bool) {
	if v, ok := r.values[key]; ok {
		return v, true
	}
	if runtime.GOOS == "windows" {
		for k, v := range r.values {
			if strings.EqualFold(k, key) {
				return v, true
			}
		}
	}
	return "", false
}

// GatewayEndpointURL は起動完了メッセージ等で表示する gateway のベース URL を返す。
func (r *ResolvedEnv) GatewayEndpointURL() string {
	if u := firstNonEmpty(r.values["MCP_GATEWAY_PUBLIC_URL"], r.values["MCP_GATEWAY_BASE_URL"]); u != "" {
		return u
	}
	port := firstNonEmpty(r.values["MCP_GATEWAY_PORT"], DefaultGatewayPort)
	return "http://127.0.0.1:" + port
}

// MainImages は --main 指定時に使用する各サービスイメージを解決して返す。
type MainImages struct {
	Gateway     string
	ReviewRaven string
	ThreadOwl   string
}

// MainImages は環境変数による上書きを考慮した :main イメージ設定を返す。
func (r *ResolvedEnv) MainImages() MainImages {
	return MainImages{
		Gateway:     firstNonEmpty(r.values["MCP_GATEWAY_MAIN_IMAGE"], DefaultMainGatewayImage),
		ReviewRaven: firstNonEmpty(r.values["REVIEW_RAVEN_MAIN_IMAGE"], DefaultMainReviewRavenImage),
		ThreadOwl:   firstNonEmpty(r.values["THREAD_OWL_MAIN_IMAGE"], DefaultMainThreadOwlImage),
	}
}

// ProcessEnv は子プロセスへ渡す環境変数スライスを構築する。
// overrides で渡されたキーは他の解決値より優先して設定される。
func (r *ResolvedEnv) ProcessEnv(overrides map[string]string) []string {
	updates := make(map[string]string, len(exportedKeys)+len(secretProcessOnlyKeys)+len(overrides)+1)
	updates["COMPOSE_FILE"] = r.composeFile

	for _, key := range exportedKeys {
		if val := r.values[key]; val != "" {
			updates[key] = val
		}
	}
	// 秘密鍵 2 項目は未設定でも空文字を明示設定し、docker compose の .env 自動補間を遮断する。
	for _, key := range secretProcessOnlyKeys {
		updates[key] = r.values[key]
	}
	for k, v := range overrides {
		updates[k] = v
	}

	// Windows の環境変数名は大小文字非区別のため EqualFold で既存キーを置換する。
	out := make([]string, 0, len(r.baseEnviron)+len(updates))
	for _, entry := range r.baseEnviron {
		key, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if hasKeyFold(updates, key) {
			continue
		}
		out = append(out, entry)
	}

	// 出力順序を安定させるため固定順 + 追加キーのソートは不要だが COMPOSE_FILE 等を確実に付与
	for k, v := range updates {
		out = append(out, k+"="+v)
	}
	return out
}

func resolveEnvFilePath(workDir, envFile string) string {
	if strings.TrimSpace(envFile) != "" {
		return envFile
	}
	if strings.TrimSpace(workDir) == "" {
		return DefaultEnvFile
	}
	return filepath.Join(workDir, DefaultEnvFile)
}

func parseEnviron(environ []string) map[string]string {
	m := make(map[string]string, len(environ))
	for _, entry := range environ {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		m[k] = v
	}
	return m
}

var canonicalKnownKeys = []string{
	"OAUTH_CLIENT_ID",
	"OAUTH_CLIENT_SECRET",
	"GITHUB_CLIENT_ID",
	"GITHUB_CLIENT_SECRET",
	"GITHUB_MCP_CLIENT_ID",
	"GITHUB_MCP_CLIENT_SECRET",
	"MCP_GATEWAY_PORT",
	"MCP_GATEWAY_PUBLIC_URL",
	"MCP_GATEWAY_BASE_URL",
	"REVIEW_RAVEN_GITHUB_APP_ID",
	"REVIEW_RAVEN_GITHUB_APP_INSTALLATION_ID",
	"REVIEW_RAVEN_GITHUB_APP_OWNER",
	"REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64",
	"REVIEW_RAVEN_PROXY_SECRET",
	"MCP_GATEWAY_MAIN_IMAGE",
	"REVIEW_RAVEN_MAIN_IMAGE",
	"THREAD_OWL_MAIN_IMAGE",
}

func lookupProcEnv(procMap map[string]string, key string) string {
	if v, ok := procMap[key]; ok {
		return v
	}
	if runtime.GOOS != "windows" {
		return ""
	}
	for k, v := range procMap {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}

func hasKeyFold(m map[string]string, target string) bool {
	if _, ok := m[target]; ok {
		return true
	}
	for k := range m {
		if strings.EqualFold(k, target) {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

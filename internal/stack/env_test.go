package stack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDotEnv(t *testing.T) {
	input := strings.Join([]string{
		"# コメント行",
		"   # インデントされたコメント",
		"",
		"PLAIN=hello",
		"SPACED =  world  ",
		`DOUBLE="value with = and spaces"`,
		`SINGLE='$(should-not-run)'`,
		"NO_EQUALS_LINE",
		"=missing_key",
		"CRLF_KEY=ok\r",
		"DUP=first",
		"DUP=second",
	}, "\n")

	got := ParseDotEnv([]byte(input))

	cases := []struct {
		key  string
		want string
	}{
		{"PLAIN", "hello"},
		{"SPACED", "world"},
		{"DOUBLE", "value with = and spaces"},
		{"SINGLE", "$(should-not-run)"},
		{"CRLF_KEY", "ok"},
		{"DUP", "second"},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			if got[tc.key] != tc.want {
				t.Fatalf("ParseDotEnv[%q] = %q, want %q", tc.key, got[tc.key], tc.want)
			}
		})
	}
	if _, exists := got["NO_EQUALS_LINE"]; exists {
		t.Fatal("= を含まない行が登録されました")
	}
	if _, exists := got[""]; exists {
		t.Fatal("空キーが登録されました")
	}
}

func TestLoadDotEnvFile(t *testing.T) {
	t.Run("存在しないファイルは空マップを返す", func(t *testing.T) {
		got, err := LoadDotEnvFile(filepath.Join(t.TempDir(), "nonexistent.env"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 0 {
			t.Fatalf("expected empty map, got %v", got)
		}
	})

	t.Run("ディレクトリ指定など読み込み不可時はエラーを返す", func(t *testing.T) {
		if _, err := LoadDotEnvFile(t.TempDir()); err == nil {
			t.Fatal("expected error for directory path")
		}
	})
}

func TestResolveEnvPrecedenceAndSecrets(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	dotEnvContent := strings.Join([]string{
		"OAUTH_CLIENT_ID=from-dotenv-oauth",
		"GITHUB_MCP_CLIENT_SECRET=from-dotenv-legacy-secret",
		"MCP_GATEWAY_PORT=9090",
		"REVIEW_RAVEN_GITHUB_APP_ID=1111",
		"REVIEW_RAVEN_GITHUB_APP_INSTALLATION_ID=2222",
		"REVIEW_RAVEN_GITHUB_APP_OWNER=dotenv-owner",
		"REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64=leaked-from-dotenv-key",
		"REVIEW_RAVEN_PROXY_SECRET=leaked-from-dotenv-proxy-secret-1234567890",
	}, "\n")
	if err := os.WriteFile(envPath, []byte(dotEnvContent), 0o600); err != nil {
		t.Fatal(err)
	}

	environ := []string{
		"OAUTH_CLIENT_ID=from-proc-oauth",
		"COMPOSE_FILE=obsolete-override.yml",
		"compose_file=lowercase-obsolete.yml",
		"REVIEW_RAVEN_GITHUB_APP_OWNER=proc-owner",
	}

	resolved, err := ResolveEnv(environ, envPath, "")
	if err != nil {
		t.Fatalf("ResolveEnv: %v", err)
	}

	if got := resolved.Get("OAUTH_CLIENT_ID"); got != "from-proc-oauth" {
		t.Fatalf("実環境変数が優先されていません: got %q", got)
	}
	if got := resolved.Get("OAUTH_CLIENT_SECRET"); got != "from-dotenv-legacy-secret" {
		t.Fatalf("GITHUB_MCP_CLIENT_SECRET フォールバックに失敗: got %q", got)
	}
	if got := resolved.Get("REVIEW_RAVEN_GITHUB_APP_OWNER"); got != "proc-owner" {
		t.Fatalf("実環境変数の OWNER が優先されていません: got %q", got)
	}
	if got := resolved.Get("REVIEW_RAVEN_GITHUB_APP_ID"); got != "1111" {
		t.Fatalf(".env の APP_ID が読み込まれていません: got %q", got)
	}

	// 秘密鍵・proxy シークレットは .env から絶対に読まない
	if got := resolved.Get("REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64"); got != "" {
		t.Fatalf("秘密鍵が .env から読み込まれました: %q", got)
	}
	if got := resolved.Get("REVIEW_RAVEN_PROXY_SECRET"); got != "" {
		t.Fatalf("proxy シークレットが .env から読み込まれました: %q", got)
	}

	// ProcessEnv で COMPOSE_FILE が標準ファイルに固定され、旧小文字キーも重複しない
	procEnv := resolved.ProcessEnv(nil)
	composeVals := findEnvValuesFold(procEnv, "COMPOSE_FILE")
	if len(composeVals) != 1 || composeVals[0] != DefaultComposeFile {
		t.Fatalf("COMPOSE_FILE の固定に失敗: %v", composeVals)
	}
	// 秘密鍵 2 項目は未設定でも空文字で明示設定され、docker compose の .env 自動補間を遮断する
	for _, secretKey := range secretProcessOnlyKeys {
		vals := findEnvValuesFold(procEnv, secretKey)
		if len(vals) != 1 || vals[0] != "" {
			t.Fatalf("%s が空文字でマスクされていません: %v", secretKey, vals)
		}
	}
}

func TestResolveEnvOAuthFallbackOrder(t *testing.T) {
	cases := []struct {
		name       string
		environ    []string
		wantID     string
		wantSecret string
	}{
		{
			name: "OAUTH 優先",
			environ: []string{
				"OAUTH_CLIENT_ID=oauth-id",
				"GITHUB_MCP_CLIENT_ID=mcp-id",
				"GITHUB_CLIENT_ID=gh-id",
				"OAUTH_CLIENT_SECRET=oauth-sec",
				"GITHUB_MCP_CLIENT_SECRET=mcp-sec",
				"GITHUB_CLIENT_SECRET=gh-sec",
			},
			wantID:     "oauth-id",
			wantSecret: "oauth-sec",
		},
		{
			name: "GITHUB_MCP が GITHUB より優先",
			environ: []string{
				"GITHUB_MCP_CLIENT_ID=mcp-id",
				"GITHUB_CLIENT_ID=gh-id",
				"GITHUB_MCP_CLIENT_SECRET=mcp-sec",
				"GITHUB_CLIENT_SECRET=gh-sec",
			},
			wantID:     "mcp-id",
			wantSecret: "mcp-sec",
		},
		{
			name: "GITHUB へフォールバック",
			environ: []string{
				"GITHUB_CLIENT_ID=gh-id",
				"GITHUB_CLIENT_SECRET=gh-sec",
			},
			wantID:     "gh-id",
			wantSecret: "gh-sec",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolved, err := ResolveEnv(tc.environ, "", "")
			if err != nil {
				t.Fatalf("ResolveEnv: %v", err)
			}
			if resolved.Get("OAUTH_CLIENT_ID") != tc.wantID {
				t.Fatalf("OAUTH_CLIENT_ID = %q, want %q", resolved.Get("OAUTH_CLIENT_ID"), tc.wantID)
			}
			if resolved.Get("OAUTH_CLIENT_SECRET") != tc.wantSecret {
				t.Fatalf("OAUTH_CLIENT_SECRET = %q, want %q", resolved.Get("OAUTH_CLIENT_SECRET"), tc.wantSecret)
			}
		})
	}
}

func TestGatewayEndpointURL(t *testing.T) {
	cases := []struct {
		name    string
		environ []string
		want    string
	}{
		{
			name:    "PUBLIC_URL 優先",
			environ: []string{"MCP_GATEWAY_PUBLIC_URL=https://localhost:8080", "MCP_GATEWAY_BASE_URL=http://old:8080", "MCP_GATEWAY_PORT=9999"},
			want:    "https://localhost:8080",
		},
		{
			name:    "BASE_URL フォールバック",
			environ: []string{"MCP_GATEWAY_BASE_URL=http://127.0.0.1:18080", "MCP_GATEWAY_PORT=9999"},
			want:    "http://127.0.0.1:18080",
		},
		{
			name:    "PORT 指定",
			environ: []string{"MCP_GATEWAY_PORT=9080"},
			want:    "http://127.0.0.1:9080",
		},
		{
			name:    "既定値",
			environ: nil,
			want:    "http://127.0.0.1:8080",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolved, err := ResolveEnv(tc.environ, "", "")
			if err != nil {
				t.Fatalf("ResolveEnv: %v", err)
			}
			if got := resolved.GatewayEndpointURL(); got != tc.want {
				t.Fatalf("GatewayEndpointURL() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValidateExplicitEnvFile(t *testing.T) {
	dir := t.TempDir()
	validFile := filepath.Join(dir, "review.env")
	if err := os.WriteFile(validFile, []byte("MCP_GATEWAY_PORT=8080\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	cases := []struct {
		name    string
		path    string
		wantErr string
	}{
		{name: "存在するファイルは成功", path: validFile},
		{name: "存在する相対ファイルは成功", path: "review.env"},
		{name: "空文字はエラー", path: "   ", wantErr: "空でないファイルパス"},
		{name: "空白付きパスはトリムせず不在エラー", path: " review.env", wantErr: "--env-file の読み込みに失敗"},
		{name: "存在しないパスはエラー", path: filepath.Join(dir, "missing.env"), wantErr: "--env-file の読み込みに失敗"},
		{name: "ディレクトリ指定はエラー", path: dir, wantErr: "ディレクトリは指定できません"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateExplicitEnvFile(tc.path)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestResolveEnvExplicitRejectsMissingFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "review.env"), []byte("MCP_GATEWAY_PORT=9090\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	if _, err := ResolveEnvExplicit(nil, " review.env", true, ""); err == nil || !strings.Contains(err.Error(), "--env-file") {
		t.Fatalf("expected --env-file error for leading space path, got %v", err)
	}
	if _, err := loadDotEnvFile(filepath.Join(dir, "missing.env"), true); err == nil || !strings.Contains(err.Error(), "--env-file") {
		t.Fatalf("expected strict loadDotEnvFile error for missing path, got %v", err)
	}
	resolved, err := ResolveEnvExplicit(nil, "review.env", true, "")
	if err != nil {
		t.Fatalf("ResolveEnvExplicit(review.env): %v", err)
	}
	if got := resolved.Get("MCP_GATEWAY_PORT"); got != "9090" {
		t.Fatalf("MCP_GATEWAY_PORT = %q, want 9090", got)
	}
}

func TestResolvedEnvLookup(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(envPath, []byte("MCP_GATEWAY_PUBLIC_URL=https://localhost:8080\nREVIEW_RAVEN_PROXY_SECRET=from-dotenv-must-be-ignored\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveEnv([]string{"MCP_GATEWAY_PORT=9443"}, envPath, "")
	if err != nil {
		t.Fatalf("ResolveEnv: %v", err)
	}
	if v, ok := resolved.Lookup("MCP_GATEWAY_PUBLIC_URL"); !ok || v != "https://localhost:8080" {
		t.Fatalf("Lookup(MCP_GATEWAY_PUBLIC_URL) = (%q, %v), want (https://localhost:8080, true)", v, ok)
	}
	if v, ok := resolved.Lookup("MCP_GATEWAY_PORT"); !ok || v != "9443" {
		t.Fatalf("Lookup(MCP_GATEWAY_PORT) = (%q, %v), want (9443, true)", v, ok)
	}
	if v, _ := resolved.Lookup("REVIEW_RAVEN_PROXY_SECRET"); v != "" {
		t.Fatalf("Lookup(REVIEW_RAVEN_PROXY_SECRET) = %q, want empty", v)
	}
	if _, ok := resolved.Lookup("NON_EXISTENT_VAR"); ok {
		t.Fatal("expected NON_EXISTENT_VAR not found")
	}
}

func findEnvValuesFold(environ []string, target string) []string {
	var out []string
	for _, entry := range environ {
		k, v, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(k, target) {
			out = append(out, v)
		}
	}
	return out
}

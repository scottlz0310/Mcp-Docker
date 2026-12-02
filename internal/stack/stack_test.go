package stack

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type recordedCall struct {
	kind string // "run" or "output"
	name string
	args []string
	env  []string
}

type fakeRunner struct {
	calls    []recordedCall
	onRun    func(spec CommandSpec) error
	onOutput func(spec CommandSpec) ([]byte, error)
}

func (f *fakeRunner) Run(_ context.Context, spec CommandSpec) error {
	f.calls = append(f.calls, recordedCall{kind: "run", name: spec.Name, args: append([]string(nil), spec.Args...), env: append([]string(nil), spec.Env...)})
	if f.onRun != nil {
		return f.onRun(spec)
	}
	return nil
}

func (f *fakeRunner) Output(_ context.Context, spec CommandSpec) ([]byte, error) {
	f.calls = append(f.calls, recordedCall{kind: "output", name: spec.Name, args: append([]string(nil), spec.Args...), env: append([]string(nil), spec.Env...)})
	if f.onOutput != nil {
		return f.onOutput(spec)
	}
	return nil, nil
}

const (
	fixturePrivateKey  = "fixture-private-key-secret-value"
	fixtureProxySecret = "proxy-secret-value-0123456789abcdef0123456789"
)

func validBaseEnviron(extra ...string) []string {
	env := []string{
		"OAUTH_CLIENT_ID=fixture-client",
		"OAUTH_CLIENT_SECRET=fixture-oauth-secret",
		"REVIEW_RAVEN_GITHUB_APP_ID=5184108",
		"REVIEW_RAVEN_GITHUB_APP_INSTALLATION_ID=169443079",
		"REVIEW_RAVEN_GITHUB_APP_OWNER=scottlz0310",
		"REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64=" + fixturePrivateKey,
		"REVIEW_RAVEN_PROXY_SECRET=" + fixtureProxySecret,
		"COMPOSE_FILE=obsolete.yml",
	}
	return append(env, extra...)
}

func envValue(environ []string, key string) string {
	vals := findEnvValuesFold(environ, key)
	if len(vals) == 0 {
		return ""
	}
	return vals[len(vals)-1]
}

func TestRestartRejectsInvalidConfigBeforeStopping(t *testing.T) {
	cases := []struct {
		name           string
		overrideKey    string
		overrideVal    string
		putSecretInEnv bool
		configFail     bool
	}{
		{name: "OAuth Client ID 欠落", overrideKey: "OAUTH_CLIENT_ID", overrideVal: ""},
		{name: "OAuth Client Secret 欠落", overrideKey: "OAUTH_CLIENT_SECRET", overrideVal: ""},
		{name: "App ID 欠落", overrideKey: "REVIEW_RAVEN_GITHUB_APP_ID", overrideVal: ""},
		{name: "Installation ID 欠落", overrideKey: "REVIEW_RAVEN_GITHUB_APP_INSTALLATION_ID", overrideVal: ""},
		{name: "組織欠落", overrideKey: "REVIEW_RAVEN_GITHUB_APP_OWNER", overrideVal: ""},
		{name: "秘密鍵欠落", overrideKey: "REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64", overrideVal: ""},
		{name: "秘密鍵が .env のみ（拒否）", overrideKey: "REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64", overrideVal: "", putSecretInEnv: true},
		{name: "共有鍵欠落", overrideKey: "REVIEW_RAVEN_PROXY_SECRET", overrideVal: ""},
		{name: "共有鍵が .env のみ（拒否）", overrideKey: "REVIEW_RAVEN_PROXY_SECRET", overrideVal: "", putSecretInEnv: true},
		{name: "共有鍵が32文字未満", overrideKey: "REVIEW_RAVEN_PROXY_SECRET", overrideVal: "short-secret"},
		{name: "docker compose config 失敗", configFail: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.putSecretInEnv {
				dotEnv := "REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64=" + fixturePrivateKey + "\nREVIEW_RAVEN_PROXY_SECRET=" + fixtureProxySecret + "\n"
				if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(dotEnv), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			environ := validBaseEnviron()
			if tc.overrideKey != "" {
				var filtered []string
				for _, entry := range environ {
					k, _, _ := strings.Cut(entry, "=")
					if k == tc.overrideKey {
						continue
					}
					filtered = append(filtered, entry)
				}
				environ = append(filtered, tc.overrideKey+"="+tc.overrideVal)
			}

			runner := &fakeRunner{
				onRun: func(spec CommandSpec) error {
					if tc.configFail && strings.Join(spec.Args, " ") == "compose config --quiet" {
						return errors.New("exit status 42")
					}
					return nil
				},
			}
			var stdout, stderr bytes.Buffer
			mgr := &Manager{
				WorkDir: dir,
				Environ: environ,
				Runner:  runner,
				Stdout:  &stdout,
				Stderr:  &stderr,
			}

			err := mgr.Restart(context.Background(), StartOptions{Main: true})
			if err == nil {
				t.Fatalf("不正設定で Restart が成功しました (stdout=%q stderr=%q)", stdout.String(), stderr.String())
			}

			for _, call := range runner.calls {
				joined := strings.Join(call.args, " ")
				if strings.Contains(joined, "down") || strings.Contains(joined, " up") {
					t.Fatalf("不正設定でコンテナ操作が実行されました: %s", joined)
				}
			}
			combined := stdout.String() + stderr.String() + err.Error()
			if strings.Contains(combined, fixturePrivateKey) || strings.Contains(combined, fixtureProxySecret) {
				t.Fatalf("出力に秘密値が含まれました: %s", combined)
			}
		})
	}
}

func TestStartAndRestartLifecycle(t *testing.T) {
	cases := []struct {
		name              string
		action            string
		mainBuild         bool
		playwrightEnabled bool
		wantUpArgs        []string
	}{
		{
			name:       "start 通常（Playwright 無効）",
			action:     "start",
			wantUpArgs: []string{"compose", "up", "-d", "--remove-orphans", "review-raven", "thread-owl", "mcp-gateway"},
		},
		{
			name:              "start 通常（Playwright 有効）",
			action:            "start",
			playwrightEnabled: true,
			wantUpArgs:        []string{"compose", "up", "-d", "--remove-orphans", "review-raven", "thread-owl", "mcp-gateway", "playwright-mcp"},
		},
		{
			name:       "restart 通常（検証→停止→起動）",
			action:     "restart",
			wantUpArgs: []string{"compose", "up", "-d", "--remove-orphans", "review-raven", "thread-owl", "mcp-gateway"},
		},
		{
			name:       "restart --main（検証→停止→--pull never 起動）",
			action:     "restart",
			mainBuild:  true,
			wantUpArgs: []string{"compose", "up", "-d", "--pull", "never", "--remove-orphans", "review-raven", "thread-owl", "mcp-gateway"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			extra := []string{"MCP_GATEWAY_PUBLIC_URL=https://localhost:8080"}
			if tc.playwrightEnabled {
				extra = append(extra, "PLAYWRIGHT_MCP_ENABLED=1")
			}
			runner := &fakeRunner{}
			var stdout, stderr bytes.Buffer
			mgr := &Manager{
				WorkDir: t.TempDir(),
				Environ: validBaseEnviron(extra...),
				Runner:  runner,
				Stdout:  &stdout,
				Stderr:  &stderr,
			}

			var err error
			if tc.action == "restart" {
				err = mgr.Restart(context.Background(), StartOptions{Main: tc.mainBuild})
			} else {
				err = mgr.Start(context.Background(), StartOptions{Main: tc.mainBuild})
			}
			if err != nil {
				t.Fatalf("%s failed: %v", tc.action, err)
			}

			// 最初は必ず compose config --quiet、COMPOSE_FILE は既定値固定
			if len(runner.calls) < 2 {
				t.Fatalf("unexpected call count: %d", len(runner.calls))
			}
			if !reflect.DeepEqual(runner.calls[0].args, []string{"compose", "config", "--quiet"}) {
				t.Fatalf("最初の呼び出しが config --quiet ではありません: %v", runner.calls[0].args)
			}
			if got := envValue(runner.calls[0].env, "COMPOSE_FILE"); got != DefaultComposeFile {
				t.Fatalf("COMPOSE_FILE = %q, want %q", got, DefaultComposeFile)
			}

			var upCall recordedCall
			if tc.action == "restart" {
				if len(runner.calls) != 3 {
					t.Fatalf("restart は 3 呼び出し（config/down/up）のはず: got %d", len(runner.calls))
				}
				if !reflect.DeepEqual(runner.calls[1].args, []string{"compose", "--profile", "*", "down"}) {
					t.Fatalf("2 番目の呼び出しが全 profile down ではありません: %v", runner.calls[1].args)
				}
				upCall = runner.calls[2]
			} else {
				if len(runner.calls) != 2 {
					t.Fatalf("start は 2 呼び出し（config/up）のはず: got %d", len(runner.calls))
				}
				upCall = runner.calls[1]
			}

			if !reflect.DeepEqual(upCall.args, tc.wantUpArgs) {
				t.Fatalf("up args = %v, want %v", upCall.args, tc.wantUpArgs)
			}
			if tc.mainBuild {
				if got := envValue(upCall.env, "GITHUB_MCP_GATEWAY_IMAGE"); got != DefaultMainGatewayImage {
					t.Fatalf("GITHUB_MCP_GATEWAY_IMAGE = %q, want %q", got, DefaultMainGatewayImage)
				}
				if got := envValue(upCall.env, "REVIEW_RAVEN_IMAGE"); got != DefaultMainReviewRavenImage {
					t.Fatalf("REVIEW_RAVEN_IMAGE = %q, want %q", got, DefaultMainReviewRavenImage)
				}
				if got := envValue(upCall.env, "THREAD_OWL_IMAGE"); got != DefaultMainThreadOwlImage {
					t.Fatalf("THREAD_OWL_IMAGE = %q, want %q", got, DefaultMainThreadOwlImage)
				}
				if !strings.Contains(stdout.String(), "main ビルド") {
					t.Fatalf("main 起動メッセージが出力されていません: %q", stdout.String())
				}
			}
			if !strings.Contains(stdout.String(), "https://localhost:8080") {
				t.Fatalf("エンドポイント URL が出力されていません: %q", stdout.String())
			}
		})
	}
}

func TestStartMainPlaywrightImageSelection(t *testing.T) {
	cases := []struct {
		name           string
		inspectResults map[string]struct {
			out string
			err error
		}
		wantSelected string
		wantErrSub   string
	}{
		{
			name: "ローカルに :main があれば :main を選択",
			inspectResults: map[string]struct {
				out string
				err error
			}{
				DefaultMainPlaywrightImage: {out: "inspected", err: nil},
			},
			wantSelected: DefaultMainPlaywrightImage,
		},
		{
			name: ":main 不在なら fallback を選択",
			inspectResults: map[string]struct {
				out string
				err error
			}{
				DefaultMainPlaywrightImage: {out: "Error: No such image", err: errors.New("exit 1")},
				DefaultFallbackPlaywright:  {out: "inspected", err: nil},
			},
			wantSelected: DefaultFallbackPlaywright,
		},
		{
			name: "両方不在ならエラー",
			inspectResults: map[string]struct {
				out string
				err error
			}{
				DefaultMainPlaywrightImage: {out: "Error: No such image", err: errors.New("exit 1")},
				DefaultFallbackPlaywright:  {out: "Error: No such image", err: errors.New("exit 1")},
			},
			wantErrSub: "mcp-docker pull --main",
		},
		{
			name: "Docker daemon エラーは fallback せず伝播",
			inspectResults: map[string]struct {
				out string
				err error
			}{
				DefaultMainPlaywrightImage: {out: "Cannot connect to the Docker daemon", err: errors.New("exit 125")},
			},
			wantErrSub: "ローカルイメージ確認に失敗",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner := &fakeRunner{
				onOutput: func(spec CommandSpec) ([]byte, error) {
					img := spec.Args[len(spec.Args)-1]
					res, ok := tc.inspectResults[img]
					if !ok {
						t.Fatalf("unexpected inspect image: %s", img)
					}
					return []byte(res.out), res.err
				},
			}
			mgr := &Manager{
				WorkDir: t.TempDir(),
				Environ: validBaseEnviron("PLAYWRIGHT_MCP_ENABLED=1"),
				Runner:  runner,
			}

			err := mgr.Start(context.Background(), StartOptions{Main: true})
			if tc.wantErrSub != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErrSub) {
					t.Fatalf("err = %v, want substring %q", err, tc.wantErrSub)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			last := runner.calls[len(runner.calls)-1]
			if got := envValue(last.env, "PLAYWRIGHT_MCP_IMAGE"); got != tc.wantSelected {
				t.Fatalf("PLAYWRIGHT_MCP_IMAGE = %q, want %q", got, tc.wantSelected)
			}
		})
	}
}

func TestPullAndPullMain(t *testing.T) {
	t.Run("通常 pull（Playwright 無効）", func(t *testing.T) {
		runner := &fakeRunner{}
		mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron(), Runner: runner}
		if err := mgr.Pull(context.Background(), PullOptions{}); err != nil {
			t.Fatalf("Pull: %v", err)
		}
		if !reflect.DeepEqual(runner.calls[1].args, []string{"compose", "pull"}) {
			t.Fatalf("pull args = %v", runner.calls[1].args)
		}
	})

	t.Run("通常 pull（Playwright 有効）", func(t *testing.T) {
		runner := &fakeRunner{}
		mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron("PLAYWRIGHT_MCP_ENABLED=1"), Runner: runner}
		if err := mgr.Pull(context.Background(), PullOptions{}); err != nil {
			t.Fatalf("Pull: %v", err)
		}
		if !reflect.DeepEqual(runner.calls[1].args, []string{"compose", "--profile", "playwright", "pull"}) {
			t.Fatalf("pull args = %v", runner.calls[1].args)
		}
	})

	t.Run("pull --main: Playwright manifest 未公開時にフォールバック", func(t *testing.T) {
		var pulledImages []string
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				img := envValue(spec.Env, "PLAYWRIGHT_MCP_IMAGE")
				pulledImages = append(pulledImages, img)
				if img == DefaultMainPlaywrightImage {
					return []byte(`failed to resolve reference "` + img + `": not found`), errors.New("exit 1")
				}
				return []byte("pulled " + img), nil
			},
		}
		var stdout, stderr bytes.Buffer
		mgr := &Manager{
			WorkDir: t.TempDir(),
			Environ: validBaseEnviron("PLAYWRIGHT_MCP_ENABLED=1"),
			Runner:  runner,
			Stdout:  &stdout,
			Stderr:  &stderr,
		}
		if err := mgr.Pull(context.Background(), PullOptions{Main: true}); err != nil {
			t.Fatalf("Pull --main: %v", err)
		}
		wantPulled := []string{DefaultMainPlaywrightImage, DefaultFallbackPlaywright}
		if !reflect.DeepEqual(pulledImages, wantPulled) {
			t.Fatalf("pulledImages = %v, want %v", pulledImages, wantPulled)
		}
		if !strings.Contains(stderr.String(), "フォールバック") {
			t.Fatalf("stderr にフォールバック警告がありません: %q", stderr.String())
		}
		if !strings.Contains(stdout.String(), "mcp-docker start --main") {
			t.Fatalf("stdout に完了メッセージがありません: %q", stdout.String())
		}
	})

	t.Run("pull --main: manifest 未公開以外のエラーはフォールバックせず伝播", func(t *testing.T) {
		var pulledImages []string
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				pulledImages = append(pulledImages, envValue(spec.Env, "PLAYWRIGHT_MCP_IMAGE"))
				return []byte("Error response from daemon: connection refused"), errors.New("exit 42")
			},
		}
		mgr := &Manager{
			WorkDir: t.TempDir(),
			Environ: validBaseEnviron("PLAYWRIGHT_MCP_ENABLED=1"),
			Runner:  runner,
		}
		err := mgr.Pull(context.Background(), PullOptions{Main: true})
		if err == nil || !strings.Contains(err.Error(), "フォールバックしません") {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(pulledImages) != 1 {
			t.Fatalf("フォールバックが呼ばれています: %v", pulledImages)
		}
	})
}

func TestStop(t *testing.T) {
	runner := &fakeRunner{}
	mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron(), Runner: runner}
	if err := mgr.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if len(runner.calls) != 1 || !reflect.DeepEqual(runner.calls[0].args, []string{"compose", "--profile", "*", "down"}) {
		t.Fatalf("unexpected calls: %+v", runner.calls)
	}
}

func TestRestartMainRejectsMissingPlaywrightImageBeforeStopping(t *testing.T) {
	t.Run("Playwright イメージ両方欠落時は down も up も呼ばれない", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				return []byte("Error: No such image"), errors.New("exit 1")
			},
		}
		mgr := &Manager{
			WorkDir: t.TempDir(),
			Environ: validBaseEnviron("PLAYWRIGHT_MCP_ENABLED=1"),
			Runner:  runner,
		}

		err := mgr.Restart(context.Background(), StartOptions{Main: true})
		if err == nil || !strings.Contains(err.Error(), "mcp-docker pull --main") {
			t.Fatalf("err = %v, want missing image error", err)
		}
		for _, call := range runner.calls {
			joined := strings.Join(call.args, " ")
			if strings.Contains(joined, "down") || strings.Contains(joined, " up") {
				t.Fatalf("イメージ欠落時にコンテナ操作が実行されました: %s", joined)
			}
		}
	})

	t.Run("Playwright イメージ存在時は image inspect が down より先に実行される", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				return []byte("inspected"), nil
			},
		}
		mgr := &Manager{
			WorkDir: t.TempDir(),
			Environ: validBaseEnviron("PLAYWRIGHT_MCP_ENABLED=1"),
			Runner:  runner,
		}

		if err := mgr.Restart(context.Background(), StartOptions{Main: true}); err != nil {
			t.Fatalf("Restart --main failed: %v", err)
		}
		if len(runner.calls) != 4 {
			t.Fatalf("expected 4 calls (config/inspect/down/up), got %d: %+v", len(runner.calls), runner.calls)
		}
		if !reflect.DeepEqual(runner.calls[1].args, []string{"image", "inspect", DefaultMainPlaywrightImage}) {
			t.Fatalf("2 番目の呼び出しが image inspect ではありません: %v", runner.calls[1].args)
		}
		if !reflect.DeepEqual(runner.calls[2].args, []string{"compose", "--profile", "*", "down"}) {
			t.Fatalf("3 番目の呼び出しが down ではありません: %v", runner.calls[2].args)
		}
		if got := envValue(runner.calls[3].env, "PLAYWRIGHT_MCP_IMAGE"); got != DefaultMainPlaywrightImage {
			t.Fatalf("up の PLAYWRIGHT_MCP_IMAGE = %q, want %q", got, DefaultMainPlaywrightImage)
		}
	})
}

func TestPlaywrightImageFromSelectedEnvFilePassedToPullAndStart(t *testing.T) {
	dir := t.TempDir()
	// 作業ディレクトリの既定 .env には別タグを置き、--env-file の値が優先されることを検証する
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("PLAYWRIGHT_MCP_ENABLED=1\nPLAYWRIGHT_MCP_IMAGE=other/playwright:stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	selectedEnv := filepath.Join(dir, "selected.env")
	const wantImage = "custom.example/playwright/mcp:v9.9.9"
	if err := os.WriteFile(selectedEnv, []byte("PLAYWRIGHT_MCP_ENABLED=1\nPLAYWRIGHT_MCP_IMAGE="+wantImage+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("通常 pull に selected.env の PLAYWRIGHT_MCP_IMAGE が渡る", func(t *testing.T) {
		runner := &fakeRunner{}
		mgr := &Manager{
			WorkDir: dir,
			EnvFile: selectedEnv,
			Environ: validBaseEnviron(),
			Runner:  runner,
		}
		if err := mgr.Pull(context.Background(), PullOptions{}); err != nil {
			t.Fatalf("Pull failed: %v", err)
		}
		if len(runner.calls) != 2 {
			t.Fatalf("expected 2 calls, got %d", len(runner.calls))
		}
		if got := envValue(runner.calls[1].env, "PLAYWRIGHT_MCP_IMAGE"); got != wantImage {
			t.Fatalf("pull PLAYWRIGHT_MCP_IMAGE = %q, want %q", got, wantImage)
		}
	})

	t.Run("通常 start に selected.env の PLAYWRIGHT_MCP_IMAGE が渡る", func(t *testing.T) {
		runner := &fakeRunner{}
		mgr := &Manager{
			WorkDir: dir,
			EnvFile: selectedEnv,
			Environ: validBaseEnviron(),
			Runner:  runner,
		}
		if err := mgr.Start(context.Background(), StartOptions{}); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		if len(runner.calls) != 2 {
			t.Fatalf("expected 2 calls, got %d", len(runner.calls))
		}
		if got := envValue(runner.calls[1].env, "PLAYWRIGHT_MCP_IMAGE"); got != wantImage {
			t.Fatalf("start PLAYWRIGHT_MCP_IMAGE = %q, want %q", got, wantImage)
		}
	})
}

// minimalDockerEnviron はテスト対象の docker compose 実行に必要な最小限の
// OS 環境変数だけを親環境から抽出し、資格情報や COMPOSE_PROJECT_NAME 等の継承を防ぐ。
func minimalDockerEnviron() []string {
	allow := []string{
		"PATH",
		"HOME",
		"USERPROFILE",
		"TMP",
		"TEMP",
		"TMPDIR",
		"SYSTEMROOT",
		"WINDIR",
		"COMSPEC",
		"PATHEXT",
		"LOCALAPPDATA",
		"APPDATA",
		"ProgramFiles",
		"ProgramFiles(x86)",
		"ProgramData",
		"DOCKER_CLI_PLUGIN_EXTRA_DIRS",
	}
	env := make([]string, 0, len(allow)+1)
	for _, key := range allow {
		if val, ok := os.LookupEnv(key); ok && val != "" {
			env = append(env, key+"="+val)
		}
	}
	env = append(env, "COMPOSE_PROJECT_NAME=mcp-docker-test-isolated")
	return env
}

func TestStopDoesNotInterpolateDotEnvSecretsWithCompose(t *testing.T) {
	dockerPath, err := exec.LookPath("docker")
	if err != nil {
		t.Skip("docker が見つかりません")
	}
	if err := exec.Command(dockerPath, "compose", "version").Run(); err != nil {
		t.Skip("docker compose v2 が利用できません")
	}

	composeData, err := os.ReadFile(filepath.Join("..", "..", DefaultComposeFile))
	if err != nil {
		t.Fatalf("docker-compose.yml の読み込みに失敗: %v", err)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, DefaultComposeFile), composeData, 0o600); err != nil {
		t.Fatal(err)
	}

	const (
		dotEnvPrivateKey  = "dotenv-only-private-key-must-not-be-used"
		dotEnvProxySecret = "dotenv-only-proxy-secret-0123456789abcdef0123"
	)
	dotEnv := strings.Join([]string{
		"OAUTH_CLIENT_ID=dummy-client",
		"OAUTH_CLIENT_SECRET=dummy-secret",
		"REVIEW_RAVEN_GITHUB_APP_ID=1234",
		"REVIEW_RAVEN_GITHUB_APP_INSTALLATION_ID=5678",
		"REVIEW_RAVEN_GITHUB_APP_OWNER=scottlz0310",
		"REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64=" + dotEnvPrivateKey,
		"REVIEW_RAVEN_PROXY_SECRET=" + dotEnvProxySecret,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(dotEnv), 0o600); err != nil {
		t.Fatal(err)
	}

	// 秘密値・既存の COMPOSE_PROJECT_NAME を一切含まない最小テスト環境のみを渡す
	isolatedEnv := minimalDockerEnviron()

	// Stop が実際に構築して docker へ渡す引数・環境変数を捕捉し、
	// 実デーモンへ down を送らず読み取り専用の compose config --quiet で補間結果を検証する。
	var capturedArgs []string
	var composeConfigErrOut string
	stopVerifier := &fakeRunner{
		onRun: func(spec CommandSpec) error {
			capturedArgs = append([]string(nil), spec.Args...)
			cfgCmd := exec.Command(dockerPath, "compose", "config", "--quiet")
			cfgCmd.Dir = spec.Dir
			cfgCmd.Env = spec.Env
			var stderrBuf bytes.Buffer
			cfgCmd.Stdout = io.Discard
			cfgCmd.Stderr = &stderrBuf
			cfgErr := cfgCmd.Run()
			composeConfigErrOut = stderrBuf.String()
			return cfgErr
		},
	}

	var stdout, stderr bytes.Buffer
	mgr := &Manager{
		WorkDir:   dir,
		DockerBin: dockerPath,
		Environ:   isolatedEnv,
		Runner:    stopVerifier,
		Stdout:    &stdout,
		Stderr:    &stderr,
	}
	stopErr := mgr.Stop(context.Background())
	if !reflect.DeepEqual(capturedArgs, []string{"compose", "--profile", "*", "down"}) {
		t.Fatalf("Stop が渡した引数が想定外です: %v", capturedArgs)
	}
	if stopErr == nil {
		t.Fatal(".env のみの秘密鍵で Stop 用の Compose 定義解決が成功しました")
	}
	if strings.Contains(composeConfigErrOut, dotEnvPrivateKey) || strings.Contains(composeConfigErrOut, dotEnvProxySecret) {
		t.Fatal("Compose エラー出力に .env のダミー秘密鍵が含まれました")
	}
	if !strings.Contains(composeConfigErrOut, "REVIEW_RAVEN_PROXY_SECRET") &&
		!strings.Contains(composeConfigErrOut, "REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64") {
		t.Fatalf("期待する必須変数欠落エラーではありません: %s", composeConfigErrOut)
	}
}

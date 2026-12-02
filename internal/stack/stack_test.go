package stack

import (
	"bytes"
	"context"
	"errors"
	"os"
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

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

func TestExtractComposeProjectName(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "通常の name 行", input: "name: mcp-docker\nservices:\n  mcp-gateway:\n    name: ignored\n", want: "mcp-docker"},
		{name: "CRLF とクォート", input: "name: \"custom-proj\"\r\nservices:\r\n", want: "custom-proj"},
		{name: "インデントされた name は無視", input: "services:\n  mcp-gateway:\n    name: nested\n", want: ""},
		{name: "空入力", input: "", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractComposeProjectName(tc.input); got != tc.want {
				t.Fatalf("extractComposeProjectName = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRotateSecret(t *testing.T) {
	t.Run("volume 1 件: 検証→事前特定→停止→config.yaml削除→再起動の順に実行", func(t *testing.T) {
		for _, mainBuild := range []bool{false, true} {
			name := "通常"
			if mainBuild {
				name = "--main"
			}
			t.Run(name, func(t *testing.T) {
				runner := &fakeRunner{
					onOutput: func(spec CommandSpec) ([]byte, error) {
						switch strings.Join(spec.Args, " ") {
						case "compose config":
							return []byte("name: test-project\nservices:\n"), nil
						case "volume ls --filter label=com.docker.compose.volume=mcp-gateway-data --filter label=com.docker.compose.project=test-project -q":
							return []byte("test-project_mcp-gateway-data\n"), nil
						default:
							t.Fatalf("unexpected Output args: %v", spec.Args)
							return nil, nil
						}
					},
				}
				var stdout bytes.Buffer
				mgr := &Manager{
					WorkDir: t.TempDir(),
					Environ: validBaseEnviron("MCP_GATEWAY_PUBLIC_URL=https://localhost:8080"),
					Runner:  runner,
					Stdout:  &stdout,
				}
				if err := mgr.RotateSecret(context.Background(), RotateSecretOptions{Main: mainBuild}); err != nil {
					t.Fatalf("RotateSecret: %v", err)
				}
				if len(runner.calls) != 6 {
					t.Fatalf("expected 6 calls (config --quiet / config / volume ls / down / run rm / up), got %d: %+v", len(runner.calls), runner.calls)
				}
				wantSequence := [][]string{
					{"compose", "config", "--quiet"},
					{"compose", "config"},
					{"volume", "ls", "--filter", "label=com.docker.compose.volume=mcp-gateway-data", "--filter", "label=com.docker.compose.project=test-project", "-q"},
					{"compose", "--profile", "*", "down", "--remove-orphans"},
					{"run", "--rm", "-v", "test-project_mcp-gateway-data:/data", "alpine", "sh", "-c", "rm -f /data/config.yaml && test ! -e /data/config.yaml"},
				}
				for i, want := range wantSequence {
					if !reflect.DeepEqual(runner.calls[i].args, want) {
						t.Fatalf("call[%d] args = %v, want %v", i, runner.calls[i].args, want)
					}
				}
				if mainBuild {
					wantUp := []string{"compose", "up", "-d", "--pull", "never", "--remove-orphans", "review-raven", "thread-owl", "mcp-gateway"}
					if !reflect.DeepEqual(runner.calls[5].args, wantUp) {
						t.Fatalf("up args = %v, want %v", runner.calls[5].args, wantUp)
					}
					if got := envValue(runner.calls[5].env, "GITHUB_MCP_GATEWAY_IMAGE"); got != DefaultMainGatewayImage {
						t.Fatalf("GITHUB_MCP_GATEWAY_IMAGE = %q, want %q", got, DefaultMainGatewayImage)
					}
				} else {
					wantUp := []string{"compose", "up", "-d", "--remove-orphans", "review-raven", "thread-owl", "mcp-gateway"}
					if !reflect.DeepEqual(runner.calls[5].args, wantUp) {
						t.Fatalf("up args = %v, want %v", runner.calls[5].args, wantUp)
					}
				}
				if !strings.Contains(stdout.String(), "config.yaml を削除しました (test-project_mcp-gateway-data)") {
					t.Fatalf("削除完了メッセージがありません: %q", stdout.String())
				}
			})
		}
	})

	t.Run("volume 0 件（初回起動前）: 削除をスキップして再起動する", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				if spec.Args[0] == "compose" {
					return []byte("name: test-project\n"), nil
				}
				return []byte("\n"), nil
			},
		}
		var stdout bytes.Buffer
		mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron(), Runner: runner, Stdout: &stdout}
		if err := mgr.RotateSecret(context.Background(), RotateSecretOptions{}); err != nil {
			t.Fatalf("RotateSecret: %v", err)
		}
		if len(runner.calls) != 5 {
			t.Fatalf("expected 5 calls (run rm skipped), got %d: %+v", len(runner.calls), runner.calls)
		}
		if !strings.Contains(stdout.String(), "初回起動前の状態です") {
			t.Fatalf("初回起動前メッセージがありません: %q", stdout.String())
		}
	})

	t.Run("複数 volume 検出時はコンテナを停止せずエラー終了する", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				if spec.Args[0] == "compose" {
					return []byte("name: test-project\n"), nil
				}
				return []byte("vol-a\nvol-b\n"), nil
			},
		}
		mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron(), Runner: runner}
		err := mgr.RotateSecret(context.Background(), RotateSecretOptions{})
		if err == nil || !strings.Contains(err.Error(), "複数見つかりました") {
			t.Fatalf("err = %v, want multiple volumes error", err)
		}
		for _, call := range runner.calls {
			joined := strings.Join(call.args, " ")
			if strings.Contains(joined, "down") || strings.Contains(joined, "run ") || strings.Contains(joined, " up") {
				t.Fatalf("複数 volume 検出時に破壊的操作が呼ばれました: %s", joined)
			}
		}
	})

	t.Run("config.yaml 削除検証に失敗した場合は再起動せずエラーを伝播する", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				if spec.Args[0] == "compose" {
					return []byte("name: test-project\n"), nil
				}
				return []byte("test-vol\n"), nil
			},
			onRun: func(spec CommandSpec) error {
				if spec.Args[0] == "run" {
					return errors.New("exit status 1")
				}
				return nil
			},
		}
		var stdout bytes.Buffer
		mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron(), Runner: runner, Stdout: &stdout}
		err := mgr.RotateSecret(context.Background(), RotateSecretOptions{})
		if err == nil || !strings.Contains(err.Error(), "削除を確認できませんでした (test-vol)") {
			t.Fatalf("err = %v, want delete verification error", err)
		}
		if strings.Contains(stdout.String(), "config.yaml を削除しました") {
			t.Fatalf("失敗時に削除完了メッセージが出力されました: %q", stdout.String())
		}
		for _, call := range runner.calls {
			if strings.Contains(strings.Join(call.args, " "), " up") {
				t.Fatalf("削除失敗後に up が呼ばれました: %v", call.args)
			}
		}
	})

	t.Run("compose project 名取得失敗時は停止せず秘密値も漏洩しない", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				return []byte("REVIEW_RAVEN_PROXY_SECRET=" + fixtureProxySecret + "\n"), errors.New("compose failed")
			},
		}
		var stdout, stderr bytes.Buffer
		mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron(), Runner: runner, Stdout: &stdout, Stderr: &stderr}
		err := mgr.RotateSecret(context.Background(), RotateSecretOptions{})
		if err == nil || !strings.Contains(err.Error(), "compose project 名の取得に失敗") {
			t.Fatalf("err = %v, want project name error", err)
		}
		combined := stdout.String() + stderr.String() + err.Error()
		if strings.Contains(combined, fixtureProxySecret) || strings.Contains(combined, fixturePrivateKey) {
			t.Fatalf("出力に秘密値が含まれました: %s", combined)
		}
		for _, call := range runner.calls {
			if strings.Contains(strings.Join(call.args, " "), "down") {
				t.Fatalf("project 名取得失敗時に down が呼ばれました: %v", call.args)
			}
		}
	})
}

func TestSetupTLS(t *testing.T) {
	t.Run("正常系: pwsh で scripts/setup-tls.ps1 を起動する", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "scripts", "setup-tls.ps1"), []byte("# stub\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		runner := &fakeRunner{}
		mgr := &Manager{
			WorkDir: dir,
			Runner:  runner,
			LookPath: func(file string) (string, error) {
				if file != "pwsh" {
					t.Fatalf("unexpected lookPath target: %s", file)
				}
				return "/usr/bin/pwsh", nil
			},
		}

		if err := mgr.SetupTLS(context.Background()); err != nil {
			t.Fatalf("SetupTLS: %v", err)
		}
		if len(runner.calls) != 1 {
			t.Fatalf("expected 1 call, got %d", len(runner.calls))
		}
		if runner.calls[0].name != "/usr/bin/pwsh" {
			t.Fatalf("name = %q, want /usr/bin/pwsh", runner.calls[0].name)
		}
		wantArgs := []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", filepath.FromSlash("scripts/setup-tls.ps1")}
		if !reflect.DeepEqual(runner.calls[0].args, wantArgs) {
			t.Fatalf("args = %v, want %v", runner.calls[0].args, wantArgs)
		}
	})

	t.Run("pwsh 未導入時は日本語エラーを返す", func(t *testing.T) {
		runner := &fakeRunner{}
		mgr := &Manager{
			WorkDir: t.TempDir(),
			Runner:  runner,
			LookPath: func(string) (string, error) {
				return "", errors.New("executable file not found")
			},
		}
		err := mgr.SetupTLS(context.Background())
		if err == nil || !strings.Contains(err.Error(), "pwsh (PowerShell 7+) が見つかりません") || !strings.Contains(err.Error(), "winget install --id Microsoft.PowerShell --exact") {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(runner.calls) != 0 {
			t.Fatalf("pwsh 不在時にコマンドが呼ばれました: %+v", runner.calls)
		}
	})

	t.Run("setup-tls.ps1 不在時はエラーを返す", func(t *testing.T) {
		runner := &fakeRunner{}
		mgr := &Manager{
			WorkDir: t.TempDir(),
			Runner:  runner,
			LookPath: func(string) (string, error) {
				return "pwsh", nil
			},
		}
		err := mgr.SetupTLS(context.Background())
		if err == nil || !strings.Contains(err.Error(), "TLS セットアップスクリプトが見つかりません") {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(runner.calls) != 0 {
			t.Fatalf("スクリプト不在時にコマンドが呼ばれました: %+v", runner.calls)
		}
	})

	t.Run("pwsh 実行失敗時はエラーを伝播する", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "scripts", "setup-tls.ps1"), []byte("# stub\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		runner := &fakeRunner{
			onRun: func(CommandSpec) error {
				return errors.New("exit status 1")
			},
		}
		mgr := &Manager{
			WorkDir: dir,
			Runner:  runner,
			LookPath: func(string) (string, error) {
				return "pwsh", nil
			},
		}
		err := mgr.SetupTLS(context.Background())
		if err == nil || !strings.Contains(err.Error(), "TLS セットアップに失敗しました") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

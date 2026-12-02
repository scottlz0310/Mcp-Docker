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

func TestParseGatewayDataVolume(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		want      composeVolumeSpec
		wantErr   string
		forbidStr string
	}{
		{
			name:  "管理ボリューム",
			input: `{"volumes":{"mcp-gateway-data":{"name":"test-project_mcp-gateway-data","driver":"local"}}}`,
			want:  composeVolumeSpec{Name: "test-project_mcp-gateway-data", External: false},
		},
		{
			name:  "外部ボリューム",
			input: `{"volumes":{"mcp-gateway-data":{"name":"my-external-gw-data","external":true}}}`,
			want:  composeVolumeSpec{Name: "my-external-gw-data", External: true},
		},
		{
			name:    "定義欠落",
			input:   `{"volumes":{"other-vol":{"name":"other"}}}`,
			wantErr: "mcp-gateway-data ボリュームが見つかりません",
		},
		{
			name:    "ボリューム名が空",
			input:   `{"volumes":{"mcp-gateway-data":{"name":"   "}}}`,
			wantErr: "mcp-gateway-data ボリュームが見つかりません",
		},
		{
			name:      "不正 JSON でも秘密値を漏洩しない",
			input:     `not-json ` + fixtureProxySecret,
			wantErr:   "compose 設定 JSON の解析に失敗しました",
			forbidStr: fixtureProxySecret,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseGatewayDataVolume([]byte(tc.input))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want substring %q", err, tc.wantErr)
				}
				if tc.forbidStr != "" && strings.Contains(err.Error(), tc.forbidStr) {
					t.Fatalf("エラーに機密文字列が含まれました: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("parseGatewayDataVolume = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestRotateSecret(t *testing.T) {
	managedConfigJSON := []byte(`{"volumes":{"mcp-gateway-data":{"name":"test-project_mcp-gateway-data","driver":"local"}}}`)
	externalConfigJSON := []byte(`{"volumes":{"mcp-gateway-data":{"name":"my-external-gw-data","external":true}}}`)

	t.Run("管理ボリューム存在: 検証→事前特定→停止→config.yaml削除→再起動の順に実行", func(t *testing.T) {
		for _, mainBuild := range []bool{false, true} {
			name := "通常"
			if mainBuild {
				name = "--main"
			}
			t.Run(name, func(t *testing.T) {
				runner := &fakeRunner{
					onOutput: func(spec CommandSpec) ([]byte, error) {
						switch strings.Join(spec.Args, " ") {
						case "image inspect " + DefaultMainGatewayImage,
							"image inspect " + DefaultMainReviewRavenImage,
							"image inspect " + DefaultMainThreadOwlImage:
							return []byte("[]\n"), nil
						case "compose config --format json":
							return managedConfigJSON, nil
						case "volume inspect test-project_mcp-gateway-data":
							return []byte(`[{"Name":"test-project_mcp-gateway-data"}]`), nil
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

				wantSequence := [][]string{
					{"compose", "config", "--quiet"},
				}
				if mainBuild {
					wantSequence = append(wantSequence,
						[]string{"image", "inspect", DefaultMainGatewayImage},
						[]string{"image", "inspect", DefaultMainReviewRavenImage},
						[]string{"image", "inspect", DefaultMainThreadOwlImage},
					)
				}
				wantSequence = append(wantSequence,
					[]string{"compose", "config", "--format", "json"},
					[]string{"volume", "inspect", "test-project_mcp-gateway-data"},
					[]string{"compose", "--profile", "*", "down", "--remove-orphans"},
					[]string{"run", "--rm", "-v", "test-project_mcp-gateway-data:/data", "alpine", "sh", "-c", "rm -f /data/config.yaml && test ! -e /data/config.yaml"},
				)
				if mainBuild {
					wantSequence = append(wantSequence, []string{"compose", "up", "-d", "--pull", "never", "--remove-orphans", "review-raven", "thread-owl", "mcp-gateway"})
				} else {
					wantSequence = append(wantSequence, []string{"compose", "up", "-d", "--remove-orphans", "review-raven", "thread-owl", "mcp-gateway"})
				}

				if len(runner.calls) != len(wantSequence) {
					t.Fatalf("expected %d calls, got %d: %+v", len(wantSequence), len(runner.calls), runner.calls)
				}
				for i, want := range wantSequence {
					if !reflect.DeepEqual(runner.calls[i].args, want) {
						t.Fatalf("call[%d] args = %v, want %v", i, runner.calls[i].args, want)
					}
				}
				if mainBuild {
					upCall := runner.calls[len(runner.calls)-1]
					if got := envValue(upCall.env, "GITHUB_MCP_GATEWAY_IMAGE"); got != DefaultMainGatewayImage {
						t.Fatalf("GITHUB_MCP_GATEWAY_IMAGE = %q, want %q", got, DefaultMainGatewayImage)
					}
				}
				if !strings.Contains(stdout.String(), "config.yaml を削除しました (test-project_mcp-gateway-data)") {
					t.Fatalf("削除完了メッセージがありません: %q", stdout.String())
				}
			})
		}
	})

	t.Run("外部ボリューム (external: true) 存在: Compose 解決済み実名で config.yaml を削除する", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				switch strings.Join(spec.Args, " ") {
				case "compose config --format json":
					return externalConfigJSON, nil
				case "volume inspect my-external-gw-data":
					return []byte(`[{"Name":"my-external-gw-data"}]`), nil
				default:
					t.Fatalf("unexpected Output args: %v", spec.Args)
					return nil, nil
				}
			},
		}
		var stdout bytes.Buffer
		mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron(), Runner: runner, Stdout: &stdout}
		if err := mgr.RotateSecret(context.Background(), RotateSecretOptions{}); err != nil {
			t.Fatalf("RotateSecret (external volume): %v", err)
		}
		wantRun := []string{"run", "--rm", "-v", "my-external-gw-data:/data", "alpine", "sh", "-c", "rm -f /data/config.yaml && test ! -e /data/config.yaml"}
		if len(runner.calls) != 6 || !reflect.DeepEqual(runner.calls[4].args, wantRun) {
			t.Fatalf("calls = %+v, want call[4] = %v", runner.calls, wantRun)
		}
		if !strings.Contains(stdout.String(), "config.yaml を削除しました (my-external-gw-data)") {
			t.Fatalf("削除完了メッセージがありません: %q", stdout.String())
		}
	})

	t.Run("管理ボリューム不在（初回起動前）: 削除をスキップして再起動する", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				if spec.Args[0] == "compose" {
					return managedConfigJSON, nil
				}
				return []byte("Error response from daemon: get test-project_mcp-gateway-data: no such volume\n"), errors.New("exit status 1")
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

	t.Run("外部ボリューム (external: true) 不在時はコンテナを停止せずエラー終了する", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				if spec.Args[0] == "compose" {
					return externalConfigJSON, nil
				}
				return []byte("Error response from daemon: get my-external-gw-data: no such volume\n"), errors.New("exit status 1")
			},
		}
		mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron(), Runner: runner}
		err := mgr.RotateSecret(context.Background(), RotateSecretOptions{})
		if err == nil || !strings.Contains(err.Error(), "外部ボリューム my-external-gw-data が見つかりません") {
			t.Fatalf("err = %v, want external volume missing error", err)
		}
		for _, call := range runner.calls {
			joined := strings.Join(call.args, " ")
			if strings.Contains(joined, "down") || strings.Contains(joined, "run ") || strings.Contains(joined, " up") {
				t.Fatalf("外部ボリューム不在時に破壊的操作が呼ばれました: %s", joined)
			}
		}
	})

	t.Run("volume inspect が daemon エラーの場合は初回起動前と誤認せず停止前にエラー終了する", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				if spec.Args[0] == "compose" {
					return managedConfigJSON, nil
				}
				return []byte("Cannot connect to the Docker daemon\n"), errors.New("exit status 1")
			},
		}
		mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron(), Runner: runner}
		err := mgr.RotateSecret(context.Background(), RotateSecretOptions{})
		if err == nil || !strings.Contains(err.Error(), "ボリュームの確認に失敗しました") {
			t.Fatalf("err = %v, want volume inspect failure", err)
		}
		for _, call := range runner.calls {
			joined := strings.Join(call.args, " ")
			if strings.Contains(joined, "down") || strings.Contains(joined, "run ") || strings.Contains(joined, " up") {
				t.Fatalf("daemon エラー時に破壊的操作が呼ばれました: %s", joined)
			}
		}
	})

	t.Run("--main でローカル開発版イメージ不足時は停止・削除前にエラー終了する", func(t *testing.T) {
		cases := []struct {
			name    string
			missing string
			output  string
			wantErr string
		}{
			{
				name:    "gateway イメージ不足 (No such image)",
				missing: DefaultMainGatewayImage,
				output:  "[]\nError response from daemon: No such image: " + DefaultMainGatewayImage + "\n",
				wantErr: "mcp-docker pull --main",
			},
			{
				name:    "thread-owl イメージ不足 (No such object)",
				missing: DefaultMainThreadOwlImage,
				output:  "[]\nError: No such object: " + DefaultMainThreadOwlImage + "\n",
				wantErr: "mcp-docker pull --main",
			},
			{
				name:    "image inspect の daemon 接続エラー",
				missing: DefaultMainReviewRavenImage,
				output:  "Cannot connect to the Docker daemon\n",
				wantErr: "開発版ローカルイメージの確認に失敗しました",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				runner := &fakeRunner{
					onOutput: func(spec CommandSpec) ([]byte, error) {
						if len(spec.Args) == 3 && spec.Args[0] == "image" && spec.Args[1] == "inspect" {
							if spec.Args[2] == tc.missing {
								return []byte(tc.output), errors.New("exit status 1")
							}
							return []byte("[]\n"), nil
						}
						t.Fatalf("イメージ確認失敗後に想定外のコマンドが呼ばれました: %v", spec.Args)
						return nil, nil
					},
				}
				mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron(), Runner: runner}
				err := mgr.RotateSecret(context.Background(), RotateSecretOptions{Main: true})
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want substring %q", err, tc.wantErr)
				}
				for _, call := range runner.calls {
					joined := strings.Join(call.args, " ")
					if strings.Contains(joined, "down") || strings.Contains(joined, "run ") || strings.Contains(joined, " up") {
						t.Fatalf("イメージ確認失敗時に破壊的操作が呼ばれました: %s", joined)
					}
				}
			})
		}
	})

	t.Run("config.yaml 削除検証に失敗した場合は再起動せずエラーを伝播する", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				if spec.Args[0] == "compose" {
					return managedConfigJSON, nil
				}
				return []byte(`[{"Name":"test-project_mcp-gateway-data"}]`), nil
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
		if err == nil || !strings.Contains(err.Error(), "削除を確認できませんでした (test-project_mcp-gateway-data)") {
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

	t.Run("compose ボリューム設定取得失敗時は停止せず秘密値も漏洩しない", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				return []byte("REVIEW_RAVEN_PROXY_SECRET=" + fixtureProxySecret + "\n"), errors.New("compose failed")
			},
		}
		var stdout, stderr bytes.Buffer
		mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron(), Runner: runner, Stdout: &stdout, Stderr: &stderr}
		err := mgr.RotateSecret(context.Background(), RotateSecretOptions{})
		if err == nil || !strings.Contains(err.Error(), "compose ボリューム設定の取得に失敗") {
			t.Fatalf("err = %v, want compose volume config error", err)
		}
		combined := stdout.String() + stderr.String() + err.Error()
		if strings.Contains(combined, fixtureProxySecret) || strings.Contains(combined, fixturePrivateKey) {
			t.Fatalf("出力に秘密値が含まれました: %s", combined)
		}
		for _, call := range runner.calls {
			if strings.Contains(strings.Join(call.args, " "), "down") {
				t.Fatalf("ボリューム設定取得失敗時に down が呼ばれました: %v", call.args)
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

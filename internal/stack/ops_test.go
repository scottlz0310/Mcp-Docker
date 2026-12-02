package stack

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const testManagedConfigJSON = `{
	"services": {
		"review-raven": {"image": "ghcr.io/scottlz0310/review-raven:main"},
		"thread-owl": {"image": "ghcr.io/scottlz0310/thread-owl:main"},
		"mcp-gateway": {"image": "ghcr.io/scottlz0310/mcp-gateway:main"}
	},
	"volumes": {
		"mcp-gateway-data": {"name": "test-project_mcp-gateway-data", "driver": "local"}
	}
}`

const testExternalConfigJSON = `{
	"services": {
		"review-raven": {"image": "custom/review-raven:pinned"},
		"thread-owl": {"image": "ghcr.io/scottlz0310/thread-owl:main"},
		"mcp-gateway": {"image": "ghcr.io/scottlz0310/mcp-gateway:main"}
	},
	"volumes": {
		"mcp-gateway-data": {"name": "my-external-gw-data", "external": true}
	}
}`

func TestParseComposeConfigSummary(t *testing.T) {
	t.Run("管理ボリュームと実効イメージを解析できる", func(t *testing.T) {
		cfg, err := parseComposeConfigSummary([]byte(testManagedConfigJSON))
		if err != nil {
			t.Fatalf("parseComposeConfigSummary: %v", err)
		}
		vol, err := extractGatewayDataVolume(cfg)
		if err != nil {
			t.Fatalf("extractGatewayDataVolume: %v", err)
		}
		if vol != (composeVolumeSpec{Name: "test-project_mcp-gateway-data", External: false}) {
			t.Fatalf("vol = %+v", vol)
		}
		imgs, err := resolveCoreServiceImages(cfg)
		if err != nil {
			t.Fatalf("resolveCoreServiceImages: %v", err)
		}
		wantImgs := []string{DefaultMainReviewRavenImage, DefaultMainThreadOwlImage, DefaultMainGatewayImage}
		if !reflect.DeepEqual(imgs, wantImgs) {
			t.Fatalf("imgs = %v, want %v", imgs, wantImgs)
		}
	})

	t.Run("外部ボリュームとカスタム固定イメージを解析できる", func(t *testing.T) {
		cfg, err := parseComposeConfigSummary([]byte(testExternalConfigJSON))
		if err != nil {
			t.Fatalf("parseComposeConfigSummary: %v", err)
		}
		vol, err := extractGatewayDataVolume(cfg)
		if err != nil {
			t.Fatalf("extractGatewayDataVolume: %v", err)
		}
		if vol != (composeVolumeSpec{Name: "my-external-gw-data", External: true}) {
			t.Fatalf("vol = %+v", vol)
		}
		imgs, err := resolveCoreServiceImages(cfg)
		if err != nil {
			t.Fatalf("resolveCoreServiceImages: %v", err)
		}
		wantImgs := []string{"custom/review-raven:pinned", DefaultMainThreadOwlImage, DefaultMainGatewayImage}
		if !reflect.DeepEqual(imgs, wantImgs) {
			t.Fatalf("imgs = %v, want %v", imgs, wantImgs)
		}
	})

	t.Run("エラーケースと秘密値非漏洩", func(t *testing.T) {
		t.Run("不正 JSON は秘密値を漏洩しない", func(t *testing.T) {
			_, err := parseComposeConfigSummary([]byte("warn " + fixtureProxySecret))
			if err == nil || !strings.Contains(err.Error(), "compose 設定 JSON の解析に失敗しました") {
				t.Fatalf("unexpected err: %v", err)
			}
			if strings.Contains(err.Error(), fixtureProxySecret) {
				t.Fatalf("エラーに秘密値が含まれました: %v", err)
			}
		})

		t.Run("ボリューム定義欠落", func(t *testing.T) {
			cfg, err := parseComposeConfigSummary([]byte(`{"volumes":{"other":{"name":"x"}}}`))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := extractGatewayDataVolume(cfg); err == nil || !strings.Contains(err.Error(), "mcp-gateway-data ボリュームが見つかりません") {
				t.Fatalf("unexpected err: %v", err)
			}
		})

		t.Run("サービス欠落・image 空", func(t *testing.T) {
			cases := []struct {
				name    string
				json    string
				wantErr string
			}{
				{
					name:    "review-raven 欠落",
					json:    `{"services":{"thread-owl":{"image":"a"},"mcp-gateway":{"image":"b"}}}`,
					wantErr: "review-raven サービスが見つかりません",
				},
				{
					name:    "thread-owl の image が空",
					json:    `{"services":{"review-raven":{"image":"a"},"thread-owl":{"image":"  "},"mcp-gateway":{"image":"b"}}}`,
					wantErr: "thread-owl サービスに image が設定されていません",
				},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					cfg, err := parseComposeConfigSummary([]byte(tc.json))
					if err != nil {
						t.Fatal(err)
					}
					if _, err := resolveCoreServiceImages(cfg); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
						t.Fatalf("err = %v, want substring %q", err, tc.wantErr)
					}
				})
			}
		})
	})
}

func TestRotateSecret(t *testing.T) {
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
						case "compose config --format json":
							if spec.Stderr != nil {
								t.Fatalf("compose config --format json では stderr を破棄（nil）する想定です")
							}
							if mainBuild {
								if got := envValue(spec.Env, "GITHUB_MCP_GATEWAY_IMAGE"); got != DefaultMainGatewayImage {
									t.Fatalf("GITHUB_MCP_GATEWAY_IMAGE = %q, want %q", got, DefaultMainGatewayImage)
								}
							}
							return []byte(testManagedConfigJSON), nil
						case "image inspect " + DefaultMainReviewRavenImage,
							"image inspect " + DefaultMainThreadOwlImage,
							"image inspect " + DefaultMainGatewayImage:
							return []byte("[]\n"), nil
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
					{"compose", "config", "--format", "json"},
				}
				if mainBuild {
					wantSequence = append(wantSequence,
						[]string{"image", "inspect", DefaultMainReviewRavenImage},
						[]string{"image", "inspect", DefaultMainThreadOwlImage},
						[]string{"image", "inspect", DefaultMainGatewayImage},
					)
				}
				wantSequence = append(wantSequence,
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
				if !strings.Contains(stdout.String(), "config.yaml を削除しました (test-project_mcp-gateway-data)") {
					t.Fatalf("削除完了メッセージがありません: %q", stdout.String())
				}
			})
		}
	})

	t.Run("外部ボリューム＋カスタム固定イメージ (--main): Compose 解決済み実効イメージと実ボリューム名を使う", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				switch strings.Join(spec.Args, " ") {
				case "compose config --format json":
					return []byte(testExternalConfigJSON), nil
				case "image inspect custom/review-raven:pinned",
					"image inspect " + DefaultMainThreadOwlImage,
					"image inspect " + DefaultMainGatewayImage:
					return []byte("[]\n"), nil
				case "volume inspect my-external-gw-data":
					return []byte(`[{"Name":"my-external-gw-data"}]`), nil
				default:
					t.Fatalf("unexpected Output args: %v", spec.Args)
					return nil, nil
				}
			},
		}
		var stdout bytes.Buffer
		mgr := &Manager{WorkDir: t.TempDir(), ComposeFile: "custom.yml", Environ: validBaseEnviron(), Runner: runner, Stdout: &stdout}
		if err := mgr.RotateSecret(context.Background(), RotateSecretOptions{Main: true}); err != nil {
			t.Fatalf("RotateSecret (custom compose): %v", err)
		}
		wantRun := []string{"run", "--rm", "-v", "my-external-gw-data:/data", "alpine", "sh", "-c", "rm -f /data/config.yaml && test ! -e /data/config.yaml"}
		if len(runner.calls) != 9 || !reflect.DeepEqual(runner.calls[7].args, wantRun) {
			t.Fatalf("calls = %+v, want call[7] = %v", runner.calls, wantRun)
		}
		if !strings.Contains(stdout.String(), "config.yaml を削除しました (my-external-gw-data)") {
			t.Fatalf("削除完了メッセージがありません: %q", stdout.String())
		}
	})

	t.Run("管理ボリューム不在（初回起動前）: 削除をスキップして再起動する", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				if spec.Args[0] == "compose" {
					return []byte(testManagedConfigJSON), nil
				}
				if spec.Stderr != nil {
					_, _ = spec.Stderr.Write([]byte("Error response from daemon: get test-project_mcp-gateway-data: no such volume\n"))
				}
				return []byte("[]\n"), errors.New("exit status 1")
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
					return []byte(testExternalConfigJSON), nil
				}
				if spec.Stderr != nil {
					_, _ = spec.Stderr.Write([]byte("Error response from daemon: get my-external-gw-data: no such volume\n"))
				}
				return []byte("[]\n"), errors.New("exit status 1")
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
					return []byte(testManagedConfigJSON), nil
				}
				if spec.Stderr != nil {
					_, _ = spec.Stderr.Write([]byte("Cannot connect to the Docker daemon\n"))
				}
				return nil, errors.New("exit status 1")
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

	t.Run("--main で実効イメージ不足時は停止・削除前にエラー終了する", func(t *testing.T) {
		cases := []struct {
			name       string
			configJSON string
			missing    string
			stderrOut  string
			wantErr    string
		}{
			{
				name:       "カスタム固定イメージ不足 (No such image)",
				configJSON: testExternalConfigJSON,
				missing:    "custom/review-raven:pinned",
				stderrOut:  "Error response from daemon: No such image: custom/review-raven:pinned\n",
				wantErr:    "mcp-docker pull --main",
			},
			{
				name:       "thread-owl イメージ不足 (No such object)",
				configJSON: testManagedConfigJSON,
				missing:    DefaultMainThreadOwlImage,
				stderrOut:  "Error: No such object: " + DefaultMainThreadOwlImage + "\n",
				wantErr:    "mcp-docker pull --main",
			},
			{
				name:       "image inspect の daemon 接続エラー",
				configJSON: testManagedConfigJSON,
				missing:    DefaultMainGatewayImage,
				stderrOut:  "Cannot connect to the Docker daemon\n",
				wantErr:    "開発版ローカルイメージの確認に失敗しました",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				runner := &fakeRunner{
					onOutput: func(spec CommandSpec) ([]byte, error) {
						if strings.Join(spec.Args, " ") == "compose config --format json" {
							return []byte(tc.configJSON), nil
						}
						if len(spec.Args) == 3 && spec.Args[0] == "image" && spec.Args[1] == "inspect" {
							if spec.Args[2] == tc.missing {
								if spec.Stderr != nil {
									_, _ = spec.Stderr.Write([]byte(tc.stderrOut))
								}
								return []byte("[]\n"), errors.New("exit status 1")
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
					return []byte(testManagedConfigJSON), nil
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

	t.Run("compose 解決済み設定取得失敗時は停止せず秘密値も漏洩しない", func(t *testing.T) {
		runner := &fakeRunner{
			onOutput: func(spec CommandSpec) ([]byte, error) {
				return []byte("REVIEW_RAVEN_PROXY_SECRET=" + fixtureProxySecret + "\n"), errors.New("compose failed")
			},
		}
		var stdout, stderr bytes.Buffer
		mgr := &Manager{WorkDir: t.TempDir(), Environ: validBaseEnviron(), Runner: runner, Stdout: &stdout, Stderr: &stderr}
		err := mgr.RotateSecret(context.Background(), RotateSecretOptions{})
		if err == nil || !strings.Contains(err.Error(), "compose 解決済み設定の取得に失敗") {
			t.Fatalf("err = %v, want compose config error", err)
		}
		combined := stdout.String() + stderr.String() + err.Error()
		if strings.Contains(combined, fixtureProxySecret) || strings.Contains(combined, fixturePrivateKey) {
			t.Fatalf("出力に秘密値が含まれました: %s", combined)
		}
		for _, call := range runner.calls {
			if strings.Contains(strings.Join(call.args, " "), "down") {
				t.Fatalf("設定取得失敗時に down が呼ばれました: %v", call.args)
			}
		}
	})
}

func TestExecRunnerHelperProcess(t *testing.T) {
	mode := os.Getenv("MCP_DOCKER_TEST_HELPER_MODE")
	if mode == "" {
		return
	}
	switch mode {
	case "warn-and-json":
		fmt.Fprintln(os.Stderr, `time="2026-12-02T00:00:00Z" level=warning msg="the attribute version is obsolete"`)
		fmt.Fprint(os.Stdout, testExternalConfigJSON)
		os.Exit(0)
	case "missing-image":
		fmt.Fprintln(os.Stdout, "[]")
		fmt.Fprintln(os.Stderr, "Error response from daemon: No such image: custom/review-raven:pinned")
		os.Exit(1)
	default:
		os.Exit(2)
	}
}

func TestExecRunnerOutputSeparatesStderr(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	t.Run("stderr に警告が出ても stdout の JSON のみを返す", func(t *testing.T) {
		out, err := (ExecRunner{}).Output(context.Background(), CommandSpec{
			Name: exe,
			Args: []string{"-test.run=^TestExecRunnerHelperProcess$"},
			Env:  append(os.Environ(), "MCP_DOCKER_TEST_HELPER_MODE=warn-and-json"),
		})
		if err != nil {
			t.Fatalf("Output failed: %v", err)
		}
		cfg, err := parseComposeConfigSummary(out)
		if err != nil {
			t.Fatalf("parseComposeConfigSummary failed (stderr 混入の疑い): %v (out=%q)", err, string(out))
		}
		vol, err := extractGatewayDataVolume(cfg)
		if err != nil || vol.Name != "my-external-gw-data" || !vol.External {
			t.Fatalf("vol = %+v, err = %v", vol, err)
		}
	})

	t.Run("Stderr バッファ指定時は失敗時の stderr を分離取得できる", func(t *testing.T) {
		var stderr bytes.Buffer
		out, err := (ExecRunner{}).Output(context.Background(), CommandSpec{
			Name:   exe,
			Args:   []string{"-test.run=^TestExecRunnerHelperProcess$"},
			Env:    append(os.Environ(), "MCP_DOCKER_TEST_HELPER_MODE=missing-image"),
			Stderr: &stderr,
		})
		if err == nil {
			t.Fatal("expected non-zero exit error")
		}
		if strings.Contains(string(out), "No such image") {
			t.Fatalf("stderr が stdout に混入しました: %q", string(out))
		}
		if !missingImagePattern.Match(stderr.Bytes()) {
			t.Fatalf("stderr に不足パターンがありません: %q", stderr.String())
		}
	})
}

func TestLoadComposeConfigSummaryIgnoresComposeStderrWarnings(t *testing.T) {
	dockerPath, err := exec.LookPath("docker")
	if err != nil {
		t.Skip("docker が見つかりません")
	}
	if err := exec.Command(dockerPath, "compose", "version").Run(); err != nil {
		t.Skip("docker compose v2 が利用できません")
	}

	dir := t.TempDir()
	composeBody := strings.Join([]string{
		`version: "3.9"`,
		`services:`,
		`  review-raven:`,
		`    image: custom/review-raven:pinned`,
		`  thread-owl:`,
		`    image: ${THREAD_OWL_IMAGE:-ghcr.io/scottlz0310/thread-owl:latest}`,
		`  mcp-gateway:`,
		`    image: ${GITHUB_MCP_GATEWAY_IMAGE:-ghcr.io/scottlz0310/mcp-gateway:latest}`,
		`    volumes:`,
		`      - mcp-gateway-data:/data`,
		`volumes:`,
		`  mcp-gateway-data:`,
		`    external: true`,
		`    name: my-external-gw-data`,
	}, "\n") + "\n"
	composePath := filepath.Join(dir, "legacy-compose.yml")
	if err := os.WriteFile(composePath, []byte(composeBody), 0o600); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{
		WorkDir:     dir,
		ComposeFile: "legacy-compose.yml",
		DockerBin:   dockerPath,
		Environ:     append(minimalDockerEnviron(), validBaseEnviron()...),
	}
	env, err := mgr.resolveEnv()
	if err != nil {
		t.Fatalf("resolveEnv: %v", err)
	}
	cfg, err := mgr.loadComposeConfigSummary(context.Background(), env, true)
	if err != nil {
		t.Fatalf("loadComposeConfigSummary failed despite valid compose with version warning: %v", err)
	}
	imgs, err := resolveCoreServiceImages(cfg)
	if err != nil {
		t.Fatalf("resolveCoreServiceImages: %v", err)
	}
	wantImgs := []string{"custom/review-raven:pinned", DefaultMainThreadOwlImage, DefaultMainGatewayImage}
	if !reflect.DeepEqual(imgs, wantImgs) {
		t.Fatalf("imgs = %v, want %v", imgs, wantImgs)
	}
	vol, err := extractGatewayDataVolume(cfg)
	if err != nil {
		t.Fatalf("extractGatewayDataVolume: %v", err)
	}
	if vol != (composeVolumeSpec{Name: "my-external-gw-data", External: true}) {
		t.Fatalf("vol = %+v", vol)
	}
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

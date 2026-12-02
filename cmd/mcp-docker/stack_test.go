package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/scottlz0310/mcp-docker/v3/internal/conformance"
	"github.com/scottlz0310/mcp-docker/v3/internal/stack"
)

type cliFakeRunner struct {
	calls    [][]string
	onOutput func(spec stack.CommandSpec) ([]byte, error)
}

func (f *cliFakeRunner) Run(_ context.Context, spec stack.CommandSpec) error {
	f.calls = append(f.calls, append([]string(nil), spec.Args...))
	return nil
}

func (f *cliFakeRunner) Output(_ context.Context, spec stack.CommandSpec) ([]byte, error) {
	f.calls = append(f.calls, append([]string(nil), spec.Args...))
	if f.onOutput != nil {
		return f.onOutput(spec)
	}
	return nil, nil
}

func cliValidEnviron() []string {
	return []string{
		"OAUTH_CLIENT_ID=client",
		"OAUTH_CLIENT_SECRET=secret",
		"REVIEW_RAVEN_GITHUB_APP_ID=1234",
		"REVIEW_RAVEN_GITHUB_APP_INSTALLATION_ID=5678",
		"REVIEW_RAVEN_GITHUB_APP_OWNER=scottlz0310",
		"REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64=dummy-key",
		"REVIEW_RAVEN_PROXY_SECRET=" + strings.Repeat("a", 32),
	}
}

func TestStackSubcommandsCLI(t *testing.T) {
	origFactory := newStackManager
	t.Cleanup(func() { newStackManager = origFactory })

	cases := []struct {
		name      string
		args      []string
		wantCalls [][]string
	}{
		{
			name:      "check-config",
			args:      []string{"check-config"},
			wantCalls: [][]string{{"compose", "config", "--quiet"}},
		},
		{
			name: "start --main",
			args: []string{"start", "--main"},
			wantCalls: [][]string{
				{"compose", "config", "--quiet"},
				{"compose", "up", "-d", "--pull", "never", "--remove-orphans", "review-raven", "thread-owl", "mcp-gateway"},
			},
		},
		{
			name:      "stop",
			args:      []string{"stop"},
			wantCalls: [][]string{{"compose", "--profile", "*", "down", "--remove-orphans"}},
		},
		{
			name: "restart --main",
			args: []string{"restart", "--main"},
			wantCalls: [][]string{
				{"compose", "config", "--quiet"},
				{"compose", "config", "--format", "json"},
				{"image", "inspect", stack.DefaultMainReviewRavenImage},
				{"image", "inspect", stack.DefaultMainThreadOwlImage},
				{"image", "inspect", stack.DefaultMainGatewayImage},
				{"compose", "--profile", "*", "down", "--remove-orphans"},
				{"compose", "up", "-d", "--pull", "never", "--remove-orphans", "review-raven", "thread-owl", "mcp-gateway"},
			},
		},
		{
			name: "pull --main",
			args: []string{"pull", "--main"},
			wantCalls: [][]string{
				{"compose", "config", "--quiet"},
				{"compose", "pull", "mcp-gateway", "review-raven", "thread-owl"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner := &cliFakeRunner{
				onOutput: func(spec stack.CommandSpec) ([]byte, error) {
					if spec.Args[0] == "compose" {
						return []byte(`{"services":{"review-raven":{"image":"ghcr.io/scottlz0310/review-raven:main"},"thread-owl":{"image":"ghcr.io/scottlz0310/thread-owl:main"},"mcp-gateway":{"image":"ghcr.io/scottlz0310/mcp-gateway:main"}},"volumes":{"mcp-gateway-data":{"name":"cli-proj_mcp-gateway-data","driver":"local"}}}`), nil
					}
					return []byte("[]\n"), nil
				},
			}
			dir := t.TempDir()
			newStackManager = func(opts stackCommonFlags, stdout, stderr io.Writer, stdin io.Reader) *stack.Manager {
				return &stack.Manager{
					WorkDir:     dir,
					ComposeFile: opts.composeFile,
					EnvFile:     opts.envFile,
					Environ:     cliValidEnviron(),
					Runner:      runner,
					Stdout:      stdout,
					Stderr:      stderr,
					Stdin:       stdin,
				}
			}

			var stdout, stderr bytes.Buffer
			err := run(context.Background(), tc.args, &stdout, &stderr, strings.NewReader(""))
			if err != nil {
				t.Fatalf("run(%v) failed: %v (stderr=%s)", tc.args, err, stderr.String())
			}
			if !reflect.DeepEqual(runner.calls, tc.wantCalls) {
				t.Fatalf("calls = %v, want %v", runner.calls, tc.wantCalls)
			}
		})
	}
}

func TestStackSubcommandsInvalidArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "start に余分な位置引数", args: []string{"start", "extra"}},
		{name: "stop に余分な位置引数", args: []string{"stop", "extra"}},
		{name: "restart に余分な位置引数", args: []string{"restart", "extra"}},
		{name: "pull に余分な位置引数", args: []string{"pull", "extra"}},
		{name: "check-config に余分な位置引数", args: []string{"check-config", "extra"}},
		{name: "rotate-secret に余分な位置引数", args: []string{"rotate-secret", "extra"}},
		{name: "setup-tls に余分な位置引数", args: []string{"setup-tls", "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if err := run(context.Background(), tc.args, &stdout, &stderr, strings.NewReader("")); err == nil {
				t.Fatalf("expected error for args %v", tc.args)
			}
		})
	}
}

func TestRotateSecretAndSetupTLSCLI(t *testing.T) {
	origFactory := newStackManager
	t.Cleanup(func() { newStackManager = origFactory })

	t.Run("rotate-secret --main", func(t *testing.T) {
		runner := &cliFakeRunner{
			onOutput: func(spec stack.CommandSpec) ([]byte, error) {
				switch spec.Args[0] {
				case "image":
					return []byte("[]\n"), nil
				case "compose":
					return []byte(`{"services":{"review-raven":{"image":"ghcr.io/scottlz0310/review-raven:main"},"thread-owl":{"image":"ghcr.io/scottlz0310/thread-owl:main"},"mcp-gateway":{"image":"ghcr.io/scottlz0310/mcp-gateway:main"}},"volumes":{"mcp-gateway-data":{"name":"cli-proj_mcp-gateway-data","driver":"local"}}}`), nil
				default:
					return []byte(`[{"Name":"cli-proj_mcp-gateway-data"}]`), nil
				}
			},
		}
		dir := t.TempDir()
		newStackManager = func(opts stackCommonFlags, stdout, stderr io.Writer, stdin io.Reader) *stack.Manager {
			return &stack.Manager{
				WorkDir:     dir,
				ComposeFile: opts.composeFile,
				EnvFile:     opts.envFile,
				Environ:     cliValidEnviron(),
				Runner:      runner,
				Stdout:      stdout,
				Stderr:      stderr,
				Stdin:       stdin,
			}
		}

		var stdout, stderr bytes.Buffer
		if err := run(context.Background(), []string{"rotate-secret", "--main"}, &stdout, &stderr, strings.NewReader("")); err != nil {
			t.Fatalf("rotate-secret --main failed: %v", err)
		}
		if len(runner.calls) != 9 {
			t.Fatalf("expected 9 calls, got %d: %v", len(runner.calls), runner.calls)
		}
		wantUp := []string{"compose", "up", "-d", "--pull", "never", "--remove-orphans", "review-raven", "thread-owl", "mcp-gateway"}
		if !reflect.DeepEqual(runner.calls[8], wantUp) {
			t.Fatalf("up args = %v, want %v", runner.calls[8], wantUp)
		}
	})

	t.Run("setup-tls", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "scripts", "setup-tls.ps1"), []byte("# stub\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runner := &cliFakeRunner{}
		newStackManager = func(opts stackCommonFlags, stdout, stderr io.Writer, stdin io.Reader) *stack.Manager {
			return &stack.Manager{
				WorkDir: dir,
				Runner:  runner,
				LookPath: func(string) (string, error) {
					return "pwsh", nil
				},
				Stdout: stdout,
				Stderr: stderr,
				Stdin:  stdin,
			}
		}

		var stdout, stderr bytes.Buffer
		if err := run(context.Background(), []string{"setup-tls"}, &stdout, &stderr, strings.NewReader("")); err != nil {
			t.Fatalf("setup-tls failed: %v", err)
		}
		want := [][]string{{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", filepath.FromSlash("scripts/setup-tls.ps1")}}
		if !reflect.DeepEqual(runner.calls, want) {
			t.Fatalf("calls = %v, want %v", runner.calls, want)
		}
	})
}

func TestConformanceAllCLI(t *testing.T) {
	origVerify := verifyConformance
	origEnv := conformanceEnviron
	t.Cleanup(func() {
		verifyConformance = origVerify
		conformanceEnviron = origEnv
	})

	t.Run("--all で env-file の URL を使い既定 2 route を順次検証する", func(t *testing.T) {
		dir := t.TempDir()
		envFile := filepath.Join(dir, "custom.env")
		if err := os.WriteFile(envFile, []byte("MCP_GATEWAY_PUBLIC_URL=https://localhost:8443/\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		conformanceEnviron = func() []string {
			return []string{"MCP_E2E_BEARER_TOKEN=test-bearer"}
		}

		var captured []conformance.Options
		var deadlines []time.Duration
		verifyConformance = func(ctx context.Context, opts conformance.Options) error {
			captured = append(captured, opts)
			if dl, ok := ctx.Deadline(); ok {
				deadlines = append(deadlines, time.Until(dl))
			}
			return nil
		}

		var stdout, stderr bytes.Buffer
		err := run(context.Background(), []string{"conformance", "--all", "--env-file", envFile}, &stdout, &stderr, strings.NewReader(""))
		if err != nil {
			t.Fatalf("conformance --all failed: %v", err)
		}
		if len(captured) != 2 {
			t.Fatalf("expected 2 targets, got %d", len(captured))
		}
		if captured[0].URL != "https://localhost:8443/mcp/thread-owl" ||
			captured[0].ResourceURI != "queue://review/queue" ||
			!captured[0].RequireNoBuffering ||
			captured[0].Token != "test-bearer" {
			t.Fatalf("unexpected thread-owl opts: %+v", captured[0])
		}
		if captured[1].URL != "https://localhost:8443/mcp/review-raven" ||
			captured[1].ResourceURI != "" ||
			captured[1].RequireNoBuffering ||
			captured[1].Token != "test-bearer" {
			t.Fatalf("unexpected review-raven opts: %+v", captured[1])
		}
		for i, d := range deadlines {
			if d < 40*time.Second || d > 46*time.Second {
				t.Fatalf("target[%d] default timeout = %v, want ~45s", i, d)
			}
		}
	})

	t.Run("--all と単一 route フラグ併用はエラー", func(t *testing.T) {
		for _, args := range [][]string{
			{"conformance", "--all", "--url", "https://localhost:8080/mcp/thread-owl"},
			{"conformance", "--all", "--resource-uri", "queue://review/queue"},
			{"conformance", "--all", "--require-no-buffering"},
			{"conformance", "--all", "--timeout", "0s"},
		} {
			var stdout, stderr bytes.Buffer
			if err := run(context.Background(), args, &stdout, &stderr, strings.NewReader("")); err == nil {
				t.Fatalf("expected error for args %v", args)
			}
		}
	})
}

func TestRegisterDotEnvURLResolution(t *testing.T) {
	origEnv := registerEnviron
	t.Cleanup(func() { registerEnviron = origEnv })

	composeBody := `services:
  mcp-gateway:
    environment:
      ROUTE_REVIEW_RAVEN: /mcp/review-raven|http://review-raven:8083/mcp
`
	cases := []struct {
		name        string
		environ     []string
		dotEnv      string
		customEnv   bool
		wantURLPart string
	}{
		{
			name:        "compose と同階層の .env から MCP_GATEWAY_PUBLIC_URL を解決する",
			environ:     []string{},
			dotEnv:      "MCP_GATEWAY_PUBLIC_URL=https://localhost:8080\n",
			wantURLPart: "https://localhost:8080/mcp/review-raven",
		},
		{
			name:        "実環境変数が .env より優先される",
			environ:     []string{"MCP_GATEWAY_PUBLIC_URL=https://env.example.test:9443"},
			dotEnv:      "MCP_GATEWAY_PUBLIC_URL=https://localhost:8080\n",
			wantURLPart: "https://env.example.test:9443/mcp/review-raven",
		},
		{
			name:        "--env-file で明示したファイルから解決する",
			environ:     []string{},
			dotEnv:      "MCP_GATEWAY_PORT=18080\n",
			customEnv:   true,
			wantURLPart: "http://127.0.0.1:18080/mcp/review-raven",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			composePath := filepath.Join(dir, "docker-compose.yml")
			externalPath := filepath.Join(dir, "mcp-external.yml")
			if err := os.WriteFile(composePath, []byte(composeBody), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(externalPath, []byte("servers: []\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			args := []string{
				"register",
				"--dry-run",
				"--agent", "claude",
				"--server", "review-raven",
				"--compose", composePath,
				"--external", externalPath,
			}
			if tc.customEnv {
				customPath := filepath.Join(dir, "custom.env")
				if err := os.WriteFile(customPath, []byte(tc.dotEnv), 0o600); err != nil {
					t.Fatal(err)
				}
				args = append(args, "--env-file", customPath)
			} else if tc.dotEnv != "" {
				if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(tc.dotEnv), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			registerEnviron = func() []string { return tc.environ }

			var stdout, stderr bytes.Buffer
			if err := run(context.Background(), args, &stdout, &stderr, strings.NewReader("")); err != nil {
				t.Fatalf("register --dry-run failed: %v (stderr=%s)", err, stderr.String())
			}
			if !strings.Contains(stdout.String(), tc.wantURLPart) {
				t.Fatalf("stdout = %q, want URL %q", stdout.String(), tc.wantURLPart)
			}
		})
	}

	t.Run("明示 --env-file が存在しない・空白付きパスなら各サブコマンドでエラーを返す", func(t *testing.T) {
		dir := t.TempDir()
		composePath := filepath.Join(dir, "docker-compose.yml")
		externalPath := filepath.Join(dir, "mcp-external.yml")
		if err := os.WriteFile(composePath, []byte(composeBody), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(externalPath, []byte("servers: []\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "review.env"), []byte("MCP_GATEWAY_PORT=9090\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)

		origFactory := newStackManager
		t.Cleanup(func() { newStackManager = origFactory })
		stackMgrCalled := false
		newStackManager = func(opts stackCommonFlags, stdout, stderr io.Writer, stdin io.Reader) *stack.Manager {
			stackMgrCalled = true
			return origFactory(opts, stdout, stderr, stdin)
		}

		missingEnv := filepath.Join(dir, "missing.env")
		spacedEnv := " review.env"

		cases := []struct {
			name string
			args []string
		}{
			{
				name: "register --env-file 不在",
				args: []string{"register", "--dry-run", "--agent", "claude", "--compose", composePath, "--external", externalPath, "--env-file", missingEnv},
			},
			{
				name: "register --env-file 空白付き不在",
				args: []string{"register", "--dry-run", "--agent", "claude", "--compose", composePath, "--external", externalPath, "--env-file", spacedEnv},
			},
			{
				name: "register --env-file 空文字",
				args: []string{"register", "--dry-run", "--agent", "claude", "--compose", composePath, "--external", externalPath, "--env-file", ""},
			},
			{
				name: "conformance --all --env-file 不在",
				args: []string{"conformance", "--all", "--env-file", missingEnv},
			},
			{
				name: "conformance --all --env-file 空白付き不在",
				args: []string{"conformance", "--all", "--env-file", spacedEnv},
			},
			{
				name: "check-config --env-file 不在",
				args: []string{"check-config", "--env-file", missingEnv},
			},
			{
				name: "check-config --env-file 空白付き不在",
				args: []string{"check-config", "--env-file", spacedEnv},
			},
			{
				name: "start --env-file 空白付き不在",
				args: []string{"start", "--env-file", spacedEnv},
			},
			{
				name: "stop --env-file 不在",
				args: []string{"stop", "--env-file", missingEnv},
			},
			{
				name: "stop --env-file 空白付き不在",
				args: []string{"stop", "--env-file", spacedEnv},
			},
			{
				name: "restart --env-file 不在",
				args: []string{"restart", "--env-file", missingEnv},
			},
			{
				name: "pull --env-file 不在",
				args: []string{"pull", "--env-file", missingEnv},
			},
			{
				name: "rotate-secret --env-file 不在",
				args: []string{"rotate-secret", "--env-file", missingEnv},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				stackMgrCalled = false
				var stdout, stderr bytes.Buffer
				err := run(context.Background(), tc.args, &stdout, &stderr, strings.NewReader(""))
				if err == nil || !strings.Contains(err.Error(), "--env-file") {
					t.Fatalf("args=%v: err = %v, want --env-file error", tc.args, err)
				}
				if stackMgrCalled {
					t.Fatalf("args=%v: validation failure should return before creating stack manager", tc.args)
				}
			})
		}
	})
}

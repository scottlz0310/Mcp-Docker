package main

import (
	"bytes"
	"context"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/scottlz0310/mcp-docker/v2/internal/stack"
)

type cliFakeRunner struct {
	calls [][]string
}

func (f *cliFakeRunner) Run(_ context.Context, spec stack.CommandSpec) error {
	f.calls = append(f.calls, append([]string(nil), spec.Args...))
	return nil
}

func (f *cliFakeRunner) Output(_ context.Context, spec stack.CommandSpec) ([]byte, error) {
	f.calls = append(f.calls, append([]string(nil), spec.Args...))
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
			runner := &cliFakeRunner{}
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

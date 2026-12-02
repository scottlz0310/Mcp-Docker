package stack

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// CommandSpec は外部コマンド実行の仕様。
type CommandSpec struct {
	Name   string
	Args   []string
	Dir    string
	Env    []string
	Stdout io.Writer
	Stderr io.Writer
	Stdin  io.Reader
}

// Runner は外部コマンド実行を抽象化する（テストでの DI 用）。
type Runner interface {
	Run(ctx context.Context, spec CommandSpec) error
	Output(ctx context.Context, spec CommandSpec) ([]byte, error)
}

// ExecRunner は os/exec を用いる標準実装。
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, spec CommandSpec) error {
	cmd := exec.CommandContext(ctx, spec.Name, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	cmd.Stdout = spec.Stdout
	cmd.Stderr = spec.Stderr
	cmd.Stdin = spec.Stdin
	return cmd.Run()
}

func (ExecRunner) Output(ctx context.Context, spec CommandSpec) ([]byte, error) {
	cmd := exec.CommandContext(ctx, spec.Name, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if spec.Stderr != nil {
		cmd.Stderr = spec.Stderr
	} else {
		cmd.Stderr = io.Discard
	}
	err := cmd.Run()
	return stdout.Bytes(), err
}

// Manager は MCP Docker スタックのライフサイクル操作を管理する。
type Manager struct {
	WorkDir         string
	ComposeFile     string
	EnvFile         string
	EnvFileExplicit bool
	DockerBin       string
	Environ         []string
	Runner          Runner
	LookPath        func(string) (string, error)
	Stdout          io.Writer
	Stderr          io.Writer
	Stdin           io.Reader
}

// CheckOptions は check-config のオプション。
type CheckOptions struct {
	Main bool
}

// StartOptions は start / restart のオプション。
type StartOptions struct {
	Main bool
}

// PullOptions は pull のオプション。
type PullOptions struct {
	Main bool
}

var coreServices = []string{"review-raven", "thread-owl", "mcp-gateway"}

func (m *Manager) runner() Runner {
	if m.Runner != nil {
		return m.Runner
	}
	return ExecRunner{}
}

func (m *Manager) dockerBin() string {
	if strings.TrimSpace(m.DockerBin) != "" {
		return m.DockerBin
	}
	return "docker"
}

func (m *Manager) stdout() io.Writer {
	if m.Stdout != nil {
		return m.Stdout
	}
	return io.Discard
}

func (m *Manager) stderr() io.Writer {
	if m.Stderr != nil {
		return m.Stderr
	}
	return io.Discard
}

func (m *Manager) environ() []string {
	if m.Environ != nil {
		return m.Environ
	}
	return os.Environ()
}

func (m *Manager) resolveEnv() (*ResolvedEnv, error) {
	if m.EnvFileExplicit {
		return ResolveEnvExplicit(m.environ(), m.EnvFile, true, m.ComposeFile)
	}
	envFile := resolveEnvFilePath(m.WorkDir, m.EnvFile)
	return ResolveEnv(m.environ(), envFile, m.ComposeFile)
}

func (m *Manager) runDocker(ctx context.Context, env []string, args ...string) error {
	return m.runner().Run(ctx, CommandSpec{
		Name:   m.dockerBin(),
		Args:   args,
		Dir:    m.WorkDir,
		Env:    env,
		Stdout: m.stdout(),
		Stderr: m.stderr(),
		Stdin:  m.Stdin,
	})
}

// ValidateCredentials は GitHub App / OAuth / review-raven 資格情報の必須条件を検証する。
// 秘密値そのものはエラーメッセージに含めない。
func ValidateCredentials(env *ResolvedEnv) error {
	if env.Get("OAUTH_CLIENT_ID") == "" || env.Get("OAUTH_CLIENT_SECRET") == "" {
		return errors.New("OAUTH_CLIENT_ID / OAUTH_CLIENT_SECRET が未設定です（旧変数: GITHUB_MCP_CLIENT_ID / GITHUB_MCP_CLIENT_SECRET）。.env または環境変数に設定してください")
	}
	if env.Get("REVIEW_RAVEN_GITHUB_APP_ID") == "" ||
		env.Get("REVIEW_RAVEN_GITHUB_APP_INSTALLATION_ID") == "" ||
		env.Get("REVIEW_RAVEN_GITHUB_APP_OWNER") == "" {
		return errors.New("REVIEW_RAVEN_GITHUB_APP_ID / REVIEW_RAVEN_GITHUB_APP_INSTALLATION_ID / REVIEW_RAVEN_GITHUB_APP_OWNER を設定してください")
	}
	if env.Get("REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64") == "" {
		return errors.New("REVIEW_RAVEN_GITHUB_APP_PRIVATE_KEY_B64 を保管庫から dsx-env などで環境変数へ注入してください（.env からは読み込みません）")
	}
	proxySecret := env.Get("REVIEW_RAVEN_PROXY_SECRET")
	if proxySecret == "" {
		return errors.New("REVIEW_RAVEN_PROXY_SECRET を保管庫から dsx-env などで環境変数へ注入してください（.env からは読み込みません）")
	}
	if len(proxySecret) < MinReviewRavenProxySecretLen {
		return fmt.Errorf("REVIEW_RAVEN_PROXY_SECRET は %d 文字以上で設定してください", MinReviewRavenProxySecretLen)
	}
	return nil
}

// CheckConfig は資格情報と Compose 定義を秘密値を表示せずに検証する。
func (m *Manager) CheckConfig(ctx context.Context, opts CheckOptions) error {
	env, err := m.resolveEnv()
	if err != nil {
		return err
	}
	return m.checkConfigWithEnv(ctx, env, opts.Main)
}

func (m *Manager) checkConfigWithEnv(ctx context.Context, env *ResolvedEnv, mainBuild bool) error {
	if err := ValidateCredentials(env); err != nil {
		return err
	}
	var overrides map[string]string
	if mainBuild {
		overrides = map[string]string{
			"THREAD_OWL_IMAGE": env.MainImages().ThreadOwl,
		}
	}
	if err := m.runDocker(ctx, env.ProcessEnv(overrides), "compose", "config", "--quiet"); err != nil {
		return fmt.Errorf("docker compose config の検証に失敗しました: %w", err)
	}
	return nil
}

func mainImageOverrides(env *ResolvedEnv) map[string]string {
	imgs := env.MainImages()
	return map[string]string{
		"GITHUB_MCP_GATEWAY_IMAGE": imgs.Gateway,
		"REVIEW_RAVEN_IMAGE":       imgs.ReviewRaven,
		"THREAD_OWL_IMAGE":         imgs.ThreadOwl,
	}
}

// Start は設定検証後に全対象サービスを起動する。
func (m *Manager) Start(ctx context.Context, opts StartOptions) error {
	env, err := m.resolveEnv()
	if err != nil {
		return err
	}
	if err := m.checkConfigWithEnv(ctx, env, opts.Main); err != nil {
		return err
	}
	return m.startAfterCheck(ctx, env, opts)
}

func (m *Manager) startAfterCheck(ctx context.Context, env *ResolvedEnv, opts StartOptions) error {
	if !opts.Main {
		args := append([]string{"compose", "up", "-d", "--remove-orphans"}, coreServices...)
		if err := m.runDocker(ctx, env.ProcessEnv(nil), args...); err != nil {
			return fmt.Errorf("サービスの起動に失敗しました: %w", err)
		}
		fmt.Fprintf(m.stdout(), "mcp-gateway を起動しました: %s\n", env.GatewayEndpointURL())
		return nil
	}

	args := append([]string{"compose", "up", "-d", "--pull", "never", "--remove-orphans"}, coreServices...)
	if err := m.runDocker(ctx, env.ProcessEnv(mainImageOverrides(env)), args...); err != nil {
		return fmt.Errorf("開発版サービスの起動に失敗しました: %w", err)
	}
	fmt.Fprintf(m.stdout(), "mcp-gateway を起動しました（main ビルド）: %s\n", env.GatewayEndpointURL())
	return nil
}

// Stop は旧構成の残存コンテナや非アクティブ profile を含む全サービスを停止・削除する。
func (m *Manager) Stop(ctx context.Context) error {
	env, err := m.resolveEnv()
	if err != nil {
		return err
	}
	return m.stopWithEnv(ctx, env)
}

func (m *Manager) stopWithEnv(ctx context.Context, env *ResolvedEnv) error {
	if err := m.runDocker(ctx, env.ProcessEnv(nil), "compose", "--profile", "*", "down", "--remove-orphans"); err != nil {
		return fmt.Errorf("サービスの停止に失敗しました: %w", err)
	}
	return nil
}

// Restart は設定検証（および --main 時のローカルイメージ存在確認）の成功後に全サービスを停止・再起動する。
// 不正な設定やローカルイメージ不足で稼働中コンテナを停止しないよう、必ず検証を先行させる。
func (m *Manager) Restart(ctx context.Context, opts StartOptions) error {
	env, err := m.resolveEnv()
	if err != nil {
		return err
	}
	if err := m.checkConfigWithEnv(ctx, env, opts.Main); err != nil {
		return err
	}
	if opts.Main {
		cfg, err := m.loadComposeConfigSummary(ctx, env, true)
		if err != nil {
			return err
		}
		if err := m.verifyEffectiveMainImagesPresent(ctx, env, cfg); err != nil {
			return err
		}
	}
	if err := m.stopWithEnv(ctx, env); err != nil {
		return err
	}
	return m.startAfterCheck(ctx, env, opts)
}

// Pull は設定検証後に全対象サービスの Docker イメージを取得する。
func (m *Manager) Pull(ctx context.Context, opts PullOptions) error {
	env, err := m.resolveEnv()
	if err != nil {
		return err
	}
	if err := m.checkConfigWithEnv(ctx, env, opts.Main); err != nil {
		return err
	}

	if !opts.Main {
		if err := m.runDocker(ctx, env.ProcessEnv(nil), "compose", "pull"); err != nil {
			return fmt.Errorf("イメージの取得に失敗しました: %w", err)
		}
		return nil
	}

	if err := m.runDocker(ctx, env.ProcessEnv(mainImageOverrides(env)), "compose", "pull", "mcp-gateway", "review-raven", "thread-owl"); err != nil {
		return fmt.Errorf("開発版イメージの取得に失敗しました: %w", err)
	}
	fmt.Fprintln(m.stdout(), "✓ 開発版イメージを取得しました。起動: mcp-docker start --main")
	return nil
}

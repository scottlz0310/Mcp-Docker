package stack

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

var (
	missingManifestPattern = regexp.MustCompile(`(?i)no such manifest|manifest[[:space:]]+unknown|manifest.*not found|not found.*manifest|resolve reference.*not found|status code[^0-9]*404`)
	missingImagePattern    = regexp.MustCompile(`(?i)no such image|image.*not found|not found.*image`)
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
	return cmd.CombinedOutput()
}

// Manager は MCP Docker スタックのライフサイクル操作を管理する。
type Manager struct {
	WorkDir     string
	ComposeFile string
	EnvFile     string
	DockerBin   string
	Environ     []string
	Runner      Runner
	Stdout      io.Writer
	Stderr      io.Writer
	Stdin       io.Reader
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

func (m *Manager) dockerOutput(ctx context.Context, env []string, args ...string) ([]byte, error) {
	return m.runner().Output(ctx, CommandSpec{
		Name: m.dockerBin(),
		Args: args,
		Dir:  m.WorkDir,
		Env:  env,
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

// Start は設定検証後に全対象サービスを起動する。
func (m *Manager) Start(ctx context.Context, opts StartOptions) error {
	env, err := m.resolveEnv()
	if err != nil {
		return err
	}
	if err := m.checkConfigWithEnv(ctx, env, opts.Main); err != nil {
		return err
	}
	overrides, err := m.resolveStartOverrides(ctx, env, opts)
	if err != nil {
		return err
	}
	return m.startResolved(ctx, env, opts, overrides)
}

func (m *Manager) resolveStartOverrides(ctx context.Context, env *ResolvedEnv, opts StartOptions) (map[string]string, error) {
	if !opts.Main {
		return nil, nil
	}
	imgs := env.MainImages()
	overrides := map[string]string{
		"GITHUB_MCP_GATEWAY_IMAGE": imgs.Gateway,
		"REVIEW_RAVEN_IMAGE":       imgs.ReviewRaven,
		"THREAD_OWL_IMAGE":         imgs.ThreadOwl,
	}
	if env.PlaywrightEnabled() {
		selected, err := m.selectPlaywrightMainImage(ctx, env, imgs.PlaywrightMain, imgs.PlaywrightFallback)
		if err != nil {
			return nil, err
		}
		overrides["PLAYWRIGHT_MCP_IMAGE"] = selected
	}
	return overrides, nil
}

func (m *Manager) startResolved(ctx context.Context, env *ResolvedEnv, opts StartOptions, overrides map[string]string) error {
	services := []string{"review-raven", "thread-owl", "mcp-gateway"}
	if env.PlaywrightEnabled() {
		services = append(services, "playwright-mcp")
	}

	if !opts.Main {
		args := append([]string{"compose", "up", "-d", "--remove-orphans"}, services...)
		if err := m.runDocker(ctx, env.ProcessEnv(overrides), args...); err != nil {
			return fmt.Errorf("サービスの起動に失敗しました: %w", err)
		}
		fmt.Fprintf(m.stdout(), "mcp-gateway を起動しました: %s\n", env.GatewayEndpointURL())
		return nil
	}

	args := append([]string{"compose", "up", "-d", "--pull", "never", "--remove-orphans"}, services...)
	if err := m.runDocker(ctx, env.ProcessEnv(overrides), args...); err != nil {
		return fmt.Errorf("開発版サービスの起動に失敗しました: %w", err)
	}
	fmt.Fprintf(m.stdout(), "mcp-gateway を起動しました（main ビルド）: %s\n", env.GatewayEndpointURL())
	return nil
}

// Stop は非アクティブ profile を含む全サービスを停止・削除する。
func (m *Manager) Stop(ctx context.Context) error {
	env, err := m.resolveEnv()
	if err != nil {
		return err
	}
	return m.stopWithEnv(ctx, env)
}

func (m *Manager) stopWithEnv(ctx context.Context, env *ResolvedEnv) error {
	// --profile "*": 無効にした（profile が非アクティブな）playwright-mcp が残っていてもあわせて停止する
	if err := m.runDocker(ctx, env.ProcessEnv(nil), "compose", "--profile", "*", "down"); err != nil {
		return fmt.Errorf("サービスの停止に失敗しました: %w", err)
	}
	return nil
}

// Restart は設定検証および起動イメージ解決の成功後に全サービスを停止・再起動する。
// 不正な設定やローカルイメージ欠落時に稼働中コンテナを停止しないよう、必ず停止前に検証を完了させる。
func (m *Manager) Restart(ctx context.Context, opts StartOptions) error {
	env, err := m.resolveEnv()
	if err != nil {
		return err
	}
	if err := m.checkConfigWithEnv(ctx, env, opts.Main); err != nil {
		return err
	}
	overrides, err := m.resolveStartOverrides(ctx, env, opts)
	if err != nil {
		return err
	}
	if err := m.stopWithEnv(ctx, env); err != nil {
		return err
	}
	return m.startResolved(ctx, env, opts, overrides)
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
		args := []string{"compose"}
		if env.PlaywrightEnabled() {
			args = append(args, "--profile", "playwright")
		}
		args = append(args, "pull")
		if err := m.runDocker(ctx, env.ProcessEnv(nil), args...); err != nil {
			return fmt.Errorf("イメージの取得に失敗しました: %w", err)
		}
		return nil
	}

	imgs := env.MainImages()
	overrides := map[string]string{
		"GITHUB_MCP_GATEWAY_IMAGE": imgs.Gateway,
		"REVIEW_RAVEN_IMAGE":       imgs.ReviewRaven,
		"THREAD_OWL_IMAGE":         imgs.ThreadOwl,
	}
	if err := m.runDocker(ctx, env.ProcessEnv(overrides), "compose", "pull", "mcp-gateway", "review-raven", "thread-owl"); err != nil {
		return fmt.Errorf("開発版イメージの取得に失敗しました: %w", err)
	}
	if env.PlaywrightEnabled() {
		if _, err := m.pullPlaywrightMainImage(ctx, env, imgs.PlaywrightMain, imgs.PlaywrightFallback); err != nil {
			return err
		}
	}
	fmt.Fprintln(m.stdout(), "✓ 開発版イメージを取得しました。起動: mcp-docker start --main")
	return nil
}

// pullPlaywrightMainImage は Playwright の :main イメージ取得を試み、
// manifest 未公開エラーの場合のみ fallback イメージへフォールバックする。
func (m *Manager) pullPlaywrightMainImage(ctx context.Context, env *ResolvedEnv, mainImage, fallbackImage string) (string, error) {
	out, err := m.dockerOutput(ctx, env.ProcessEnv(map[string]string{
		"PLAYWRIGHT_MCP_IMAGE": mainImage,
	}), "compose", "pull", "playwright-mcp")
	if len(out) > 0 {
		fmt.Fprint(m.stderr(), ensureTrailingNewline(string(out)))
	}
	if err == nil {
		return mainImage, nil
	}

	if !missingManifestPattern.Match(out) {
		return "", fmt.Errorf("playwright-mcp の :main イメージ取得に失敗しました（manifest 未公開以外のエラーのためフォールバックしません）: %w", err)
	}

	fmt.Fprintf(m.stderr(), "警告: playwright-mcp の :main イメージの manifest が公開されていないため、%s にフォールバックします\n", fallbackImage)
	fbOut, fbErr := m.dockerOutput(ctx, env.ProcessEnv(map[string]string{
		"PLAYWRIGHT_MCP_IMAGE": fallbackImage,
	}), "compose", "pull", "playwright-mcp")
	if len(fbOut) > 0 {
		fmt.Fprint(m.stderr(), ensureTrailingNewline(string(fbOut)))
	}
	if fbErr != nil {
		return "", fmt.Errorf("playwright-mcp のフォールバックイメージ取得にも失敗しました (%s): %w", fallbackImage, fbErr)
	}
	return fallbackImage, nil
}

// selectPlaywrightMainImage はローカルの Playwright イメージ（:main → fallback）を確認して選択する。
func (m *Manager) selectPlaywrightMainImage(ctx context.Context, env *ResolvedEnv, mainImage, fallbackImage string) (string, error) {
	found, err := m.inspectLocalImage(ctx, env, mainImage)
	if err != nil {
		return "", err
	}
	if found {
		return mainImage, nil
	}

	found, err = m.inspectLocalImage(ctx, env, fallbackImage)
	if err != nil {
		return "", err
	}
	if found {
		return fallbackImage, nil
	}

	return "", fmt.Errorf("playwright-mcp のローカルイメージが見つかりません（確認対象: %s, %s）。先に mcp-docker pull --main を実行してください", mainImage, fallbackImage)
}

func (m *Manager) inspectLocalImage(ctx context.Context, env *ResolvedEnv, image string) (bool, error) {
	out, err := m.dockerOutput(ctx, env.ProcessEnv(nil), "image", "inspect", image)
	if err == nil {
		return true, nil
	}
	if missingImagePattern.Match(out) {
		return false, nil
	}
	if len(out) > 0 {
		fmt.Fprint(m.stderr(), ensureTrailingNewline(string(out)))
	}
	return false, fmt.Errorf("playwright-mcp のローカルイメージ確認に失敗しました (%s): %w", image, err)
}

func ensureTrailingNewline(s string) string {
	if s == "" || strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}

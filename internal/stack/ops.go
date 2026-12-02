package stack

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	gatewayDataVolumeName = "mcp-gateway-data"
	setupTLSScriptRelPath = "scripts/setup-tls.ps1"
)

// RotateSecretOptions は rotate-secret のオプション。
type RotateSecretOptions struct {
	Main bool
}

func (m *Manager) lookPath(file string) (string, error) {
	if m.LookPath != nil {
		return m.LookPath(file)
	}
	return exec.LookPath(file)
}

func (m *Manager) dockerOutput(ctx context.Context, env []string, args ...string) ([]byte, error) {
	return m.runner().Output(ctx, CommandSpec{
		Name: m.dockerBin(),
		Args: args,
		Dir:  m.WorkDir,
		Env:  env,
	})
}

// RotateSecret は設定検証および対象ボリューム特定後にスタックを停止し、
// mcp-gateway-data ボリューム内の config.yaml のみ削除（tokens.db は保持）して再起動する。
func (m *Manager) RotateSecret(ctx context.Context, opts RotateSecretOptions) error {
	env, err := m.resolveEnv()
	if err != nil {
		return err
	}
	if err := m.checkConfigWithEnv(ctx, env, opts.Main); err != nil {
		return err
	}

	// コンテナを停止する前に、読み取り専用の project 名・volume 特定を完了させる。
	// 複数 volume 検出などの異常時に稼働中スタックを止めないため。
	project, err := m.composeProjectName(ctx, env, opts.Main)
	if err != nil {
		return err
	}
	volumes, err := m.findGatewayDataVolumes(ctx, env, project)
	if err != nil {
		return err
	}
	if len(volumes) > 1 {
		return fmt.Errorf("mcp-gateway-data volume が複数見つかりました: %s", strings.Join(volumes, ", "))
	}

	if err := m.stopWithEnv(ctx, env); err != nil {
		return err
	}

	if len(volumes) == 0 {
		fmt.Fprintln(m.stdout(), "mcp-gateway-data volume が見つかりません（初回起動前の状態です）")
	} else {
		vol := volumes[0]
		if err := m.removeGatewayConfigYAML(ctx, env, vol); err != nil {
			return err
		}
		fmt.Fprintf(m.stdout(), "config.yaml を削除しました (%s)\n", vol)
	}

	return m.startAfterCheck(ctx, env, StartOptions(opts))
}

func (m *Manager) composeProjectName(ctx context.Context, env *ResolvedEnv, mainBuild bool) (string, error) {
	var overrides map[string]string
	if mainBuild {
		overrides = mainImageOverrides(env)
	}
	out, err := m.dockerOutput(ctx, env.ProcessEnv(overrides), "compose", "config")
	if err != nil {
		// docker compose config の出力には秘密値が含まれ得るため生出力をエラーへ含めない
		return "", fmt.Errorf("compose project 名の取得に失敗しました: %w", err)
	}
	project := extractComposeProjectName(string(out))
	if project == "" {
		return "", errors.New("compose project 名を取得できませんでした")
	}
	return project, nil
}

// extractComposeProjectName は docker compose config の出力からトップレベル name: 行の値を抽出する。
func extractComposeProjectName(configYAML string) string {
	for line := range strings.SplitSeq(configYAML, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if !strings.HasPrefix(line, "name:") {
			continue
		}
		val := strings.TrimSpace(strings.TrimPrefix(line, "name:"))
		val = trimOuterQuotes(val)
		if val != "" {
			return val
		}
	}
	return ""
}

func (m *Manager) findGatewayDataVolumes(ctx context.Context, env *ResolvedEnv, project string) ([]string, error) {
	out, err := m.dockerOutput(
		ctx,
		env.ProcessEnv(nil),
		"volume", "ls",
		"--filter", "label=com.docker.compose.volume="+gatewayDataVolumeName,
		"--filter", "label=com.docker.compose.project="+project,
		"-q",
	)
	if err != nil {
		return nil, fmt.Errorf("mcp-gateway-data volume の検索に失敗しました: %w", err)
	}
	var volumes []string
	for line := range strings.SplitSeq(string(out), "\n") {
		v := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if v != "" {
			volumes = append(volumes, v)
		}
	}
	return volumes, nil
}

func (m *Manager) removeGatewayConfigYAML(ctx context.Context, env *ResolvedEnv, volume string) error {
	err := m.runDocker(
		ctx,
		env.ProcessEnv(nil),
		"run", "--rm",
		"-v", volume+":/data",
		"alpine",
		"sh", "-c", "rm -f /data/config.yaml && test ! -e /data/config.yaml",
	)
	if err != nil {
		return fmt.Errorf("/data/config.yaml の削除を確認できませんでした (%s): %w", volume, err)
	}
	return nil
}

// SetupTLS は PowerShell 7+ (pwsh) の存在を確認した上で scripts/setup-tls.ps1 を実行する。
func (m *Manager) SetupTLS(ctx context.Context) error {
	pwshPath, err := m.lookPath("pwsh")
	if err != nil {
		return errors.New("pwsh (PowerShell 7+) が見つかりません。Windows PowerShell 5.1 (powershell.exe) は BOM なし UTF-8 スクリプト内の日本語を誤読するため使用できません。winget install --id Microsoft.PowerShell --exact でインストールしてください")
	}

	relScript := filepath.FromSlash(setupTLSScriptRelPath)
	checkPath := relScript
	if strings.TrimSpace(m.WorkDir) != "" {
		checkPath = filepath.Join(m.WorkDir, relScript)
	}
	info, err := os.Stat(checkPath)
	if err != nil {
		return fmt.Errorf("TLS セットアップスクリプトが見つかりません (%s): %w", checkPath, err)
	}
	if info.IsDir() {
		return fmt.Errorf("TLS セットアップスクリプトのパスがディレクトリです (%s)", checkPath)
	}

	if err := m.runner().Run(ctx, CommandSpec{
		Name:   pwshPath,
		Args:   []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", relScript},
		Dir:    m.WorkDir,
		Env:    m.environ(),
		Stdout: m.stdout(),
		Stderr: m.stderr(),
		Stdin:  m.Stdin,
	}); err != nil {
		return fmt.Errorf("TLS セットアップに失敗しました: %w", err)
	}
	return nil
}

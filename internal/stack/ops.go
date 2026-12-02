package stack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	gatewayDataVolumeName = "mcp-gateway-data"
	setupTLSScriptRelPath = "scripts/setup-tls.ps1"
)

var (
	missingVolumePattern = regexp.MustCompile(`(?i)no such volume|volume.*not found|not found.*volume`)
	missingImagePattern  = regexp.MustCompile(`(?i)no such image|no such object|image.*not found|not found.*image`)
)

// RotateSecretOptions は rotate-secret のオプション。
type RotateSecretOptions struct {
	Main bool
}

type composeVolumeSpec struct {
	Name     string `json:"name"`
	External bool   `json:"external"`
}

type composeConfigSummary struct {
	Volumes map[string]composeVolumeSpec `json:"volumes"`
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

// verifyMainImagesPresent は --main 指定時に必要な 3 サービスの開発版イメージが
// ローカルに揃っていることを停止前に検証する。
func (m *Manager) verifyMainImagesPresent(ctx context.Context, env *ResolvedEnv) error {
	imgs := env.MainImages()
	required := []string{imgs.Gateway, imgs.ReviewRaven, imgs.ThreadOwl}
	procEnv := env.ProcessEnv(nil)
	for _, img := range required {
		out, err := m.dockerOutput(ctx, procEnv, "image", "inspect", img)
		if err == nil {
			continue
		}
		if missingImagePattern.Match(out) {
			return fmt.Errorf("開発版ローカルイメージが見つかりません (%s)。先に mcp-docker pull --main を実行してください", img)
		}
		return fmt.Errorf("開発版ローカルイメージの確認に失敗しました (%s): %w", img, err)
	}
	return nil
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
	if opts.Main {
		if err := m.verifyMainImagesPresent(ctx, env); err != nil {
			return err
		}
	}

	// コンテナを停止する前に、Compose 解決済み実ボリューム名の特定と存在確認を完了させる。
	// 外部ボリューム未存在・daemon 障害などの異常時に稼働中スタックを止めないため。
	volSpec, err := m.resolveGatewayDataVolume(ctx, env, opts.Main)
	if err != nil {
		return err
	}
	exists, err := m.gatewayVolumeExists(ctx, env, volSpec)
	if err != nil {
		return err
	}

	if err := m.stopWithEnv(ctx, env); err != nil {
		return err
	}

	if !exists {
		fmt.Fprintln(m.stdout(), "mcp-gateway-data volume が見つかりません（初回起動前の状態です）")
	} else {
		if err := m.removeGatewayConfigYAML(ctx, env, volSpec.Name); err != nil {
			return err
		}
		fmt.Fprintf(m.stdout(), "config.yaml を削除しました (%s)\n", volSpec.Name)
	}

	return m.startAfterCheck(ctx, env, StartOptions(opts))
}

func (m *Manager) resolveGatewayDataVolume(ctx context.Context, env *ResolvedEnv, mainBuild bool) (composeVolumeSpec, error) {
	var overrides map[string]string
	if mainBuild {
		overrides = mainImageOverrides(env)
	}
	out, err := m.dockerOutput(ctx, env.ProcessEnv(overrides), "compose", "config", "--format", "json")
	if err != nil {
		// docker compose config の出力には秘密値が含まれ得るため生出力をエラーへ含めない
		return composeVolumeSpec{}, fmt.Errorf("compose ボリューム設定の取得に失敗しました: %w", err)
	}
	spec, err := parseGatewayDataVolume(out)
	if err != nil {
		return composeVolumeSpec{}, err
	}
	return spec, nil
}

func parseGatewayDataVolume(configJSON []byte) (composeVolumeSpec, error) {
	var cfg composeConfigSummary
	if err := json.Unmarshal(configJSON, &cfg); err != nil {
		// 秘密値を含む生 JSON をエラーへ含めない
		return composeVolumeSpec{}, errors.New("compose 設定 JSON の解析に失敗しました")
	}
	vol, ok := cfg.Volumes[gatewayDataVolumeName]
	if !ok || strings.TrimSpace(vol.Name) == "" {
		return composeVolumeSpec{}, fmt.Errorf("compose 定義に %s ボリュームが見つかりません", gatewayDataVolumeName)
	}
	vol.Name = strings.TrimSpace(vol.Name)
	return vol, nil
}

func (m *Manager) gatewayVolumeExists(ctx context.Context, env *ResolvedEnv, vol composeVolumeSpec) (bool, error) {
	out, err := m.dockerOutput(ctx, env.ProcessEnv(nil), "volume", "inspect", vol.Name)
	if err == nil {
		return true, nil
	}
	if missingVolumePattern.Match(out) {
		if vol.External {
			return false, fmt.Errorf("外部ボリューム %s が見つかりません。先にボリュームを作成するか Compose 定義を確認してください", vol.Name)
		}
		return false, nil
	}
	return false, fmt.Errorf("ボリュームの確認に失敗しました (%s): %w", vol.Name, err)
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

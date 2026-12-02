package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/scottlz0310/mcp-docker/v2/internal/compose"
	"github.com/scottlz0310/mcp-docker/v2/internal/conformance"
	"github.com/scottlz0310/mcp-docker/v2/internal/external"
	"github.com/scottlz0310/mcp-docker/v2/internal/register"
	"github.com/scottlz0310/mcp-docker/v2/internal/stack"
)

const usage = `mcp-docker は MCP Docker のスタック運用と補助ワークフローを管理します。

使い方:
  mcp-docker check-config  [--main] [--compose-file path] [--env-file path]
  mcp-docker start         [--main] [--compose-file path] [--env-file path]
  mcp-docker stop                   [--compose-file path] [--env-file path]
  mcp-docker restart       [--main] [--compose-file path] [--env-file path]
  mcp-docker pull          [--main] [--compose-file path] [--env-file path]
  mcp-docker rotate-secret [--main] [--compose-file path] [--env-file path]
  mcp-docker setup-tls
  mcp-docker register [--agent <csv>|all] [--server <csv>|all] [--compose path] [--env-file path] [--external path] [--profile path] [--interactive] [--yes] [--dry-run] [--prune]
  mcp-docker skill <list|status|install|uninstall> [--agent <csv>|all] [--skill <csv>|all] [--dry-run] [--yes] [--force]
  mcp-docker instruction <configure|status|link|repair> [options]
  mcp-docker reviewgate validate --record <path> --repo <owner/repository> --pr <number> --head-sha <sha>
  mcp-docker conformance (--all [--env-file path] | --url <MCP endpoint>) [--token-env <環境変数名>] [--resource-uri <URI>] [--wait-for-update] [--require-no-buffering]
  mcp-docker version
  mcp-docker --version
  mcp-docker -v

register に何も引数を指定せず TTY から実行した場合は対話モードで起動します
（agent と MCP サーバーを番号入力で複数選択できます）。

--server を指定しない場合、プロファイル（既定は config/mcp-profiles.yml）に宣言された agent には、
宣言されたサーバーだけを登録します（宣言のない agent、プロファイルが無い場合は全サーバー）。
--prune は、プロファイルに宣言された agent で、gateway 配下のプロファイルにない登録も削除候補にします。
`

var allAgentNames = []string{"claude", "copilot", "codex", "antigravity"}

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, os.Stdin); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	if len(args) == 0 {
		fmt.Fprint(stdout, usage)
		return nil
	}

	switch args[0] {
	case "check-config":
		return runCheckConfig(ctx, args[1:], stdout, stderr, stdin)
	case "start":
		return runStart(ctx, args[1:], stdout, stderr, stdin)
	case "stop":
		return runStop(ctx, args[1:], stdout, stderr, stdin)
	case "restart":
		return runRestart(ctx, args[1:], stdout, stderr, stdin)
	case "pull":
		return runPull(ctx, args[1:], stdout, stderr, stdin)
	case "rotate-secret":
		return runRotateSecret(ctx, args[1:], stdout, stderr, stdin)
	case "setup-tls":
		return runSetupTLS(ctx, args[1:], stdout, stderr, stdin)
	case "register":
		return runRegister(ctx, args[1:], stdout, stderr, stdin)
	case "skill":
		return runSkill(args[1:], stdout, stderr, stdin)
	case "instruction":
		return runInstruction(args[1:], stdout, stderr, stdin)
	case "reviewgate":
		return runReviewGate(args[1:], stdout, stderr)
	case "conformance":
		return runConformance(ctx, args[1:], stdout, stderr)
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "mcp-docker %s\n", currentVersion())
		return nil
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return nil
	default:
		return fmt.Errorf("不明なコマンド %q\n\n%s", args[0], usage)
	}
}

const defaultAllConformanceTimeout = 45 * time.Second

// verifyConformance / conformanceEnviron / registerEnviron はテストで差し替え可能にする。
var (
	verifyConformance  = conformance.Verify
	conformanceEnviron = os.Environ
	registerEnviron    = os.Environ
)

func runConformance(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("conformance", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		allRoutes               bool
		envFile                 string
		endpoint                string
		directEndpoint          string
		tokenEnv                string
		directTokenEnv          string
		authenticatedUser       string
		directAuthenticatedUser string
		resourceURI             string
		triggerTool             string
		triggerArgumentsJSON    string
		timeout                 time.Duration
		waitForUpdate           bool
		requireKeepAlive        bool
		requireNoBuffering      bool
		allowUnauthenticated    bool
	)
	fs.BoolVar(&allRoutes, "all", false, "既定の全 route（thread-owl / review-raven）を順次検証する")
	fs.StringVar(&envFile, "env-file", stack.DefaultEnvFile, "--all 時にゲートウェイ URL 解決へ使う .env ファイル")
	fs.StringVar(&endpoint, "url", "", "gateway 経由の MCP endpoint URL（--all 未指定時は必須）")
	fs.StringVar(&directEndpoint, "direct-url", "", "比較対象の direct MCP endpoint URL")
	fs.StringVar(&tokenEnv, "token-env", "MCP_E2E_BEARER_TOKEN", "gateway Bearer token を保持する環境変数名")
	fs.StringVar(&directTokenEnv, "direct-token-env", "", "direct endpoint の Bearer token を保持する環境変数名")
	fs.StringVar(&authenticatedUser, "authenticated-user", "", "primary endpointへ送るX-Authenticated-User（閉じた診断環境専用）")
	fs.StringVar(&directAuthenticatedUser, "direct-authenticated-user", "", "direct endpointへ送るX-Authenticated-User（閉じた診断環境専用）")
	fs.StringVar(&resourceURI, "resource-uri", "", "resources/read と subscriptions/listen で検証する URI")
	fs.StringVar(&triggerTool, "trigger-tool", "", "subscription ack 後に呼び出す通知発火用 tool 名")
	fs.StringVar(&triggerArgumentsJSON, "trigger-args", "{}", "trigger tool に渡す JSON object")
	fs.DurationVar(&timeout, "timeout", 30*time.Second, "conformance 検証全体の timeout（--all 未指定時の既定: 30s、--all 時の既定: 45s）")
	fs.BoolVar(&waitForUpdate, "wait-for-update", false, "resources/updated を待って resource を再readする")
	fs.BoolVar(&requireKeepAlive, "require-keepalive", false, "subscription ack 後に SSE keep-alive comment を待つ")
	fs.BoolVar(&requireNoBuffering, "require-no-buffering", false, "subscription response に X-Accel-Buffering: no を要求する")
	fs.BoolVar(&allowUnauthenticated, "allow-unauthenticated", false, "Bearer認証境界の検証を省略する")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("想定外の引数です: %s", strings.Join(fs.Args(), " "))
	}

	explicit := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = true })

	if allRoutes {
		if !explicit["timeout"] {
			timeout = defaultAllConformanceTimeout
		}
		if timeout <= 0 {
			return errors.New("conformance: --timeout は正の期間を指定してください")
		}
		for _, disallowed := range []string{
			"url", "direct-url", "direct-token-env", "direct-authenticated-user",
			"resource-uri", "trigger-tool", "trigger-args",
			"wait-for-update", "require-keepalive", "require-no-buffering",
		} {
			if explicit[disallowed] {
				return fmt.Errorf("conformance: --all と --%s は同時に指定できません", disallowed)
			}
		}
		if explicit["env-file"] {
			if err := stack.ValidateExplicitEnvFile(envFile); err != nil {
				return fmt.Errorf("conformance: %w", err)
			}
		}
		resolvedEnv, err := stack.ResolveEnv(conformanceEnviron(), envFile, "")
		if err != nil {
			return fmt.Errorf("conformance: %w", err)
		}
		baseURL := strings.TrimRight(resolvedEnv.GatewayEndpointURL(), "/")
		token := lookupEnvValue(conformanceEnviron(), tokenEnv)
		targets := []conformance.Options{
			{
				URL:                baseURL + "/mcp/thread-owl",
				Token:              token,
				AuthenticatedUser:  authenticatedUser,
				ResourceURI:        "queue://review/queue",
				RequireAuth:        !allowUnauthenticated,
				RequireNoBuffering: true,
				Output:             stdout,
			},
			{
				URL:               baseURL + "/mcp/review-raven",
				Token:             token,
				AuthenticatedUser: authenticatedUser,
				RequireAuth:       !allowUnauthenticated,
				Output:            stdout,
			},
		}
		for _, target := range targets {
			if err := runSingleConformance(ctx, timeout, target, stdout); err != nil {
				return err
			}
		}
		return nil
	}

	if endpoint == "" {
		return errors.New("conformance: --url は必須です（全既定 route を検証する場合は --all を指定してください）")
	}
	if timeout <= 0 {
		return errors.New("conformance: --timeout は正の期間を指定してください")
	}
	if triggerTool == "" && triggerArgumentsJSON != "{}" {
		return errors.New("conformance: --trigger-args を使う場合は --trigger-tool が必須です")
	}

	var triggerArguments map[string]any
	if err := json.Unmarshal([]byte(triggerArgumentsJSON), &triggerArguments); err != nil {
		return fmt.Errorf("conformance: --trigger-args はJSON objectで指定してください: %w", err)
	}
	if triggerArguments == nil {
		return errors.New("conformance: --trigger-args はJSON objectで指定してください")
	}

	return runSingleConformance(ctx, timeout, conformance.Options{
		URL:                     endpoint,
		DirectURL:               directEndpoint,
		Token:                   lookupEnvValue(conformanceEnviron(), tokenEnv),
		DirectToken:             lookupEnvValue(conformanceEnviron(), directTokenEnv),
		AuthenticatedUser:       authenticatedUser,
		DirectAuthenticatedUser: directAuthenticatedUser,
		ResourceURI:             resourceURI,
		RequireAuth:             !allowUnauthenticated,
		WaitForUpdate:           waitForUpdate,
		RequireKeepAlive:        requireKeepAlive,
		RequireNoBuffering:      requireNoBuffering,
		TriggerTool:             triggerTool,
		TriggerArguments:        triggerArguments,
		Output:                  stdout,
	}, stdout)
}

func runSingleConformance(ctx context.Context, timeout time.Duration, opts conformance.Options, stdout io.Writer) error {
	verifyCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	fmt.Fprintf(stdout, "MCP %s conformance: %s\n", conformance.ProtocolVersion, opts.URL)
	if err := verifyConformance(verifyCtx, opts); err != nil {
		return fmt.Errorf("conformance: %w", err)
	}
	fmt.Fprintln(stdout, "MCP conformance 検証に合格しました")
	return nil
}

func lookupEnvValue(environ []string, key string) string {
	if key == "" {
		return ""
	}
	for _, entry := range environ {
		k, v, ok := strings.Cut(entry, "=")
		if ok && k == key {
			return v
		}
	}
	if runtime.GOOS == "windows" {
		for _, entry := range environ {
			k, v, ok := strings.Cut(entry, "=")
			if ok && strings.EqualFold(k, key) {
				return v
			}
		}
	}
	return ""
}

func runRegister(ctx context.Context, args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	fs := flag.NewFlagSet("register", flag.ContinueOnError)
	fs.SetOutput(stderr)

	opts := registerOptions{}
	fs.StringVar(&opts.agent, "agent", "all", "登録対象エージェント（カンマ区切り可）: claude, copilot, codex, antigravity, all")
	fs.StringVar(&opts.server, "server", "all", "登録対象 MCP サーバー（カンマ区切り可）: <name>, all")
	fs.StringVar(&opts.composePath, "compose", "docker-compose.yml", "読み込む docker compose ファイル")
	fs.StringVar(&opts.envFile, "env-file", "", "ゲートウェイ URL 解決にフォールバック参照する .env ファイル（未指定時は compose ファイルと同階層の .env）")
	fs.StringVar(&opts.externalPath, "external", "config/mcp-external.yml", "外部 MCP サーバー定義ファイル")
	fs.StringVar(&opts.profilePath, "profile", defaultProfilePath, "agent ごとに登録する MCP サーバーを宣言するプロファイル（既定のパスは、無ければ使わない）")
	fs.BoolVar(&opts.yes, "yes", false, "サジェスト名を確認なしで採用")
	fs.BoolVar(&opts.dryRun, "dry-run", false, "実行せず、登録時に使うコマンドと条件を表示")
	fs.BoolVar(&opts.interactive, "interactive", false, "agent/server を対話的に選択")
	fs.BoolVar(&opts.prune, "prune", false, "定義ファイルに含まれない gateway 配下の既存登録を削除（候補確認のため各 agent の list を実行）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("想定外の引数です: %s", strings.Join(fs.Args(), " "))
	}

	explicit := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = true })

	stdinIsTTY := isTerminal(stdin)
	stdoutIsTTY := isTerminal(stdout)

	if opts.interactive && (!stdinIsTTY || !stdoutIsTTY) {
		return errors.New("--interactive は TTY 環境でのみ利用可能です。代わりに --agent / --server / --yes を指定してください")
	}

	useInteractive := opts.interactive
	if !explicit["interactive"] && !explicit["yes"] && !explicit["dry-run"] &&
		!explicit["agent"] && !explicit["server"] && !explicit["profile"] &&
		stdinIsTTY && stdoutIsTTY {
		useInteractive = true
	}

	envFile := strings.TrimSpace(opts.envFile)
	if explicit["env-file"] {
		if err := stack.ValidateExplicitEnvFile(envFile); err != nil {
			return err
		}
	} else {
		envFile = filepath.Join(filepath.Dir(opts.composePath), stack.DefaultEnvFile)
	}
	resolvedEnv, err := stack.ResolveEnv(registerEnviron(), envFile, opts.composePath)
	if err != nil {
		return err
	}

	servers, err := loadServers(opts.composePath, opts.externalPath, resolvedEnv.Lookup)
	if err != nil {
		return err
	}
	if len(servers) == 0 {
		return errors.New("MCP サーバーが見つかりませんでした")
	}

	availableServerNames := serverNames(servers)
	prof, err := resolveProfile(opts.profilePath, explicit["profile"], allAgentNames, availableServerNames)
	if err != nil {
		return err
	}
	stdinReader := bufio.NewReader(stdin)

	var agentNames, selectedServerNames []string
	if useInteractive {
		agentNames, err = promptSelection(stdinReader, stdout, "登録する IDE/CLI を選択", allAgentNames)
		if err != nil {
			return err
		}
		selectedServerNames, err = promptSelection(stdinReader, stdout, "登録する MCP サーバーを選択", availableServerNames)
		if err != nil {
			return err
		}
	} else {
		agentNames, err = resolveSelection(opts.agent, allAgentNames, "agent")
		if err != nil {
			return err
		}
		selectedServerNames, err = resolveSelection(opts.server, availableServerNames, "server")
		if err != nil {
			return err
		}
	}

	selectedIndices := selectIndices(servers, selectedServerNames)
	if len(selectedIndices) == 0 {
		return errors.New("選択された MCP サーバーがありません")
	}

	if !opts.yes && !opts.dryRun {
		if err := confirmRouteNames(stdinReader, stdout, servers); err != nil {
			return err
		}
		if err := validateUniqueServers(servers); err != nil {
			return err
		}
	}

	selectedServers := pickServers(servers, selectedIndices)
	// --server の指定と対話選択は、全 agent に同じサーバーを登録する。指定がなければ、agent ごとにプロファイルに従う。
	explicitServers := useInteractive || explicit["server"]

	selected, err := selectAgentsByNames(agentNames)
	if err != nil {
		return err
	}
	pruneEnabled := opts.prune || useInteractive
	var gatewayOrigins []string
	if pruneEnabled {
		gatewayOrigins, err = compose.GatewayOriginsWithLookup(opts.composePath, resolvedEnv.Lookup)
		if err != nil {
			return err
		}
	}

	timeout := getRegisterTimeout()

	execRunner := register.ExecRunner{}
	for _, spec := range selected {
		agent := spec.newAgent(execRunner)
		agentServers := serversForAgent(spec.name, servers, selectedServers, explicitServers, prof)
		_, declared := prof.Servers(spec.name)
		var existing []register.Entry
		if pruneEnabled || (!opts.dryRun && !agent.OverwritesOnAdd()) {
			var err error
			listCtx, cancel := context.WithTimeout(ctx, timeout)
			existing, err = agent.ListEntries(listCtx)
			cancel()
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) {
					return fmt.Errorf("%s list: 外部コマンドの実行がタイムアウトしました。OAuth認証フローがキャンセルされたか、接続に失敗した可能性があります (%s)", agent.Name(), timeout)
				}
				return fmt.Errorf("%s list: %w", agent.Name(), err)
			}
		}

		if opts.dryRun {
			register.PrintPlan(stdout, agent, agentServers)
		} else {
			regCtx, cancel := context.WithTimeout(ctx, timeout)
			err := register.Register(regCtx, stdout, agent, agentServers, existing)
			cancel()
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) {
					return fmt.Errorf("%s register: 外部コマンドの実行がタイムアウトしました。OAuth認証フローがキャンセルされたか、接続に失敗した可能性があります (%s)", agent.Name(), timeout)
				}
				return err
			}
		}
		if !pruneEnabled {
			continue
		}
		keep := keepForAgent(spec.name, servers, agentServers, prof)
		if declared && opts.dryRun {
			register.PrintUnmanaged(stdout, agent, register.UnmanagedEntries(existing, gatewayOrigins))
		}
		err := pruneAgent(ctx, stdinReader, stdout, agent, existing, keep, gatewayOrigins, opts, useInteractive)
		if err != nil {
			return err
		}
	}
	return nil
}

// pruneAgent は agent に登録済みで、keep に含まれない gateway 配下のエントリを削除する。
// keep は、プロファイルのない agent では定義ファイルの全サーバー、プロファイルのある agent ではその宣言と今回登録するサーバー。
// interactive では候補を個別選択（既定は削除しない）し、削除前に必ず最終確認を行う。
// 非対話では --yes 指定時のみ確認を省略する。
func pruneAgent(ctx context.Context, reader *bufio.Reader, stdout io.Writer, agent register.Agent, existing []register.Entry, keep []register.Server, gatewayOrigins []string, opts registerOptions, interactive bool) error {
	stale := register.StaleEntries(existing, keep, gatewayOrigins)
	if len(stale) == 0 {
		fmt.Fprintf(stdout, "%s: 削除対象の stale エントリはありません\n", agent.Name())
		return nil
	}
	if opts.dryRun {
		register.PrintPrunePlan(stdout, agent, stale)
		return nil
	}
	targets := stale
	var err error
	if interactive {
		targets, err = promptPruneSelection(reader, stdout, agent.Name(), stale)
		if err != nil {
			return err
		}
		if len(targets) == 0 {
			fmt.Fprintf(stdout, "%s: stale エントリの削除をスキップしました\n", agent.Name())
			return nil
		}
	}
	if interactive || !opts.yes {
		ok, err := confirmPrune(reader, stdout, agent.Name(), targets)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintf(stdout, "%s: stale エントリの削除を中止しました\n", agent.Name())
			return nil
		}
	}
	timeout := getRegisterTimeout()
	pruneCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := register.Prune(pruneCtx, stdout, agent, targets); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("%s prune: 外部コマンドの実行がタイムアウトしました。OAuth認証フローがキャンセルされたか、接続に失敗した可能性があります (%s)", agent.Name(), timeout)
		}
		return err
	}
	return nil
}

type registerOptions struct {
	agent        string
	server       string
	composePath  string
	envFile      string
	externalPath string
	profilePath  string
	yes          bool
	dryRun       bool
	interactive  bool
	prune        bool
}

func loadServers(composePath, externalPath string, lookup func(string) (string, bool)) ([]register.Server, error) {
	composeServers, err := compose.LoadWithLookup(composePath, lookup)
	if err != nil {
		return nil, err
	}
	externalServers, err := external.Load(externalPath)
	if err != nil {
		return nil, err
	}

	servers := make([]register.Server, 0, len(composeServers)+len(externalServers))
	servers = append(servers, composeServers...)
	servers = append(servers, externalServers...)
	return servers, validateUniqueServers(servers)
}

func confirmRouteNames(reader *bufio.Reader, stdout io.Writer, servers []register.Server) error {
	for i := range servers {
		if servers[i].Source == "" {
			continue
		}
		fmt.Fprintf(stdout, "%s -> suggested name %q [Enter to accept / type override]: ", servers[i].Source, servers[i].Name)
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		override := strings.TrimSpace(line)
		if override != "" {
			servers[i].Name = override
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}
	return nil
}

func validateUniqueServers(servers []register.Server) error {
	seen := make(map[string]string)
	for _, server := range servers {
		label := serverLabel(server)
		if prev, ok := seen[server.Name]; ok {
			return fmt.Errorf("MCP サーバー名 %q が重複しています（%s と %s）", server.Name, prev, label)
		}
		seen[server.Name] = label
	}
	return nil
}

func serverLabel(server register.Server) string {
	if server.Source != "" {
		return server.Source
	}
	return server.URL
}

func serverNames(servers []register.Server) []string {
	names := make([]string, 0, len(servers))
	seen := make(map[string]struct{}, len(servers))
	for _, s := range servers {
		if s.Name == "" {
			continue
		}
		if _, ok := seen[s.Name]; ok {
			continue
		}
		seen[s.Name] = struct{}{}
		names = append(names, s.Name)
	}
	return names
}

func selectIndices(servers []register.Server, selected []string) []int {
	out := make([]int, 0, len(selected))
	for _, name := range selected {
		for i, s := range servers {
			if s.Name == name {
				out = append(out, i)
				break
			}
		}
	}
	return out
}

func pickServers(servers []register.Server, indices []int) []register.Server {
	out := make([]register.Server, 0, len(indices))
	for _, i := range indices {
		out = append(out, servers[i])
	}
	return out
}

func resolveSelection(value string, items []string, label string) ([]string, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "all") {
		out := make([]string, len(items))
		copy(out, items)
		return out, nil
	}
	var out []string
	seen := make(map[string]struct{})
	for raw := range strings.SplitSeq(value, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		name, err := resolveSelectionToken(tok, items)
		if err != nil {
			return nil, fmt.Errorf("--%s: %w", label, err)
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("--%s: 少なくとも 1 つ指定してください", label)
	}
	return out, nil
}

type agentSpec struct {
	name     string
	newAgent func(register.Runner) register.Agent
}

func selectAgentsByNames(names []string) ([]agentSpec, error) {
	all := []agentSpec{
		{name: "claude", newAgent: register.NewClaudeAgent},
		{name: "copilot", newAgent: register.NewCopilotAgent},
		{name: "codex", newAgent: register.NewCodexAgent},
		{name: "antigravity", newAgent: register.NewAntigravityAgent},
	}
	specsByName := make(map[string]agentSpec, len(all))
	for _, spec := range all {
		specsByName[spec.name] = spec
	}
	out := make([]agentSpec, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, name := range names {
		spec, ok := specsByName[name]
		if !ok {
			return nil, fmt.Errorf("不明なエージェント %q", name)
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, spec)
	}
	if len(out) == 0 {
		return nil, errors.New("エージェントが選択されていません")
	}
	return out, nil
}

const defaultRegisterTimeout = 3 * time.Minute

func getRegisterTimeout() time.Duration {
	if val := os.Getenv("MCP_DOCKER_REGISTER_TIMEOUT"); val != "" {
		if d, err := time.ParseDuration(val); err == nil {
			return d
		}
	}
	return defaultRegisterTimeout
}

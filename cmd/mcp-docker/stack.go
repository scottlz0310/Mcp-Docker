package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/scottlz0310/mcp-docker/v3/internal/stack"
)

type stackCommonFlags struct {
	composeFile     string
	envFile         string
	envFileExplicit bool
}

func bindStackCommonFlags(fs *flag.FlagSet, opts *stackCommonFlags) {
	fs.StringVar(&opts.composeFile, "compose-file", stack.DefaultComposeFile, "使用する Docker Compose ファイル")
	fs.StringVar(&opts.envFile, "env-file", stack.DefaultEnvFile, "フォールバック読み込みする .env ファイル")
}

func validateExplicitStackFlags(fs *flag.FlagSet, opts *stackCommonFlags) error {
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "env-file" {
			opts.envFileExplicit = true
		}
	})
	if opts.envFileExplicit {
		return stack.ValidateExplicitEnvFile(opts.envFile)
	}
	return nil
}

// newStackManager は CLI から使用する stack.Manager を生成する（テストで差し替え可能）。
var newStackManager = func(opts stackCommonFlags, stdout, stderr io.Writer, stdin io.Reader) *stack.Manager {
	return &stack.Manager{
		ComposeFile:     opts.composeFile,
		EnvFile:         opts.envFile,
		EnvFileExplicit: opts.envFileExplicit,
		Runner:          stack.ExecRunner{},
		Stdout:          stdout,
		Stderr:          stderr,
		Stdin:           stdin,
	}
}

func runCheckConfig(ctx context.Context, args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	fs := flag.NewFlagSet("check-config", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var common stackCommonFlags
	var mainBuild bool
	bindStackCommonFlags(fs, &common)
	fs.BoolVar(&mainBuild, "main", false, "main ブランチ開発版イメージ設定で検証する")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("想定外の引数です: %s", strings.Join(fs.Args(), " "))
	}
	if err := validateExplicitStackFlags(fs, &common); err != nil {
		return err
	}

	mgr := newStackManager(common, stdout, stderr, stdin)
	return mgr.CheckConfig(ctx, stack.CheckOptions{Main: mainBuild})
}

func runStart(ctx context.Context, args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	fs := flag.NewFlagSet("start", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var common stackCommonFlags
	var mainBuild bool
	bindStackCommonFlags(fs, &common)
	fs.BoolVar(&mainBuild, "main", false, "pull --main で取得済みの開発版イメージで起動する（--pull never）")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("想定外の引数です: %s", strings.Join(fs.Args(), " "))
	}
	if err := validateExplicitStackFlags(fs, &common); err != nil {
		return err
	}

	mgr := newStackManager(common, stdout, stderr, stdin)
	return mgr.Start(ctx, stack.StartOptions{Main: mainBuild})
}

func runStop(ctx context.Context, args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	fs := flag.NewFlagSet("stop", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var common stackCommonFlags
	bindStackCommonFlags(fs, &common)

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("想定外の引数です: %s", strings.Join(fs.Args(), " "))
	}
	if err := validateExplicitStackFlags(fs, &common); err != nil {
		return err
	}

	mgr := newStackManager(common, stdout, stderr, stdin)
	return mgr.Stop(ctx)
}

func runRestart(ctx context.Context, args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	fs := flag.NewFlagSet("restart", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var common stackCommonFlags
	var mainBuild bool
	bindStackCommonFlags(fs, &common)
	fs.BoolVar(&mainBuild, "main", false, "設定検証後に取得済みの開発版イメージで再起動する")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("想定外の引数です: %s", strings.Join(fs.Args(), " "))
	}
	if err := validateExplicitStackFlags(fs, &common); err != nil {
		return err
	}

	mgr := newStackManager(common, stdout, stderr, stdin)
	return mgr.Restart(ctx, stack.StartOptions{Main: mainBuild})
}

func runPull(ctx context.Context, args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	fs := flag.NewFlagSet("pull", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var common stackCommonFlags
	var mainBuild bool
	bindStackCommonFlags(fs, &common)
	fs.BoolVar(&mainBuild, "main", false, "最新の開発版（main ブランチビルド）イメージを取得する")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("想定外の引数です: %s", strings.Join(fs.Args(), " "))
	}
	if err := validateExplicitStackFlags(fs, &common); err != nil {
		return err
	}

	mgr := newStackManager(common, stdout, stderr, stdin)
	return mgr.Pull(ctx, stack.PullOptions{Main: mainBuild})
}

func runRotateSecret(ctx context.Context, args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	fs := flag.NewFlagSet("rotate-secret", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var common stackCommonFlags
	var mainBuild bool
	bindStackCommonFlags(fs, &common)
	fs.BoolVar(&mainBuild, "main", false, "永続 config 消去後に開発版イメージで再起動する")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("想定外の引数です: %s", strings.Join(fs.Args(), " "))
	}
	if err := validateExplicitStackFlags(fs, &common); err != nil {
		return err
	}

	mgr := newStackManager(common, stdout, stderr, stdin)
	return mgr.RotateSecret(ctx, stack.RotateSecretOptions{Main: mainBuild})
}

func runSetupTLS(ctx context.Context, args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	fs := flag.NewFlagSet("setup-tls", flag.ContinueOnError)
	fs.SetOutput(stderr)

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("想定外の引数です: %s", strings.Join(fs.Args(), " "))
	}

	mgr := newStackManager(stackCommonFlags{}, stdout, stderr, stdin)
	return mgr.SetupTLS(ctx)
}

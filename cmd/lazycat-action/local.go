package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/ca-x/lazycat-github-action/internal/action"
	"github.com/ca-x/lazycat-github-action/internal/appversion"
	"github.com/ca-x/lazycat-github-action/internal/config"
	"github.com/ca-x/lazycat-github-action/internal/githubio"
	"github.com/ca-x/lazycat-github-action/internal/imageflow"
	"github.com/ca-x/lazycat-github-action/internal/platform"
)

const usage = `Usage: lazycat-action <command> [options]
  init           Create a source project config without overwriting files
  doctor         Check local config, project and declared tools offline
  plan           Preview a manual run (may query registries and GitHub)
  build          Build and verify a local LPK (may run project scripts)
  explain CODE   Explain an error code
  --version      Print machine-readable version information

Options: --config PATH (or :source for static/Exec), --lang en|zh-CN
No arguments: read GitHub Action inputs from the environment.
`

func local(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	cmd := args[0]
	switch cmd {
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return 0
	case "init", "doctor", "plan", "build", "explain":
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	flags.SetOutput(stderr)
	language := flags.String("lang", getenv("LAZYCAT_LANGUAGE"), "en or zh-CN")
	configPath := config.DefaultPath
	if cmd == "init" {
		configPath = config.AutoPath
	} else if cmd != "explain" {
		flags.StringVar(&configPath, "config", configPath, "Action config path or :source")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	report := githubio.Report{Chinese: strings.EqualFold(*language, "zh-CN")}
	t := report.Text
	if *language != "" && !report.Chinese && *language != "en" {
		fmt.Fprintln(stderr, "--lang: en | zh-CN")
		return 2
	}
	if cmd == "explain" && flags.NArg() == 1 {
		if hint := report.Hint(strings.ToUpper(flags.Arg(0))); hint != "" {
			fmt.Fprintln(stdout, hint)
			return 0
		}
		fmt.Fprintln(stderr, t("Unknown error code", "未知错误码"))
		return 2
	}
	if flags.NArg() != 0 || cmd == "explain" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	host, err := platform.NormalizeHost(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	deps, err := action.DefaultDependenciesWithEnv(host, getenv)
	if err != nil {
		return failure(report, stderr, getenv, err)
	}
	// Explicit local commands must not inherit CI publication or handoff inputs.
	deps.DiscardPreview = true
	deps.EnsureRepoHomepage = nil
	deps.LookupLicense = nil
	input := action.Input{Operation: action.OperationAuto, ConfigPath: configPath, EventName: "workflow_dispatch"}
	if cmd == "doctor" || cmd == "init" {
		plan, err := action.Preflight(ctx, input, deps)
		if err != nil {
			return failure(report, stderr, getenv, err)
		}
		info, cfg := plan.Project, plan.Config
		if !appversion.IsValid(info.Version) {
			fmt.Fprintln(stderr, t("package.yml: expected a SemVer version", "package.yml: version 必须是 SemVer"))
			return 1
		}
		if cmd == "init" {
			if err := initConfig(); err != nil {
				fmt.Fprintln(stderr, t("Cannot create ", "无法创建 ")+config.DefaultPath+":", err)
				return 1
			}
			fmt.Fprintln(stdout, t("Created .github/lazycat-action.yml. Next: lazycat-action plan", "已创建 .github/lazycat-action.yml。下一步：lazycat-action plan"))
			return 0
		}
		fmt.Fprintf(stdout, "%s: %s %s · %s · %s · %s/%s\n", t("Project", "项目"), info.PackageID, info.Version, info.Kind, cfg.Project.Target().Platform(), cfg.Update.VersionSource.Type, plan.Operation)
		if len(cfg.Images) > 0 {
			if err := imageflow.ValidateTargets(info.ManifestFile, cfg.Images); err != nil {
				fmt.Fprintln(stderr, t("Check images[].target and service against the manifest.", "请核对 images[].target 和 service 与 Manifest 是否一致。"))
				return 1
			}
			fmt.Fprintf(stdout, "%s: %d\n", t("Image targets", "镜像目标数"), len(cfg.Images))
		}
		missing := false
		for _, tool := range cfg.Build.Toolchains {
			name := tool.Kind
			if name == "rust" {
				name = "rustc"
			}
			if _, err := exec.LookPath(name); err != nil {
				fmt.Fprintf(stderr, "%s: %s\n", t("Missing executable", "缺少可执行文件"), name)
				missing = true
			}
		}
		if missing {
			return 1
		}
		next := "lazycat-action plan"
		if configPath != config.DefaultPath {
			next += fmt.Sprintf(" --config %q", configPath)
		}
		fmt.Fprintln(stdout, t("Local checks passed. Next:", "本地检查通过。下一步："), next)
		return 0
	}
	input.DryRun = cmd == "plan"
	if !input.DryRun {
		input.Operation = action.OperationBuild
	}
	start := time.Now()
	result, err := action.Run(ctx, input, deps)
	if err != nil {
		return failure(report, stderr, getenv, err)
	}
	report.Elapsed = time.Since(start)
	if err := report.Write(stdout, result); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func initConfig() error {
	root, err := os.OpenRoot(".")
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Mkdir(".github", 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	fi, err := root.Lstat(".github")
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return errors.New(".github must be a directory, not a symlink")
	}
	f, err := root.OpenFile(config.DefaultPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, config.SourceTemplate)
	return errors.Join(err, f.Close())
}

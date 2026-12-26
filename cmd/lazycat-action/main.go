package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/ca-x/lazycat-github-action/internal/action"
	"github.com/ca-x/lazycat-github-action/internal/githubio"
	"github.com/ca-x/lazycat-github-action/internal/platform"
	"github.com/ca-x/lazycat-github-action/internal/version"
)

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		if len(args) == 1 && args[0] == "--version" {
			if err := json.NewEncoder(stdout).Encode(version.Info()); err != nil {
				fmt.Fprintln(stderr, "unable to encode version information")
				return 1
			}
			return 0
		}
		return local(args, getenv, stdout, stderr)
	}

	host, err := platform.NormalizeHost(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	report := githubio.Report{Markdown: true, Chinese: strings.EqualFold(getenv("LAZYCAT_LANGUAGE"), "zh-CN")}
	input, err := githubio.ReadInput(getenv)
	if err != nil {
		return failure(report, stderr, getenv, &action.Error{Code: action.CodeConfigInvalid, Message: err.Error()})
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	dependencies, err := action.DefaultDependenciesWithEnv(host, getenv)
	if err != nil {
		return failure(report, stderr, getenv, &action.Error{Code: action.CodeConfigInvalid, Message: err.Error()})
	}
	started := time.Now()
	result, err := action.Run(ctx, input, dependencies)
	if err != nil {
		return failure(report, stderr, getenv, err)
	}
	report.Elapsed = time.Since(started)

	outputPath := getenv("GITHUB_OUTPUT")
	if outputPath == "" {
		if err := json.NewEncoder(stdout).Encode(result); err != nil {
			fmt.Fprintln(stderr, "unable to encode Action result")
			return 1
		}
	} else if err := appendFile(outputPath, func(writer io.Writer) error { return githubio.WriteOutputs(writer, result) }); err != nil {
		fmt.Fprintln(stderr, "unable to write GitHub outputs")
		return 1
	}
	if summaryPath := getenv("GITHUB_STEP_SUMMARY"); summaryPath != "" && !result.BuildRequired {
		if err := appendFile(summaryPath, func(writer io.Writer) error { return report.Write(writer, result) }); err != nil {
			fmt.Fprintln(stderr, "unable to write GitHub step summary")
			return 1
		}
	}
	return 0
}

func appendFile(filename string, write func(io.Writer) error) error {
	file, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	writeErr := write(file)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func failure(report githubio.Report, stderr io.Writer, getenv func(string) string, err error) int {
	var problem *action.Error
	if !errors.As(err, &problem) {
		fmt.Fprintln(stderr, err)
		return 1
	}
	hint := report.Hint(problem.Code)
	message := strings.Join(strings.Fields(err.Error()), " ")
	if report.Markdown && getenv("GITHUB_ACTIONS") == "true" {
		fmt.Fprintf(stderr, "::error title=LazyCat %s::%s\n", problem.Code, strings.ReplaceAll(message+" — "+hint, "%", "%25"))
	} else {
		fmt.Fprintln(stderr, message)
		if hint != "" {
			fmt.Fprintln(stderr, hint)
		}
	}
	if path := getenv("GITHUB_STEP_SUMMARY"); report.Markdown && path != "" {
		_ = appendFile(path, func(w io.Writer) error {
			_, e := fmt.Fprintf(w, "## LazyCat · %s · `%s`\n\n%s\n", report.Text("Failed", "执行失败"), problem.Code, hint)
			return e
		})
	}
	return 1
}

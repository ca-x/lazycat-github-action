package action

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	actionbuild "github.com/ca-x/lazycat-github-action/internal/build"
	"github.com/ca-x/lazycat-github-action/internal/config"
	"github.com/ca-x/lazycat-github-action/internal/project"
	"github.com/ca-x/lazycat-github-action/internal/yamledit"
)

func prepareBuild(ctx context.Context, input Input, cfg config.Config, info project.Info, deps Dependencies, result Result) (Result, error) {
	change, err := deps.SetVersion(info.PackageFile, result.Version)
	if err != nil {
		return Result{}, actionError(CodeConfigInvalid, "unable to update package.yml version", err)
	}
	if result.Operation == string(OperationBuild) {
		result.Changed = change.Changed || result.LicenseChanged
	}
	if input.DeferBuild {
		result.BuildRequired = true
		result.BuildInputs, err = buildInputs(cfg, info, result.EmbeddedDockerfile, input.SourceDateEpoch)
		if err == nil {
			err = deps.writeResult(&result, info.Root)
		}
		if err != nil {
			rollbackVersion(deps, info.PackageFile, change)
			return Result{}, actionError(CodeBuildFailed, "unable to save build plan", err)
		}
		return result, nil
	}
	updated, err := deps.Inspect(ctx, cfg.Project)
	if err != nil {
		rollbackVersion(deps, info.PackageFile, change)
		return Result{}, actionError(CodeConfigInvalid, "unable to inspect updated LazyCat project", err)
	}
	built, err := finishBuild(ctx, input, cfg, updated, deps, result)
	if err != nil {
		rollbackVersion(deps, info.PackageFile, change)
	}
	return built, err
}

// Bind the approved selection to the normalized policy and the packaging
// metadata after version, image and license edits, not to generated assets.
func buildInputs(cfg config.Config, info project.Info, dockerfile string, epoch int64) (string, error) {
	hash := sha256.New()
	if err := json.NewEncoder(hash).Encode(cfg); err != nil {
		return "", err
	}
	fmt.Fprintf(hash, "%d\n", epoch)
	for _, path := range []string{info.BuildConfig, info.PackageFile, info.ManifestFile, dockerfile} {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(hash, "%x\n", sha256.Sum256(data))
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

// Only the reusable workflow defers a build. Resume the exact selection, not
// a second registry lookup that could race a tag change or repeat a copy.
func resumeBuild(ctx context.Context, input Input, cfg config.Config, info project.Info, deps Dependencies) (Result, error) {
	var result Result
	path := filepath.Join(resultDirectory(deps.ResultDir, info.Root), "result.json")
	data, err := os.ReadFile(path)
	if err != nil || input.Operation != OperationBuild || input.DryRun || input.DeferBuild ||
		fmt.Sprintf("%x", sha256.Sum256(data)) != input.ResumeDigest || json.Unmarshal(data, &result) != nil ||
		!result.BuildRequired || result.DryRun || result.Version != input.Version || result.Version != info.Version ||
		result.PackageID != info.PackageID || result.TargetPlatform != cfg.Project.Target().Platform() || result.PlannedOutput != cfg.Project.Output {
		return Result{}, actionError(CodeConfigInvalid, "build plan is missing, changed or no longer matches the project; restart the job", nil)
	}
	inputs, err := buildInputs(cfg, info, result.EmbeddedDockerfile, input.SourceDateEpoch)
	if err != nil || inputs != result.BuildInputs {
		return Result{}, actionError(CodeConfigInvalid, "build policy or project metadata changed after planning; restart the job", err)
	}
	// Never include the intermediate handoff in a project packaging its root.
	if err := os.Remove(path); err != nil {
		return Result{}, actionError(CodeBuildFailed, "unable to consume build plan", err)
	}
	result.BuildInputs = ""
	result.BuildRequired = false
	return finishBuild(ctx, input, cfg, info, deps, result)
}

func finishBuild(ctx context.Context, input Input, cfg config.Config, info project.Info, deps Dependencies, result Result) (Result, error) {
	built, err := deps.Build(ctx, actionbuild.Request{
		Project: info, Version: result.Version, Tag: result.Tag, Channel: result.Channel,
		SourceDateEpoch: input.SourceDateEpoch, Official: cfg.Stores.Official.Enabled,
		RunBuildScript: cfg.Build.ShouldRunBuildScript(), Target: cfg.Project.Target(),
	})
	if err != nil {
		return Result{}, actionError(CodeBuildFailed, "LPK build failed", err)
	}
	if built.TargetPlatform != cfg.Project.Target().Platform() {
		return Result{}, actionError(CodeLPKInvalid, fmt.Sprintf("LPK target platform %q does not match required %q", built.TargetPlatform, cfg.Project.Target().Platform()), nil)
	}
	result.PackageID, result.LPKPath, result.SHA256, result.Warnings = built.PackageID, built.Path, built.SHA256, built.Warnings
	if err := deps.writeResult(&result, info.Root); err != nil {
		return Result{}, actionError(CodeBuildFailed, "unable to write Action result", err)
	}
	return result, nil
}

func rollbackVersion(dependencies Dependencies, filename string, change yamledit.Change) {
	if change.Changed && change.Old != "" {
		_, _ = dependencies.SetVersion(filename, change.Old)
	}
}

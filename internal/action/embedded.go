package action

import (
	"context"
	"errors"
	"regexp"

	"github.com/Masterminds/semver/v3"
	"github.com/ca-x/lazycat-github-action/internal/config"
	"github.com/ca-x/lazycat-github-action/internal/imagebuild"
	"github.com/ca-x/lazycat-github-action/internal/imageflow"
	"github.com/ca-x/lazycat-github-action/internal/platform"
	"github.com/ca-x/lazycat-github-action/internal/project"
	"github.com/ca-x/lazycat-github-action/internal/registry"
	"github.com/ca-x/lazycat-github-action/internal/versioning"
)

type embeddedRegistry interface {
	imageflow.Registry
	InspectTarget(context.Context, string, platform.Target) (registry.Image, error)
}

var stableTag = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func discoverEmbeddedImage(input Input) bool {
	auto := (input.Operation == "" || input.Operation == OperationAuto) &&
		(input.EventName == "schedule" || input.EventName == "workflow_dispatch")
	return input.Version == "" && input.RefType != "tag" && (input.Operation == OperationCheck || auto)
}

func runEmbeddedBuild(ctx context.Context, input Input, cfg config.Config, info project.Info, reviewVersion string, deps Dependencies) (Result, error) {
	pin, err := imagebuild.ReadPin(info, cfg.Update.VersionSource.EmbeddedImage)
	if err != nil || deps.EmbeddedRegistry == nil {
		return Result{}, actionError(CodeConfigInvalid, "embedded_image requires a referenced local Dockerfile containing only FROM registry/repository:X.Y.Z@sha256:<digest>", err)
	}
	current, err := semver.StrictNewVersion(info.Version)
	if err != nil || !stableTag.MatchString(info.Version) || pin.Version != info.Version || (input.Version != "" && input.Version != info.Version) {
		return Result{}, actionError(CodeConfigInvalid, "embedded Dockerfile tag, package version and requested version must agree; run auto on the default branch before tagging", err)
	}
	target := cfg.Project.Target()
	discover := discoverEmbeddedImage(input)
	version := info.Version
	var digest string
	if discover {
		rule := versioning.Rule{Channel: versioning.ChannelStable, Sort: versioning.SortSemVer, TagRegex: stableTag}
		candidates, err := deps.EmbeddedRegistry.CandidatesForTarget(ctx, pin.Source, target, registry.TagFilter{Include: stableTag, SemVerRule: &rule})
		if err != nil {
			return Result{}, embeddedRegistryError(err, target)
		}
		selected, err := versioning.Select(rule, candidates)
		if err != nil {
			return Result{}, actionError(CodeVersionNotFound, "no stable embedded image version found", err)
		}
		next, err := semver.StrictNewVersion(selected.Version)
		if err != nil || next.LessThan(current) {
			return Result{}, actionError(CodeVersionDowngradeBlocked, "refusing an older embedded image", err)
		}
		if reviewVersion != "" {
			pending, err := semver.StrictNewVersion(reviewVersion)
			if err != nil {
				return Result{}, actionError(CodeConfigInvalid, "invalid official review version for embedded image comparison", err)
			}
			if !pending.LessThan(next) {
				return pausedOfficialReviewResult(input, OperationBuild, reviewVersion, info, cfg, deps, deps.Logger, "automatic direct publication paused because official review covers the selected candidate")
			}
		}
		version, digest = selected.Version, selected.Candidate.Digest
	} else {
		image, err := deps.EmbeddedRegistry.InspectTarget(ctx, pin.Source+":"+version, target)
		if err != nil {
			return Result{}, embeddedRegistryError(err, target)
		}
		digest = image.Digest
	}
	if version == info.Version && digest != pin.Digest {
		return Result{}, actionError(CodeConfigInvalid, "embedded image digest differs for the same version; review the registry tag and Dockerfile pin", nil)
	}
	if deps.Logger != nil {
		deps.Logger.Info("embedded image selected", "alias", cfg.Update.VersionSource.EmbeddedImage, "target", target.Platform(), "version", version, "digest", digest)
	}
	input.Version = version
	if version != info.Version && !input.DryRun {
		if err := pin.Update(version, digest); err != nil {
			return Result{}, actionError(CodeConfigInvalid, "cannot update the embedded Dockerfile pin", err)
		}
	}
	// Unchanged automatic runs can reconcile existing Release assets. The workflow
	// invokes an explicit build if the corresponding asset is actually missing.
	result, err := runBuild(ctx, input, cfg, info, deps, buildOptions{embeddedDockerfile: pin.Path, skipUnchanged: discover})
	if err != nil && version != info.Version && !input.DryRun {
		if restoreErr := pin.Restore(); restoreErr != nil {
			return Result{}, actionError(CodeBuildFailed, "build failed and the previous Dockerfile pin could not be restored", errors.Join(err, restoreErr))
		}
	}
	return result, err
}

func embeddedRegistryError(err error, target platform.Target) *Error {
	if errors.Is(err, registry.ErrPlatformNotFound) {
		return mapImageError(imageflow.ErrPlatformNotFound, target)
	}
	return actionError(CodeVersionNotFound, "cannot resolve the embedded image in the registry", err)
}

package action

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	actionbuild "github.com/ca-x/lazycat-github-action/internal/build"
	"github.com/ca-x/lazycat-github-action/internal/config"
	"github.com/ca-x/lazycat-github-action/internal/delivery"
	"github.com/ca-x/lazycat-github-action/internal/diagnostic"
	"github.com/ca-x/lazycat-github-action/internal/githubrepo"
	"github.com/ca-x/lazycat-github-action/internal/httpx"
	"github.com/ca-x/lazycat-github-action/internal/imageflow"
	"github.com/ca-x/lazycat-github-action/internal/imagemirror"
	"github.com/ca-x/lazycat-github-action/internal/licenselookup"
	"github.com/ca-x/lazycat-github-action/internal/platform"
	"github.com/ca-x/lazycat-github-action/internal/platformauth"
	"github.com/ca-x/lazycat-github-action/internal/project"
	"github.com/ca-x/lazycat-github-action/internal/publishflow"
	"github.com/ca-x/lazycat-github-action/internal/registry"
	"github.com/ca-x/lazycat-github-action/internal/releasenotes"
	"github.com/ca-x/lazycat-github-action/internal/store/official"
	"github.com/ca-x/lazycat-github-action/internal/yamledit"
	lpkgo "github.com/lib-x/lzc-toolkit-go"
	"github.com/lib-x/lzc-toolkit-go/appstore"
)

const (
	CodeConfigInvalid            = "CONFIG_INVALID"
	CodeProjectUnsupported       = "PROJECT_UNSUPPORTED"
	CodeVersionNotFound          = "VERSION_NOT_FOUND"
	CodeVersionDowngradeBlocked  = "VERSION_DOWNGRADE_BLOCKED"
	CodeBuildFailed              = "BUILD_FAILED"
	CodeLPKInvalid               = "LPK_INVALID"
	CodePlatformNotFound         = "PLATFORM_NOT_FOUND"
	CodeImageCopyFailed          = "IMAGE_COPY_FAILED"
	CodeMirrorVerificationFailed = "MIRROR_VERIFICATION_FAILED"
	CodeReleaseAssetMissing      = "RELEASE_ASSET_MISSING"
	CodeStoreAuthFailed          = "STORE_AUTH_FAILED"
	CodeStorePublishFailed       = "STORE_PUBLISH_FAILED"
)

type Operation string

const (
	OperationAuto            Operation = "auto"
	OperationCheck           Operation = "check"
	OperationBuild           Operation = "build"
	OperationPublishOfficial Operation = "publish-official"
	OperationPublishPrivate  Operation = "publish-private"
)

type Input struct {
	Operation             Operation
	ConfigPath            string
	ImageID               string
	Version               string
	Tag                   string
	Channel               string
	Changelog             string
	ChangelogTemplate     string
	ReleaseRepository     string
	ReleaseNotes          string
	ReleaseURL            string
	ReleaseAssets         []string
	LPKPath               string
	DownloadURL           string
	ExpectedSHA256        string
	EventName             string
	RefType               string
	RefName               string
	SourceDateEpoch       int64
	WorkflowToolchains    string
	WorkflowGoVersion     string
	WorkflowNodeVersion   string
	WorkflowRustToolchain string
	GuardOfficialReview   bool
	DryRun                bool
}

type Result struct {
	Operation             string          `json:"operation"`
	LicenseChanged        bool            `json:"licenseChanged"`
	License               string          `json:"license,omitempty"`
	LicenseFile           string          `json:"licenseFile,omitempty"`
	Changed               bool            `json:"changed"`
	PackageID             string          `json:"packageId"`
	PackageFile           string          `json:"packageFile"`
	ManifestFile          string          `json:"manifestFile"`
	EmbeddedDockerfile    string          `json:"embeddedDockerfile,omitempty"`
	Version               string          `json:"version"`
	Tag                   string          `json:"tag"`
	Changelog             string          `json:"changelog"`
	LPKPath               string          `json:"lpkPath"`
	SHA256                string          `json:"sha256"`
	DownloadURL           string          `json:"downloadUrl,omitempty"`
	ImageResults          json.RawMessage `json:"imageResults"`
	StoreResults          json.RawMessage `json:"storeResults"`
	UpdateStrategy        string          `json:"updateStrategy"`
	OfficialStoreEnabled  bool            `json:"officialStoreEnabled"`
	OfficialReviewPending bool            `json:"officialReviewPending"`
	OfficialReviewVersion string          `json:"officialReviewVersion,omitempty"`
	PrivateStoreEnabled   bool            `json:"privateStoreEnabled"`
	ReleaseCleanupEnabled bool            `json:"releaseCleanupEnabled"`
	ReleaseKeepLatest     int             `json:"releaseKeepLatest"`
	Channel               string          `json:"channel,omitempty"`
	ResultFile            string          `json:"resultFile"`
	RunnerArch            string          `json:"runnerArch"`
	TargetPlatform        string          `json:"targetPlatform"`
	Warnings              []lpkgo.Warning `json:"warnings,omitempty"`
}

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Cause   error  `json:"-"`
}

func (err *Error) Error() string {
	if err == nil {
		return "<nil>"
	}
	message := err.Code + ": " + err.Message
	details := make([]string, 0, 5)
	var toolkitError *lpkgo.Error
	if errors.As(err.Cause, &toolkitError) {
		if toolkitError.Code != "" {
			details = append(details, "upstream="+string(toolkitError.Code))
		}
		if toolkitError.StatusCode > 0 {
			details = append(details, fmt.Sprintf("status=%d", toolkitError.StatusCode))
		}
		if toolkitError.Op != "" {
			details = append(details, "op="+toolkitError.Op)
		}
	}
	var publicPath interface{ PublicErrorPath() string }
	if errors.As(err.Cause, &publicPath) {
		if path := diagnostic.SafePath(publicPath.PublicErrorPath()); path != "" {
			details = append(details, "path="+quoteDiagnosticToken(path))
		}
	}
	var publicDetail interface{ PublicErrorDetail() string }
	if errors.As(err.Cause, &publicDetail) {
		if detail := diagnostic.SafeDetail(publicDetail.PublicErrorDetail()); detail != "" {
			details = append(details, "message="+strconv.Quote(detail))
		}
	}
	if len(details) == 0 {
		return message
	}
	return message + " (" + strings.Join(details, " ") + ")"
}

func quoteDiagnosticToken(value string) string {
	if strings.ContainsAny(value, " \t\r\n\"\\()") {
		return strconv.Quote(value)
	}
	return value
}

func (err *Error) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Cause
}

type Dependencies struct {
	EmbeddedRegistry            embeddedRegistry
	Host                        platform.Host
	GitHubRepository            string
	ResultDir                   string
	Logger                      *slog.Logger
	LoadConfig                  func(string) (config.Config, error)
	Inspect                     func(context.Context, config.Project) (project.Info, error)
	EnsureRepoHomepage          func(context.Context, string) (bool, error)
	LookupLicense               func(context.Context, string) (string, error)
	LookupReleaseNotes          func(context.Context, string, []string) (releasenotes.Release, error)
	LookupPublishedReleaseNotes func(context.Context, string, []string) (releasenotes.Release, error)
	SetVersion                  func(string, string) (yamledit.Change, error)
	Build                       func(context.Context, actionbuild.Request) (actionbuild.Result, error)
	CheckImages                 func(context.Context, imageflow.Request) (imageflow.Result, error)
	WaitingReviewVersion        func(context.Context, string) (string, bool, error)
	Publish                     func(context.Context, publishflow.Request) (publishflow.Result, error)
}

func DefaultDependencies(host platform.Host) Dependencies {
	dependencies, err := DefaultDependenciesWithEnv(host, func(string) string { return "" })
	if err != nil {
		panic(err)
	}
	return dependencies
}

func DefaultDependenciesWithEnv(host platform.Host, getenv func(string) string) (Dependencies, error) {
	mirrors, err := imagemirror.FromEnvironment(getenv)
	if err != nil {
		return Dependencies{}, fmt.Errorf("configure image mirrors: %w", err)
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	builder := actionbuild.Builder{Logger: logger}
	registryClient := registry.New()
	resolver := platformauth.Resolver{}
	storeClient := &platformImageCopier{resolver: resolver}
	deliveryResolver := delivery.Resolver{CNB: delivery.CNB{
		Registry: getenv("CNB_DOCKER_REGISTRY"), Slug: getenv("CNB_REPO_SLUG_LOWERCASE"), Token: getenv("CNB_TOKEN"),
	}, Copier: storeClient, Inspector: registryClient, Mirrors: mirrors}
	imageFlow := imageflow.Flow{
		Registry:     registryClient,
		Deliverer:    deliveryResolver,
		ResolveImage: deliveryResolver.ResolveImage,
		Logger:       logger,
	}
	repository := ""
	if strings.TrimRight(getenv("GITHUB_SERVER_URL"), "/") == "https://github.com" {
		repository = getenv("GITHUB_REPOSITORY")
	}
	publishFlow := publishflow.Default()
	publishFlow.Logger = logger
	return Dependencies{
		Host:                        host,
		GitHubRepository:            repository,
		Logger:                      logger,
		LoadConfig:                  config.Load,
		Inspect:                     project.Inspect,
		SetVersion:                  yamledit.SetPackageVersion,
		LookupLicense:               licenselookup.Client{Token: getenv("GITHUB_TOKEN")}.Lookup,
		LookupReleaseNotes:          releasenotes.Client{Token: cmp.Or(getenv("GH_REPO_TOKEN"), getenv("GITHUB_TOKEN"))}.Lookup,
		LookupPublishedReleaseNotes: releasenotes.Client{Token: cmp.Or(getenv("GH_RELEASE_TOKEN"), getenv("GITHUB_TOKEN"))}.Lookup,
		EnsureRepoHomepage:          githubrepo.Client{ServerURL: getenv("GITHUB_SERVER_URL"), Repository: getenv("GITHUB_REPOSITORY"), Token: cmp.Or(getenv("GH_REPO_TOKEN"), getenv("GITHUB_TOKEN"))}.EnsureHomepage,
		Build:                       builder.Build,
		CheckImages:                 imageFlow.Check,
		EmbeddedRegistry:            registryClient,
		WaitingReviewVersion: func(ctx context.Context, packageID string) (string, bool, error) {
			resolved, err := resolver.Resolve(ctx)
			if err != nil {
				return "", false, err
			}
			client, err := platformStoreClient(resolved, appstore.Options{})
			if err != nil {
				return "", false, err
			}
			return client.WaitingReviewVersion(ctx, packageID)
		},
		Publish: publishFlow.Publish,
	}, nil
}

type platformImageCopier struct {
	resolver platformauth.Resolver
	mu       sync.Mutex
	client   *appstore.Client
}

func (copier *platformImageCopier) CopyImage(ctx context.Context, request appstore.CopyImageRequest) (appstore.CopyImageResult, error) {
	client, err := copier.clientFor(ctx)
	if err != nil {
		return appstore.CopyImageResult{}, err
	}
	return client.CopyImage(ctx, request)
}

func (copier *platformImageCopier) clientFor(ctx context.Context) (*appstore.Client, error) {
	copier.mu.Lock()
	defer copier.mu.Unlock()
	if copier.client != nil {
		return copier.client, nil
	}
	resolved, err := copier.resolver.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	copier.client, err = platformStoreClient(resolved, appstore.Options{})
	if err != nil {
		return nil, err
	}
	return copier.client, nil
}

func platformStoreClient(resolved platformauth.Result, options appstore.Options) (*appstore.Client, error) {
	options.Token = resolved.Provider
	if resolved.Protocol == platformauth.ProtocolPAT {
		options.BaseURL = resolved.BaseURL
		return appstore.NewPAT(options)
	}
	options.HTTPClient = httpx.NoRedirect(options.HTTPClient, 30*time.Second)
	return appstore.New(options), nil
}

func ResolveOperation(input Input, cfg config.Config) (Operation, error) {
	operation := input.Operation
	if operation == "" {
		operation = OperationAuto
	}
	if operation != OperationAuto {
		switch operation {
		case OperationCheck:
			if cfg.Update.VersionSource.Type == config.VersionSourceGit {
				if input.EventName == "release" || input.RefType == "tag" {
					return "", errors.New("check operation is not supported for tag or release events")
				}
				if input.ImageID != "" {
					return "", errors.New("image-id requires update.version_source.type=image for check")
				}
				return OperationBuild, nil
			}
			return OperationCheck, nil
		case OperationBuild, OperationPublishOfficial, OperationPublishPrivate:
			return operation, nil
		default:
			return "", fmt.Errorf("unsupported operation %q", operation)
		}
	}
	switch input.EventName {
	case "release":
		return OperationBuild, nil
	case "workflow_dispatch":
		if input.Version != "" || cfg.Update.VersionSource.Type == config.VersionSourceGit {
			return OperationBuild, nil
		}
		return OperationCheck, nil
	case "push":
		if input.RefType == "tag" || strings.HasPrefix(input.RefName, "v") {
			return OperationBuild, nil
		}
		return OperationBuild, nil
	case "schedule":
		if cfg.Update.VersionSource.Type == config.VersionSourceGit {
			return OperationBuild, nil
		}
		return OperationCheck, nil
	default:
		return OperationBuild, nil
	}
}

func Run(ctx context.Context, input Input, dependencies Dependencies) (Result, error) {
	if ctx == nil {
		return Result{}, actionError(CodeConfigInvalid, "context is required", nil)
	}
	if err := validateDependencies(dependencies); err != nil {
		return Result{}, actionError(CodeConfigInvalid, "Action dependencies are incomplete", err)
	}
	if input.ConfigPath == "" {
		input.ConfigPath = ".github/lazycat-action.yml"
	}

	cfg, err := dependencies.LoadConfig(input.ConfigPath)
	if err != nil {
		return Result{}, actionError(CodeConfigInvalid, "unable to load Action configuration", err)
	}
	input.ReleaseRepository = strings.TrimSpace(input.ReleaseRepository)
	if input.ReleaseRepository != "" && releasenotes.Repository(input.ReleaseRepository) != input.ReleaseRepository {
		return Result{}, actionError(CodeConfigInvalid, "release-repository must be owner/repo", nil)
	}
	if len(input.Changelog) > releasenotes.MaxChangelogBytes {
		return Result{}, actionError(CodeConfigInvalid, "release changelog exceeds 64 KiB", nil)
	}
	if err := releasenotes.ValidateTemplate(changelogTemplate(input, cfg)); err != nil {
		return Result{}, actionError(CodeConfigInvalid, "invalid release changelog template", err)
	}
	requestedOperation := input.Operation
	if requestedOperation == "" {
		requestedOperation = OperationAuto
	}
	operation, err := ResolveOperation(input, cfg)
	if err != nil {
		return Result{}, actionError(CodeConfigInvalid, err.Error(), err)
	}
	if err := validateWorkflowToolchains(input, cfg.Build.Toolchains); err != nil {
		return Result{}, actionError(CodeConfigInvalid, "workflow toolchains do not match Action configuration", err)
	}
	info, err := dependencies.Inspect(ctx, cfg.Project)
	if err != nil {
		return Result{}, actionError(CodeConfigInvalid, "unable to inspect LazyCat project", err)
	}
	logger := dependencies.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	logger.Info("execution selected", "operation", operation, "mode", executionMode(operation, cfg), "package", info.PackageID, "version", info.Version, "project_kind", info.Kind, "target", cfg.Project.Target().Platform())
	officialReviewVersion := ""
	if shouldPauseForOfficialReview(input, requestedOperation, operation, cfg) {
		if dependencies.WaitingReviewVersion == nil {
			return Result{}, actionError(CodeConfigInvalid, "official waiting-review lookup dependency is unavailable", nil)
		}
		version, found, lookupErr := dependencies.WaitingReviewVersion(ctx, info.PackageID)
		if lookupErr != nil {
			return Result{}, mapWaitingReviewError(lookupErr)
		}
		if found {
			version = strings.TrimSpace(version)
			if version == "" {
				return Result{}, actionError(CodeConfigInvalid, "official waiting-review lookup returned an empty version", nil)
			}
			discoverEmbedded := cfg.Update.VersionSource.EmbeddedImage != "" && discoverEmbeddedImage(input)
			if (operation == OperationCheck || discoverEmbedded) && cfg.CompareReviewCandidate() {
				officialReviewVersion = version
				logger.Info("official review found; checking whether the selected image version is newer", "package", info.PackageID, "review_version", version)
			} else {
				return pausedOfficialReviewResult(input, operation, version, info, cfg, dependencies, logger, "automatic direct publication paused for official review")
			}
		}
	}
	var result Result
	switch operation {
	case OperationBuild:
		if cfg.Update.VersionSource.EmbeddedImage != "" {
			result, err = runEmbeddedBuild(ctx, input, cfg, info, officialReviewVersion, dependencies)
		} else {
			result, err = runBuild(ctx, input, cfg, info, dependencies, buildOptions{})
		}
	case OperationCheck:
		result, err = runCheck(ctx, input, cfg, info, officialReviewVersion, dependencies)
	case OperationPublishOfficial, OperationPublishPrivate:
		return runPublish(ctx, input, operation, cfg, info, dependencies)
	default:
		return Result{}, actionError(CodeConfigInvalid, fmt.Sprintf("unsupported operation %q", operation), nil)
	}
	if err == nil && !input.DryRun && input.EventName != "pull_request" && input.EventName != "pull_request_target" && !result.OfficialReviewPending && cfg.Update.ShouldSyncHomepage() && info.Homepage != "" && dependencies.EnsureRepoHomepage != nil {
		updated, syncErr := dependencies.EnsureRepoHomepage(ctx, info.Homepage)
		if syncErr != nil {
			logger.Warn("GitHub repository website synchronization failed; continuing")
		} else if updated {
			logger.Info("GitHub repository website filled from package.yml")
		}
	}
	return result, err
}

func pausedOfficialReviewResult(input Input, operation Operation, reviewVersion string, info project.Info, cfg config.Config, dependencies Dependencies, logger *slog.Logger, message string) (Result, error) {
	if input.Version == "" {
		input.Version = info.Version
	}
	if input.Tag == "" && info.Version != "" {
		input.Tag = "v" + info.Version
	}
	result := baseResult(input, dependencies.Host, info, cfg)
	result.Operation = string(operation)
	result.OfficialReviewPending = true
	result.OfficialReviewVersion = reviewVersion
	if logger != nil {
		logger.Info(message, "package", info.PackageID, "review_version", reviewVersion)
	}
	if err := writeResult(&result, resultDirectory(dependencies.ResultDir, info.Root)); err != nil {
		return Result{}, actionError(CodeStorePublishFailed, "unable to write paused Action result", err)
	}
	return result, nil
}

func shouldPauseForOfficialReview(input Input, requested, resolved Operation, cfg config.Config) bool {
	if input.DryRun || requested != OperationAuto || cfg.Update.Strategy != config.StrategyPublish || !cfg.Stores.Official.Enabled {
		return false
	}
	if input.EventName != "schedule" && input.EventName != "workflow_dispatch" {
		return false
	}
	return resolved == OperationCheck || resolved == OperationBuild
}

func mapWaitingReviewError(err error) *Error {
	if errors.Is(err, lpkgo.ErrUnauthenticated) || errors.Is(err, lpkgo.ErrPermissionDenied) {
		return actionError(CodeStoreAuthFailed, "official waiting-review authentication failed", err)
	}
	return actionError(CodeStorePublishFailed, "unable to query official waiting-review version", err)
}

func executionMode(operation Operation, cfg config.Config) string {
	switch operation {
	case OperationCheck:
		return "docker-image"
	case OperationPublishOfficial, OperationPublishPrivate:
		return "store-publish"
	case OperationBuild:
		if cfg.Build.ShouldRunBuildScript() {
			return "source-build"
		}
		return "prebuilt-content"
	default:
		return "unknown"
	}
}

func runPublish(ctx context.Context, input Input, operation Operation, cfg config.Config, info project.Info, dependencies Dependencies) (Result, error) {
	if dependencies.Publish == nil {
		return Result{}, actionError(CodeConfigInvalid, "store publisher dependency is unavailable", nil)
	}
	if input.Version == "" {
		input.Version = info.Version
	}
	if input.Tag == "" && input.Version != "" {
		input.Tag = "v" + input.Version
	}
	target := publishflow.TargetOfficial
	if operation == OperationPublishPrivate {
		target = publishflow.TargetPrivate
	}
	result := baseResult(input, dependencies.Host, info, cfg)
	var err error
	result.Changelog, err = resolveChangelog(ctx, input, cfg, info, result, dependencies)
	if err != nil {
		return Result{}, err
	}
	published, err := dependencies.Publish(ctx, publishflow.Request{
		Target: target, Config: cfg, Project: info, LPKPath: input.LPKPath, Version: input.Version,
		Changelog: result.Changelog, DownloadURL: input.DownloadURL, ExpectedSHA256: input.ExpectedSHA256,
		GuardOfficialReview: input.GuardOfficialReview, DryRun: input.DryRun,
	})
	if err != nil {
		var pendingReview *official.PendingReviewError
		if operation == OperationPublishOfficial && input.GuardOfficialReview && errors.As(err, &pendingReview) {
			logger := dependencies.Logger
			if logger == nil {
				logger = slog.New(slog.NewTextHandler(io.Discard, nil))
			}
			return pausedOfficialReviewResult(input, operation, pendingReview.Version, info, cfg, dependencies, logger, "official publication paused after final waiting-review recheck")
		}
		return Result{}, mapPublishError(err)
	}
	encodedStores, err := json.Marshal(published)
	if err != nil {
		return Result{}, actionError(CodeStorePublishFailed, "unable to encode store publishing result", err)
	}
	result.Operation = string(operation)
	result.PackageID = published.Artifact.PackageID
	result.Version = published.Artifact.Version
	result.LPKPath = published.Artifact.Path
	result.SHA256 = published.Artifact.SHA256
	result.TargetPlatform = published.Artifact.TargetPlatform
	result.StoreResults = encodedStores
	if err := writeResult(&result, resultDirectory(dependencies.ResultDir, info.Root)); err != nil {
		return Result{}, actionError(CodeStorePublishFailed, "unable to write store publishing result", err)
	}
	return result, nil
}

type buildOptions struct {
	embeddedDockerfile string
	skipUnchanged      bool
}

func runBuild(ctx context.Context, input Input, cfg config.Config, info project.Info, dependencies Dependencies, options buildOptions) (Result, error) {
	if input.Version == "" {
		input.Version = info.Version
	}
	if input.Version == "" {
		return Result{}, actionError(CodeVersionNotFound, "a SemVer version is required for build", nil)
	}
	if input.Tag == "" {
		input.Tag = "v" + input.Version
	}
	result := baseResult(input, dependencies.Host, info, cfg)
	result.Operation = string(OperationBuild)
	result.EmbeddedDockerfile = options.embeddedDockerfile
	var err error
	result.Changelog, err = resolveChangelog(ctx, input, cfg, info, result, dependencies)
	if err != nil {
		return Result{}, err
	}
	result.Changed = info.Version != input.Version
	if input.DryRun {
		if err := writeResult(&result, resultDirectory(dependencies.ResultDir, info.Root)); err != nil {
			return Result{}, actionError(CodeBuildFailed, "unable to write dry-run result", err)
		}
		return result, nil
	}

	syncLicense(ctx, input, cfg, info, dependencies, &result)
	if options.skipUnchanged && info.Version == input.Version {
		if err := writeResult(&result, resultDirectory(dependencies.ResultDir, info.Root)); err != nil {
			return Result{}, actionError(CodeBuildFailed, "unable to write unchanged build result", err)
		}
		return result, nil
	}
	change, err := dependencies.SetVersion(info.PackageFile, input.Version)
	if err != nil {
		return Result{}, actionError(CodeConfigInvalid, "unable to update package.yml version", err)
	}
	result.Changed = change.Changed || result.LicenseChanged
	updated, err := dependencies.Inspect(ctx, cfg.Project)
	if err != nil {
		rollbackVersion(dependencies, info.PackageFile, change)
		return Result{}, actionError(CodeConfigInvalid, "unable to inspect updated LazyCat project", err)
	}
	built, err := dependencies.Build(ctx, actionbuild.Request{
		Project:         updated,
		Version:         input.Version,
		Tag:             input.Tag,
		Channel:         input.Channel,
		SourceDateEpoch: input.SourceDateEpoch,
		Official:        cfg.Stores.Official.Enabled,
		RunBuildScript:  cfg.Build.ShouldRunBuildScript(),
		Target:          cfg.Project.Target(),
	})
	if err != nil {
		rollbackVersion(dependencies, info.PackageFile, change)
		return Result{}, actionError(CodeBuildFailed, "LPK build failed", err)
	}
	if built.TargetPlatform != cfg.Project.Target().Platform() {
		rollbackVersion(dependencies, info.PackageFile, change)
		return Result{}, actionError(CodeLPKInvalid, fmt.Sprintf("LPK target platform %q does not match required %q", built.TargetPlatform, cfg.Project.Target().Platform()), nil)
	}
	result.PackageID = built.PackageID
	result.LPKPath = built.Path
	result.SHA256 = built.SHA256
	result.TargetPlatform = built.TargetPlatform
	result.Warnings = built.Warnings
	if err := writeResult(&result, resultDirectory(dependencies.ResultDir, updated.Root)); err != nil {
		if options.embeddedDockerfile != "" {
			rollbackVersion(dependencies, info.PackageFile, change)
		}
		return Result{}, actionError(CodeBuildFailed, "unable to write Action result", err)
	}
	return result, nil
}

func runCheck(ctx context.Context, input Input, cfg config.Config, info project.Info, officialReviewVersion string, dependencies Dependencies) (Result, error) {
	if cfg.Update.VersionSource.Type != config.VersionSourceImage {
		return Result{}, actionError(CodeConfigInvalid, "check operation requires update.version_source.type=image", nil)
	}
	if cfg.Update.Strategy == config.StrategyPublish && input.ImageID != "" && input.ImageID != cfg.Update.VersionSource.Image {
		return Result{}, actionError(CodeConfigInvalid, fmt.Sprintf("publish strategy image-id %q must select version-source image %q", input.ImageID, cfg.Update.VersionSource.Image), nil)
	}
	if input.EventName == "release" || input.RefType == "tag" {
		return Result{}, actionError(CodeConfigInvalid, "check operation is not supported for tag or release events", nil)
	}
	if dependencies.CheckImages == nil {
		return Result{}, actionError(CodeConfigInvalid, "image check dependency is unavailable", nil)
	}
	changelog := ""
	checked, err := dependencies.CheckImages(ctx, imageflow.Request{
		Config: cfg, Project: info, ImageID: input.ImageID, DryRun: input.DryRun, OfficialReviewVersion: officialReviewVersion,
		BeforeApply: func(selected imageflow.Result) error {
			selectedInput := input
			selectedInput.Version, selectedInput.Tag = selected.Version, "v"+selected.Version
			var notesErr error
			changelog, notesErr = resolveChangelog(ctx, selectedInput, cfg, info, baseResult(selectedInput, dependencies.Host, info, cfg), dependencies)
			return notesErr
		},
	})
	if err != nil {
		var notesErr *Error
		if errors.As(err, &notesErr) {
			return Result{}, notesErr
		}
		if officialReviewVersion != "" && errors.Is(err, imageflow.ErrOfficialReviewCoversCandidate) {
			logger := dependencies.Logger
			if logger == nil {
				logger = slog.New(slog.NewTextHandler(io.Discard, nil))
			}
			return pausedOfficialReviewResult(input, OperationCheck, officialReviewVersion, info, cfg, dependencies, logger, "automatic direct publication paused because official review covers the selected candidate")
		}
		return Result{}, mapImageError(err, cfg.Project.Target())
	}
	input.Version = checked.Version
	input.Tag = "v" + checked.Version
	input.Channel = checked.Channel
	result := baseResult(input, dependencies.Host, info, cfg)
	result.Operation = string(OperationCheck)
	result.Changelog = changelog
	if result.Changelog == "" {
		result.Changelog, err = resolveChangelog(ctx, input, cfg, info, result, dependencies)
		if err != nil {
			return Result{}, err
		}
	}
	result.Channel = checked.Channel
	encodedImages, err := json.Marshal(checked.Images)
	if err != nil {
		return Result{}, actionError(CodeBuildFailed, "unable to encode image results", err)
	}
	result.ImageResults = encodedImages
	result.Changed = checked.Changed || info.Version != checked.Version
	if !input.DryRun {
		syncLicense(ctx, input, cfg, info, dependencies, &result)
	}
	// Metadata-only updates do not require an image validation build.
	imageChanged := checked.Changed || info.Version != checked.Version
	if input.DryRun || !imageChanged {
		if err := writeResult(&result, resultDirectory(dependencies.ResultDir, info.Root)); err != nil {
			return Result{}, actionError(CodeBuildFailed, "unable to write image check result", err)
		}
		return result, nil
	}

	change, err := dependencies.SetVersion(info.PackageFile, checked.Version)
	if err != nil {
		return Result{}, actionError(CodeConfigInvalid, "unable to update package.yml version", err)
	}
	updated, err := dependencies.Inspect(ctx, cfg.Project)
	if err != nil {
		rollbackVersion(dependencies, info.PackageFile, change)
		return Result{}, actionError(CodeConfigInvalid, "unable to inspect image-updated LazyCat project", err)
	}
	built, err := dependencies.Build(ctx, actionbuild.Request{
		Project: updated, Version: checked.Version, Tag: input.Tag, Channel: checked.Channel,
		SourceDateEpoch: input.SourceDateEpoch, Official: cfg.Stores.Official.Enabled,
		RunBuildScript: cfg.Build.ShouldRunBuildScript(),
		Target:         cfg.Project.Target(),
	})
	if err != nil {
		rollbackVersion(dependencies, info.PackageFile, change)
		return Result{}, actionError(CodeBuildFailed, "LPK validation build failed after image update", err)
	}
	if built.TargetPlatform != cfg.Project.Target().Platform() {
		rollbackVersion(dependencies, info.PackageFile, change)
		return Result{}, actionError(CodeLPKInvalid, fmt.Sprintf("LPK target platform %q does not match required %q", built.TargetPlatform, cfg.Project.Target().Platform()), nil)
	}
	result.PackageID = built.PackageID
	result.LPKPath = built.Path
	result.SHA256 = built.SHA256
	result.Warnings = built.Warnings
	if err := writeResult(&result, resultDirectory(dependencies.ResultDir, updated.Root)); err != nil {
		return Result{}, actionError(CodeBuildFailed, "unable to write image update result", err)
	}
	return result, nil
}

func baseResult(input Input, host platform.Host, info project.Info, cfg config.Config) Result {
	return Result{
		PackageID:             info.PackageID,
		PackageFile:           info.PackageFile,
		ManifestFile:          info.ManifestFile,
		Version:               input.Version,
		Tag:                   input.Tag,
		DownloadURL:           input.DownloadURL,
		ImageResults:          json.RawMessage("[]"),
		StoreResults:          json.RawMessage("{}"),
		UpdateStrategy:        string(cfg.Update.Strategy),
		OfficialStoreEnabled:  cfg.Stores.Official.Enabled,
		PrivateStoreEnabled:   cfg.Stores.Private.Enabled,
		ReleaseCleanupEnabled: cfg.Release.Cleanup.ShouldCleanup(),
		ReleaseKeepLatest:     cfg.Release.Cleanup.KeepLatestCount(),
		Channel:               input.Channel,
		RunnerArch:            host.Arch,
		TargetPlatform:        cfg.Project.Target().Platform(),
	}
}

func mapImageError(err error, target platform.Target) *Error {
	switch {
	case errors.Is(err, imageflow.ErrVersionDowngrade):
		return actionError(CodeVersionDowngradeBlocked, "selected image version is lower than the current application version; set update.allow_downgrade=true only for an intentional rollback", err)
	case errors.Is(err, imageflow.ErrVersionNotFound):
		return actionError(CodeVersionNotFound, "no image version matched the configured channel", err)
	case errors.Is(err, imageflow.ErrPlatformNotFound):
		return actionError(CodePlatformNotFound, fmt.Sprintf("the configured image has no usable %s candidate", target.Platform()), err)
	case errors.Is(err, imageflow.ErrMirrorVerificationFailed):
		return actionError(CodeMirrorVerificationFailed, "mirror image verification failed", err)
	case errors.Is(err, imageflow.ErrDeliveryFailed):
		return actionError(CodeImageCopyFailed, "image delivery failed", err)
	default:
		return actionError(CodeConfigInvalid, "image check failed", err)
	}
}

func mapPublishError(err error) *Error {
	switch {
	case errors.Is(err, publishflow.ErrReleaseAssetMissing):
		return actionError(CodeReleaseAssetMissing, "private publishing requires a confirmed GitHub Release Asset URL and SHA256", err)
	case errors.Is(err, publishflow.ErrPublishStrategyRequired), errors.Is(err, publishflow.ErrStoreDisabled), errors.Is(err, lpkgo.ErrInvalidArgument), errors.Is(err, lpkgo.ErrInvalidConfig):
		return actionError(CodeConfigInvalid, "store publishing configuration is invalid", err)
	case errors.Is(err, lpkgo.ErrUnauthenticated), errors.Is(err, lpkgo.ErrPermissionDenied):
		return actionError(CodeStoreAuthFailed, "store authentication failed", err)
	case errors.Is(err, lpkgo.ErrInvalidManifest), errors.Is(err, lpkgo.ErrUnsupportedFormat), errors.Is(err, lpkgo.ErrIntegrityMismatch):
		return actionError(CodeLPKInvalid, "LPK validation failed before store publishing", err)
	default:
		return actionError(CodeStorePublishFailed, "store publishing failed", err)
	}
}

func validateDependencies(dependencies Dependencies) error {
	if dependencies.Host.OS == "" || dependencies.Host.Arch == "" || dependencies.LoadConfig == nil || dependencies.Inspect == nil || dependencies.SetVersion == nil || dependencies.Build == nil {
		return errors.New("host, loader, inspector, editor, and builder are required")
	}
	return nil
}

func validateWorkflowToolchains(input Input, configured []config.Toolchain) error {
	declared := strings.TrimSpace(input.WorkflowToolchains)
	if declared == "" || len(configured) == 0 {
		return nil
	}
	want := make(map[string]string, len(configured))
	for _, toolchain := range configured {
		want[toolchain.Kind] = toolchain.Version
	}
	got := make(map[string]struct{})
	if declared != "none" {
		for _, kind := range strings.Split(declared, ",") {
			got[strings.TrimSpace(kind)] = struct{}{}
		}
	}
	if len(got) != len(want) {
		return fmt.Errorf("workflow declares %q; config declares %v", declared, sortedToolchainKinds(want))
	}
	for kind := range want {
		if _, found := got[kind]; !found {
			return fmt.Errorf("workflow declares %q; config declares %v", declared, sortedToolchainKinds(want))
		}
	}
	explicitVersions := map[string]string{
		"go": input.WorkflowGoVersion, "node": input.WorkflowNodeVersion, "rust": input.WorkflowRustToolchain,
	}
	for kind, configuredVersion := range want {
		workflowVersion := strings.TrimSpace(explicitVersions[kind])
		if configuredVersion != "" && workflowVersion != "" && configuredVersion != workflowVersion {
			return fmt.Errorf("%s version %q does not match configured version %q", kind, workflowVersion, configuredVersion)
		}
	}
	return nil
}

func sortedToolchainKinds(toolchains map[string]string) []string {
	kinds := make([]string, 0, len(toolchains))
	for kind := range toolchains {
		kinds = append(kinds, kind)
	}
	slices.Sort(kinds)
	return kinds
}

func rollbackVersion(dependencies Dependencies, filename string, change yamledit.Change) {
	if change.Changed && change.Old != "" {
		_, _ = dependencies.SetVersion(filename, change.Old)
	}
}

func resultDirectory(configured, root string) string {
	if configured != "" {
		return configured
	}
	return filepath.Join(root, ".lazycat-action")
}

func writeResult(result *Result, directory string) (resultErr error) {
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return err
	}
	if info, statErr := os.Lstat(absolute); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("result directory %q must not be a symbolic link", absolute)
	} else if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	if err := os.MkdirAll(absolute, 0o700); err != nil {
		return err
	}
	result.ResultFile = filepath.Join(absolute, "result.json")
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(absolute, ".result-*.json")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	defer func() {
		if resultErr != nil {
			_ = os.Remove(temporaryName)
		}
	}()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryName, result.ResultFile)
}

func actionError(code, message string, cause error) *Error {
	return &Error{Code: code, Message: message, Cause: cause}
}

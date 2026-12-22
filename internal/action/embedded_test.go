package action_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ca-x/lazycat-github-action/internal/action"
	actionbuild "github.com/ca-x/lazycat-github-action/internal/build"
	"github.com/ca-x/lazycat-github-action/internal/platform"
	"github.com/ca-x/lazycat-github-action/internal/registry"
	"github.com/ca-x/lazycat-github-action/internal/versioning"
)

type embeddedRegistry struct {
	t           *testing.T
	tag, digest string
}

func (r embeddedRegistry) CandidatesForTarget(_ context.Context, source string, target platform.Target, filters ...registry.TagFilter) ([]versioning.Candidate, error) {
	if source != "ghcr.io/example/reader" || target.Platform() != "linux/arm64" || len(filters) != 1 || filters[0].SemVerRule == nil || filters[0].Include.MatchString("latest") {
		r.t.Fatal("incorrect registry query")
	}
	if r.tag == "missing" {
		return nil, registry.ErrPlatformNotFound
	}
	return []versioning.Candidate{{Tag: "latest"}, {Tag: "9.0.0-rc.1"}, {Tag: "1.0.0"}, {Tag: r.tag, Digest: r.digest}}, nil
}
func (r embeddedRegistry) InspectTarget(_ context.Context, ref string, target platform.Target) (registry.Image, error) {
	if ref != "ghcr.io/example/reader:1.2.3" || target.Platform() != "linux/arm64" {
		r.t.Fatal("unexpected explicit build")
	}
	return registry.Image{Digest: r.digest}, nil
}

func TestEmbeddedImageUpdates(t *testing.T) {
	oldDigest := "sha256:" + strings.Repeat("a", 64)
	newDigest := "sha256:" + strings.Repeat("b", 64)
	const prefix = "FROM ghcr.io/example/reader:"
	const manifest = "services:\n  reader:\n    image: embed:reader\n"
	const cfg = `version: 1
project: {output: dist/app.lpk, target_arch: arm64}
update:
  strategy: publish
  version_source: {type: git, embedded_image: reader}
build:
  toolchains: [{kind: docker}]
  run_buildscript: false
`
	for _, tc := range []struct {
		name, tag, digest, requested, wantErr string
		dry, build, fail, changed             bool
		review, policy                        string
		paused                                bool
	}{
		{name: "older review opted in", review: "1.9.9", policy: "true", tag: "1.10.0", digest: newDigest, build: true, changed: true},
		{name: "same review", review: "1.10.0", policy: "true", tag: "1.10.0", digest: newDigest, paused: true},
		{name: "newer review", review: "1.11.0", policy: "true", tag: "1.10.0", digest: newDigest, paused: true},
		{name: "invalid review", review: "latest", policy: "true", tag: "1.10.0", digest: newDigest, wantErr: action.CodeConfigInvalid},
		{name: "default pauses before discovery", review: "1.9.9", tag: "missing", paused: true},
		{name: "disabled pauses before discovery", review: "1.9.9", policy: "false", tag: "missing", paused: true},
		{name: "schedule", tag: "1.10.0", digest: newDigest, build: true, changed: true},
		{name: "dry-run", tag: "1.10.0", digest: newDigest, dry: true, changed: true},
		{name: "already current", tag: "1.2.3", digest: oldDigest},
		{name: "rollback", tag: "1.10.0", digest: newDigest, build: true, fail: true, wantErr: action.CodeBuildFailed},
		{name: "same version retagged", tag: "1.2.3", digest: newDigest, wantErr: action.CodeConfigInvalid},
		{name: "wrong platform", tag: "missing", wantErr: action.CodePlatformNotFound},
		{name: "older", tag: "1.1.0", digest: newDigest, wantErr: action.CodeVersionDowngradeBlocked},
		{name: "tag on stale commit", requested: "1.10.0", wantErr: action.CodeConfigInvalid},
		{name: "exact tag", requested: "1.2.3", digest: oldDigest, build: true},
		{name: "tag digest drift", requested: "1.2.3", digest: newDigest, wantErr: action.CodeConfigInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			t.Chdir(root)
			original := prefix + "1.2.3@" + oldDigest + "\n"
			candidate := prefix + tc.tag + "@" + tc.digest + "\n"
			settings := cfg
			if tc.review != "" {
				settings += "stores:\n  official:\n    enabled: true\n"
				if tc.policy != "" {
					settings += "    continue_if_newer_version: " + tc.policy + "\n"
				}
			}
			for file, body := range map[string]string{"config.yml": settings, "package.yml": "package: cloud.example.reader\nversion: 1.2.3\n", "lzc-manifest.yml": manifest, "lzc-build.yml": "images:\n  reader: {dockerfile: Dockerfile, builder: local}\n", "Dockerfile": original} {
				if err := os.WriteFile(file, []byte(body), 0644); err != nil {
					t.Fatal(err)
				}
			}
			read := func(file string) string {
				b, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			deps := action.DefaultDependencies(platform.Host{OS: "linux", Arch: "amd64"})
			deps.EmbeddedRegistry = embeddedRegistry{t, tc.tag, tc.digest}
			deps.WaitingReviewVersion = func(context.Context, string) (string, bool, error) {
				return tc.review, tc.review != "", nil
			}
			built := false
			deps.Build = func(_ context.Context, req actionbuild.Request) (actionbuild.Result, error) {
				built = true
				if tc.requested == "" && (read("Dockerfile") != candidate || req.Project.Version != tc.tag || req.Tag != "v"+tc.tag) {
					t.Fatal("building mismatched versions")
				}
				if tc.fail {
					return actionbuild.Result{}, errors.New("failed build")
				}
				return actionbuild.Result{TargetPlatform: "linux/arm64", PackageID: req.Project.PackageID, Path: req.Project.Output}, nil
			}
			input := action.Input{ConfigPath: "config.yml", EventName: "schedule", RefType: "branch", DryRun: tc.dry}
			if tc.requested != "" {
				input.Version = tc.requested
				input.Tag = "v" + tc.requested
				input.EventName = "push"
				input.RefType = "tag"
			}
			if tc.dry {
				input.EventName = "workflow_dispatch"
			}
			got, err := action.Run(t.Context(), input, deps)
			if tc.wantErr != "" {
				var ae *action.Error
				if !errors.As(err, &ae) || ae.Code != tc.wantErr {
					t.Fatalf("want %s; got %v", tc.wantErr, err)
				}
			} else if tc.paused {
				if err != nil || !got.OfficialReviewPending || got.OfficialReviewVersion != tc.review || got.Changed || got.Version != "1.2.3" {
					t.Fatalf("paused result=%+v err=%v", got, err)
				}
			} else if err != nil || got.OfficialReviewPending || got.Changed != tc.changed || got.EmbeddedDockerfile != filepath.Join(root, "Dockerfile") || (tc.changed && got.Version != tc.tag) {
				t.Fatalf("result=%+v err=%v", got, err)
			}
			wantDocker, wantVersion := original, "1.2.3"
			if tc.changed && !tc.dry {
				wantDocker, wantVersion = candidate, tc.tag
			}
			if built != tc.build || read("Dockerfile") != wantDocker || !strings.Contains(read("package.yml"), "version: "+wantVersion) || read("lzc-manifest.yml") != manifest {
				t.Fatalf("unexpected build=%v, pin=%s, package=%s", built, read("Dockerfile"), read("package.yml"))
			}
		})
	}
}

package imagebuild

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ca-x/lazycat-github-action/internal/atomicfile"
	"github.com/ca-x/lazycat-github-action/internal/project"
	"github.com/google/go-containerregistry/pkg/name"
)

// Only transparent, single-instruction Dockerfiles can identify an application's
// version. Never interpret build stages, ARG expansion or arbitrary base images.
var pinnedFrom = regexp.MustCompile(`^FROM ([^\s@]+):([0-9]+\.[0-9]+\.[0-9]+)@(sha256:[a-f0-9]{64})(?:\r?\n)?$`)

type Pin struct {
	Path, Source, Version, Digest string
	original                      string
	mode                          os.FileMode
}

func ReadPin(info project.Info, alias string) (Pin, error) {
	if !slices.Contains(info.ImageRefs, "embed:"+alias) {
		return Pin{}, errors.New("missing embedded image reference")
	}
	configs, err := parseConfig(info.ImageConfig)
	if err != nil {
		return Pin{}, err
	}
	cfg, ok := configs[alias]
	if !ok || cfg.Dockerfile == "" {
		return Pin{}, errors.New("expected file-backed local image")
	}
	path, _, err := resolveBuildPaths(info.Root, cfg)
	if err != nil {
		return Pin{}, err
	}
	if path != filepath.Join(info.Root, cfg.Dockerfile) || strings.ContainsAny(path, "\r\n") {
		return Pin{}, errors.New("expected a non-symlink Dockerfile")
	}
	stat, err := os.Stat(path)
	if err != nil || stat.Size() > 4096 {
		return Pin{}, errors.New("expected a small Dockerfile")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Pin{}, err
	}
	original := string(data)
	m := pinnedFrom.FindStringSubmatch(original)
	if m == nil {
		return Pin{}, errors.New("expected a single pinned FROM")
	}
	if _, err := name.NewRepository(m[1], name.StrictValidation); err != nil {
		return Pin{}, err
	}
	return Pin{Path: path, Source: m[1], Version: m[2], Digest: m[3], original: original, mode: stat.Mode().Perm()}, nil
}

func (p Pin) Update(version, digest string) error {
	next := strings.Replace(p.original, ":"+p.Version+"@"+p.Digest, ":"+version+"@"+digest, 1)
	if !pinnedFrom.MatchString(next) {
		return errors.New("invalid image pin")
	}
	return atomicfile.Replace(p.Path, []byte(next), p.mode)
}

func (p Pin) Restore() error { return atomicfile.Replace(p.Path, []byte(p.original), p.mode) }

package delivery

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

type CNB struct {
	Registry, Slug, Token string
}

var cnbSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(/[a-z0-9][a-z0-9._-]*)+$`)

func (c CNB) deliver(ctx context.Context, req Request) (Result, error) {
	host := strings.TrimSpace(c.Registry)
	if host == "" {
		host = "docker.cnb.cool"
	}
	slug := strings.ToLower(strings.TrimSpace(c.Slug))
	if !cnbSlug.MatchString(slug) {
		return Result{}, errors.New("CNB_REPO_SLUG_LOWERCASE must be a CNB group/repository path")
	}
	if suffix := req.Image.Delivery.CNBImage; suffix != "" {
		slug += "/" + suffix
	}
	dest, err := name.NewTag(host+"/"+slug+":"+req.Tag, name.StrictValidation)
	if err != nil || dest.RegistryStr() != host || dest.RepositoryStr() != slug {
		return Result{}, errors.New("invalid CNB_DOCKER_REGISTRY, repository or tag")
	}
	digest, err := normalizedDigest(req.SourceDigest)
	if err != nil {
		return Result{}, err
	}
	result := Result{Mode: "cnb", RuntimeRef: dest.Name() + "@" + digest}
	result.DeliveryChanged = result.RuntimeRef != req.CurrentRef
	if req.Mutable {
		baseline := req.CurrentDigest
		if baseline == "" {
			_, baseline, _ = strings.Cut(req.CurrentRef, "@")
		}
		if baseline != "" {
			result.CurrentDigest, err = normalizedDigest(baseline)
			if err != nil {
				return Result{}, fmt.Errorf("current digest: %w", err)
			}
			result.DigestChanged = result.CurrentDigest != digest
		}
	}
	if req.DryRun || !result.DeliveryChanged {
		return result, nil
	}
	token := strings.TrimSpace(c.Token)
	if token == "" {
		return Result{}, errors.New("CNB_TOKEN is required to copy images to CNB")
	}
	src, err := name.ParseReference(req.SourceRef)
	if err != nil {
		return Result{}, fmt.Errorf("parse CNB copy source: %w", err)
	}
	// Discovery selected the platform manifest. Fetch it by digest even if the tag moves.
	img, err := remote.Image(src.Context().Digest(digest), remote.WithContext(ctx), remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return Result{}, fmt.Errorf("read CNB copy source: %w", err)
	}
	opts := []remote.Option{remote.WithContext(ctx), remote.WithAuth(&authn.Basic{Username: "cnb", Password: token})}
	if err := remote.Write(dest, img, opts...); err != nil {
		return Result{}, fmt.Errorf("push CNB image %s: %w", dest, err)
	}
	desc, err := remote.Head(dest, opts...)
	if err != nil {
		return Result{}, fmt.Errorf("verify CNB image %s: %w", dest, err)
	}
	if desc.Digest.String() != digest {
		return Result{}, fmt.Errorf("CNB image %s digest %s does not match %s", dest, desc.Digest, digest)
	}
	result.Copied = true
	return result, nil
}

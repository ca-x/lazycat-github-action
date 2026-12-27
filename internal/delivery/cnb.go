package delivery

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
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
		return Result{}, &cnbError{detail: "CNB_REPO_SLUG_LOWERCASE must be a CNB group/repository path"}
	}
	if suffix := req.Image.Delivery.CNBImage; suffix != "" {
		slug += "/" + suffix
	}
	dest, err := name.NewTag(host+"/"+slug+":"+req.Tag, name.StrictValidation)
	if err != nil || dest.RegistryStr() != host || dest.RepositoryStr() != slug {
		return Result{}, &cnbError{detail: "invalid CNB_DOCKER_REGISTRY, repository or tag"}
	}
	digest, err := normalizedDigest(req.SourceDigest)
	if err != nil {
		return Result{}, &cnbError{detail: "invalid CNB source digest", cause: err}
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
				return Result{}, &cnbError{detail: "invalid current CNB digest", cause: err}
			}
			result.DigestChanged = result.CurrentDigest != digest
		}
	}
	if req.DryRun || !result.DeliveryChanged {
		return result, nil
	}
	token := strings.TrimSpace(c.Token)
	if token == "" {
		return Result{}, &cnbError{detail: "missing CNB_TOKEN"}
	}
	src, err := name.ParseReference(req.SourceRef)
	if err != nil {
		return Result{}, &cnbError{detail: "invalid CNB copy source", cause: err}
	}
	// Discovery selected the platform manifest. Fetch it by digest even if the tag moves.
	img, err := remote.Image(src.Context().Digest(digest), remote.WithContext(ctx), remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return Result{}, cnbFailure("CNB source read failed", err)
	}
	opts := []remote.Option{
		remote.WithContext(ctx),
		remote.WithAuth(&authn.Basic{Username: "cnb", Password: token}),
		remote.WithTransport(newCNBUploadTransport(remote.DefaultTransport, host)),
	}
	if err := remote.Write(dest, img, opts...); err != nil {
		return Result{}, cnbFailure("CNB push failed", err)
	}
	desc, err := remote.Head(dest, opts...)
	if err != nil {
		return Result{}, cnbFailure("CNB verification failed", err)
	}
	if desc.Digest.String() != digest {
		return Result{}, &cnbError{detail: "CNB tag digest does not match the selected source digest"}
	}
	result.Copied = true
	return result, nil
}

// Registry errors can include signed upload URLs and arbitrary response bodies.
// Keep the cause for errors.Is/As but expose only the stage and safe metadata.
type cnbError struct {
	detail  string
	cause   error
	restart bool
}

func (e *cnbError) Temporary() bool           { return e.restart }
func (e *cnbError) Error() string             { return e.detail }
func (e *cnbError) PublicErrorDetail() string { return e.detail }
func (e *cnbError) Unwrap() error             { return e.cause }

func cnbFailure(stage string, err error) *cnbError {
	var known *cnbError
	var registryErr *transport.Error
	var networkErr net.Error
	switch {
	case errors.As(err, &known):
		return known
	case errors.As(err, &registryErr):
		method := ""
		if req := registryErr.Request; req != nil {
			// remote.Write fetches missing source layers lazily during the push.
			if req.Method == http.MethodGet && req.URL != nil && strings.Contains(req.URL.Path, "/blobs/") {
				stage = "CNB source layer read failed"
			}
			method = req.Method + " "
		}
		stage += fmt.Sprintf(": %sHTTP %d", method, registryErr.StatusCode)
	case errors.Is(err, context.Canceled):
		stage += ": canceled"
	case errors.As(err, &networkErr) && networkErr.Timeout():
		stage += ": timeout"
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		stage += ": interrupted stream"
	case errors.As(err, &networkErr):
		stage += ": network error"
	}
	return &cnbError{detail: stage, cause: err}
}

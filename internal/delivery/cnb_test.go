package delivery_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ca-x/lazycat-github-action/internal/config"
	"github.com/ca-x/lazycat-github-action/internal/delivery"
	"github.com/ca-x/lazycat-github-action/internal/diagnostic"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

func TestCNBCopy(t *testing.T) {
	source := httptest.NewServer(registry.New())
	defer source.Close()
	dest := httptest.NewServer(registry.New())
	defer dest.Close()
	img, err := random.Image(128, 2)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := img.Digest()
	if err != nil {
		t.Fatal(err)
	}
	ref, err := name.NewTag(strings.TrimPrefix(source.URL, "http://") + "/org/source:latest")
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(ref, img); err != nil {
		t.Fatal(err)
	}
	r := delivery.Resolver{CNB: delivery.CNB{Slug: "Team/App"}}
	req := delivery.Request{Image: config.Image{Delivery: config.Delivery{Mode: "cnb"}}, Tag: "latest", SourceRef: ref.Name(), SourceDigest: digest.String(), DryRun: true, Mutable: true}
	plan, err := r.Deliver(t.Context(), req)
	if err != nil || plan.Copied || plan.RuntimeRef != "docker.cnb.cool/team/app:latest@"+digest.String() {
		t.Fatalf("plan %+v %v", plan, err)
	}
	req.DryRun = false
	r.CNB.Registry = strings.TrimPrefix(dest.URL, "http://")
	req.Image.Delivery.CNBImage = "web"
	if _, err := r.Deliver(t.Context(), req); err == nil || !strings.Contains(err.Error(), "CNB_TOKEN") {
		t.Fatalf("missing token: %v", err)
	}
	r.CNB.Token = "test"
	req.CurrentDigest = "sha256:" + strings.Repeat("0", 64)
	got, err := r.Deliver(t.Context(), req)
	if err != nil || !got.Copied || !got.DigestChanged || got.RuntimeRef != r.CNB.Registry+"/team/app/web:latest@"+digest.String() {
		t.Fatalf("copy %+v %v", got, err)
	}
	req.CurrentRef = got.RuntimeRef
	req.CurrentDigest = req.SourceDigest
	r.CNB.Token = ""
	again, err := r.Deliver(t.Context(), req)
	if err != nil || again.Copied || again.DigestChanged || again.DeliveryChanged {
		t.Fatalf("repeat %+v %v", again, err)
	}
}

func TestCNBCopyLargeLayerThroughBoundedRequests(t *testing.T) {
	const limit = 4 << 20
	source := httptest.NewServer(registry.New())
	defer source.Close()
	backend := registry.New()
	var chunks, oversized, manifests atomic.Int32
	var rejectLast, expireOnce atomic.Bool
	var expired atomic.Value
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/uploads/") {
			expired.Store(r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodPatch {
			if r.ContentLength < 0 || r.ContentLength > limit {
				oversized.Add(1)
				http.Error(w, "layer request too large", http.StatusRequestEntityTooLarge)
				return
			}
			if r.Header.Get("Content-Range") != "" {
				if expireOnce.Swap(false) {
					w.WriteHeader(http.StatusGatewayTimeout)
					return
				}
				if previous := expired.Load(); previous != nil && (r.URL.Path == previous || r.ContentLength > limit/2) {
					t.Error("reused expired session or failed to lower the ceiling")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				chunks.Add(1)
				if rejectLast.Load() && r.ContentLength < limit {
					http.Error(w, "sensitive response body", http.StatusForbidden)
					return
				}
			}
		}
		if r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/manifests/") {
			manifests.Add(1)
		}
		backend.ServeHTTP(w, r)
	}))
	defer dest.Close()

	data := make([]byte, 2*limit+10)
	copy(data[2*limit:], "last chunk")
	img, err := mutate.AppendLayers(empty.Image, static.NewLayer(data, types.OCIUncompressedLayer))
	if err != nil {
		t.Fatal(err)
	}
	ref, err := name.NewTag(strings.TrimPrefix(source.URL, "http://") + "/org/source:1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(ref, img); err != nil {
		t.Fatal(err)
	}
	hash, err := img.Digest()
	if err != nil {
		t.Fatal(err)
	}
	r := delivery.Resolver{CNB: delivery.CNB{Registry: strings.TrimPrefix(dest.URL, "http://"), Slug: "team/app", Token: "test"}}
	req := delivery.Request{
		Image: config.Image{Delivery: config.Delivery{Mode: "cnb"}},
		Tag:   ref.TagStr(), SourceRef: ref.Name(), SourceDigest: hash.String(),
	}
	rejectLast.Store(true)
	got, err := r.Deliver(t.Context(), req)
	if err == nil || err.Error() != "CNB push failed: PATCH HTTP 403" || got.Copied || manifests.Load() != 0 {
		t.Fatalf("rejected chunk: copy %+v, manifests=%d, err=%v", got, manifests.Load(), err)
	}
	// Retry a fresh delivery: rediscover the 4 MiB limit, then lose the
	// session. The next POST must start at byte zero with a 2 MiB ceiling.
	rejectLast.Store(false)
	expireOnce.Store(true)
	chunks.Store(0)
	got, err = r.Deliver(t.Context(), req)
	if err != nil || !got.Copied || !strings.HasSuffix(got.RuntimeRef, "@"+hash.String()) || expired.Load() == nil || oversized.Load() != 2 || chunks.Load() != 5 || manifests.Load() != 1 {
		t.Fatalf("copy %+v, oversized=%d chunks=%d, err=%v", got, oversized.Load(), chunks.Load(), err)
	}
}

func TestCNBPublicDiagnostics(t *testing.T) {
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/" {
			return
		}
		http.Error(w, "sensitive response body", http.StatusForbidden)
	}))
	defer source.Close()
	req := delivery.Request{
		Image: config.Image{Delivery: config.Delivery{Mode: "cnb"}}, Tag: "latest",
		SourceRef: strings.TrimPrefix(source.URL, "http://") + "/org/source:latest", SourceDigest: digest("a"),
	}
	for _, tc := range []struct {
		cnb  delivery.CNB
		want string
	}{
		{delivery.CNB{}, "CNB_REPO_SLUG_LOWERCASE"},
		{delivery.CNB{Slug: "team/app"}, "CNB_TOKEN"},
		{delivery.CNB{Slug: "team/app", Token: "sensitive value"}, "CNB source read failed: GET HTTP 403"},
	} {
		_, err := (delivery.Resolver{CNB: tc.cnb}).Deliver(t.Context(), req)
		var public interface{ PublicErrorDetail() string }
		if !errors.As(err, &public) {
			t.Errorf("missing public detail for %q", tc.want)
			continue
		}
		detail := diagnostic.SafeDetail(public.PublicErrorDetail())
		if !strings.Contains(detail, tc.want) || strings.Contains(detail, "sensitive") || strings.Contains(detail, "org/source") {
			t.Errorf("unexpected detail %q; want %q", detail, tc.want)
		}
	}
}

package delivery_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ca-x/lazycat-github-action/internal/config"
	"github.com/ca-x/lazycat-github-action/internal/delivery"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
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

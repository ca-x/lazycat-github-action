package imageflow_test

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ca-x/lazycat-github-action/internal/config"
	"github.com/ca-x/lazycat-github-action/internal/delivery"
	"github.com/ca-x/lazycat-github-action/internal/imageflow"
	"github.com/ca-x/lazycat-github-action/internal/project"
	"github.com/ca-x/lazycat-github-action/internal/registry"
	"github.com/google/go-containerregistry/pkg/name"
	server "github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

func TestCNBSharedRepository(t *testing.T) {
	src := httptest.NewServer(server.New())
	defer src.Close()
	dst := httptest.NewServer(server.New())
	defer dst.Close()
	host := strings.TrimPrefix(dst.URL, "http://")
	cfg := imageConfig()
	var expected []string
	for i := range cfg.Images {
		entry := &cfg.Images[i]
		entry.Source = strings.TrimPrefix(src.URL, "http://") + "/upstream/" + entry.ID
		entry.Delivery = config.Delivery{Mode: "cnb", CNBImage: entry.ID}
		ref, err := name.NewTag(entry.Source + ":2.0.0")
		if err != nil {
			t.Fatal(err)
		}
		img, err := random.Image(256, 1)
		if err != nil {
			t.Fatal(err)
		}
		meta, err := img.ConfigFile()
		if err != nil {
			t.Fatal(err)
		}
		meta.OS = "linux"
		meta.Architecture = "amd64"
		img, err = mutate.ConfigFile(img, meta)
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
		expected = append(expected, host+"/team/app/"+entry.ID+":2.0.0@"+hash.String(), ref.Name())
	}
	path := filepath.Join(t.TempDir(), "manifest.yml")
	if err := os.WriteFile(path, []byte("services:\n  web:\n    image: old/web:1\n  db:\n    image: old/db:1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	flow := imageflow.Flow{Registry: registry.New(), Deliverer: delivery.Resolver{CNB: delivery.CNB{Registry: host, Slug: "team/app", Token: "test"}}}
	req := imageflow.Request{Config: cfg, Project: project.Info{ManifestFile: path, Version: "1.0.0"}}
	got, err := flow.Check(t.Context(), req)
	if err != nil || !got.Changed || got.Version != "2.0.0" {
		t.Fatalf("first check %+v %v", got, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range expected {
		if !strings.Contains(string(data), ref) {
			t.Fatalf("missing %q in %s", ref, data)
		}
	}
	req.Project.Version = got.Version
	got, err = flow.Check(t.Context(), req)
	if err != nil || got.Changed {
		t.Fatalf("repeat check %+v %v", got, err)
	}
}

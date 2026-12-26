package imageflow_test

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ca-x/lazycat-github-action/internal/delivery"
	"github.com/ca-x/lazycat-github-action/internal/imageflow"
	"github.com/ca-x/lazycat-github-action/internal/project"
	"github.com/ca-x/lazycat-github-action/internal/registry"
	"github.com/google/go-containerregistry/pkg/name"
	server "github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

func TestSharedImageDiscovery(t *testing.T) {
	var queries, requests atomic.Int32
	reg := server.New(server.Logger(log.New(io.Discard, "", 0)))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if strings.HasSuffix(r.URL.Path, "/tags/list") {
			queries.Add(1)
		}
		reg.ServeHTTP(w, r)
	}))
	defer srv.Close()
	repo, err := name.NewRepository(strings.TrimPrefix(srv.URL, "http://")+"/acme/shared", name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	img, err := mutate.ConfigFile(empty.Image, &v1.ConfigFile{Architecture: "amd64", OS: "linux"})
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(repo.Tag("v2.0.0"), img); err != nil {
		t.Fatal(err)
	}
	flow := imageflow.Flow{Registry: registry.New(), Deliverer: delivery.Resolver{}}
	cfg := imageConfig()
	base := cfg.Images[1]
	cfg.Images = nil
	var manifest strings.Builder
	manifest.WriteString("services:\n")
	for i := range 100 {
		im := base
		im.Source = repo.Name()
		im.ID = fmt.Sprintf("worker%d", i)
		im.Service = im.ID
		cfg.Images = append(cfg.Images, im)
		fmt.Fprintf(&manifest, "  %s:\n    image: %s:v1.0.0\n", im.ID, im.Source)
	}
	cfg.Update.VersionSource.Image = cfg.Images[0].ID
	path := filepath.Join(t.TempDir(), "manifest.yml")
	if err := os.WriteFile(path, []byte(manifest.String()), 0600); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int32{1, 2} {
		if want == 2 {
			cfg.Images[1].MaxMatchingTags = 5
		}
		queries.Store(0)
		requests.Store(0)
		started := time.Now()
		result, err := flow.Check(t.Context(), imageflow.Request{Config: cfg, Project: project.Info{ManifestFile: path, Version: "1.0.0"}, DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("services=%d filters=%d tag_lists=%d http_requests=%d duration=%s", len(result.Images), want, queries.Load(), requests.Load(), time.Since(started))
		if queries.Load() != want || len(result.Images) != 100 || result.Version != "2.0.0" || !result.Changed {
			t.Errorf("want %d independent queries and all 100 targets updated", want)
		}
	}
}

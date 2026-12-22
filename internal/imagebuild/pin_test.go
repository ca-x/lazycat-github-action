package imagebuild

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ca-x/lazycat-github-action/internal/project"
)

func TestPinRejectsAmbiguousInputs(t *testing.T) {
	root := t.TempDir()
	pinned := "FROM ghcr.io/example/app:1.2.3@sha256:" + strings.Repeat("a", 64) + "\n"
	file := filepath.Join(root, "Dockerfile")
	info := project.Info{Root: root, ImageConfig: map[string]string{"app": "Dockerfile"}, ImageRefs: []string{"embed:app"}}
	for _, invalid := range []string{"FROM ghcr.io/example/app:1.2.3\n", pinned + "RUN make\n", pinned + pinned, "ARG BASE\nFROM ${BASE}\n", strings.Replace(pinned, "1.2.3", "latest", 1)} {
		if err := os.WriteFile(file, []byte(invalid), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadPin(info, "app"); err == nil {
			t.Fatalf("accepted %q", invalid)
		}
	}
	if err := os.WriteFile(file, []byte(pinned), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	info.ImageConfig = map[string]string{"app": "link"}
	if _, err := ReadPin(info, "app"); err == nil {
		t.Fatal("accepted symlink")
	}
	info.ImageConfig = map[string]string{"app": "Dockerfile"}
	info.ImageRefs = []string{"embed:other"}
	if _, err := ReadPin(info, "app"); err == nil {
		t.Fatal("accepted unused alias")
	}
}

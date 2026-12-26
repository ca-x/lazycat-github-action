package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ca-x/lazycat-github-action/internal/config"
)

func fixture(t *testing.T, name string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../testdata/"+name)); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
}

func execute(t *testing.T, want int, env map[string]string, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	code := run(args, func(k string) string { return env[k] }, &out, &stderr)
	if code != want {
		t.Fatalf("args=%v code=%d want=%d stdout=%s stderr=%s", args, code, want, &out, &stderr)
	}
	return out.String() + stderr.String()
}

func read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
func absent(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected %s: %v", path, err)
		}
	}
}

func TestSourceProjectLocalLifecycle(t *testing.T) {
	fixture(t, "static-app")
	if err := os.Remove(config.DefaultPath); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"LAZYCAT_LANGUAGE": "zh-CN", "INPUT_OPERATION": "publish-official", "INPUT_VERSION": "7.7.7", "LAZYCAT_RESUME_DIGEST": "ignore", "GITHUB_STEP_SUMMARY": "summary", "GITHUB_OUTPUT": "outputs"}
	original := read(t, "package.yml")
	if got := execute(t, 1, env, "doctor"); !strings.Contains(got, "lazycat-action init") {
		t.Fatal(got)
	}
	for _, cmd := range []string{"doctor", "plan"} {
		if got := execute(t, 0, env, cmd, "--config", ":source"); !strings.Contains(got, "linux/amd64") || strings.Contains(got, "7.7.7") {
			t.Fatal(got)
		}
	}
	absent(t, config.DefaultPath, "dist", ".lazycat-action", "outputs", "summary")
	execute(t, 0, env, "init")
	execute(t, 1, env, "init")
	if read(t, config.DefaultPath) != config.SourceTemplate {
		t.Fatal("init did not persist source defaults")
	}
	if got := execute(t, 0, env, "build"); !strings.Contains(got, "LPK 已构建并校验") || !strings.Contains(got, "dist/application.lpk") {
		t.Fatal(got)
	}
	if len(read(t, "dist/application.lpk")) == 0 || read(t, "package.yml") != original {
		t.Fatal("missing LPK or modified package")
	}
	absent(t, "outputs", "summary")
	if got := execute(t, 0, env, "explain", "build_failed"); !strings.Contains(got, "构建脚本") {
		t.Fatal(got)
	}
	execute(t, 2, env, "explain", "UNKNOWN")
	execute(t, 2, env, "plan", "--lang", "invalid")
}

func TestSourceDefaultsRejectAmbiguousProjects(t *testing.T) {
	t.Run("services", func(t *testing.T) {
		fixture(t, "image-app")
		execute(t, 0, nil, "doctor")
		data := strings.Replace(read(t, config.DefaultPath), "service: web", "service: nonexistent", 1)
		if err := os.WriteFile(config.DefaultPath, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if got := execute(t, 1, nil, "doctor"); !strings.Contains(got, "images[].target") {
			t.Fatal(got)
		}
		if got := execute(t, 1, nil, "plan", "--config", ":source"); !strings.Contains(got, "explicit configuration") {
			t.Fatal(got)
		}
	})
	t.Run("output within content", func(t *testing.T) {
		fixture(t, "static-app")
		if err := os.WriteFile("lzc-build.yml", []byte("contentdir: dist\n"), 0600); err != nil {
			t.Fatal(err)
		}
		execute(t, 1, nil, "plan", "--config", ":source")
	})
	t.Run("symlink", func(t *testing.T) {
		fixture(t, "contrib-exec")
		execute(t, 1, nil, "doctor", "--config", ":source") // this upstream fixture uses a four-part version
		data := strings.Replace(read(t, "package.yml"), "2026.07.08.0050", "1.2.3", 1)
		if err := os.WriteFile("package.yml", []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		dest := t.TempDir()
		if err := os.Symlink(dest, ".github"); err != nil {
			t.Fatal(err)
		}
		execute(t, 0, nil, "doctor", "--config", ":source")
		execute(t, 1, nil, "init")
		absent(t, filepath.Join(dest, "lazycat-action.yml"))
	})
}

func output(t *testing.T, file, key string) string {
	t.Helper()
	_, tail, ok := strings.Cut(read(t, file), key+"<<")
	if !ok {
		t.Fatalf("missing %s", key)
	}
	_, tail, _ = strings.Cut(tail, "\n")
	value, _, _ := strings.Cut(tail, "\n")
	return value
}

func TestGitHubDryRunAndDiagnostics(t *testing.T) {
	fixture(t, "static-app")
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	env := map[string]string{"INPUT_DRY_RUN": "true", "INPUT_VERSION": "1.2.4", "GITHUB_ACTIONS": "true", "GITHUB_OUTPUT": "outputs", "GITHUB_STEP_SUMMARY": "summary", "LAZYCAT_LANGUAGE": "zh-CN", "LAZYCAT_DEFER_BUILD": "true"}
	original := read(t, "package.yml")
	execute(t, 0, env)
	absent(t, "dist", ".lazycat-action")
	path := output(t, "outputs", "result-file")
	if filepath.Dir(filepath.Dir(path)) != tmp || !strings.Contains(read(t, path), `"dryRun":true`) || output(t, "outputs", "plan-digest") != "" {
		t.Fatal(path)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("unexpected permissions: %v %v", info, err)
	}
	if !strings.Contains(read(t, "summary"), "1.2.3 → 1.2.4") || read(t, "package.yml") != original {
		t.Fatal("preview changed project or lost version delta")
	}
	if err := os.WriteFile(config.DefaultPath, []byte("version: 1\nupdate: [private-value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got := execute(t, 1, env)
	if !strings.Contains(got, "::error title=LazyCat CONFIG_INVALID") || !strings.Contains(got, "yaml: line") || !strings.Contains(read(t, "summary"), "执行失败") || strings.Contains(got, "private-value") {
		t.Fatal(got)
	}
}

func TestDeferredBuildHandoff(t *testing.T) {
	fixture(t, "static-app")
	const path = ".lazycat-action/result.json"
	env := map[string]string{"INPUT_VERSION": "1.2.4", "LAZYCAT_DEFER_BUILD": "true", "GITHUB_OUTPUT": "outputs", "SOURCE_DATE_EPOCH": "1783641600"}
	execute(t, 0, env)
	absent(t, "dist")
	digest := output(t, "outputs", "plan-digest")
	if len(digest) != 64 || output(t, "outputs", "lpk-path") != "" {
		t.Fatal(digest)
	}
	delete(env, "LAZYCAT_DEFER_BUILD")
	env["LAZYCAT_RESUME_DIGEST"] = digest
	env["INPUT_OPERATION"] = "build"
	env["GITHUB_OUTPUT"] = "final"
	for _, file := range []string{path, "lzc-manifest.yml", "package.yml", "lzc-build.yml"} {
		data := read(t, file)
		if err := os.WriteFile(file, []byte(data+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		execute(t, 1, env)
		absent(t, "dist")
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	execute(t, 0, env)
	if len(output(t, "final", "sha256")) != 64 || output(t, "final", "plan-digest") != "" || len(read(t, "dist/app.lpk")) == 0 {
		t.Fatal(read(t, "final"))
	}
	execute(t, 1, env) // completed plans cannot be replayed
}

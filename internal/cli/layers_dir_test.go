package cli

import (
	"bytes"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
)

func TestLayersDirectoryIsolationAndCapture(t *testing.T) {
	root := t.TempDir()
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "Test", "GIT_AUTHOR_EMAIL": "test@example.invalid", "GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.invalid"} {
		t.Setenv(k, v)
	}
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s: %v", args, data, err)
		}
		return strings.TrimSpace(string(data))
	}
	git(root, "init", "-q")
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"layers", "vendor/a/patches", "vendor/b/layers"} {
		base := filepath.Join(root, dir, "0001-base")
		write(filepath.Join(base, "layer.toml"), "[vcs]\ncommit-msg = \"Base\"\n[[operation]]\n[operation.overlay]\ndirectory = \"overlay\"\n")
		write(filepath.Join(base, "overlay", "value"), dir+"\n")
	}
	t.Chdir(root)
	run := func(args ...string) string {
		t.Helper()
		var out, errout bytes.Buffer
		if err := Run(t.Context(), args, log.New(&errout, "", 0), os.Getwd, func() string { return "test" }, kong.Writers(&out, &errout)); err != nil {
			t.Fatalf("Run(%v): %v\n%s", args, err, errout.String())
		}
		return strings.TrimSpace(out.String())
	}
	// Invalid explicit input must not create state or fall back to root/layers.
	var out, errout bytes.Buffer
	if err := Run(t.Context(), []string{"--layers-dir", "missing", "projection", "create", "source"}, log.New(&errout, "", 0), os.Getwd, func() string { return "test" }, kong.Writers(&out, &errout)); err == nil {
		t.Fatal("missing layers directory accepted")
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "layerctl")); !os.IsNotExist(err) {
		t.Fatalf("invalid input created state: %v", err)
	}
	defaultWork := run("projection", "create", "source")
	aWork := run("--layers-dir", "vendor/a/patches", "projection", "create", "source")
	bWork := run("--layers-dir", "vendor/b/layers", "projection", "create", "source")
	if aWork == bWork || aWork == defaultWork {
		t.Fatal("definition directories share a workspace")
	}
	for _, check := range []struct{ work, want string }{{defaultWork, "layers\n"}, {aWork, "vendor/a/patches\n"}, {bWork, "vendor/b/layers\n"}} {
		got, err := os.ReadFile(filepath.Join(check.work, "value"))
		if err != nil || string(got) != check.want {
			t.Fatalf("workspace content %q %v, want %q", got, err, check.want)
		}
	}
	// Explicit selection of the default must address the existing legacy record.
	if got := run("--layers-dir", "layers", "projection", "path", "source"); got != defaultWork {
		t.Fatalf("default alias: %s != %s", got, defaultWork)
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "layerctl", "compositions", "source", "record.json")); err != nil {
		t.Fatal(err)
	}
	// Without a flag, each project root and its subdirectories discover the
	// nearest layers directory rather than the enclosing repository default.
	for _, project := range []struct{ dir, work string }{{"vendor/b", bWork}} {
		projectRoot := filepath.Join(root, project.dir)
		t.Chdir(projectRoot)
		if got := run("projection", "path", "source"); got != project.work {
			t.Fatalf("project discovery: %s", got)
		}
		child := filepath.Join(projectRoot, "subdir")
		if err := os.Mkdir(child, 0755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(child)
		if got := run("projection", "path", "source"); got != project.work {
			t.Fatalf("subdirectory discovery: %s", got)
		}
		// Explicit selection still overrides the nearest project's directory.
		if got := run("--layers-dir", filepath.Join(root, "vendor/a/patches"), "projection", "path", "source"); got != aWork {
			t.Fatalf("override: %s", got)
		}
	}
	t.Chdir(root)
	// A symlinked default directory also retains the legacy namespace.
	if err := os.Rename(filepath.Join(root, "layers"), filepath.Join(root, "canonical")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("canonical", filepath.Join(root, "layers")); err != nil {
		t.Fatal(err)
	}
	if got := run("--layers-dir", "canonical", "projection", "path", "source"); got != defaultWork {
		t.Fatalf("symlink default alias: %s", got)
	}
	// Relative flag values resolve against the invocation directory.
	if err := os.Mkdir(filepath.Join(root, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(root, "sub"))
	if got := run("--layers-dir", "../vendor/a/patches", "projection", "path", "source"); got != aWork {
		t.Fatalf("subdirectory invocation: %s", got)
	}
	t.Chdir(root)
	// Capturing and refreshing must write to the selected path, even when it
	// is not named layers, and must leave other definitions untouched.
	write(filepath.Join(aWork, "new"), "first\n")
	git(aWork, "add", "-A")
	git(aWork, "commit", "-qm", "Add new")
	run("--layers-dir", "vendor/a/patches", "layer", "add", "0002-feature", "--from", "source")
	captured := filepath.Join(root, "vendor/a/patches/0002-feature/layer.toml")
	if _, err := os.Stat(captured); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "layers/0002-feature")); !os.IsNotExist(err) {
		t.Fatalf("capture wrote to default layers: %v", err)
	}
	refreshed := run("--layers-dir", "vendor/a/patches", "projection", "create", "refresh")
	write(filepath.Join(refreshed, "new"), "second\n")
	git(refreshed, "add", "-A")
	git(refreshed, "commit", "-qm", "Adjust new")
	run("--layers-dir", "vendor/a/patches", "layer", "refresh", "0002-feature", "--from", "refresh")
	run("--layers-dir", "vendor/a/patches", "check")
	final := run("--layers-dir", "vendor/a/patches", "projection", "create", "final")
	data, err := os.ReadFile(filepath.Join(final, "new"))
	if err != nil || string(data) != "second\n" {
		t.Fatalf("refreshed content: %q, %v", data, err)
	}
	if got := run("--layers-dir", "vendor/b/layers", "projection", "path", "source"); got != bWork {
		t.Fatalf("other definition changed: %s", got)
	}
	// Both location aliases share state; delete through the default flag.
	run("--layers-dir", "layers", "projection", "delete", "source")
	if _, err := os.Stat(defaultWork); !os.IsNotExist(err) {
		t.Fatalf("default deletion did not remove workspace: %v", err)
	}
}

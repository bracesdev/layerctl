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

func TestStandaloneProjectsAndCallerIndependentState(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	t.Setenv("XDG_STATE_HOME", state)
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "Test", "GIT_AUTHOR_EMAIL": "test@example.invalid", "GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.invalid"} {
		t.Setenv(k, v)
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s %v", args, data, err)
		}
	}
	makeProject := func(name string) string {
		p := filepath.Join(root, name)
		base := filepath.Join(p, "layers/0001-base")
		write(filepath.Join(base, "layer.toml"), "[vcs]\ncommit-msg=\"base\"\n[[operation]]\n[operation.overlay]\ndirectory=\"overlay\"\n")
		write(filepath.Join(base, "overlay/value"), name)
		return p
	}
	a, b := makeProject("standalone-a"), makeProject("standalone-b")
	gitProject := makeProject("with-git")
	git(gitProject, "init", "-q")
	unrelated := filepath.Join(root, "unrelated")
	if err := os.Mkdir(unrelated, 0755); err != nil {
		t.Fatal(err)
	}
	git(unrelated, "init", "-q")
	run := func(args ...string) string {
		t.Helper()
		var out, errout bytes.Buffer
		if err := Run(t.Context(), args, log.New(&errout, "", 0), os.Getwd, func() string { return "test" }, kong.Writers(&out, &errout)); err != nil {
			t.Fatalf("Run %v: %v %s", args, err, errout.String())
		}
		return strings.TrimSpace(out.String())
	}
	t.Chdir(a)
	run("graph")
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatalf("graph created state: %v", err)
	}
	aWork := run("projection", "create", "source")
	t.Chdir(b)
	bWork := run("projection", "create", "source")
	if aWork == bWork {
		t.Fatal("standalone projects share state")
	}
	t.Chdir(gitProject)
	gitWork := run("projection", "create", "source")
	// Selecting standalone definitions from unrelated Git must retain standalone state.
	t.Chdir(unrelated)
	if got := run("--layers-dir", filepath.Join(a, "layers"), "projection", "path", "source"); got != aWork {
		t.Fatalf("standalone registry changed: %s", got)
	}
	// Selecting Git-owned definitions from outside Git must retain Git-owned state.
	t.Chdir(b)
	if got := run("--layers-dir", filepath.Join(gitProject, "layers"), "projection", "path", "source"); got != gitWork {
		t.Fatalf("Git registry changed: %s", got)
	}
	// Alias the layers directory; its canonical path must identify the same state.
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(filepath.Join(a, "layers"), alias); err != nil {
		t.Fatal(err)
	}
	if got := run("--layers-dir", alias, "projection", "path", "source"); got != aWork {
		t.Fatalf("symlink registry changed: %s", got)
	}
	// Discovery from within a generated checkout crosses its .git boundary.
	// A nested Git directory models a generated checkout inside the project.
	child := filepath.Join(a, "work")
	if err := os.Mkdir(child, 0755); err != nil {
		t.Fatal(err)
	}
	git(child, "init", "-q")
	t.Chdir(child)
	if got := run("projection", "path", "source"); got != aWork {
		t.Fatalf("nested Git boundary blocked discovery: %s", got)
	}
	t.Chdir(a)
	run("check")
	if _, err := os.Stat(filepath.Join(a, ".git")); !os.IsNotExist(err) {
		t.Fatalf("standalone project acquired Git metadata: %v", err)
	}
	if _, err := os.Stat(filepath.Join(b, ".git")); !os.IsNotExist(err) {
		t.Fatalf("standalone project acquired Git metadata: %v", err)
	}
}

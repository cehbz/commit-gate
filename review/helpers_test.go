package review_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cehbz/commit-gate/internal/testenv"
	"github.com/cehbz/commit-gate/review"
)

func TestMain(m *testing.M) {
	testenv.ClearCallerRepo()
	os.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	os.Exit(m.Run())
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// write puts files, path to content, into dir and stages them.
func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", "-A")
}

// repo is a new repository whose first commit holds files.
func repo(t *testing.T, files map[string]string) string {
	t.Helper()
	d := t.TempDir()
	git(t, d, "init", "-q")
	write(t, d, files)
	git(t, d, "commit", "-q", "--allow-empty", "-m", "base")
	return d
}

// lines is n numbered lines, with the replacements in edits applied by
// number.
func lines(n int, edits map[int]string) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		if e, ok := edits[i]; ok {
			b.WriteString(e + "\n")
			continue
		}
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

func staged(t *testing.T, dir string) review.Change {
	t.Helper()
	c, err := review.Staged(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func identity(t *testing.T, c review.Change) string {
	t.Helper()
	id, err := c.Identity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

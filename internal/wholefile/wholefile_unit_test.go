package wholefile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteReplacesTheFileAndLeavesNothingBeside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	for _, content := range []string{"the first, longer content", "second"} {
		if err := Write(path, []byte(content)); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(path); string(b) != content {
			t.Errorf("content %q, %v; want %q", b, err, content)
		}
	}
	wantAlone(t, path)
}

func TestAWriteThatFailsLeavesNothingBeside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "taken")
	if err := os.Mkdir(path, 0o755); err != nil { // a directory can't be renamed over
		t.Fatal(err)
	}
	if err := Write(path, []byte("x")); err == nil {
		t.Error("no error for a path that is a directory")
	}
	wantAlone(t, path)
}

// wantAlone requires path to be the one entry of its directory.
func wantAlone(t *testing.T, path string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Errorf("directory holds %v, %v; want %s alone", entries, err, filepath.Base(path))
	}
}

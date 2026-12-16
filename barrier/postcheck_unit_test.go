package barrier

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unwritableStore is a store whose state directory can't be created.
func unwritableStore(t *testing.T) Store {
	t.Helper()
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return NewStore(filepath.Join(f, "state"))
}

func TestAnUnrecordableBarrierErrorNamesWhatWasFound(t *testing.T) {
	r := ToolResult{Session: "S", Tool: "Bash", Command: "ssh h true", Output: "Permission denied (publickey)."}
	o, err := Postcheck(r, unwritableStore(t), at)
	if err == nil || o.Raised != nil {
		t.Fatalf("err=%v raised=%v", err, o.Raised)
	}
	for _, want := range []string{"ssh h true", "Permission denied (publickey).", "barrier could not be recorded"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if errors.Unwrap(err) == nil && !errors.Is(err, os.ErrNotExist) && !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("error %q doesn't wrap the cause", err)
	}
}

func TestAnUnrecordableWatchErrorNamesTheWatchNotAFailure(t *testing.T) {
	r := ToolResult{Session: "S", Tool: "Bash", Command: "ssh h true", Output: "ok", BackgroundPath: "/t/b1.output"}
	_, err := Postcheck(r, unwritableStore(t), at)
	if err == nil {
		t.Fatal("no error")
	}
	if !strings.Contains(err.Error(), "/t/b1.output") || strings.Contains(err.Error(), "barrier could not") {
		t.Errorf("error %q", err)
	}
}

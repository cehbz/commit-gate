package barrier

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRecordsAreReadableOnlyByTheUser(t *testing.T) {
	dir := filepath.Join(stateDir(t), "state")
	s := NewStore(dir)
	if err := s.Raise("S", Barrier{Failure: "f", Command: "c", At: at}); err != nil {
		t.Fatal(err)
	}
	if err := s.Watch("S", Watch{Path: "/t/b1.output", Command: "c"}); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{
		dir:                             0o700,
		filepath.Join(dir, "S.watches"): 0o700,
		filepath.Join(dir, "S.json"):    0o600,
		filepath.Join(dir, "S.watches", "b1.output.json"): 0o600,
	} {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := fi.Mode().Perm(); got != want {
			t.Errorf("%s mode = %o, want %o", path, got, want)
		}
	}
}

func TestAFailureLineIsReturnedWithoutItsCarriageReturn(t *testing.T) {
	got, ok := Failure("a\r\nHost key verification failed.\r\nb\r\n")
	if !ok || got != "Host key verification failed." {
		t.Errorf("Failure = %q, %v", got, ok)
	}
}

func TestABarrierIsRecordedWhenTheWatchCannotBeWritten(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T, dir string){
		"a plain file where the watches directory goes": func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "S.watches"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"an unwritable watches directory": func(t *testing.T, dir string) {
			w := filepath.Join(dir, "S.watches")
			if err := os.Mkdir(w, 0o500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(w, 0o700) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := stateDir(t)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			setup(t, dir)
			s := NewStore(dir)
			o, err := Postcheck(ToolResult{Session: "S", Tool: "Bash", Command: "ssh host1 uptime",
				Output: "Host key verification failed.\n", BackgroundPath: "/t/b1.output"}, s, at.Add(time.Second))
			if err == nil {
				t.Error("no error for the unwritable watch")
			}
			if o.Raised == nil {
				t.Error("Outcome holds no barrier")
			}
			if _, ok, _ := s.Get("S"); !ok {
				t.Error("barrier not recorded")
			}
		})
	}
}

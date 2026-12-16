package barrier

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var at = time.Date(2026, 12, 12, 3, 44, 50, 0, time.UTC)

// stateDir is a state directory that doesn't exist yet: the gate's first use.
func stateDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), ".local", "state", "commit-gate")
}

func mustGet(t *testing.T, s Store, session string) (Barrier, bool) {
	t.Helper()
	b, ok, err := s.Get(session)
	if err != nil {
		t.Fatalf("Get(%q): %v", session, err)
	}
	return b, ok
}

func mustWatched(t *testing.T, s Store, session, path string) (Watch, bool) {
	t.Helper()
	w, ok, err := s.Watched(session, path)
	if err != nil {
		t.Fatalf("Watched(%q, %q): %v", session, path, err)
	}
	return w, ok
}

func TestNoStateDirectoryMeansNoBarrierAndNoWatch(t *testing.T) {
	pending(t)
	dir := stateDir(t)
	s := NewStore(dir)
	if b, ok := mustGet(t, s, "S"); ok {
		t.Errorf("a barrier with no state directory: %+v", b)
	}
	if w, ok := mustWatched(t, s, "S", "/tmp/x.output"); ok {
		t.Errorf("a watch with no state directory: %+v", w)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("reading made the state directory: %v", err)
	}
	b := Barrier{Failure: "Host key verification failed.", Command: "ssh host1 true", At: at}
	if err := s.Raise("S", b); err != nil {
		t.Fatalf("Raise: %v", err)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("raising did not make the state directory: %v", err)
	}
	if got, ok := mustGet(t, NewStore(dir), "S"); !ok || got.Failure != b.Failure || got.Command != b.Command || !got.At.Equal(at) {
		t.Errorf("Get after Raise = %+v, %v; want %+v", got, ok, b)
	}
}

func TestABarrierBelongsToItsSession(t *testing.T) {
	pending(t)
	dir := stateDir(t)
	b := Barrier{Failure: "git@github.com: Permission denied (publickey).", Command: "git push origin main", At: at}
	if err := NewStore(dir).Raise("S", b); err != nil {
		t.Fatalf("Raise: %v", err)
	}
	s := NewStore(dir)
	if got, ok := mustGet(t, s, "S"); !ok || got.Failure != b.Failure || got.Command != b.Command || !got.At.Equal(at) {
		t.Errorf("Get(S) = %+v, %v; want %+v", got, ok, b)
	}
	if got, ok := mustGet(t, s, "T"); ok {
		t.Errorf("Get(T) = %+v; another session's barrier", got)
	}
}

func TestAWatchBelongsToItsSession(t *testing.T) {
	pending(t)
	dir := stateDir(t)
	w := Watch{Path: "/private/tmp/claude-501/p/S/tasks/b1.output", Command: "ssh host1 uptime"}
	if err := NewStore(dir).Watch("S", w); err != nil {
		t.Fatalf("Watch: %v", err)
	}
	s := NewStore(dir)
	if got, ok := mustWatched(t, s, "S", w.Path); !ok || got != w {
		t.Errorf("Watched(S) = %+v, %v; want %+v", got, ok, w)
	}
	if got, ok := mustWatched(t, s, "T", w.Path); ok {
		t.Errorf("Watched(T) = %+v; another session's watch", got)
	}
	if got, ok := mustWatched(t, s, "S", "/private/tmp/claude-501/p/S/tasks/b2.output"); ok {
		t.Errorf("Watched(S, another file) = %+v", got)
	}
}

func TestClearingLiftsTheSessionsBarrierAndKeepsItsWatches(t *testing.T) {
	pending(t)
	s := NewStore(stateDir(t))
	w := Watch{Path: "/private/tmp/claude-501/p/S/tasks/b1.output", Command: "ssh host1 uptime"}
	if err := s.Watch("S", w); err != nil {
		t.Fatalf("Watch: %v", err)
	}
	for _, session := range []string{"S", "T"} {
		if err := s.Raise(session, Barrier{Failure: "Host key verification failed.", Command: "ssh host1 uptime", At: at}); err != nil {
			t.Fatalf("Raise(%s): %v", session, err)
		}
	}
	cleared, err := s.Clear("S")
	if err != nil || !cleared {
		t.Fatalf("Clear(S) = %v, %v; want true, nil", cleared, err)
	}
	if b, ok := mustGet(t, s, "S"); ok {
		t.Errorf("S still has a barrier after Clear: %+v", b)
	}
	if _, ok := mustGet(t, s, "T"); !ok {
		t.Error("clearing S lifted T's barrier")
	}
	if got, ok := mustWatched(t, s, "S", w.Path); !ok || got != w {
		t.Errorf("Clear dropped S's watch: %+v, %v", got, ok)
	}
}

func TestClearingASessionWithNoBarrierSaysThereWasNone(t *testing.T) {
	pending(t)
	dir := stateDir(t)
	s := NewStore(dir)
	if cleared, err := s.Clear("S"); err != nil || cleared {
		t.Errorf("Clear with no state directory = %v, %v; want false, nil", cleared, err)
	}
	if err := s.Raise("S", Barrier{Failure: "sudo: a password is required", Command: "sudo true", At: at}); err != nil {
		t.Fatalf("Raise: %v", err)
	}
	if cleared, err := s.Clear("S"); err != nil || !cleared {
		t.Errorf("first Clear = %v, %v; want true, nil", cleared, err)
	}
	if cleared, err := s.Clear("S"); err != nil || cleared {
		t.Errorf("second Clear = %v, %v; want false, nil", cleared, err)
	}
	if cleared, err := s.Clear("never-barred"); err != nil || cleared {
		t.Errorf("Clear of a session never barred = %v, %v; want false, nil", cleared, err)
	}
}

// A barrier names the last failure: what stands between the session and
// going on now.
func TestALaterFailureReplacesTheSessionsBarrier(t *testing.T) {
	pending(t)
	s := NewStore(stateDir(t))
	first := Barrier{Failure: "Host key verification failed.", Command: "ssh host1 uptime", At: at}
	second := Barrier{Failure: "sudo: a password is required", Command: "sudo true", At: at.Add(time.Minute)}
	for _, b := range []Barrier{first, second} {
		if err := s.Raise("S", b); err != nil {
			t.Fatalf("Raise: %v", err)
		}
	}
	if got, ok := mustGet(t, s, "S"); !ok || got.Failure != second.Failure || got.Command != second.Command || !got.At.Equal(second.At) {
		t.Errorf("Get = %+v, %v; want %+v", got, ok, second)
	}
	if cleared, err := s.Clear("S"); err != nil || !cleared {
		t.Errorf("Clear = %v, %v; want true, nil", cleared, err)
	}
	if b, ok := mustGet(t, s, "S"); ok {
		t.Errorf("one Clear left a barrier: %+v", b)
	}
}

func TestAWordThatIsNoSessionIDIsRefused(t *testing.T) {
	pending(t)
	dir := stateDir(t)
	s := NewStore(dir)
	for _, id := range []string{"", "../x", "a/b", ".", "S T"} {
		if err := s.Raise(id, Barrier{Failure: "f", Command: "c", At: at}); err == nil {
			t.Errorf("Raise(%q) succeeded", id)
		}
		if err := s.Watch(id, Watch{Path: "/t/b1.output", Command: "c"}); err == nil {
			t.Errorf("Watch(%q) succeeded", id)
		}
		if _, _, err := s.Get(id); err == nil {
			t.Errorf("Get(%q) succeeded", id)
		}
		if _, _, err := s.Watched(id, "/t/b1.output"); err == nil {
			t.Errorf("Watched(%q) succeeded", id)
		}
		if _, err := s.Clear(id); err == nil {
			t.Errorf("Clear(%q) succeeded", id)
		}
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("a refused id made the state directory: %v", err)
	}
}

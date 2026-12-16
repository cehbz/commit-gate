package barrier

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Store holds every session's barriers and watches in the gate's state
// directory, one file per record: <session>.json is the session's barrier,
// <session>.watches/<file name>.json one of its watches, keyed by the name
// of the watched file, which Claude Code makes unique. A missing directory
// holds none.
type Store struct {
	dir string
}

// NewStore returns the store kept in dir, the gate's state directory.
func NewStore(dir string) Store {
	return Store{dir: dir}
}

// sessionID is the form of Claude Code's session ids (UUIDs). A session id
// names files, so any other is refused before it is used in a path.
var sessionID = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// ErrNotSession is wrapped by the error every Store method returns for a
// word that is not a session id.
var ErrNotSession = errors.New("not a session id")

// notSession is the refusal of a word that is no session id; it is
// ErrNotSession.
type notSession struct{ word string }

func (e notSession) Error() string        { return fmt.Sprintf("barrier: %q is not a session id", e.word) }
func (e notSession) Is(target error) bool { return target == ErrNotSession }

func checkSession(session string) error {
	if !sessionID.MatchString(session) {
		return notSession{session}
	}
	return nil
}

func (s Store) barrierPath(session string) string {
	return filepath.Join(s.dir, session+".json")
}

func (s Store) watchesDir(session string) string {
	return filepath.Join(s.dir, session+".watches")
}

func (s Store) watchPath(session, path string) string {
	return filepath.Join(s.watchesDir(session), filepath.Base(path)+".json")
}

// Raise records b as session's barrier, replacing any it had.
func (s Store) Raise(session string, b Barrier) error {
	if err := checkSession(session); err != nil {
		return err
	}
	return writeJSON(s.barrierPath(session), b)
}

// Get returns session's barrier, and whether it has one.
func (s Store) Get(session string) (Barrier, bool, error) {
	var b Barrier
	if err := checkSession(session); err != nil {
		return b, false, err
	}
	ok, err := readJSON(s.barrierPath(session), &b)
	return b, ok, err
}

// Clear lifts session's barrier and leaves its watches. It reports whether
// there was a barrier to lift; a session with none is not an error.
func (s Store) Clear(session string) (bool, error) {
	if err := checkSession(session); err != nil {
		return false, err
	}
	err := os.Remove(s.barrierPath(session))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Watch records w for session.
func (s Store) Watch(session string, w Watch) error {
	if err := checkSession(session); err != nil {
		return err
	}
	return writeJSON(s.watchPath(session, w.Path), w)
}

// Watched returns session's watch of the file at path, and whether there
// is one. The file's name finds it, by whatever path.
func (s Store) Watched(session, path string) (Watch, bool, error) {
	var w Watch
	if err := checkSession(session); err != nil {
		return w, false, err
	}
	ok, err := readJSON(s.watchPath(session, path), &w)
	return w, ok, err
}

// WatchNamedIn returns the watch of session whose file's name text
// contains, and whether there is one.
func (s Store) WatchNamedIn(session, text string) (Watch, bool, error) {
	var w Watch
	if err := checkSession(session); err != nil {
		return w, false, err
	}
	entries, err := os.ReadDir(s.watchesDir(session))
	if errors.Is(err, fs.ErrNotExist) {
		return w, false, nil
	}
	if err != nil {
		return w, false, err
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || strings.HasPrefix(e.Name(), ".tmp-") || !strings.Contains(text, name) {
			continue
		}
		found, err := readJSON(filepath.Join(s.watchesDir(session), e.Name()), &w)
		if err != nil || found {
			return w, found, err
		}
	}
	return Watch{}, false, nil
}

// readJSON decodes the file at path into v. A missing file, or a missing
// state directory, reports false and no error.
func readJSON(path string, v any) (bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, nil
}

// writeJSON writes v to path in one step, a temporary file beside it
// renamed over it, so a reader sees the old record or the new one. It makes
// the directories it needs; the records hold command lines, so only the
// user reads them (directories 0700, files 0600).
func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // gone once renamed
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

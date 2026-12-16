package barrier

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/cehbz/commit-gate/internal/wholefile"
)

// Store holds every session's barriers and watches in the gate's state
// directory, one file per record: <session>.json is the session's barrier,
// <session>.watches/<file name>.json one of its watches, keyed by the name
// of the watched file, which Claude Code makes unique. A missing directory
// holds none.
type Store struct {
	dir string
}

// dirMode is the mode of the directories the store makes: the records hold
// command lines, so only the user reads them.
const dirMode = 0o700

// NewStore returns the store kept in dir, the gate's state directory.
func NewStore(dir string) Store {
	return Store{dir: dir}
}

// sessionID is the form of Claude Code's session ids (UUIDs). A session id
// names files, so any other is refused before it is used in a path.
var sessionID = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// ErrNotSession is wrapped by the error every Store method returns for a
// word that is not a session id.
var ErrNotSession = errors.New("is not a session id")

func checkSession(session string) error {
	if !sessionID.MatchString(session) {
		return fmt.Errorf("barrier: %q %w", session, ErrNotSession)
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
	return wholefile.WriteJSON(s.barrierPath(session), b, dirMode)
}

// Get returns session's barrier, and whether it has one.
func (s Store) Get(session string) (Barrier, bool, error) {
	var b Barrier
	if err := checkSession(session); err != nil {
		return b, false, err
	}
	ok, err := wholefile.ReadJSON(s.barrierPath(session), &b)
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
	return wholefile.WriteJSON(s.watchPath(session, w.Path), w, dirMode)
}

// Watched returns session's watch of the file at path, and whether there
// is one. The file's name finds it, by whatever path.
func (s Store) Watched(session, path string) (Watch, bool, error) {
	var w Watch
	if err := checkSession(session); err != nil {
		return w, false, err
	}
	ok, err := wholefile.ReadJSON(s.watchPath(session, path), &w)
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
		if !ok || !strings.Contains(text, name) {
			continue
		}
		found, err := wholefile.ReadJSON(filepath.Join(s.watchesDir(session), e.Name()), &w)
		if err != nil || found {
			return w, found, err
		}
	}
	return Watch{}, false, nil
}

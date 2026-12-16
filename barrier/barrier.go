// Package barrier stops a Claude Code session at an authentication failure
// (DESIGN.md: Login command, Authentication failure, Barrier, Watch,
// Postcheck, Clear barrier). It recognizes a login command in a shell
// command and a failure text in its output, keeps each session's barriers
// and watches in the gate's state directory, and decides what the postcheck
// records for one tool result.
package barrier

import (
	"time"

	"github.com/cehbz/commit-gate/shellscan"
)

// Failure returns the line of output that holds one of the gate's failure
// texts, and whether there is one.
func Failure(output string) (line string, ok bool) {
	return "", false
}

// RunsLogin reports whether a shell command runs a login command: an
// invocation, anywhere in it, of a program that authenticates to something.
func RunsLogin(r shellscan.Result) bool {
	return false
}

// Barrier is what a session hits when a login command's output shows an
// authentication failure: the failure line, the command that printed it and
// when.
type Barrier struct {
	Failure string
	Command string
	At      time.Time
}

// Watch is a login command's background output file, recorded with the
// command whose result named it.
type Watch struct {
	Path    string
	Command string
}

// Store holds every session's barriers and watches in the gate's state
// directory. A missing directory holds none.
type Store struct {
	dir string
}

// NewStore returns the store kept in dir, the gate's state directory.
func NewStore(dir string) Store {
	return Store{dir: dir}
}

// Raise records b as session's barrier.
func (s Store) Raise(session string, b Barrier) error {
	return nil
}

// Get returns session's barrier, and whether it has one.
func (s Store) Get(session string) (Barrier, bool, error) {
	return Barrier{}, false, nil
}

// Clear lifts session's barrier and leaves its watches. It reports whether
// there was a barrier to lift; a session with none is not an error.
func (s Store) Clear(session string) (bool, error) {
	return false, nil
}

// Watch records w for session.
func (s Store) Watch(session string, w Watch) error {
	return nil
}

// Watched returns session's watch of the file at path, and whether there
// is one.
func (s Store) Watched(session, path string) (Watch, bool, error) {
	return Watch{}, false, nil
}

// ToolResult is one Bash or Read result as the postcheck sees it.
type ToolResult struct {
	Session        string // Claude Code's session id
	Tool           string // "Bash" or "Read"
	Command        string // Bash: the shell command
	FilePath       string // Read: the file read
	Output         string // Bash: stdout and stderr, or the failure's error text; Read: the file's content
	BackgroundPath string // the background output file the result names, if any
}

// Outcome is what the postcheck recorded for one tool result, and what it
// tells the model and the user. Empty messages mean it says nothing.
type Outcome struct {
	Raised  *Barrier // the barrier recorded, if any
	Watched *Watch   // the watch recorded, if any
	Model   string   // for the model (additionalContext)
	User    string   // for the user (systemMessage)
}

// Postcheck decides one tool result of session r.Session against s at now:
// it records a watch when a login command's result names a background
// output file, and a barrier on an authentication failure in a login
// command's result or in a read of a watched file.
func Postcheck(r ToolResult, s Store, now time.Time) (Outcome, error) {
	return Outcome{}, nil
}

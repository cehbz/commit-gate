package barrier

import (
	"errors"
	"fmt"
	"time"

	"github.com/cehbz/commit-gate/shellscan"
)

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

// The postcheck's messages. Model args: the command, the failure line, the
// clearing command. User args: the session, the command, the failure line,
// the clearing command.
const (
	modelMessage = "commit-gate: `%s` failed to authenticate: %s\n" +
		"This session is now barred: every tool but Read, Grep and Glob is denied until the user lifts the barrier. " +
		"Stop here and give the user the failure above and the recorded way through it (the step your instructions record for this host or tool); " +
		"don't reach the same end by another route. The user lifts the barrier with: %s"
	userMessage = "commit-gate: session %s is barred: `%s` failed to authenticate: %s\n" +
		"Once it's dealt with, lift the barrier with: %s"
)

// Postcheck decides one tool result of session r.Session against s at now:
// it records a watch when a login command's result names a background
// output file, and a barrier on an authentication failure in a login
// command's result or in a read of a watched file. The barrier is recorded
// first; an error writing either record is returned with the Outcome of
// what was recorded.
func Postcheck(r ToolResult, s Store, now time.Time) (Outcome, error) {
	var o Outcome
	line, failed := Failure(r.Output)
	loginCommand := r.Tool == "Bash" && RunsLogin(shellscan.Scan(r.Command))
	var raiseErr error
	switch {
	case loginCommand && failed:
		o, raiseErr = o.raise(s, r.Session, Barrier{Failure: line, Command: r.Command, At: now})
	case !loginCommand && failed:
		w, ok, err := s.watchRead(r)
		if err != nil {
			return o, err
		}
		if ok {
			o, raiseErr = o.raise(s, r.Session, Barrier{Failure: line, Command: w.Command, At: now})
		}
	}
	// The watch is recorded after the barrier, so a failed write of it
	// can't hide an authentication failure.
	var watchErr error
	if loginCommand && r.BackgroundPath != "" {
		w := Watch{Path: r.BackgroundPath, Command: r.Command}
		if err := s.Watch(r.Session, w); err != nil {
			watchErr = fmt.Errorf("the background output %s of `%s` could not be recorded as watched: %w", w.Path, w.Command, err)
		} else {
			o.Watched = &w
		}
	}
	return o, errors.Join(raiseErr, watchErr)
}

// watchRead returns the watch whose file the result read: a Read's file, or
// a shell command whose text holds the file's name.
func (s Store) watchRead(r ToolResult) (Watch, bool, error) {
	switch r.Tool {
	case "Read":
		if r.FilePath != "" {
			return s.Watched(r.Session, r.FilePath)
		}
	case "Bash":
		return s.WatchNamedIn(r.Session, r.Command)
	}
	return Watch{}, false, nil
}

// raise records b as session's barrier and says so to the model and the
// user.
func (o Outcome) raise(s Store, session string, b Barrier) (Outcome, error) {
	if err := s.Raise(session, b); err != nil {
		return o, fmt.Errorf("`%s` failed to authenticate: %s; session %s's barrier could not be recorded: %w", b.Command, b.Failure, session, err)
	}
	o.Raised = &b
	o.Model = fmt.Sprintf(modelMessage, b.Command, b.Failure, ClearCommand(session))
	o.User = fmt.Sprintf(userMessage, session, b.Command, b.Failure, ClearCommand(session))
	return o, nil
}

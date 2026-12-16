// Package barrier stops a Claude Code session at an authentication failure
// (DESIGN.md: Login command, Authentication failure, Barrier, Watch,
// Postcheck, Clear barrier). It recognizes a login command in a shell
// command and a failure text in its output, keeps each session's barriers
// and watches in the gate's state directory, and decides what the postcheck
// records for one tool result.
package barrier

import (
	"strings"
	"time"

	"github.com/cehbz/commit-gate/shellscan"
)

// failureTexts are the gate's failure texts (DESIGN.md, Authentication
// failure), as ssh, sudo, op and git over HTTPS print them.
var failureTexts = []string{
	"Permission denied (publickey",
	"Permission denied, please try again",
	"Too many authentication failures",
	"sign_and_send_pubkey: signing failed",
	"Host key verification failed",
	"sudo: a password is required",
	"sudo: a terminal is required",
	"authorization timeout",
	"account is not signed in",
	"not currently signed in",
	"could not read Username",
	"Authentication failed",
}

// Failure returns the line of output that holds one of the gate's failure
// texts outside quotes, and whether there is one.
func Failure(output string) (line string, ok bool) {
	for _, l := range strings.Split(output, "\n") {
		for _, t := range failureTexts {
			for i := range l {
				if strings.HasPrefix(l[i:], t) && !leavesQuoteOpen(l[:i]) {
					return strings.TrimRight(l, "\r"), true
				}
			}
		}
	}
	return "", false
}

// leavesQuoteOpen reports whether s opens a quote it doesn't close.
func leavesQuoteOpen(s string) bool {
	for _, q := range []string{`"`, "'", "`"} {
		if strings.Count(s, q)%2 == 1 {
			return true
		}
	}
	return false
}

// loginPrograms authenticate to something whatever their arguments; git
// does only with a network subcommand.
var (
	loginPrograms = map[string]bool{
		"ssh": true, "scp": true, "sftp": true, "rsync": true, "mosh": true, "ssh-add": true, "op": true, "sudo": true,
	}
	gitNetwork = map[string]bool{"fetch": true, "pull": true, "push": true, "clone": true, "ls-remote": true}
)

// RunsLogin reports whether a shell command runs a login command: an
// invocation, anywhere in it, of a program that authenticates to something.
// A program that runs one itself (go run, make) is not one.
func RunsLogin(r shellscan.Result) bool {
	for _, inv := range r.Invocations {
		if !inv.HasCommand {
			continue
		}
		if loginPrograms[shellscan.Basename(inv.Name)] {
			return true
		}
		if sub, ok := shellscan.GitSubcommand(inv); ok && gitNetwork[sub] {
			return true
		}
	}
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

// ClearCommand is the command the user runs to lift session's barrier.
func ClearCommand(session string) string {
	return "commit-gate clear-barrier " + session
}

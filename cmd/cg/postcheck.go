// postcheck.go implements the postcheck (DESIGN.md, Stopping at a
// failed login), Claude Code's PostToolUse and PostToolUseFailure hook for Bash and Read: it
// hands each result to barrier.Postcheck and passes on what that says. It
// always exits 0; what it can't check it reports to the user.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cehbz/commit-gate/barrier"
	"github.com/cehbz/commit-gate/harness"
	"github.com/cehbz/commit-gate/release"
)

// stateStore is the barrier store in the gate's state directory under the
// home directory.
func stateStore() (barrier.Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return barrier.Store{}, err
	}
	return barrier.NewStore(release.Layout{Home: home}.State()), nil
}

func cmdPostcheck() (code int) {
	defer func() {
		if r := recover(); r != nil {
			code = postcheckFailed("internal error", fmt.Errorf("%v", r))
		}
	}()
	in, err := harness.ParsePostInput(os.Stdin)
	if err != nil {
		return postcheckFailed("unreadable hook input", err)
	}
	r, ok, err := toolResult(in)
	if err != nil {
		return postcheckFailed("unreadable tool response", err)
	}
	if !ok {
		return 0
	}
	s, err := stateStore()
	if err != nil {
		return postcheckFailed("no home directory", err)
	}
	o, err := barrier.Postcheck(r, s, time.Now())
	if err != nil { // the result was checked; what couldn't be recorded is said as it is
		msg := "commit-gate postcheck: " + err.Error()
		if o.User != "" {
			msg = o.User + "\n" + msg
		}
		o.User = msg
	}
	if o.Model != "" || o.User != "" {
		os.Stdout.Write(harness.PostNotice(in.HookEventName, o.Model, o.User))
	}
	return 0
}

// postcheckFailed tells the user the postcheck couldn't check this result,
// and why, and returns 0: the failure is reported, not made the tool's.
func postcheckFailed(what string, err error) int {
	os.Stdout.Write(harness.UserNotice(fmt.Sprintf(
		"commit-gate postcheck: %s (%v); this tool result was not checked for an authentication failure", what, err)))
	return 0
}

// toolResult is the postcheck's view of a Bash or Read result, and false
// for any other tool.
func toolResult(in harness.PostToolUseInput) (barrier.ToolResult, bool, error) {
	r := barrier.ToolResult{Session: in.SessionID, Tool: in.ToolName, Output: in.Error}
	switch in.ToolName {
	case "Bash":
		resp, err := in.Bash()
		if err != nil {
			return r, false, err
		}
		r.Command = in.ToolInput.Command
		r.BackgroundPath = resp.BackgroundOutputPath
		if in.Error == "" {
			r.Output = joinOutput(resp.Stdout, resp.Stderr)
		}
	case "Read":
		resp, err := in.Read()
		if err != nil {
			return r, false, err
		}
		r.FilePath = in.ToolInput.FilePath
		if in.Error == "" {
			r.Output = resp.File.Content
		}
	default:
		return r, false, nil
	}
	return r, true, nil
}

// joinOutput is a Bash result's stdout and stderr as one output, each
// starting on its own line.
func joinOutput(stdout, stderr string) string {
	if stdout != "" && stderr != "" && !strings.HasSuffix(stdout, "\n") {
		return stdout + "\n" + stderr
	}
	return stdout + stderr
}

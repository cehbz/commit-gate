// barrier_test.go drives the barrier end to end through the built binary:
// the postcheck records a session's barrier, the precheck denies the
// session's calls, and commit-gate clear-barrier lifts it. Each test runs
// with a temporary home directory, which holds the gate's state directory.
package main_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
)

const (
	sessionS  = "0f6c2a8e-1b7d-4c55-9e0a-3d2b1c4e5f60"
	sessionT  = "7a1e9c3d-2b4f-4e6a-8c0d-5f9b3a2e1d47"
	publickey = "me@203.0.113.7: Permission denied (publickey,password)."
)

// tempHome runs the rest of the test with a new, empty home directory and
// returns it.
func tempHome(t *testing.T) string {
	t.Helper()
	h, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", h)
	return h
}

// runPostcheck runs the binary as Claude Code runs the postcheck, by name,
// with input on stdin.
func runPostcheck(t *testing.T, input string) (string, string, int) {
	t.Helper()
	link := filepath.Join(t.TempDir(), "postcheck")
	if err := os.Symlink(bin, link); err != nil {
		t.Fatal(err)
	}
	return runPath(t, t.TempDir(), input, link)
}

func jsonInput(t *testing.T, v map[string]any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// bashFailure is a PostToolUseFailure of a Bash call: no tool_response, the
// exit code and merged output in error.
func bashFailure(t *testing.T, session, cwd, command, output string) string {
	return jsonInput(t, map[string]any{
		"session_id": session, "cwd": cwd, "hook_event_name": "PostToolUseFailure",
		"tool_name": "Bash", "tool_input": map[string]any{"command": command},
		"error": "Exit code 255\n" + output,
	})
}

// bashSuccess is a PostToolUse of a Bash call, with an optional background
// output file as a command run or moved to the background names it.
func bashSuccess(t *testing.T, session, cwd, command, stdout, stderr, bgPath string) string {
	resp := map[string]any{"stdout": stdout, "stderr": stderr, "interrupted": false, "isImage": false}
	if bgPath != "" {
		resp["backgroundTaskId"] = "ba3d6n6jj"
		resp["backgroundOutputPath"] = bgPath
	}
	return jsonInput(t, map[string]any{
		"session_id": session, "cwd": cwd, "hook_event_name": "PostToolUse",
		"tool_name": "Bash", "tool_input": map[string]any{"command": command},
		"tool_response": resp,
	})
}

// readResult is a PostToolUse of a Read call.
func readResult(t *testing.T, session, cwd, path, content string) string {
	return jsonInput(t, map[string]any{
		"session_id": session, "cwd": cwd, "hook_event_name": "PostToolUse",
		"tool_name": "Read", "tool_input": map[string]any{"file_path": path},
		"tool_response": map[string]any{"type": "text", "file": map[string]any{"filePath": path, "content": content, "numLines": 1, "startLine": 1, "totalLines": 1}},
	})
}

// precheckCall runs the precheck on one call of tool by session and returns
// its output.
func precheckCall(t *testing.T, session, cwd, tool string, toolInput map[string]any) string {
	t.Helper()
	out, errStr, code := run(t, jsonInput(t, map[string]any{
		"session_id": session, "cwd": cwd, "hook_event_name": "PreToolUse",
		"tool_name": tool, "tool_input": toolInput,
	}), "precheck")
	if code != 0 {
		t.Fatalf("precheck exit %d, stderr=%q", code, errStr)
	}
	return out
}

func bashDenied(t *testing.T, session, cwd string) (bool, string) {
	t.Helper()
	out := precheckCall(t, session, cwd, "Bash", map[string]any{"command": "ls"})
	return strings.Contains(out, `"permissionDecision":"deny"`), out
}

// postOut decodes the postcheck's output.
type postOut struct {
	SystemMessage      string `json:"systemMessage"`
	HookSpecificOutput struct {
		HookEventName     string `json:"hookEventName"`
		AdditionalContext string `json:"additionalContext"`
	} `json:"hookSpecificOutput"`
}

func decodePost(t *testing.T, out string) postOut {
	t.Helper()
	var p postOut
	if err := json.Unmarshal([]byte(out), &p); err != nil {
		t.Fatalf("postcheck output is not JSON: %q: %v", out, err)
	}
	return p
}

func TestAnAuthenticationFailureBarsTheSessionUntilTheUserClearsIt(t *testing.T) {
	home := tempHome(t)
	cwd := t.TempDir()
	_, errStr, code := runPostcheck(t, bashFailure(t, sessionS, cwd, "ssh -o BatchMode=yes host1 true", publickey+"\n"))
	if code != 0 {
		t.Errorf("postcheck exit %d, stderr=%q", code, errStr)
	}
	if info, err := os.Stat(filepath.Join(home, ".local", "state", "commit-gate")); err != nil || !info.IsDir() {
		t.Errorf("no state directory under the home directory: %v", err)
	}
	denied, out := bashDenied(t, sessionS, cwd)
	if !denied {
		t.Fatalf("S's Bash call after the failure: %q, want deny", out)
	}
	for _, want := range []string{publickey, "commit-gate clear-barrier " + sessionS} {
		if !strings.Contains(out, want) {
			t.Errorf("the denial lacks %q: %q", want, out)
		}
	}
	if out := precheckCall(t, sessionS, cwd, "Read", map[string]any{"file_path": filepath.Join(cwd, "notes.md")}); out != "" {
		t.Errorf("S's Read: %q, want silent", out)
	}
	if denied, out := bashDenied(t, sessionT, cwd); denied {
		t.Errorf("T's Bash call: %q, want allowed", out)
	}
	if out, errStr, code := run(t, "", "commit-gate", "clear-barrier", sessionS, "--yes"); code != 0 {
		t.Fatalf("clear-barrier exit %d, out=%q stderr=%q", code, out, errStr)
	}
	if denied, out := bashDenied(t, sessionS, cwd); denied {
		t.Errorf("S's Bash call after clear-barrier: %q, want allowed", out)
	}
}

func TestAFailureInALoginCommandsSucceedingResultBarsTheSession(t *testing.T) {
	tempHome(t)
	cwd := t.TempDir()
	out, errStr, code := runPostcheck(t, bashSuccess(t, sessionS, cwd, "ssh host1 true; echo exit=$?", "exit=255\n", publickey+"\n", ""))
	if code != 0 {
		t.Errorf("postcheck exit %d, stderr=%q", code, errStr)
	}
	if p := decodePost(t, out); p.HookSpecificOutput.HookEventName != "PostToolUse" {
		t.Errorf("hookEventName = %q, want PostToolUse", p.HookSpecificOutput.HookEventName)
	}
	if denied, out := bashDenied(t, sessionS, cwd); !denied {
		t.Errorf("S's Bash call: %q, want deny", out)
	}
}

func TestAReadOfAWatchedBackgroundOutputWithAFailureBarsTheSession(t *testing.T) {
	tempHome(t)
	cwd := t.TempDir()
	bg := filepath.Join(t.TempDir(), "tasks", "ba3d6n6jj.output")
	out, errStr, code := runPostcheck(t, bashSuccess(t, sessionS, cwd, "ssh -o BatchMode=yes host1 'git -C ~/x fetch'", "", "", bg))
	if code != 0 || out != "" {
		t.Errorf("the launch: exit %d, out=%q stderr=%q; want silent", code, out, errStr)
	}
	if denied, out := bashDenied(t, sessionS, cwd); denied {
		t.Fatalf("S barred by a launch with no failure: %q", out)
	}
	if _, errStr, code := runPostcheck(t, readResult(t, sessionS, cwd, bg, "Fetching origin\n"+publickey+"\n")); code != 0 {
		t.Errorf("the read: exit %d, stderr=%q", code, errStr)
	}
	if denied, out := bashDenied(t, sessionS, cwd); !denied {
		t.Errorf("S's Bash call after the watched read: %q, want deny", out)
	}
}

func TestThePostcheckTellsTheModelAndTheUser(t *testing.T) {
	tempHome(t)
	cwd := t.TempDir()
	cmd := "ssh -o BatchMode=yes host1 true"
	out, errStr, code := runPostcheck(t, bashFailure(t, sessionS, cwd, cmd, publickey+"\n"))
	if code != 0 {
		t.Errorf("postcheck exit %d, stderr=%q", code, errStr)
	}
	p := decodePost(t, out)
	if p.HookSpecificOutput.HookEventName != "PostToolUseFailure" {
		t.Errorf("hookEventName = %q, want PostToolUseFailure", p.HookSpecificOutput.HookEventName)
	}
	clear := "commit-gate clear-barrier " + sessionS
	for _, want := range []string{publickey, clear} {
		if !strings.Contains(p.HookSpecificOutput.AdditionalContext, want) {
			t.Errorf("additionalContext lacks %q: %q", want, p.HookSpecificOutput.AdditionalContext)
		}
	}
	for _, want := range []string{publickey, cmd, clear} {
		if !strings.Contains(p.SystemMessage, want) {
			t.Errorf("systemMessage lacks %q: %q", want, p.SystemMessage)
		}
	}
}

func TestThePostcheckSaysNothingWithoutAFailure(t *testing.T) {
	tempHome(t)
	cwd := t.TempDir()
	for _, input := range []string{
		bashSuccess(t, sessionS, cwd, "ssh host1 uptime", " 10:00:00 up 3 days\n", "", ""),
		bashSuccess(t, sessionS, cwd, "cat notes.txt", publickey+"\n", "", ""),
		readResult(t, sessionS, cwd, filepath.Join(cwd, "notes.md"), publickey+"\n"),
	} {
		out, errStr, code := runPostcheck(t, input)
		if code != 0 || out != "" {
			t.Errorf("exit %d, out=%q stderr=%q; want exit 0 and nothing", code, out, errStr)
		}
	}
	if denied, out := bashDenied(t, sessionS, cwd); denied {
		t.Errorf("S barred without a login command's failure: %q", out)
	}
}

func TestThePostcheckReportsUnreadableInputToTheUser(t *testing.T) {
	tempHome(t)
	out, errStr, code := runPostcheck(t, "{not json")
	if code != 0 {
		t.Errorf("exit %d, stderr=%q; want 0", code, errStr)
	}
	if p := decodePost(t, out); p.SystemMessage == "" {
		t.Errorf("no systemMessage for unreadable input: %q", out)
	}
}

// barS records a barrier for sessionS through the postcheck.
func barS(t *testing.T) {
	t.Helper()
	if _, errStr, code := runPostcheck(t, bashFailure(t, sessionS, t.TempDir(), "ssh host1 true", publickey+"\n")); code != 0 {
		t.Errorf("postcheck exit %d, stderr=%q", code, errStr)
	}
}

func TestClearBarrierNamesTheClearedSession(t *testing.T) {
	tempHome(t)
	barS(t)
	out, errStr, code := run(t, "", "commit-gate", "clear-barrier", sessionS, "--yes")
	if code != 0 || !strings.Contains(out, sessionS) {
		t.Errorf("clear-barrier: exit %d, out=%q stderr=%q; want 0 naming %s", code, out, errStr, sessionS)
	}
}

func TestClearBarrierOfASessionWithNoBarrierSaysThereWasNone(t *testing.T) {
	tempHome(t)
	out, errStr, code := run(t, "", "commit-gate", "clear-barrier", sessionT, "--yes")
	if code != 0 || !strings.Contains(out+errStr, sessionT) || !strings.Contains(out+errStr, "no barrier") {
		t.Errorf("clear-barrier of a session with none: exit %d, out=%q stderr=%q; want 0, naming it and saying no barrier", code, out, errStr)
	}
}

func TestClearBarrierRefusesWhenTheShellLaunchAlsoRunsSomethingElse(t *testing.T) {
	skipUnlessSupportedPlatform(t)
	tempHome(t)
	barS(t)
	script := bin + " clear-barrier " + sessionS + " --yes; ec=$?; rm -rf /tmp/should-not-run; exit $ec"
	out, code := runShellC(t, t.TempDir(), "", script)
	if code == 0 {
		t.Fatalf("want non-zero exit, got 0; output=%q", out)
	}
	want := "clear-barrier refuses to run in a command that also runs rm, exit — run commit-gate clear-barrier on its own"
	if !strings.Contains(out, want) {
		t.Errorf("output must contain %q, got %q", want, out)
	}
	if denied, out := bashDenied(t, sessionS, t.TempDir()); !denied {
		t.Errorf("the refused clear-barrier lifted the barrier: %q", out)
	}
}

// With no --yes, no macOS dialog (osascript off PATH) and no controlling
// terminal, clear-barrier aborts and the barrier stays.
func TestClearBarrierWithoutConfirmationAborts(t *testing.T) {
	tempHome(t)
	barS(t)
	cmd := exec.Command(filepath.Join(binDir, "commit-gate"), "clear-barrier", sessionS)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "PATH="+t.TempDir())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if err == nil || !strings.Contains(out.String(), "no confirmation channel") {
		t.Errorf("clear-barrier without confirmation: err=%v output=%q; want an abort for no confirmation channel", err, out.String())
	}
	if denied, o := bashDenied(t, sessionS, t.TempDir()); !denied {
		t.Errorf("the aborted clear-barrier lifted the barrier: %q", o)
	}
}

func TestCommitGateWithNoCommandNamesClearBarrier(t *testing.T) {
	_, errStr, _ := run(t, "", "commit-gate")
	if !regexp.MustCompile(`\bclear-barrier\b`).MatchString(errStr) {
		t.Errorf("usage must name clear-barrier: %q", errStr)
	}
}

func TestAnUnreadableBarrierDeniesAndClearBarrierLiftsIt(t *testing.T) {
	home := tempHome(t)
	barS(t)
	records, err := filepath.Glob(filepath.Join(home, ".local", "state", "commit-gate", "*"+sessionS+"*"))
	if err != nil || len(records) != 1 {
		t.Fatalf("S's records: %v, %v; want one", records, err)
	}
	if err := os.WriteFile(records[0], []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	if denied, out := bashDenied(t, sessionS, cwd); !denied {
		t.Errorf("a barrier that can't be read let the call through: %q", out)
	}
	if out, errStr, code := run(t, "", "commit-gate", "clear-barrier", sessionS, "--yes"); code != 0 {
		t.Errorf("clear-barrier exit %d, out=%q stderr=%q; want 0", code, out, errStr)
	}
	if denied, out := bashDenied(t, sessionS, cwd); denied {
		t.Errorf("S's Bash call after clear-barrier: %q, want allowed", out)
	}
}

func TestClearBarrierRefusesAWordThatIsNoSessionID(t *testing.T) {
	tempHome(t)
	for _, id := range []string{"../x", "a/b"} {
		out, errStr, code := run(t, "", "commit-gate", "clear-barrier", id, "--yes")
		if code == 0 || !strings.Contains(errStr, "session id") {
			t.Errorf("clear-barrier %s: exit %d, out=%q stderr=%q; want a refusal naming the session id", id, code, out, errStr)
		}
	}
}

// An MCP tool names and shapes its input as it likes, so a field the precheck
// reads in its own tools can hold anything there.
func TestThePrecheckIsSilentForAnotherToolWhateverItsInputsShape(t *testing.T) {
	pending(t)
	tempHome(t)
	cwd := t.TempDir()
	for _, input := range []map[string]any{
		{"command": []string{"ls", "-l"}},
		{"command": map[string]any{"name": "ls"}},
		{"file_path": map[string]any{"path": "/w/a"}},
		{"notebook_path": 3},
	} {
		if out := precheckCall(t, sessionS, cwd, "mcp__docker__run", input); out != "" {
			t.Errorf("%v: %q, want silence", input, out)
		}
	}
}

func TestABarredSessionsOtherToolIsDeniedWithTheBarrierWhateverItsInputsShape(t *testing.T) {
	pending(t)
	tempHome(t)
	cwd := t.TempDir()
	runPostcheck(t, bashFailure(t, sessionS, cwd, "ssh host1 uptime", publickey))
	out := precheckCall(t, sessionS, cwd, "mcp__docker__run", map[string]any{"command": []string{"ls", "-l"}})
	for _, want := range []string{`"permissionDecision":"deny"`, publickey, "commit-gate clear-barrier " + sessionS} {
		if !strings.Contains(out, want) {
			t.Errorf("the denial lacks %q: %q", want, out)
		}
	}
}

func TestThePrecheckDeniesAJudgedToolWhoseInputItCantRead(t *testing.T) {
	tempHome(t)
	cwd := t.TempDir()
	for tool, input := range map[string]map[string]any{
		"Bash":         {"command": []string{"ls"}},
		"Monitor":      {"command": []string{"ls"}},
		"Write":        {"file_path": 3},
		"Edit":         {"file_path": 3},
		"MultiEdit":    {"file_path": 3},
		"NotebookEdit": {"notebook_path": 3},
	} {
		if out := precheckCall(t, sessionS, cwd, tool, input); !strings.Contains(out, `"permissionDecision":"deny"`) {
			t.Errorf("%s %v: %q, want a denial", tool, input, out)
		}
	}
}

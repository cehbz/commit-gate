package barrier

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	publickey = "me@203.0.113.7: Permission denied (publickey,password)."
	bgPath    = "/private/tmp/claude-501/-Users-u-p/S/tasks/ba3d6n6jj.output"
)

func postcheck(t *testing.T, s Store, r ToolResult) Outcome {
	t.Helper()
	o, err := Postcheck(r, s, at)
	if err != nil {
		t.Fatalf("Postcheck(%+v): %v", r, err)
	}
	return o
}

// wantBarrier: the outcome raised a barrier with failure and command, and
// the store holds it for session.
func wantBarrier(t *testing.T, s Store, o Outcome, session, failure, command string) {
	t.Helper()
	if o.Raised == nil || o.Raised.Failure != failure || o.Raised.Command != command || !o.Raised.At.Equal(at) {
		t.Errorf("raised %+v, want {%q %q %v}", o.Raised, failure, command, at)
	}
	if b, ok := mustGet(t, s, session); !ok || b.Failure != failure || b.Command != command || !b.At.Equal(at) {
		t.Errorf("%s's barrier = %+v, %v; want {%q %q %v}", session, b, ok, failure, command, at)
	}
}

// wantNoBarrier: the outcome raised nothing, said nothing, and session has
// no barrier.
func wantNoBarrier(t *testing.T, s Store, o Outcome, session string) {
	t.Helper()
	if o.Raised != nil || o.Model != "" || o.User != "" {
		t.Errorf("outcome %+v, want no barrier and no message", o)
	}
	if b, ok := mustGet(t, s, session); ok {
		t.Errorf("%s has a barrier: %+v", session, b)
	}
}

func TestALoginCommandsResultWithAFailureRaisesABarrier(t *testing.T) {
	pending(t)
	cmd := "ssh -o BatchMode=yes -o ConnectTimeout=5 host1 true"
	for name, output := range map[string]string{
		"succeeded (stdout and stderr)": "\n" + publickey + "\n",
		"failed (the error text)":       "Exit code 255\n" + publickey + "\n",
	} {
		s := NewStore(stateDir(t))
		o := postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: cmd, Output: output})
		t.Run(name, func(t *testing.T) { wantBarrier(t, s, o, "S", publickey, cmd) })
	}
}

func TestALoginCommandsResultWithoutAFailureRaisesNothing(t *testing.T) {
	pending(t)
	s := NewStore(stateDir(t))
	o := postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: "ssh host1 uptime", Output: " 10:00:00 up 3 days\n"})
	wantNoBarrier(t, s, o, "S")
	o = postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: "ssh host1 uptime", Output: "Exit code 255\nHost key verification failed.\n"})
	wantBarrier(t, s, o, "S", "Host key verification failed.", "ssh host1 uptime")
}

func TestAFailureTextInAnotherCommandsOutputRaisesNothing(t *testing.T) {
	pending(t)
	s := NewStore(stateDir(t))
	for _, r := range []ToolResult{
		{Session: "S", Tool: "Bash", Command: "cat notes.txt", Output: publickey + "\n"},
		{Session: "S", Tool: "Bash", Command: "grep -r 'Permission denied' ~/.claude/projects", Output: "x.jsonl: " + publickey + "\n"},
		{Session: "S", Tool: "Bash", Command: "go run ./cmd/categorize run", Output: "Exit code 1\ncategorize: op read op://v/i/f: exit status 1: [ERROR] 2026/11/02 10:00:00 authorization timeout\n"},
		{Session: "S", Tool: "Read", FilePath: "/w/notes.md", Output: publickey + "\n"},
	} {
		wantNoBarrier(t, s, postcheck(t, s, r), "S")
	}
	// The same text from a login command bars the session.
	o := postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: "ssh host1 cat notes.txt", Output: publickey + "\n"})
	wantBarrier(t, s, o, "S", publickey, "ssh host1 cat notes.txt")
}

func TestALoginCommandsResultNamingABackgroundOutputFileRecordsAWatch(t *testing.T) {
	pending(t)
	s := NewStore(stateDir(t))
	cmd := "ssh -o BatchMode=yes host1 'journalctl -n 50'"
	o := postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: cmd, BackgroundPath: bgPath})
	want := Watch{Path: bgPath, Command: cmd}
	if o.Watched == nil || *o.Watched != want {
		t.Errorf("watched %+v, want %+v", o.Watched, want)
	}
	if o.Raised != nil || o.Model != "" || o.User != "" {
		t.Errorf("a launch with no failure raised or said something: %+v", o)
	}
	if w, ok := mustWatched(t, s, "S", bgPath); !ok || w != want {
		t.Errorf("S's watch = %+v, %v; want %+v", w, ok, want)
	}
	// Another command's background output is not watched.
	other := "/private/tmp/claude-501/-Users-u-p/S/tasks/b2.output"
	o = postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: "sleep 600", BackgroundPath: other})
	if o.Watched != nil {
		t.Errorf("a background sleep was watched: %+v", o.Watched)
	}
	if w, ok := mustWatched(t, s, "S", other); ok {
		t.Errorf("a background sleep was watched: %+v", w)
	}
}

func TestALoginCommandMovedToTheBackgroundAfterAFailureIsBothWatchedAndBarred(t *testing.T) {
	pending(t)
	s := NewStore(stateDir(t))
	cmd := "ssh host2 uptime"
	o := postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: cmd, Output: publickey + "\n", BackgroundPath: bgPath})
	if w, ok := mustWatched(t, s, "S", bgPath); !ok || w.Command != cmd {
		t.Errorf("S's watch = %+v, %v; want one for %q", w, ok, cmd)
	}
	wantBarrier(t, s, o, "S", publickey, cmd)
}

func TestAReadOfAWatchedFileWithAFailureRaisesABarrierForItsLoginCommand(t *testing.T) {
	pending(t)
	login := "timeout 40 ssh host1 'git -C ~/x fetch'"
	for _, read := range []ToolResult{
		{Session: "S", Tool: "Read", FilePath: bgPath, Output: publickey + "\n"},
		{Session: "S", Tool: "Bash", Command: "cat " + bgPath, Output: publickey + "\n"},
		{Session: "S", Tool: "Bash", Command: "tail -n 20 " + bgPath, Output: publickey + "\n"},
		{Session: "S", Tool: "Bash", Command: "sleep 5; cat " + bgPath + " | tail -3", Output: publickey + "\n"},
	} {
		s := NewStore(stateDir(t))
		postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: login, BackgroundPath: bgPath})
		o := postcheck(t, s, read)
		t.Run(read.Tool+" "+read.Command, func(t *testing.T) { wantBarrier(t, s, o, "S", publickey, login) })
	}
}

func TestAReadOfAWatchedFileWithoutAFailureRaisesNothing(t *testing.T) {
	pending(t)
	s := NewStore(stateDir(t))
	postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: "ssh host1 uptime", BackgroundPath: bgPath})
	wantNoBarrier(t, s, postcheck(t, s, ToolResult{Session: "S", Tool: "Read", FilePath: bgPath, Output: " 10:00 up 3 days\n"}), "S")
	o := postcheck(t, s, ToolResult{Session: "S", Tool: "Read", FilePath: bgPath, Output: " 10:00 up 3 days\nHost key verification failed.\n"})
	wantBarrier(t, s, o, "S", "Host key verification failed.", "ssh host1 uptime")
}

func TestAReadOfABackgroundOutputFileNoWatchNamesRaisesNothing(t *testing.T) {
	pending(t)
	s := NewStore(stateDir(t))
	postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: "ssh host1 uptime", BackgroundPath: bgPath})
	other := "/private/tmp/claude-501/-Users-u-p/S/tasks/b2.output"
	for _, r := range []ToolResult{
		{Session: "S", Tool: "Read", FilePath: other, Output: publickey + "\n"},
		{Session: "S", Tool: "Bash", Command: "cat " + other, Output: publickey + "\n"},
	} {
		wantNoBarrier(t, s, postcheck(t, s, r), "S")
	}
	wantBarrier(t, s, postcheck(t, s, ToolResult{Session: "S", Tool: "Read", FilePath: bgPath, Output: publickey + "\n"}), "S", publickey, "ssh host1 uptime")
}

func TestAWatchInOneSessionDoesntCountForAnother(t *testing.T) {
	pending(t)
	s := NewStore(stateDir(t))
	postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: "ssh host1 uptime", BackgroundPath: bgPath})
	wantNoBarrier(t, s, postcheck(t, s, ToolResult{Session: "T", Tool: "Read", FilePath: bgPath, Output: publickey + "\n"}), "T")
	wantBarrier(t, s, postcheck(t, s, ToolResult{Session: "S", Tool: "Read", FilePath: bgPath, Output: publickey + "\n"}), "S", publickey, "ssh host1 uptime")
	if b, ok := mustGet(t, s, "T"); ok {
		t.Errorf("T barred by S's watch: %+v", b)
	}
}

// The watch is of the file: a read naming it through a symlinked directory
// (on macOS /tmp is a link to /private/tmp, where Claude Code writes the
// background output) reads the watched file.
func TestAReadOfTheWatchedFileByAnotherPathToItCounts(t *testing.T) {
	pending(t)
	dir := t.TempDir()
	real := filepath.Join(dir, "private", "tmp")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "tmp")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	watched := filepath.Join(real, "b1.output")
	if err := os.WriteFile(watched, []byte(publickey+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, read := range []ToolResult{
		{Session: "S", Tool: "Read", FilePath: filepath.Join(alias, "b1.output"), Output: publickey + "\n"},
		{Session: "S", Tool: "Bash", Command: "cat " + filepath.Join(alias, "b1.output"), Output: publickey + "\n"},
	} {
		s := NewStore(stateDir(t))
		postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: "ssh host1 uptime", BackgroundPath: watched})
		o := postcheck(t, s, read)
		t.Run(read.Tool, func(t *testing.T) { wantBarrier(t, s, o, "S", publickey, "ssh host1 uptime") })
	}
}

func TestThePostchecksMessagesNameTheFailureTheCommandAndTheClearingCommand(t *testing.T) {
	pending(t)
	s := NewStore(stateDir(t))
	cmd := "git push origin main"
	failure := "git@github.com: Permission denied (publickey)."
	o := postcheck(t, s, ToolResult{Session: "0f6c2a8e-1b7d-4c55-9e0a-3d2b1c4e5f60", Tool: "Bash", Command: cmd, Output: "Exit code 128\n" + failure + "\nfatal: Could not read from remote repository.\n"})
	clear := "commit-gate clear-barrier 0f6c2a8e-1b7d-4c55-9e0a-3d2b1c4e5f60"
	for _, want := range []string{failure, clear} {
		if !strings.Contains(o.Model, want) {
			t.Errorf("the model's message lacks %q: %q", want, o.Model)
		}
	}
	if !strings.Contains(strings.ToLower(o.Model), "stop") {
		t.Errorf("the model's message doesn't tell it to stop: %q", o.Model)
	}
	for _, want := range []string{failure, cmd, clear} {
		if !strings.Contains(o.User, want) {
			t.Errorf("the user's message lacks %q: %q", want, o.User)
		}
	}
}

// A shell command reads the watched file however it spells the way there.
func TestAShellCommandHoldingTheWatchedFilesNameReadsIt(t *testing.T) {
	pending(t)
	dir := "/private/tmp/claude-501/-Users-u-p/S/tasks"
	login := "ssh host1 uptime"
	for _, cmd := range []string{
		"f=" + bgPath + "; tail -n 4 \"$f\"",
		"D=" + dir + "; tail -3 $D/ba3d6n6jj.output | cut -c1-160",
		"cd " + dir + " && cat ba3d6n6jj.output",
		"for f in " + bgPath + "; do cat $f; done",
		"while read l; do echo $l; done < " + bgPath,
		"python3 -c 'print(open(\"" + bgPath + "\").read())'",
	} {
		s := NewStore(stateDir(t))
		postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: login, BackgroundPath: bgPath})
		o := postcheck(t, s, ToolResult{Session: "S", Tool: "Bash", Command: cmd, Output: publickey + "\n"})
		t.Run(cmd, func(t *testing.T) { wantBarrier(t, s, o, "S", publickey, login) })
	}
}

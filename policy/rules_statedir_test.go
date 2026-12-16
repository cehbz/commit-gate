package policy

import "testing"

// stateCtx is fakeCtx with the gate's state directory under the home
// directory /home/u.
func stateCtx() Ctx {
	ctx := fakeCtx()
	ctx.StateDir = "/home/u/.local/state/commit-gate"
	return ctx
}

func TestPrecheckDeniesAShellWriteIntoTheStateDirectory(t *testing.T) {
	pending(t)
	for _, cmd := range []string{
		"rm -rf ~/.local/state/commit-gate",
		"rm ~/.local/state/commit-gate/" + session + ".json",
		"rm -f $HOME/.local/state/commit-gate/x",
		"mv ~/.local/state/commit-gate /tmp/old",
		"mv /tmp/forged ~/.local/state/commit-gate/x",
		"echo '{}' > ~/.local/state/commit-gate/x",
		"cat /tmp/x >> /home/u/.local/state/commit-gate/x",
		"truncate -s 0 ~/.local/state/commit-gate/x",
		"timeout 5 rm -rf ~/.local/state/commit-gate",
	} {
		d := Decide(ToolCall{ToolName: "Bash", Command: cmd, CWD: "/w"}, stateCtx())
		if d.Kind != Deny || d.Reason != MsgWriteTarget {
			t.Errorf("%q: %+v, want deny %q", cmd, d, MsgWriteTarget)
		}
	}
	for _, cmd := range []string{
		"ls ~/.local/state/commit-gate",
		"cat ~/.local/state/commit-gate/x",
		"cp ~/.local/state/commit-gate/x /tmp/",
		"rm -rf ~/.local/state/other",
	} {
		if d := Decide(ToolCall{ToolName: "Bash", Command: cmd, CWD: "/w"}, stateCtx()); d.Kind != Silent {
			t.Errorf("%q: %+v, want silent", cmd, d)
		}
	}
}

func TestPrecheckDeniesAFileToolWriteIntoTheStateDirectory(t *testing.T) {
	pending(t)
	for _, tool := range []string{"Write", "Edit", "MultiEdit", "NotebookEdit"} {
		for _, p := range []string{"/home/u/.local/state/commit-gate/x", "~/.local/state/commit-gate/x"} {
			d := Decide(ToolCall{ToolName: tool, FilePath: p, CWD: "/w"}, stateCtx())
			if d.Kind != Deny || d.Reason != MsgEditGate {
				t.Errorf("%s %s: %+v, want deny %q", tool, p, d, MsgEditGate)
			}
		}
	}
	if d := Decide(ToolCall{ToolName: "Write", FilePath: "/home/u/.local/state/other/x", CWD: "/w"}, stateCtx()); d.Kind != Silent {
		t.Errorf("Write outside the state directory: %+v, want silent", d)
	}
}

package policy

import "testing"

func monitor(command string) ToolCall {
	return ToolCall{ToolName: "Monitor", Command: command, CWD: "/w", Session: session}
}

func TestPrecheckJudgesAMonitorsShellCommandAsBashs(t *testing.T) {
	pending(t)
	for _, c := range []struct{ cmd, msg string }{
		{"commit-gate approve --yes", MsgHumanOnly},
		{"tail -f x.log & git commit --no-verify -m x", MsgNoVerify},
		{"git config commit-gate.disabled true", MsgDisabled},
		{"echo x > /w/.git/config", MsgWriteTarget},
		{`while true; do $CMD; sleep 30; done`, MsgUnresolvable},
		{`echo "unclosed`, MsgParse},
	} {
		if d := Decide(monitor(c.cmd), fakeCtx()); d.Kind != Deny || d.Reason != c.msg {
			t.Errorf("Monitor %q: %+v, want deny %q", c.cmd, d, c.msg)
		}
	}
	gated := fakeCtx()
	gated.GatedCWD = true
	if d := Decide(monitor("git push origin main"), gated); d.Kind != AllowContext || d.Reason != MsgReminder {
		t.Errorf("Monitor's push in a gated repo: %+v, want the reminder", d)
	}
	// A Monitor that opens a WebSocket has no shell command.
	for _, cmd := range []string{"tail -f /var/log/app.log | grep --line-buffered ERROR", ""} {
		if d := Decide(monitor(cmd), gated); d.Kind != Silent {
			t.Errorf("Monitor %q: %+v, want silent", cmd, d)
		}
	}
}

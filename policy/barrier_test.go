package policy

import (
	"strings"
	"testing"
	"time"

	"github.com/cehbz/commit-gate/barrier"
)

const session = "0f6c2a8e-1b7d-4c55-9e0a-3d2b1c4e5f60"

func barredCtx() Ctx {
	ctx := fakeCtx()
	ctx.Barrier = &barrier.Barrier{
		Failure: "me@203.0.113.7: Permission denied (publickey,password).",
		Command: "ssh host1 uptime",
		At:      time.Date(2026, 12, 12, 3, 44, 50, 0, time.UTC),
	}
	return ctx
}

// everyToolCall is one call of each tool kind: the shell, the file-editing
// tools, Monitor (which runs a shell command), Agent, an MCP tool, and the
// reads.
func everyToolCall() []ToolCall {
	return []ToolCall{
		{ToolName: "Bash", Command: "ls", CWD: "/w", Session: session},
		{ToolName: "Bash", Command: "commit-gate status", CWD: "/w", Session: session},
		{ToolName: "Write", FilePath: "/w/notes.md", CWD: "/w", Session: session},
		{ToolName: "Edit", FilePath: "/w/main.go", CWD: "/w", Session: session},
		{ToolName: "MultiEdit", FilePath: "/w/main.go", CWD: "/w", Session: session},
		{ToolName: "NotebookEdit", FilePath: "/w/n.ipynb", CWD: "/w", Session: session},
		{ToolName: "Monitor", CWD: "/w", Session: session},
		{ToolName: "Agent", CWD: "/w", Session: session},
		{ToolName: "WebFetch", CWD: "/w", Session: session},
		{ToolName: "mcp__claude_ai_Gmail__send_message", CWD: "/w", Session: session},
	}
}

func TestASessionWithABarrierIsDeniedEveryToolButTheReads(t *testing.T) {
	pending(t)
	ctx := barredCtx()
	for _, tc := range everyToolCall() {
		d := Decide(tc, ctx)
		if d.Kind != Deny {
			t.Errorf("%s %q%q: %+v, want deny", tc.ToolName, tc.Command, tc.FilePath, d)
			continue
		}
		for _, want := range []string{ctx.Barrier.Failure, "commit-gate clear-barrier " + session} {
			if !strings.Contains(d.Reason, want) {
				t.Errorf("%s: the denial lacks %q: %q", tc.ToolName, want, d.Reason)
			}
		}
	}
	for _, tc := range []ToolCall{
		{ToolName: "Read", FilePath: "/w/notes.md", CWD: "/w", Session: session},
		{ToolName: "Grep", CWD: "/w", Session: session},
		{ToolName: "Glob", CWD: "/w", Session: session},
	} {
		if d := Decide(tc, ctx); d.Kind != Silent {
			t.Errorf("%s with a barrier: %+v, want silent", tc.ToolName, d)
		}
	}
}

func TestWithoutABarrierOnlyTheShellAndFileToolsAreJudged(t *testing.T) {
	pending(t)
	for _, tc := range everyToolCall() {
		if d := Decide(tc, fakeCtx()); d.Kind != Silent {
			t.Errorf("%s %q%q without a barrier: %+v, want silent", tc.ToolName, tc.Command, tc.FilePath, d)
		}
	}
	for _, tc := range everyToolCall() {
		if d := Decide(tc, barredCtx()); d.Kind != Deny {
			t.Errorf("%s %q%q with a barrier: %+v, want deny", tc.ToolName, tc.Command, tc.FilePath, d)
		}
	}
}

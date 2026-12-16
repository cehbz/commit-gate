package harness

import (
	"strings"
	"testing"
)

func TestPostNoticeShape(t *testing.T) {
	got := string(PostNotice("PostToolUseFailure", "c", `u "q"`))
	want := `{"systemMessage":"u \"q\"","hookSpecificOutput":{"hookEventName":"PostToolUseFailure","additionalContext":"c"}}` + "\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestUserNoticeHoldsOnlyTheSystemMessage(t *testing.T) {
	got := string(UserNotice("u"))
	want := `{"systemMessage":"u"}` + "\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestParseInputKeepsTheRestOfAnInputWhoseToolInputItCantDecode(t *testing.T) {
	in, err := ParseInput(strings.NewReader(`{"session_id":"s","tool_name":"mcp__x__run","tool_input":{"command":["ls"]},"cwd":"/x"}`))
	if err != nil || in.SessionID != "s" || in.ToolName != "mcp__x__run" || in.CWD != "/x" {
		t.Errorf("got %+v, err %v; want the session, tool and cwd and no error", in, err)
	}
	if in.ToolInputErr == nil {
		t.Error("ToolInputErr = nil, want the decode error")
	}
}

func TestParseInputOfACallWithNoToolInputHasNoToolInputErr(t *testing.T) {
	for _, s := range []string{`{"session_id":"s"}`, `{"session_id":"s","tool_input":null}`} {
		if in, err := ParseInput(strings.NewReader(s)); err != nil || in.ToolInputErr != nil {
			t.Errorf("%s: err %v, ToolInputErr %v; want neither", s, err, in.ToolInputErr)
		}
	}
}

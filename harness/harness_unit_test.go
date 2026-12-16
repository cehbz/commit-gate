package harness

import "testing"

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

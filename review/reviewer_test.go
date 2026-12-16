package review_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cehbz/commit-gate/review"
)

var given = review.Sources{
	Instructions: "THE INSTRUCTIONS",
	Rules:        []review.Rule{{File: "profile.md", Text: "RULE ONE"}, {File: "style.md", Text: "RULE TWO"}},
	Model:        "THE MODEL",
}

// standIn puts a claude first on PATH that runs script in place of the real
// one, after recording its input, arguments and directory beside itself. It
// returns where those records are.
func standIn(t *testing.T, script string) string {
	t.Helper()
	d := t.TempDir()
	body := "#!/bin/sh\nd=" + d + "\ncat > $d/stdin\nfor a; do printf '%s\\n' \"$a\"; done > $d/args\npwd -P > $d/cwd\nls -A > $d/ls\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(d, "claude"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", d+string(os.PathListSeparator)+os.Getenv("PATH"))
	return d
}

// answer is a script that prints what claude prints for a structured answer.
func answer(structured string) string {
	return `echo '{"type":"result","subtype":"success","is_error":false,"result":"","structured_output":` + structured + `}'`
}

func record(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("the reviewer wasn't run: %v", err)
	}
	return string(b)
}

func reviewer(t *testing.T) review.Reviewer {
	return review.Reviewer{Dir: filepath.Join(t.TempDir(), "reviewer"), Limit: 20 * time.Second}
}

func TestTheReviewerIsGivenTheSourcesAndTheDiff(t *testing.T) {
	pending(t)
	d := standIn(t, answer(`{"verdict":"clean","findings":[]}`))
	reviewer(t).Review(given, "THE DIFF")
	in, at := record(t, d, "stdin"), 0
	for _, part := range []string{"THE INSTRUCTIONS", "## Rules", "profile.md", "RULE ONE", "style.md", "RULE TWO", "## Model", "THE MODEL", "## Change", "THE DIFF"} {
		i := strings.Index(in[at:], part)
		if i < 0 {
			t.Fatalf("input lacks %q after its first %d bytes:\n%s", part, at, in)
		}
		at += i
	}
	bare := given
	bare.Model = ""
	reviewer(t).Review(bare, "THE DIFF")
	if in := record(t, d, "stdin"); strings.Contains(in, "## Model") {
		t.Errorf("a repo with no Model gives no Model part:\n%s", in)
	}
}

func TestTheReviewerRunsIsolated(t *testing.T) {
	pending(t)
	d := standIn(t, answer(`{"verdict":"clean","findings":[]}`))
	r := reviewer(t)
	r.Review(given, "THE DIFF")
	args := "\n" + record(t, d, "args")
	for _, want := range []string{"\n-p\n", "\n--safe-mode\n", "\n--tools\n\n", "\n--no-session-persistence\n"} {
		if !strings.Contains(args, want) {
			t.Errorf("arguments lack %q:%s", want, args)
		}
	}
	dir, err := filepath.EvalSymlinks(r.Dir)
	if err != nil || strings.TrimSpace(record(t, d, "cwd")) != dir {
		t.Errorf("ran in %s, want %s (%v)", record(t, d, "cwd"), dir, err)
	}
	if ls := record(t, d, "ls"); ls != "" {
		t.Errorf("its directory holds %q, want nothing", ls)
	}
}

func TestACleanAnswerIsACleanResult(t *testing.T) {
	pending(t)
	standIn(t, answer(`{"verdict":"clean","findings":[]}`))
	r := reviewer(t).Review(given, "d")
	if r.State != review.Clean || len(r.Findings) != 0 || !r.Admits() {
		t.Fatalf("result %+v, want clean and admitting", r)
	}
	if r.Sources != given.Identity() || r.At.IsZero() {
		t.Errorf("result %+v, want its sources' identity and its time", r)
	}
}

func TestAnAnswerWithFindingsAdmitsOnlyWhenWaived(t *testing.T) {
	pending(t)
	standIn(t, answer(`{"verdict":"findings","findings":[{"file":"a.go","line":7,"rule":"R","what":"W","fix":"F"}]}`))
	r := reviewer(t).Review(given, "d")
	want := review.Finding{File: "a.go", Line: 7, Rule: "R", What: "W", Fix: "F"}
	if r.State != review.Found || len(r.Findings) != 1 || r.Findings[0] != want || r.Admits() {
		t.Fatalf("result %+v, want the finding and no admission", r)
	}
	if r.Waived = true; !r.Admits() {
		t.Error("a waived result admits")
	}
}

func TestAReviewThatGivesNoAnswerFailsWithItsReason(t *testing.T) {
	pending(t)
	for _, c := range []struct{ what, script, want string }{
		{"an error it reports", `echo '{"type":"result","is_error":true,"result":"Not logged in"}'; exit 1`, "Not logged in"},
		{"an error it lists", `echo '{"type":"result","is_error":true,"subtype":"error_max_structured_output_retries","errors":["Failed to provide valid structured output after 5 attempts"]}'; exit 1`, "after 5 attempts"},
		{"an error it doesn't explain", `echo '{"type":"result","is_error":true,"subtype":"error_during_execution"}'; exit 1`, "error_during_execution"},
		{"an error on standard error", `echo "no such flag" >&2; exit 2`, "no such flag"},
		{"an answer that isn't JSON", `echo hello`, "hello"},
		{"an answer with no verdict", answer(`{"findings":[]}`), "verdict"},
		{"a clean verdict with no list of findings", answer(`{"verdict":"clean"}`), "structured answer"},
		{"findings that name none", answer(`{"verdict":"findings","findings":[]}`), "findings"},
	} {
		standIn(t, c.script)
		r := reviewer(t).Review(given, "d")
		if r.State != review.Failed || !strings.Contains(r.Reason, c.want) || r.Admits() {
			t.Errorf("%s: result %+v, want failed with a reason holding %q", c.what, r, c.want)
		}
	}
}

func TestAReviewWithNoReviewerOnPathFails(t *testing.T) {
	pending(t)
	t.Setenv("PATH", t.TempDir())
	if r := reviewer(t).Review(given, "d"); r.State != review.Failed || !strings.Contains(r.Reason, "claude") {
		t.Fatalf("result %+v, want failed, naming claude", r)
	}
}

func TestAReviewFailsAtItsTimeLimit(t *testing.T) {
	pending(t)
	standIn(t, "sleep 30")
	r := reviewer(t)
	r.Limit = 300 * time.Millisecond
	start := time.Now()
	res := r.Review(given, "d")
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %s past a limit of %s", took, r.Limit)
	}
	if res.State != review.Failed || !strings.Contains(res.Reason, "300ms") {
		t.Fatalf("result %+v, want failed, naming the limit", res)
	}
}

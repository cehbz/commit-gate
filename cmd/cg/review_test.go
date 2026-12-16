package main_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"

	"github.com/cehbz/commit-gate/gatestate"
	"github.com/cehbz/commit-gate/review"
)

const (
	noBreach = `{"verdict":"clean","findings":[]}`
	aBreach  = `{"verdict":"findings","findings":[{"file":"f","line":1,"rule":"States what exists","what":"Tells how it came about.","fix":"Drop the history."}]}`
)

// standInReviewer makes dir hold a claude that counts its runs and prints an
// answer, and returns dir.
func standInReviewer(dir, structured string) string {
	script := "#!/bin/sh\ncat > /dev/null\necho run >> " + dir + "/runs\n" +
		`echo '{"type":"result","is_error":false,"result":"","structured_output":` + structured + "}'\n"
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o755); err != nil {
		panic(err)
	}
	return dir
}

// standInRules makes home hold a rules repository of one rule.
func standInRules(home string) {
	kb := filepath.Join(home, ".claude", "knowledge")
	if err := os.MkdirAll(kb, 0o755); err != nil {
		panic(err)
	}
	for name, content := range map[string]string{
		"review.json":     `{"instructions":"instructions.md","rules":[{"file":"rules.md","heading":"Documents"}]}`,
		"instructions.md": "Review the change.\n",
		"rules.md":        "## Documents\nStates what exists.\n",
	} {
		if err := os.WriteFile(filepath.Join(kb, name), []byte(content), 0o644); err != nil {
			panic(err)
		}
	}
	if out, err := exec.Command("git", "init", "-q", kb).CombinedOutput(); err != nil {
		panic(string(out))
	}
	commitRules(home, "rules")
}

// commitRules commits what home's rules repository holds.
func commitRules(home, msg string) {
	out, err := exec.Command("sh", "-c", `cd "$1" && git add -A && git -c core.hooksPath=/dev/null -c user.name=Test -c user.email=t@example.com commit -q -m "$2"`,
		"sh", filepath.Join(home, ".claude", "knowledge"), msg).CombinedOutput()
	if err != nil {
		panic(string(out))
	}
}

// reviewerSays makes structured the reviewer's answer for the rest of the
// test, and returns where its runs are counted.
func reviewerSays(t *testing.T, structured string) string {
	t.Helper()
	d := standInReviewer(t.TempDir(), structured)
	t.Setenv("PATH", d+string(os.PathListSeparator)+os.Getenv("PATH"))
	return d
}

// reviewerFails makes every review fail for the rest of the test.
func reviewerFails(t *testing.T) {
	t.Helper()
	d := t.TempDir()
	script := "#!/bin/sh\ncat > /dev/null\n" + `echo '{"type":"result","is_error":true,"result":"Not logged in"}'` + "\nexit 1\n"
	if err := os.WriteFile(filepath.Join(d, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", d+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func runs(dir string) int {
	b, _ := os.ReadFile(filepath.Join(dir, "runs"))
	return bytes.Count(b, []byte("\n"))
}

// reviewed reviews what is staged in repo and requires it clean.
func reviewed(t *testing.T, repo string) {
	t.Helper()
	if out, errStr, code := runIn(t, repo, "", "commit-gate", "review"); code != 0 {
		t.Fatalf("review: code=%d stdout=%q stderr=%q", code, out, errStr)
	}
}

// wantReview runs commit-gate review with args and checks its exit status
// and that its output holds each of want.
func wantReview(t *testing.T, repo string, code int, args []string, want ...string) {
	t.Helper()
	out, errStr, got := runIn(t, repo, "", "commit-gate", append([]string{"review"}, args...)...)
	if got != code {
		t.Fatalf("review %v: code=%d, want %d; stdout=%q stderr=%q", args, got, code, out, errStr)
	}
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("review %v: stdout %q lacks %q", args, out, w)
		}
	}
}

func approved(t *testing.T, repo string, msgs ...string) {
	t.Helper()
	r, err := gatestate.Open(repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := gatestate.AppendApprovals(r.ManifestPath(), msgs); err != nil {
		t.Fatal(err)
	}
}

// wantRejected commits with args and requires a rejection whose lines hold
// each of reasons whole and none of the other reasons.
func wantRejected(t *testing.T, repo string, reasons []string, args ...string) string {
	t.Helper()
	_, errStr, code := gitCommit(t, repo, args...)
	if code == 0 {
		t.Fatalf("commit %v landed, want it rejected for %q", args, reasons)
	}
	got := regexp.MustCompile(`(?m)^commit-gate: (commit message not approved|change not reviewed|review found breaches|review failed)\.$`).FindAllString(errStr, -1)
	if strings.Join(got, "|") != strings.Join(reasons, "|") {
		t.Fatalf("commit %v rejected for %q, want %q; stderr=%q", args, got, reasons, errStr)
	}
	return errStr
}

func wantLanded(t *testing.T, repo string, args ...string) {
	t.Helper()
	if _, errStr, code := gitCommit(t, repo, args...); code != 0 {
		t.Fatalf("commit %v: code=%d stderr=%q, want it landed", args, code, errStr)
	}
}

const (
	notApproved = "commit-gate: commit message not approved."
	notReviewed = "commit-gate: change not reviewed."
	breaches    = "commit-gate: review found breaches."
	reviewFails = "commit-gate: review failed."
)

func changeID(t *testing.T, repo string) string {
	t.Helper()
	c, err := review.Staged(repo)
	if err != nil {
		t.Fatal(err)
	}
	id, err := c.Identity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// baseRepo is a repo with one commit holding f.
func baseRepo(t *testing.T) string {
	t.Helper()
	repo := mkrepoT(t)
	writeAndAdd(t, repo, "f", "base\n")
	machineCommit(t, repo, "base")
	return repo
}

func TestAnApprovedCommitLandsOnceItsChangeIsReviewedClean(t *testing.T) {
	reviewer := reviewerSays(t, noBreach)
	repo := baseRepo(t)
	writeAndAdd(t, repo, "f", "x\n")
	approved(t, repo, "feat: x")
	wantRejected(t, repo, []string{notReviewed}, "-m", "feat: x")
	if n := runs(reviewer); n != 0 {
		t.Errorf("the commit check ran %d reviews, want none", n)
	}
	r, _ := gatestate.Open(repo)
	if _, err := os.Stat(r.PendingPath()); !os.IsNotExist(err) {
		t.Errorf("a commit rejected for its review alone recorded a pending message")
	}
	wantReview(t, repo, 0, nil, changeID(t, repo), "clean")
	wantLanded(t, repo, "-m", "feat: x")
}

// The rejection names the review of exactly what git was about to commit.
func TestARejectionNamesTheReviewThatAdmitsTheCommit(t *testing.T) {
	for _, c := range []struct {
		what string
		repo func(*testing.T) string
		args []string
	}{
		{"a plain commit", baseRepo, nil},
		{"a commit of named paths with another file staged", baseRepo, []string{"--", "f"}},
		{"a commit of every change", baseRepo, []string{"-a"}},
		{"a first commit", mkrepoT, nil},
	} {
		t.Run(c.what, func(t *testing.T) {
			repo := c.repo(t)
			writeAndAdd(t, repo, "f", "x\n")
			if len(c.args) > 1 {
				writeAndAdd(t, repo, "other", "staged by another session\n")
			}
			approved(t, repo, "feat: x")
			args := append([]string{"-m", "feat: x"}, c.args...)
			errStr := wantRejected(t, repo, []string{notReviewed}, args...)
			named := regexp.MustCompile(`commit-gate review ([0-9a-f]{40,}) ([0-9a-f]{40,})`).FindStringSubmatch(errStr)
			if named == nil {
				t.Fatalf("stderr %q names no review", errStr)
			}
			wantReview(t, repo, 0, named[1:], "clean")
			wantLanded(t, repo, args...)
		})
	}
}

func TestARejectionGivesEveryReasonAndSpendsNothing(t *testing.T) {
	repo := baseRepo(t)
	writeAndAdd(t, repo, "f", "x\n")
	wantRejected(t, repo, []string{notApproved, notReviewed}, "-m", "feat: x")
	reviewed(t, repo)
	wantRejected(t, repo, []string{notApproved}, "-m", "feat: x")
	r, _ := gatestate.Open(repo)
	if p, _ := os.ReadFile(r.PendingPath()); gatestate.Subject(string(p)) != "feat: x" {
		t.Errorf("pending message %q, want the rejected one", p)
	}
	approved(t, repo, "feat: x")
	wantLanded(t, repo, "-m", "feat: x")
}

func TestFindingsBlockTheCommitUntilTheUserWaivesThem(t *testing.T) {
	reviewer := reviewerSays(t, aBreach)
	repo := baseRepo(t)
	writeAndAdd(t, repo, "f", "x\n")
	approved(t, repo, "feat: x")
	id := changeID(t, repo)
	said := []string{id, "f:1", "States what exists", "Tells how it came about.", "Drop the history.", "commit-gate waive " + id}
	wantReview(t, repo, 3, nil, said...)
	errStr := wantRejected(t, repo, []string{breaches}, "-m", "feat: x")
	for _, w := range said {
		if !strings.Contains(errStr, w) {
			t.Errorf("rejection %q lacks %q", errStr, w)
		}
	}
	out, errStr, code := runIn(t, repo, "", "commit-gate", "waive", id, "--yes")
	if code != 0 || !strings.Contains(out, "Tells how it came about.") {
		t.Fatalf("waive: code=%d stdout=%q stderr=%q; want the findings shown and waived", code, out, errStr)
	}
	wantReview(t, repo, 0, nil, "waived")
	if n := runs(reviewer); n != 1 {
		t.Errorf("%d reviews ran, want one: a waived change isn't reviewed again", n)
	}
	wantLanded(t, repo, "-m", "feat: x")
}

func TestAFailedReviewBlocksTheCommitAndIsRunAgain(t *testing.T) {
	repo := baseRepo(t)
	writeAndAdd(t, repo, "f", "x\n")
	approved(t, repo, "feat: x")
	reviewerFails(t)
	wantReview(t, repo, 4, nil, "Not logged in")
	errStr := wantRejected(t, repo, []string{reviewFails}, "-m", "feat: x")
	for _, w := range []string{"Not logged in", "commit-gate review ", "commit-gate waive " + changeID(t, repo)} {
		if !strings.Contains(errStr, w) {
			t.Errorf("rejection %q lacks %q", errStr, w)
		}
	}
	reviewerSays(t, noBreach)
	wantReview(t, repo, 0, nil, "clean")
	wantLanded(t, repo, "-m", "feat: x")
}

func TestAWaivedFailureAdmitsTheCommit(t *testing.T) {
	repo := baseRepo(t)
	writeAndAdd(t, repo, "f", "x\n")
	approved(t, repo, "feat: x")
	reviewerFails(t)
	wantReview(t, repo, 4, nil)
	if _, errStr, code := runIn(t, repo, "", "commit-gate", "waive", changeID(t, repo), "--yes"); code != 0 {
		t.Fatalf("waive: code=%d stderr=%q", code, errStr)
	}
	wantReview(t, repo, 0, nil, "waived")
	wantLanded(t, repo, "-m", "feat: x")
}

func TestFindingsAreReviewedAgainOnlyOnceTheSourcesChange(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	standInRules(home)
	reviewer := reviewerSays(t, aBreach)
	repo := baseRepo(t)
	writeAndAdd(t, repo, "f", "x\n")
	wantReview(t, repo, 3, nil)
	wantReview(t, repo, 3, nil, "Tells how it came about.")
	if n := runs(reviewer); n != 1 {
		t.Fatalf("%d reviews ran under the same sources, want one", n)
	}

	if err := os.WriteFile(filepath.Join(home, ".claude", "knowledge", "rules.md"), []byte("## Documents\nAnother rule.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	commitRules(home, "another rule")
	wantReview(t, repo, 3, nil)
	if n := runs(reviewer); n != 2 {
		t.Fatalf("%d reviews ran once a rule changed, want two", n)
	}

	gitIn(t, repo, "stash", "-q")
	writeAndAdd(t, repo, "DESIGN.md", "## Model\nA model.\n")
	machineCommit(t, repo, "the Model, in its own commit")
	gitIn(t, repo, "stash", "pop", "-q", "--index")
	reviewer = reviewerSays(t, noBreach)
	wantReview(t, repo, 0, nil, "clean")
	if n := runs(reviewer); n != 1 {
		t.Errorf("%d reviews ran once the Model changed, want one more", n)
	}
	wantReview(t, repo, 0, nil, "clean")
	if n := runs(reviewer); n != 1 {
		t.Errorf("a clean change was reviewed again")
	}
}

func TestAResultIsForOneChangeAndOneCommit(t *testing.T) {
	repo := baseRepo(t)
	writeAndAdd(t, repo, "f", "x\n")
	reviewed(t, repo)
	writeAndAdd(t, repo, "f", "x, then edited\n")
	approved(t, repo, "feat: x", "feat: back", "feat: x again")
	wantRejected(t, repo, []string{notReviewed}, "-m", "feat: x")
	writeAndAdd(t, repo, "f", "x\n")
	wantLanded(t, repo, "-m", "feat: x")
	writeAndAdd(t, repo, "f", "base\n")
	reviewed(t, repo)
	wantLanded(t, repo, "-m", "feat: back")
	writeAndAdd(t, repo, "f", "x\n")
	wantRejected(t, repo, []string{notReviewed}, "-m", "feat: x again")
}

func TestAChangeReviewedOnAnotherParentIsReviewed(t *testing.T) {
	repo := baseRepo(t)
	writeAndAdd(t, repo, "g", "x\n")
	approved(t, repo, "feat: g")
	wantRejected(t, repo, []string{notReviewed}, "-m", "feat: g")
	reviewed(t, repo)
	gitIn(t, repo, "stash", "-q")
	writeAndAdd(t, repo, "f", "another session's\n")
	machineCommit(t, repo, "another session's")
	gitIn(t, repo, "stash", "pop", "-q", "--index")
	wantLanded(t, repo, "-m", "feat: g")
}

func TestACommitThatChangesNothingOrMergesNeedsNoReview(t *testing.T) {
	reviewer := reviewerSays(t, aBreach)
	repo := baseRepo(t)
	approved(t, repo, "base, reworded", "Merge side")
	wantLanded(t, repo, "--amend", "-m", "base, reworded")
	wantReview(t, repo, 0, nil, "nothing to review")

	trunk := gitIn(t, repo, "symbolic-ref", "--short", "HEAD")
	gitIn(t, repo, "checkout", "-q", "-b", "side")
	writeAndAdd(t, repo, "g", "side\n")
	machineCommit(t, repo, "side")
	gitIn(t, repo, "checkout", "-q", trunk)
	machineCommit(t, repo, "trunk")
	if out, err := exec.Command("git", "-C", repo, "merge", "--no-ff", "side", "-m", "Merge side").CombinedOutput(); err != nil {
		t.Errorf("an approved merge: %v %s; want it landed", err, out)
	}
	if n := runs(reviewer); n != 0 {
		t.Errorf("%d reviews ran, want none", n)
	}
}

func TestAnOptedOutRepoNeedsNoReview(t *testing.T) {
	reviewer := reviewerSays(t, aBreach)
	repo := baseRepo(t)
	gitSetConfig(t, repo, "commit-gate.disabled", "true")
	writeAndAdd(t, repo, "f", "x\n")
	wantReview(t, repo, 0, nil, "opted out")
	if n := runs(reviewer); n != 0 {
		t.Errorf("%d reviews ran, want none", n)
	}
	wantLanded(t, repo, "-m", "anything")
}

func TestReviewRefusesWhatItCannotReview(t *testing.T) {
	if _, errStr, code := runIn(t, t.TempDir(), "", "commit-gate", "review"); code != 1 || !strings.Contains(errStr, "not inside a git repository") {
		t.Errorf("outside a repo: code=%d stderr=%q", code, errStr)
	}
	repo := baseRepo(t)
	if _, errStr, code := runIn(t, repo, "", "commit-gate", "review", "HEAD"); code != 2 || !strings.Contains(errStr, "usage:") {
		t.Errorf("one tree: code=%d stderr=%q; want the usage", code, errStr)
	}
	if _, errStr, code := runIn(t, repo, "", "commit-gate", "review", "HEAD", "no-such-name"); code != 1 || !strings.Contains(errStr, "no-such-name") {
		t.Errorf("an unknown tree: code=%d stderr=%q; want it named", code, errStr)
	}
}

func TestWaiveRefusesAChangeWithNothingToWaive(t *testing.T) {
	repo := baseRepo(t)
	writeAndAdd(t, repo, "f", "x\n")
	id := changeID(t, repo)
	if _, errStr, code := runIn(t, repo, "", "commit-gate", "waive", id, "--yes"); code != 1 || !strings.Contains(errStr, "no review") {
		t.Errorf("a change never reviewed: code=%d stderr=%q", code, errStr)
	}
	reviewed(t, repo)
	if _, errStr, code := runIn(t, repo, "", "commit-gate", "waive", id, "--yes"); code != 1 || !strings.Contains(errStr, "clean") {
		t.Errorf("a clean change: code=%d stderr=%q", code, errStr)
	}
	for _, args := range [][]string{{"waive"}, {"waive", "--yes"}, {"waive", "../approved", "--yes"}} {
		if _, errStr, code := runIn(t, repo, "", "commit-gate", args...); code == 0 || !strings.Contains(errStr, "usage: commit-gate waive") {
			t.Errorf("%v: code=%d stderr=%q; want the usage", args, code, errStr)
		}
	}
}

// found is a repo whose staged change has findings, and the change.
func found(t *testing.T) (repo, id string) {
	t.Helper()
	reviewerSays(t, aBreach)
	repo = baseRepo(t)
	writeAndAdd(t, repo, "f", "x\n")
	wantReview(t, repo, 3, nil)
	return repo, changeID(t, repo)
}

func TestWaiveRefusesWhenTheShellLaunchAlsoRunsSomethingElse(t *testing.T) {
	skipUnlessSupportedPlatform(t)
	repo, id := found(t)
	out, code := runShellC(t, repo, "", bin+" waive "+id+" --yes; ec=$?; rm -rf /tmp/should-not-run; exit $ec")
	if code == 0 || !strings.Contains(out, "waive refuses to run in a command that also runs rm, exit") {
		t.Errorf("code=%d output=%q; want the launch guard's refusal", code, out)
	}
	wantReview(t, repo, 3, nil)
}

func TestWaiveWithoutConfirmationAborts(t *testing.T) {
	repo, id := found(t)
	cmd := exec.Command(bin, "waive", id)
	cmd.Dir = repo
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	onlyGit := t.TempDir()
	if err := os.Symlink(git, filepath.Join(onlyGit, "git")); err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(os.Environ(), "PATH="+onlyGit)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "no confirmation channel") {
		t.Errorf("err=%v output=%q; want an abort for no confirmation channel", err, out)
	}
	wantReview(t, repo, 3, nil)
}

func TestCommitGateWithNoCommandNamesReviewAndWaive(t *testing.T) {
	_, errStr, _ := run(t, "", "commit-gate")
	for _, w := range []string{"review", "waive"} {
		if !regexp.MustCompile(`\b` + w + `\b`).MatchString(errStr) {
			t.Errorf("usage must name %s: %q", w, errStr)
		}
	}
}

// An amend keeps HEAD's message, which needs no approval; what it adds needs
// its review all the same.
func TestAnAmendThatKeepsItsMessageIsRejectedUntilItsChangeIsReviewed(t *testing.T) {
	repo := baseRepo(t)
	writeAndAdd(t, repo, "f", "x\n")
	wantRejected(t, repo, []string{notReviewed}, "--amend", "--no-edit")
	reviewed(t, repo)
	wantLanded(t, repo, "--amend", "--no-edit")
}

func TestAResultThatCantBeReadBlocksTheCommit(t *testing.T) {
	repo := baseRepo(t)
	writeAndAdd(t, repo, "f", "x\n")
	approved(t, repo, "feat: x")
	reviewed(t, repo)
	r, err := gatestate.Open(repo)
	if err != nil {
		t.Fatal(err)
	}
	results, err := filepath.Glob(filepath.Join(r.ReviewsDir(), "*.json"))
	if err != nil || len(results) != 1 {
		t.Fatalf("results %q, %v; want one", results, err)
	}
	if err := os.WriteFile(results[0], []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, errStr, code := gitCommit(t, repo, "-m", "feat: x"); code == 0 || !strings.Contains(errStr, results[0]) {
		t.Errorf("code=%d stderr=%q, want a rejection naming %s", code, errStr, results[0])
	}
}

func TestAChangeReviewedInOneWorktreeLandsFromAnother(t *testing.T) {
	repo := baseRepo(t)
	tree := filepath.Join(t.TempDir(), "worktree")
	gitIn(t, repo, "worktree", "add", "-q", "--detach", tree)
	for _, d := range []string{repo, tree} {
		writeAndAdd(t, d, "f", "x\n")
	}
	approved(t, repo, "feat: x")
	wantRejected(t, tree, []string{notReviewed}, "-m", "feat: x")
	reviewed(t, repo)
	wantLanded(t, tree, "-m", "feat: x")
}

// Findings can be settled by correcting the rule they cite, so their
// rejection names the review to run again.
func TestARejectionForFindingsNamesTheReviewToRunAgain(t *testing.T) {
	pending(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	standInRules(home)
	reviewerSays(t, aBreach)
	repo := baseRepo(t)
	writeAndAdd(t, repo, "f", "x\n")
	approved(t, repo, "feat: x")
	wantReview(t, repo, 3, nil)
	errStr := wantRejected(t, repo, []string{breaches}, "-m", "feat: x")
	named := regexp.MustCompile(`commit-gate review ([0-9a-f]{40,}) ([0-9a-f]{40,})`).FindStringSubmatch(errStr)
	if named == nil {
		t.Fatalf("stderr %q names no review", errStr)
	}
	reviewerSays(t, noBreach)
	if err := os.WriteFile(filepath.Join(home, ".claude", "knowledge", "rules.md"), []byte("## Documents\nThe rule, corrected.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	commitRules(home, "the rule, corrected")
	wantReview(t, repo, 0, named[1:], "clean")
	wantLanded(t, repo, "-m", "feat: x")
}

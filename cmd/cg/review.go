// review.go implements `commit-gate review` and `commit-gate waive` (DESIGN.md,
// Review command and Waiver), and the commit check's half that asks whether
// the change git is about to commit has been reviewed.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/cehbz/commit-gate/confirm"
	"github.com/cehbz/commit-gate/gatestate"
	"github.com/cehbz/commit-gate/release"
	"github.com/cehbz/commit-gate/review"
)

const (
	reviewUsage = "usage: commit-gate review [<base> <tree-ish>]   (bare: the staged change)"
	waiveUsage  = "usage: commit-gate waive <change> [--yes]   (the change commit-gate review names)"
)

// reviewLimit is how long one review may take.
const reviewLimit = 90 * time.Second

// Exit statuses of commit-gate review.
const (
	exitFindings = 3
	exitFailed   = 4
)

// cmdReview implements `commit-gate review [<base> <tree-ish>]`: review the
// staged change, or the one between two trees, unless a result stands, and
// print the result.
func cmdReview(args []string) int {
	if len(args) != 0 && len(args) != 2 {
		dieApprove("%s", reviewUsage)
		return 2
	}
	cwd, _ := os.Getwd()
	repo, err := gatestate.Open(cwd)
	if err != nil {
		return dieApprove("not inside a git repository")
	}
	if repo.Disabled() {
		fmt.Println("commit-gate: repo is opted out; its changes need no review")
		return 0
	}
	var c review.Change
	if len(args) == 2 {
		c, err = review.Between(repo.Dir, args[0], args[1])
	} else {
		c, err = review.Staged(repo.Dir)
	}
	if err != nil {
		return dieApprove("%s", err)
	}
	id, err := c.Identity()
	if err != nil {
		return dieApprove("%s", err)
	}
	if id == "" {
		fmt.Println("commit-gate: nothing to review: the change is empty")
		return 0
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return dieApprove("%s", err)
	}
	by := review.Reviewer{Dir: filepath.Join(release.Layout{Home: home}.State(), "reviewer"), Limit: reviewLimit}
	r, err := record(repo).Review(c, filepath.Join(home, ".claude", "knowledge"), by)
	if err != nil {
		return dieApprove("%s", err)
	}
	fmt.Print(describe(id, r))
	switch {
	case r.Admits():
		return 0
	case r.State == review.Found:
		return exitFindings
	}
	return exitFailed
}

// record is the repo's review record.
func record(repo *gatestate.Repo) review.Record { return review.Record{Dir: repo.ReviewsDir()} }

// describe is a change's result as the user and the agent read it.
func describe(id string, r review.Result) string {
	var b strings.Builder
	state := string(r.State)
	if r.Waived {
		state += ", waived"
	}
	fmt.Fprintf(&b, "change %s: %s\n", id, state)
	if r.Reason != "" {
		fmt.Fprintf(&b, "  %s\n", r.Reason)
	}
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "%s:%d\n  rule: %s\n  what: %s\n  fix : %s\n", f.File, f.Line, f.Rule, f.What, f.Fix)
	}
	if !r.Admits() {
		fmt.Fprintf(&b, "To commit it as it is, have the user run:  commit-gate waive %s\n", id)
	}
	return b.String()
}

// changeID is the form of a change's identity, a git object name's.
var changeID = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// cmdWaive implements `commit-gate waive <change>`: the user's leave to
// commit one change despite the result its review has.
func cmdWaive(args []string) int {
	if code := checkLaunchGuard("waive"); code != 0 {
		return code
	}
	if len(args) == 0 || len(args) > 2 || !changeID.MatchString(args[0]) || len(args) == 2 && args[1] != "--yes" {
		return dieApprove("%s", waiveUsage)
	}
	id := args[0]
	cwd, _ := os.Getwd()
	repo, err := gatestate.Open(cwd)
	if err != nil {
		return dieApprove("not inside a git repository")
	}
	rec := record(repo)
	r, ok, err := rec.Get(id)
	switch {
	case err != nil:
		return dieApprove("%s", err)
	case !ok:
		return dieApprove("no review of change %s in this repo", id)
	case r.State == review.Clean:
		return dieApprove("the review of change %s is clean; there is nothing to waive", id)
	}
	fmt.Print(describe(id, r))
	if !hasYes(args[1:]) {
		if err := confirm.Confirm(fmt.Sprintf("commit-gate — commit this change despite its review?\n%s", describe(id, r))); err != nil {
			return dieApprove("%s", err)
		}
	}
	r.Waived = true
	if err := rec.Put(id, r); err != nil {
		return dieApprove("%s", err)
	}
	fmt.Printf("commit-gate: waived change %s\n", id)
	return 0
}

// checkReviewed asks whether the change git is about to commit in repo may
// land: "" with the identity its result is kept under when it may, "" when
// it needs none, and otherwise the rejection.
func checkReviewed(repo *gatestate.Repo) (id, rejection string, err error) {
	if merging, err := inMerge(repo.Dir); merging || err != nil {
		return "", "", err
	}
	c, err := review.Staged(repo.Dir)
	if err != nil {
		return "", "", err
	}
	id, err = c.Identity()
	if id == "" || err != nil {
		return "", "", err
	}
	r, ok, err := record(repo).Get(id)
	if err != nil {
		return "", "", err
	}
	again := fmt.Sprintf("commit-gate review %s %s", c.Base, c.Tree)
	switch {
	case !ok:
		return id, "commit-gate: change not reviewed.\nReview it first:  " + again + "\n", nil
	case r.Admits():
		return id, "", nil
	case r.State == review.Found:
		return id, "commit-gate: review found breaches.\n" + describe(id, r), nil
	}
	return id, "commit-gate: review failed.\n" + describe(id, r) + "To review it again:  " + again + "\n", nil
}

// inMerge reports whether git is committing a merge in dir.
func inMerge(dir string) (bool, error) {
	err := exec.Command("git", "-C", dir, "rev-parse", "--quiet", "--verify", "MERGE_HEAD").Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

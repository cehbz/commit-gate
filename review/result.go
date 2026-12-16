package review

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cehbz/commit-gate/gatestate"
	"github.com/cehbz/commit-gate/internal/wholefile"
)

// State is what a review came to.
type State string

const (
	Clean  State = "clean"
	Found  State = "findings"
	Failed State = "failed"
)

// Finding is one breach of a rule.
type Finding struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Rule string `json:"rule"` // the rule, quoted
	What string `json:"what"` // what the line does against it
	Fix  string `json:"fix"`
}

// Result is a review's outcome for one change.
type Result struct {
	State    State     `json:"state"`
	Findings []Finding `json:"findings,omitempty"`
	Reason   string    `json:"reason,omitempty"` // why a failed review failed
	Sources  string    `json:"sources"`          // the identity of the sources it was judged by
	Waived   bool      `json:"waived,omitempty"`
	At       time.Time `json:"at"`
}

// Admits reports whether the result lets its change be committed.
func (r Result) Admits() bool { return r.State == Clean || r.Waived }

// Describe is the result of change as the user and the agent read it.
func (r Result) Describe(change string) string {
	var b strings.Builder
	state := string(r.State)
	if r.Waived {
		state += ", waived"
	}
	fmt.Fprintf(&b, "change %s: %s\n", change, state)
	if r.Reason != "" {
		fmt.Fprintf(&b, "  %s\n", r.Reason)
	}
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "%s:%d\n  rule: %s\n  what: %s\n  fix : %s\n", f.File, f.Line, f.Rule, f.What, f.Fix)
	}
	return b.String()
}

// Record keeps the result of each change reviewed and not yet committed, one
// file per change in Dir.
type Record struct{ Dir string }

// RecordOf is repo's review record.
func RecordOf(repo *gatestate.Repo) Record { return Record{Dir: repo.ReviewsDir()} }

func (rec Record) path(change string) string { return filepath.Join(rec.Dir, change+".json") }

// Get returns the change's result; ok is false when it has none.
func (rec Record) Get(change string) (r Result, ok bool, err error) {
	ok, err = wholefile.ReadJSON(rec.path(change), &r)
	return r, ok, err
}

// Put replaces the change's result.
func (rec Record) Put(change string, r Result) error {
	return wholefile.WriteJSON(rec.path(change), r, 0o755)
}

// Remove drops the change's result; a change with none is no error.
func (rec Record) Remove(change string) error {
	if err := os.Remove(rec.path(change)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Review returns the result that stands for c, a change that isn't empty,
// reviewing it by the rules repository at rules when none does and keeping
// what the review came to. A source that can't be read is a failed review.
func (rec Record) Review(c Change, rules string, by Reviewer) (Result, error) {
	id, err := c.Identity()
	if err != nil {
		return Result{}, err
	}
	prior, ok, err := rec.Get(id)
	if err != nil {
		return Result{}, err
	}
	if ok && prior.Admits() {
		return prior, nil
	}
	s, err := Load(rules, c)
	if err != nil {
		r := Result{State: Failed, Reason: err.Error(), At: time.Now()}
		return r, rec.Put(id, r)
	}
	if ok && prior.State == Found && prior.Sources == s.Identity() {
		return prior, nil
	}
	d, err := c.Diff()
	if err != nil {
		return Result{}, err
	}
	r := by.Review(s, d)
	return r, rec.Put(id, r)
}

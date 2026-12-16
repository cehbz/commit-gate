// Package review judges one change against the user's rules with a headless
// Claude run that sees nothing but the rules and the change, and keeps each
// change's result until the commit that lands it (DESIGN.md, Change to
// Waiver).
package review

import "time"

// Change is the difference between two trees of the repo at Dir.
type Change struct {
	Dir  string
	Base string // tree
	Tree string // tree
}

// Staged is the change a commit made now in dir would make: from HEAD's
// tree, or the empty tree before the first commit, to the index's.
func Staged(dir string) (Change, error) { return Change{Dir: dir}, nil }

// Between is the change from base to tree, each any name git resolves to a
// tree.
func Between(dir, base, tree string) (Change, error) { return Change{Dir: dir}, nil }

// Identity names the change by its content, the same on any parent. It is ""
// for an empty change.
func (c Change) Identity() (string, error) { return "", nil }

// Diff is the change as the reviewer reads it, with ten lines of context.
func (c Change) Diff() (string, error) { return "", nil }

// Rule is one of the user's rules: a file of the rules repository, or the
// section of it under one heading.
type Rule struct {
	File string
	Text string
}

// Sources is what the reviewer is given besides the diff.
type Sources struct {
	Instructions string
	Rules        []Rule
	Model        string // the Model section of the repo's DESIGN.md, "" without one
}

// Load reads the sources for a change: the instructions and rules that
// review.json lists at the HEAD of the repository at rules, and the Model as
// the change leaves it.
func Load(rules string, c Change) (Sources, error) { return Sources{}, nil }

// Identity names the sources by their text.
func (s Sources) Identity() string { return "" }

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
func (r Result) Admits() bool { return false }

// Reviewer runs the claude command found on PATH.
type Reviewer struct {
	Dir   string        // the empty directory it runs in, made when missing
	Limit time.Duration // how long a run may take
}

// Review judges diff by s. A run that can't be made or gives no answer is a
// failed Result with its reason.
func (r Reviewer) Review(s Sources, diff string) Result { return Result{State: Failed} }

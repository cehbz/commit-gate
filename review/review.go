package review

import "time"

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

package review

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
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

// Record keeps the result of each change reviewed and not yet committed, one
// file per change in Dir.
type Record struct{ Dir string }

func (rec Record) path(change string) string { return filepath.Join(rec.Dir, change+".json") }

// Get returns the change's result; ok is false when it has none.
func (rec Record) Get(change string) (r Result, ok bool, err error) {
	b, err := os.ReadFile(rec.path(change))
	if os.IsNotExist(err) {
		return Result{}, false, nil
	}
	if err != nil {
		return Result{}, false, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return Result{}, false, fmt.Errorf("%s: %w", rec.path(change), err)
	}
	return r, true, nil
}

// Put replaces the change's result, whole, through a rename.
func (rec Record) Put(change string, r Result) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(rec.Dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(rec.Dir, "tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), rec.path(change))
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

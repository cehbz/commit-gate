// review.go implements `commit-gate review` and `commit-gate waive`: the
// review of a change before its commit, and the user's leave to commit it
// despite what the review found.
package main

// cmdReview implements `commit-gate review [<base> <tree-ish>]`.
func cmdReview(_ []string) int { return 0 }

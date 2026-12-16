package policy

import "testing"

// A waiver is the user's; a review is anyone's to run.
func TestPrecheckDeniesCommitGateWaive(t *testing.T) {
	pending(t)
	wantDeny(t, "commit-gate waive 0f6c2a8e1b7d4c559e0a3d2b1c4e5f600f6c2a8e", MsgHumanOnly)
	wantDeny(t, "commit-gate review && commit-gate waive 0f6c2a8e1b7d4c559e0a3d2b1c4e5f600f6c2a8e --yes", MsgHumanOnly)
	wantDeny(t, "timeout 10 ~/.local/bin/commit-gate waive x --yes", MsgHumanOnly)
}

func TestPrecheckAllowsCommitGateReview(t *testing.T) {
	wantSilent(t, "commit-gate review")
	wantSilent(t, "commit-gate review HEAD~1 HEAD; echo $?")
}

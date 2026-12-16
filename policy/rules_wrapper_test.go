package policy

import "testing"

func TestPrecheckDeniesCommitGateClearBarrier(t *testing.T) {
	pending(t)
	wantDeny(t, "commit-gate clear-barrier "+session, MsgHumanOnly)
	wantDeny(t, "commit-gate clear-barrier "+session+" --yes", MsgHumanOnly)
	wantDeny(t, "echo hi && commit-gate clear-barrier "+session, MsgHumanOnly)
	wantDeny(t, "bash -c 'commit-gate clear-barrier "+session+" --yes'", MsgHumanOnly)
	wantDeny(t, "/Users/x/.local/bin/commit-gate clear-barrier "+session, MsgHumanOnly)
	wantDeny(t, "~/.local/libexec/commit-gate/commit-gate clear-barrier "+session, MsgHumanOnly)
	wantDeny(t, "timeout 10 commit-gate clear-barrier "+session+" --yes", MsgHumanOnly)
	wantDeny(t, "nohup ~/.local/bin/commit-gate clear-barrier "+session, MsgHumanOnly)
}

func TestPrecheckDeniesAHumanOnlyCommandBehindAWrapper(t *testing.T) {
	pending(t)
	wantDeny(t, "timeout 60 commit-gate approve", MsgHumanOnly)
	wantDeny(t, "timeout -s KILL 60 commit-gate approve --yes -F /tmp/m", MsgHumanOnly)
	wantDeny(t, "nohup commit-gate approve-push", MsgHumanOnly)
	wantDeny(t, "env commit-gate disable", MsgHumanOnly)
	wantDeny(t, "env -u X FOO=1 commit-gate disable --yes", MsgHumanOnly)
	wantDeny(t, "nice -n 10 commit-gate approve-deploy", MsgHumanOnly)
	wantDeny(t, "caffeinate -i commit-gate install", MsgHumanOnly)
	wantDeny(t, "stdbuf -oL /Users/x/.local/bin/commit-gate approve", MsgHumanOnly)
	wantDeny(t, "echo f | xargs -n 1 commit-gate approve -F", MsgHumanOnly)
	wantDeny(t, "sudo -u u commit-gate approve", MsgHumanOnly)
	wantDeny(t, "timeout 5 nice commit-gate disable", MsgHumanOnly)
	wantDeny(t, "env bash -c 'commit-gate approve --yes'", MsgHumanOnly)
	wantDeny(t, "timeout 5 $CG approve", MsgUnresolvable)
	wantSilent(t, "timeout 60 commit-gate status")
	wantSilent(t, "nohup commit-gate version")
}

func TestPrecheckDeniesNoVerifyAndConfigInjectionBehindAWrapper(t *testing.T) {
	pending(t)
	wantDeny(t, "timeout 30 git commit --no-verify -m x", MsgNoVerify)
	wantDeny(t, "nice git push --no-verify origin main", MsgNoVerify)
	wantDeny(t, "env git -c core.hooksPath=/tmp/evil commit -m x", MsgHooksPath)
	wantDeny(t, "env GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=commit-gate.disabled GIT_CONFIG_VALUE_0=true git commit -m x", MsgEnvConfig)
	wantDeny(t, "sudo rm -rf /x/.git/commit-gate", MsgWriteTarget)
	wantSilent(t, "timeout 30 git status")
}

func TestPrecheckRemindsOfTheWorkflowOnAWrappedCommitInAGatedRepo(t *testing.T) {
	pending(t)
	gated := fakeCtx()
	gated.GatedCWD = true
	for _, cmd := range []string{"timeout 30 git commit -F /tmp/m", "nice -n 5 git push origin main", "env A=1 git commit -F /tmp/m"} {
		d := Decide(ToolCall{ToolName: "Bash", Command: cmd, CWD: "/w"}, gated)
		if d.Kind != AllowContext || d.Reason != MsgReminder {
			t.Errorf("%q: %+v, want the reminder", cmd, d)
		}
	}
}

// A wrapper passes its environment on: its own prefix assignments, and the
// NAME=value words env and sudo take.
func TestPrecheckDeniesConfigInjectionThroughTheEnvironmentAWrapperPassesOn(t *testing.T) {
	pending(t)
	wantDeny(t, "GIT_CONFIG_COUNT=1 timeout 5 git commit -m x", MsgEnvConfig)
	wantDeny(t, "GIT_CONFIG_COUNT=1 timeout 5 nice git commit -m x", MsgEnvConfig)
	wantDeny(t, "sudo GIT_CONFIG_COUNT=1 git commit -m x", MsgEnvConfig)
	wantDeny(t, "sudo -u u GIT_CONFIG_COUNT=1 git commit -m x", MsgEnvConfig)
	wantSilent(t, "FOO=1 timeout 5 git status")
	wantSilent(t, "sudo FOO=1 git status")
}

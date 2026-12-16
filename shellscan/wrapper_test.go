package shellscan

import (
	"slices"
	"testing"
)

// hasInvocation reports whether r holds an invocation named name whose
// words after the name are exactly args.
func hasInvocation(r Result, name string, args []string) bool {
	for _, i := range names(r) {
		if i.name == name && slices.Equal(i.args, args) {
			return true
		}
	}
	return false
}

func TestTheShellCommandFollowsTheCommandAWrapperRuns(t *testing.T) {
	pending(t)
	cases := []struct {
		cmd  string
		name string
		args []string
	}{
		{"timeout 40 ssh host1 uptime", "ssh", []string{"host1", "uptime"}},
		{"timeout 40s ssh -o BatchMode=yes host1 true", "ssh", []string{"-o", "BatchMode=yes", "host1", "true"}},
		{"timeout -s KILL 40 ssh host1 true", "ssh", []string{"host1", "true"}},
		{"timeout -k 5 -s TERM 1m ssh host1 true", "ssh", []string{"host1", "true"}},
		{"timeout --kill-after=5 --signal=KILL 40 ssh host1 true", "ssh", []string{"host1", "true"}},
		{"timeout --foreground --preserve-status 40 ssh host1 true", "ssh", []string{"host1", "true"}},
		{"env ssh host1 true", "ssh", []string{"host1", "true"}},
		{"env -i ssh host1 true", "ssh", []string{"host1", "true"}},
		{"env -u CLAUDE_CODE_ENTRYPOINT claude -p hi", "claude", []string{"-p", "hi"}},
		{"env A=1 B=2 git push origin main", "git", []string{"push", "origin", "main"}},
		{"env -u X A=1 git push", "git", []string{"push"}},
		{"nice ssh host1 true", "ssh", []string{"host1", "true"}},
		{"nice -n 19 make test", "make", []string{"test"}},
		{"nice -n19 ssh host1 true", "ssh", []string{"host1", "true"}},
		{"nohup ssh host1 true", "ssh", []string{"host1", "true"}},
		{"caffeinate ssh host1 true", "ssh", []string{"host1", "true"}},
		{"caffeinate -dimsu ssh host1 true", "ssh", []string{"host1", "true"}},
		{"caffeinate -i -t 54000 ssh host1 true", "ssh", []string{"host1", "true"}},
		{"stdbuf -oL ssh host1 true", "ssh", []string{"host1", "true"}},
		{"stdbuf -oL -eL ssh host1 true", "ssh", []string{"host1", "true"}},
		{"stdbuf -o 0 ssh host1 true", "ssh", []string{"host1", "true"}},
		{"echo host1 | xargs ssh", "ssh", nil},
		{"echo host1 | xargs -n 1 ssh", "ssh", nil},
		{"echo host1 | xargs -I {} ssh {} uptime", "ssh", []string{"{}", "uptime"}},
		{"echo host1 host2 | xargs -P 4 -n 1 -I{} ssh {} uptime", "ssh", []string{"{}", "uptime"}},
		{"printf 'host1\\0' | xargs -0 ssh", "ssh", nil},
		{"sudo systemctl restart x", "systemctl", []string{"restart", "x"}},
		{"sudo -u root ssh host1 true", "ssh", []string{"host1", "true"}},
		{"sudo -n -u admin -g staff ssh host1 true", "ssh", []string{"host1", "true"}},
		{"sudo -E ssh host1 true", "ssh", []string{"host1", "true"}},
		{"/usr/bin/timeout 40 ssh host1 true", "ssh", []string{"host1", "true"}},
		{"cd /x && timeout 40 ssh host1 true; echo done", "ssh", []string{"host1", "true"}},
		{"timeout 40 nice -n 5 ssh host1 true", "ssh", []string{"host1", "true"}},
		{"timeout 60 commit-gate approve", "commit-gate", []string{"approve"}},
		{"nohup commit-gate approve-push", "commit-gate", []string{"approve-push"}},
		{"env commit-gate disable", "commit-gate", []string{"disable"}},
	}
	for _, c := range cases {
		r := Scan(c.cmd)
		if r.ParseErr {
			t.Errorf("%q: ParseErr", c.cmd)
			continue
		}
		if !hasInvocation(r, c.name, c.args) {
			t.Errorf("%q: no invocation %s %v among %v", c.cmd, c.name, c.args, names(r))
		}
	}
}

func TestTheShellCommandRecursesIntoTheShellAWrapperRuns(t *testing.T) {
	pending(t)
	for _, cmd := range []string{
		"env bash -c 'ssh host1 true'",
		"sudo bash -c 'ssh host1 true'",
		"timeout 40 sh -c 'ssh host1 true'",
		"echo x | xargs bash -c 'ssh host1 true'",
	} {
		if r := Scan(cmd); !hasInvocation(r, "ssh", []string{"host1", "true"}) {
			t.Errorf("%q: no invocation ssh [host1 true] among %v", cmd, names(r))
		}
	}
}

func TestTheWrappedInvocationCarriesEnvsAssignments(t *testing.T) {
	pending(t)
	r := Scan("env -u X GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.hooksPath git commit -m x")
	for _, inv := range r.Invocations {
		if Basename(inv.Name) != "git" {
			continue
		}
		if !HasAssign(inv, "GIT_CONFIG_COUNT") || !HasAssign(inv, "GIT_CONFIG_KEY_0") || HasAssign(inv, "X") {
			t.Errorf("git's assignments = %+v, want GIT_CONFIG_COUNT and GIT_CONFIG_KEY_0", inv.Assigns)
		}
		return
	}
	t.Errorf("no git invocation among %v", names(r))
}

func TestAWrapperWithNoCommandAndAWrapperNameAsDataRunNothingElse(t *testing.T) {
	pending(t)
	for _, c := range []struct {
		cmd  string
		want []inv
	}{
		{"env", []inv{{"env", nil}}},
		{"env -u X", []inv{{"env", []string{"-u", "X"}}}},
		{"echo timeout 40 ssh host1", []inv{{"echo", []string{"timeout", "40", "ssh", "host1"}}}},
		{"grep nohup log.txt", []inv{{"grep", []string{"nohup", "log.txt"}}}},
	} {
		got := names(Scan(c.cmd))
		if len(got) != len(c.want) {
			t.Errorf("%q: got %v want %v", c.cmd, got, c.want)
			continue
		}
		for i := range got {
			if got[i].name != c.want[i].name || !slices.Equal(got[i].args, c.want[i].args) {
				t.Errorf("%q: got %v want %v", c.cmd, got, c.want)
			}
		}
	}
	// The wrapper's own invocation stays beside the one it runs.
	if r := Scan("timeout 40 ssh host1 true"); !hasInvocation(r, "timeout", []string{"40", "ssh", "host1", "true"}) || !hasInvocation(r, "ssh", []string{"host1", "true"}) {
		t.Errorf("timeout 40 ssh host1 true: %v", names(r))
	}
}

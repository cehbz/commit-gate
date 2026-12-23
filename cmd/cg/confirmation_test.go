package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/cehbz/commit-gate/gatestate"
)

// plainlyGated is a new repo the plain build gates.
func plainlyGated(t *testing.T) string {
	t.Helper()
	hooks := filepath.Join(filepath.Dir(plainBin), "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte("[core]\n\thooksPath = "+hooks+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	return mkrepoT(t)
}

// unconfirmed runs prog in dir with a PATH of git alone, so no dialog, and
// with no controlling terminal.
func unconfirmed(t *testing.T, dir, prog string, args ...string) (string, int) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	onlyGit := t.TempDir()
	if err := os.Symlink(git, filepath.Join(onlyGit, "git")); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(prog, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+onlyGit)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := cmd.CombinedOutput()
	if _, exited := err.(*exec.ExitError); err != nil && !exited {
		t.Fatal(err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

// granted reports which of the gate's authorizations repo holds.
func granted(t *testing.T, repo string) string {
	t.Helper()
	r, err := gatestate.Open(repo)
	if err != nil {
		t.Fatal(err)
	}
	var held []string
	for name, path := range map[string]string{"approval": r.ManifestPath(), "push": r.PushTokenPath(), "deploy": r.DeployTokenPath()} {
		if _, err := os.Stat(path); err == nil {
			held = append(held, name)
		}
	}
	return strings.Join(held, " ")
}

// Every command that is the user's alone refuses a flag to skip the
// confirmation, wherever it stands, and does nothing.
func TestNoCommandTakesAFlagToSkipTheConfirmation(t *testing.T) {
	wantUsage := func(t *testing.T, dir string, args ...string) {
		t.Helper()
		_, errStr, code := runIn(t, dir, "feat: x\n", "commit-gate", args...)
		if code == 0 || !strings.Contains(errStr, "usage: commit-gate "+args[0]) || strings.Contains(errStr, "[--yes]") {
			t.Errorf("%v: code=%d stderr=%q; want its usage, naming no --yes", args, code, errStr)
		}
	}
	for _, args := range [][]string{{"approve", "--yes"}, {"approve-push", "--yes"}, {"approve-deploy", "--yes"}} {
		repo := mkrepoT(t)
		wantUsage(t, repo, args...)
		if held := granted(t, repo); held != "" {
			t.Errorf("%v granted: %s", args, held)
		}
	}
	repo := mkrepoT(t)
	wantUsage(t, repo, "disable", "--yes")
	if got := gitGetConfig(t, repo, "commit-gate.disabled"); got != "" {
		t.Errorf("disable --yes opted the repo out: %q", got)
	}
	repo, id := found(t)
	wantUsage(t, repo, "waive", id, "--yes")
	wantUsage(t, repo, "waive", "--yes", id)
	wantReview(t, repo, 3, nil)
	tempHome(t)
	barS(t)
	wantUsage(t, t.TempDir(), "clear-barrier", sessionS, "--yes")
	wantUsage(t, t.TempDir(), "clear-barrier", "--yes", sessionS)
	if denied, _ := bashDenied(t, sessionS, t.TempDir()); !denied {
		t.Error("clear-barrier --yes lifted the barrier")
	}
}

// The launch guard passes a script file, so the confirmation alone stops an
// approval a script runs.
func TestAnApprovalRunFromAScriptWithoutConfirmationRecordsNothing(t *testing.T) {
	msg := filepath.Join(t.TempDir(), "msg")
	if err := os.WriteFile(msg, []byte("feat: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"approve -F " + msg, "approve --yes -F " + msg, "approve-push", "approve-push --yes"} {
		repo := plainlyGated(t)
		script := filepath.Join(t.TempDir(), "x.sh")
		if err := os.WriteFile(script, []byte(plainBin+" "+c+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, code := unconfirmed(t, repo, "/bin/bash", script)
		if held := granted(t, repo); code == 0 || held != "" {
			t.Errorf("%s: code=%d granted=%q output=%q; want nothing granted", c, code, held, out)
		}
	}
}

// The answer the suite gives stands in for the user's only in a build made
// for the tests.
func TestADeployedBuildIgnoresTheTestsAnswer(t *testing.T) {
	t.Setenv("CG_TEST_CONFIRM", "y")
	repo := plainlyGated(t)
	out, code := unconfirmed(t, repo, plainBin, "approve-push")
	if held := granted(t, repo); code == 0 || held != "" || !strings.Contains(out, "no confirmation channel") {
		t.Errorf("code=%d granted=%q output=%q; want an abort for no confirmation channel", code, held, out)
	}
}

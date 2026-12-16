// hooks.go implements the two enforcing git hooks, commit-msg and pre-push,
// and chainLocal, which runs a repo's own hook of the same name first. git
// runs them from the gate's hook directory, which the global core.hooksPath
// names; every other hook there passes through to the repo's own
// (passthrough.go).
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/cehbz/commit-gate/gatestate"
	"github.com/cehbz/commit-gate/review"
)

// localHook returns the repo's own executable hook <repo.Common>/hooks/<name>,
// the native location, whatever core.hooksPath names.
func localHook(repo *gatestate.Repo, name string) (string, bool) {
	path := filepath.Join(repo.Common, "hooks", name)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return "", false
	}
	return path, true
}

// chainLocal runs the repo-local hook <repo.Common>/hooks/<name> — the
// NATIVE git hook location, independent of whatever core.hooksPath is
// configured to — if it exists and is executable, passing args and
// inheriting stdio, with Dir set to the repo's working directory. It
// returns -1 to mean "continue" (no local hook present, or the local hook
// ran and exited 0), or the child's exit code to propagate immediately: a
// hook killed by a signal is 128+signal, as the shell reports it. A hook
// the kernel won't exec (ENOEXEC: no #! line) runs under /bin/sh, as git
// runs it.
func chainLocal(repo *gatestate.Repo, name string, args []string) int {
	path, ok := localHook(repo, name)
	if !ok {
		return -1
	}
	run := func(prog string, argv ...string) error {
		cmd := exec.Command(prog, argv...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Dir = repo.Dir
		return cmd.Run()
	}
	err := run(path, args...)
	if errors.Is(err, syscall.ENOEXEC) {
		err = run("/bin/sh", append([]string{path}, args...)...)
	}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
				return 128 + int(ws.Signal())
			}
			return ee.ExitCode()
		}
		return 1 // couldn't even run it; fail closed
	}
	return -1
}

// cmdCommitMsg implements the commit-msg git hook.
func cmdCommitMsg(args []string) int {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "commit-gate: usage: commit-msg <message-file>")
		return 1
	}
	msgFile := args[0]

	cwd, _ := os.Getwd()
	repo, err := gatestate.Open(cwd)
	if err != nil {
		return 0 // not a repo
	}

	if code := chainLocal(repo, "commit-msg", args); code != -1 {
		return code
	}

	if repo.Disabled() {
		return 0
	}

	content, err := os.ReadFile(msgFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "commit-gate: %s\n", err)
		return 1
	}
	msg := string(content)
	hash := gatestate.CanonicalHash(msg)

	change, rejection, err := checkReviewed(repo)
	if err != nil {
		fmt.Fprintf(os.Stderr, "commit-gate: %s\n", err)
		return 1
	}
	approved, err := gatestate.Approved(repo.ManifestPath(), hash)
	if err != nil {
		fmt.Fprintf(os.Stderr, "commit-gate: %s\n", err)
		return 1
	}
	headMsg, has := repo.HeadMessage()
	admitted := approved || has && gatestate.CanonicalHash(headMsg) == hash
	if admitted && rejection == "" {
		return admit(repo, hash, change)
	}
	if admitted {
		fmt.Fprint(os.Stderr, rejection)
		return 1
	}

	// Stage the rejected message for the human's bare `commit-gate approve`.
	if err := os.WriteFile(repo.PendingPath(), content, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "commit-gate: %s\n", err)
		return 1
	}
	subject := gatestate.Subject(msg)
	fmt.Fprintf(os.Stderr,
		"commit-gate: commit message not approved.\n"+
			"  subject: %s\n"+
			"  sha256 : %s\n"+
			"Have the user run:  commit-gate approve -F <file holding this exact message>\n"+
			"Human override:     git commit --no-verify\n",
		subject, hash)
	fmt.Fprint(os.Stderr, rejection)
	return 1
}

// admit spends what let the commit through: the message's approval and the
// change's review result.
func admit(repo *gatestate.Repo, hash, change string) int {
	if _, err := gatestate.ConsumeApproval(repo.ManifestPath(), hash); err != nil {
		fmt.Fprintf(os.Stderr, "commit-gate: %s\n", err)
		return 1
	}
	if change != "" {
		if err := review.RecordOf(repo).Remove(change); err != nil {
			fmt.Fprintf(os.Stderr, "commit-gate: %s\n", err)
			return 1
		}
	}
	os.Remove(repo.PendingPath())
	return 0
}

// cmdPrePush implements the pre-push git hook.
func cmdPrePush(args []string) int {
	cwd, _ := os.Getwd()
	repo, err := gatestate.Open(cwd)
	if err != nil {
		return 0 // not a repo
	}

	if code := chainLocal(repo, "pre-push", args); code != -1 {
		return code
	}

	if repo.Disabled() {
		return 0
	}

	token := repo.PushTokenPath()
	if _, err := os.Stat(token); err == nil {
		os.Remove(token)
		return 0
	}

	fmt.Fprint(os.Stderr,
		"commit-gate: push not approved.\n"+
			"Have the user run:  commit-gate approve-push\n"+
			"Human override:     git push --no-verify\n")
	return 1
}

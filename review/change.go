// Package review judges one change against the user's rules with a headless
// Claude run that sees nothing but the rules and the change, and keeps each
// change's result until the commit that lands it (DESIGN.md, Change to
// Waiver).
package review

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// Change is the difference between two trees of the repo at Dir.
type Change struct {
	Dir  string
	Base string // tree
	Tree string // tree
}

// git runs git in dir with stdin and returns its output. It leaves
// GIT_DIFF_OPTS out of the environment, which would override the diff's
// lines of context.
func git(dir, stdin string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "GIT_DIFF_OPTS=") })
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

// tree resolves name, any name git knows, to a tree.
func tree(dir, name string) (string, error) {
	out, err := git(dir, "", "rev-parse", "--verify", "--end-of-options", name+"^{tree}")
	return strings.TrimSpace(out), err
}

// Staged is the change a commit made now in dir would make: from HEAD's
// tree, or the empty tree before the first commit, to the index's. Run by
// git's commit-msg hook, it reads the index git commits from.
func Staged(dir string) (Change, error) {
	staged, err := git(dir, "", "write-tree")
	if err != nil {
		return Change{}, err
	}
	base, err := headTree(dir)
	if err != nil {
		return Change{}, err
	}
	return Change{Dir: dir, Base: base, Tree: strings.TrimSpace(staged)}, nil
}

// headTree is HEAD's tree, or the empty tree on a branch with no commit.
func headTree(dir string) (string, error) {
	_, err := git(dir, "", "rev-parse", "--quiet", "--verify", "HEAD")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		empty, err := git(dir, "", "mktree")
		return strings.TrimSpace(empty), err
	}
	if err != nil {
		return "", err
	}
	return tree(dir, "HEAD")
}

// Between is the change from base to to, each any name git resolves to a
// tree.
func Between(dir, base, to string) (Change, error) {
	b, err := tree(dir, base)
	if err != nil {
		return Change{}, err
	}
	t, err := tree(dir, to)
	if err != nil {
		return Change{}, err
	}
	return Change{Dir: dir, Base: b, Tree: t}, nil
}

// diff is the change as git diff-tree prints it with options. diff-tree is
// plumbing and ignores most of the user's diff settings; the options given
// here override those it obeys, .gitmodules' leave to ignore a submodule
// among them, but for a diff driver that git attributes name and the user
// configures: its xfuncname picks the text after a hunk's @@, which the
// identity leaves out, and its binary says whether a file is one.
func (c Change) diff(options ...string) (string, error) {
	args := []string{"-c", "core.quotePath=true", "-c", "diff.suppressBlankEmpty=false",
		"diff-tree", "-r", "-p", "--full-index", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames",
		"--ignore-submodules=none", "--diff-algorithm=myers", "--indent-heuristic", "--src-prefix=a/", "--dst-prefix=b/"}
	return git(c.Dir, "", append(append(args, options...), c.Base, c.Tree)...)
}

// Identity names the change by its content, the same on any parent. It is ""
// for an empty change.
func (c Change) Identity() (string, error) {
	d, err := c.diff("-U3", "--binary")
	if err != nil {
		return "", err
	}
	id, err := git(c.Dir, d, "patch-id", "--verbatim")
	if err != nil {
		return "", err
	}
	id, _, _ = strings.Cut(id, " ")
	if id == "" && d != "" {
		return "", fmt.Errorf("git patch-id names no identity for the change from %s to %s", c.Base, c.Tree)
	}
	return id, nil
}

// Diff is the change as the reviewer reads it, with ten lines of context. Of
// a binary file it says only that it changed.
func (c Change) Diff() (string, error) { return c.diff("-U10") }

// model is the Model section of the DESIGN.md the change leaves, "" when
// there is none.
func (c Change) model() (string, error) {
	names, err := git(c.Dir, "", "ls-tree", "--name-only", "--full-tree", c.Tree, "--", "DESIGN.md")
	if err != nil || names == "" {
		return "", err
	}
	text, err := git(c.Dir, "", "show", c.Tree+":DESIGN.md")
	if err != nil {
		return "", err
	}
	text, _ = section(text, "Model")
	return text, nil
}

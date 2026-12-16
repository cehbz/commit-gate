package review_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cehbz/commit-gate/review"
)

func TestTheSameDifferenceOnAnotherParentIsTheSameChange(t *testing.T) {
	d := repo(t, map[string]string{"f": lines(40, nil), "other": "a\n"})
	write(t, d, map[string]string{"f": lines(40, map[int]string{30: "changed"})})
	before := identity(t, staged(t, d))
	if before == "" {
		t.Fatal("a change has an identity")
	}
	git(t, d, "reset", "-q", "--hard")
	write(t, d, map[string]string{"f": lines(40, map[int]string{2: "two\nmore\nlines"}), "other": "b\n"})
	git(t, d, "commit", "-q", "-m", "another session's")
	write(t, d, map[string]string{"f": lines(40, map[int]string{2: "two\nmore\nlines", 30: "changed"})})
	if after := identity(t, staged(t, d)); after != before {
		t.Fatalf("identity on the new parent = %s, want %s", after, before)
	}
}

func TestADifferentDifferenceIsAnotherChange(t *testing.T) {
	d := repo(t, map[string]string{"f": "one\ntwo\n"})
	seen := map[string]string{}
	for _, c := range []struct {
		what string
		make func()
	}{
		{"an edit", func() { write(t, d, map[string]string{"f": "one\n2\n"}) }},
		{"other content", func() { write(t, d, map[string]string{"f": "one\n3\n"}) }},
		{"other whitespace", func() { write(t, d, map[string]string{"f": "one\n 2\n"}) }},
		{"another file", func() { write(t, d, map[string]string{"g": "one\n2\n"}) }},
		{"a mode", func() { git(t, d, "update-index", "--chmod=+x", "f") }},
		{"a rename", func() { git(t, d, "mv", "f", "h") }},
		{"a removal", func() { git(t, d, "rm", "-q", "f") }},
		{"an empty file", func() { write(t, d, map[string]string{"e": ""}) }},
		{"another empty file", func() { write(t, d, map[string]string{"e2": ""}) }},
		{"a binary file", func() { write(t, d, map[string]string{"b": "\x00\x01"}) }},
		{"another binary file", func() { write(t, d, map[string]string{"b": "\x00\x02"}) }},
	} {
		git(t, d, "reset", "-q", "--hard")
		c.make()
		id := identity(t, staged(t, d))
		if id == "" {
			t.Errorf("%s has no identity", c.what)
		} else if was, ok := seen[id]; ok {
			t.Errorf("%s has the identity of %s", c.what, was)
		}
		seen[id] = c.what
	}
}

func TestAnEmptyChangeHasNoIdentity(t *testing.T) {
	d := repo(t, map[string]string{"f": "one\n"})
	if id := identity(t, staged(t, d)); id != "" {
		t.Fatalf("nothing staged: identity %q, want none", id)
	}
	write(t, d, map[string]string{"f": "two\n"})
	if id := identity(t, staged(t, d)); id == "" {
		t.Fatal("a staged edit has no identity")
	}
}

func TestTheFirstCommitsChangeIsItsWholeTree(t *testing.T) {
	d := t.TempDir()
	git(t, d, "init", "-q")
	write(t, d, map[string]string{"f": "first\n"})
	diff, err := staged(t, d).Diff()
	if err != nil || !strings.Contains(diff, "+first") {
		t.Fatalf("diff = %q, %v; want the file added", diff, err)
	}
}

func TestAChangeIsWhatIsStagedNotTheWorkingTree(t *testing.T) {
	d := repo(t, map[string]string{"f": "one\n"})
	write(t, d, map[string]string{"f": "staged\n"})
	if err := os.WriteFile(filepath.Join(d, "f"), []byte("unstaged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diff, err := staged(t, d).Diff()
	if err != nil || !strings.Contains(diff, "+staged") || strings.Contains(diff, "unstaged") {
		t.Fatalf("diff = %q, %v; want the staged content alone", diff, err)
	}
}

func TestAChangeBetweenTwoNamedTreesIsTheOneTheirCommitMakes(t *testing.T) {
	d := repo(t, map[string]string{"f": "one\n"})
	write(t, d, map[string]string{"f": "two\n"})
	want := identity(t, staged(t, d))
	tree := git(t, d, "write-tree")
	git(t, d, "commit", "-q", "-m", "two")
	for _, names := range [][2]string{{"HEAD~1", "HEAD"}, {"HEAD~1", tree}, {"HEAD~1^{tree}", "HEAD"}} {
		c, err := review.Between(d, names[0], names[1])
		if err != nil {
			t.Fatal(err)
		}
		if id := identity(t, c); id != want || id == "" {
			t.Errorf("between %s: identity %q, want %q", names, id, want)
		}
	}
	if _, err := review.Between(d, "HEAD", "no-such-name"); err == nil {
		t.Error("a name git doesn't know must be refused")
	}
}

func TestTheDiffCarriesTenLinesOfContext(t *testing.T) {
	d := repo(t, map[string]string{"f": lines(60, nil)})
	write(t, d, map[string]string{"f": lines(60, map[int]string{30: "changed"})})
	diff, err := staged(t, d).Diff()
	if err != nil || !strings.Contains(diff, "\n line 20\n") || !strings.Contains(diff, "\n line 40\n") ||
		strings.Contains(diff, "\n line 19\n") || strings.Contains(diff, "\n line 41\n") {
		t.Fatalf("diff = %q, %v; want lines 20 to 40", diff, err)
	}
}

// The user's git settings shape the diffs they read, not the change.
func TestTheUsersDiffSettingsDoNotAlterAChange(t *testing.T) {
	blank := map[int]string{29: ""}
	d := repo(t, map[string]string{"f": lines(60, blank), "g": "x\n"})
	blank[30] = "changed"
	write(t, d, map[string]string{"f": lines(60, blank), "é": "x\n"})
	git(t, d, "mv", "g", "h")
	wantID, wantDiff := identity(t, staged(t, d)), ""
	if wantDiff, _ = staged(t, d).Diff(); wantDiff == "" || wantID == "" {
		t.Fatalf("identity %q, diff %q", wantID, wantDiff)
	}
	for _, kv := range [][2]string{
		{"diff.context", "0"}, {"diff.noprefix", "true"}, {"diff.mnemonicPrefix", "true"}, {"diff.renames", "copies"},
		{"diff.algorithm", "histogram"}, {"color.ui", "always"}, {"diff.external", "false"},
		{"core.quotePath", "false"}, {"diff.suppressBlankEmpty", "true"},
	} {
		git(t, d, "config", kv[0], kv[1])
	}
	if id := identity(t, staged(t, d)); id != wantID {
		t.Errorf("identity %s, want %s", id, wantID)
	}
	if diff, err := staged(t, d).Diff(); diff != wantDiff {
		t.Errorf("diff %q, %v; want %q", diff, err, wantDiff)
	}
}

// .gitmodules can tell git to leave a submodule out of its diffs; a commit
// moves it all the same.
func TestAMovedSubmoduleIsAChangeThoughItsDiffsAreIgnored(t *testing.T) {
	d := repo(t, map[string]string{".gitmodules": "[submodule \"sub\"]\n\tpath = sub\n\turl = ./sub\n\tignore = all\n"})
	at := func(commit string) { git(t, d, "update-index", "--add", "--cacheinfo", "160000,"+commit+",sub") }
	from, to := strings.Repeat("1", 40), strings.Repeat("2", 40)
	at(from)
	git(t, d, "commit", "-q", "-m", "sub")
	at(to)
	if id := identity(t, staged(t, d)); id == "" {
		t.Error("a moved submodule has no identity")
	}
	if diff, err := staged(t, d).Diff(); err != nil || !strings.Contains(diff, "+Subproject commit "+to) {
		t.Errorf("diff = %q, %v; want the submodule's new commit", diff, err)
	}
}

func TestTheReviewerIsToldABinaryFileChangedWithoutItsContent(t *testing.T) {
	pending(t)
	d := repo(t, map[string]string{"f": "x\n"})
	write(t, d, map[string]string{"b.png": "\x00" + strings.Repeat("one", 400), "f": "y\n"})
	first := identity(t, staged(t, d))
	diff, err := staged(t, d).Diff()
	if err != nil || !strings.Contains(diff, "b.png") || !strings.Contains(diff, "+y") || strings.Contains(diff, "GIT binary patch") {
		t.Errorf("diff = %q, %v; want the text change and b.png named without content", diff, err)
	}
	write(t, d, map[string]string{"b.png": "\x00" + strings.Repeat("two", 400)})
	if second := identity(t, staged(t, d)); second == first {
		t.Error("another content of b.png is the same change")
	}
}

// Git slides an added block by its indentation, a choice the user can turn
// off.
func TestTheUsersIndentHeuristicDoesNotAlterAChange(t *testing.T) {
	pending(t)
	block := func(name string) string { return "// doc\nfunc " + name + "() {\n\tx()\n}\n\n" }
	d := repo(t, map[string]string{"f": block("a") + block("c")})
	write(t, d, map[string]string{"f": block("a") + block("b") + block("c")})
	want := identity(t, staged(t, d))
	git(t, d, "config", "diff.indentHeuristic", "false")
	if id := identity(t, staged(t, d)); id != want {
		t.Errorf("identity %s, want %s", id, want)
	}
}

func TestGitsDiffOptionsVariableDoesNotAlterAChange(t *testing.T) {
	pending(t)
	d := repo(t, map[string]string{"f": lines(60, nil)})
	write(t, d, map[string]string{"f": lines(60, map[int]string{30: "changed"})})
	wantID := identity(t, staged(t, d))
	wantDiff, err := staged(t, d).Diff()
	if err != nil || wantDiff == "" {
		t.Fatalf("diff %q, %v", wantDiff, err)
	}
	t.Setenv("GIT_DIFF_OPTS", "-u7")
	if id := identity(t, staged(t, d)); id != wantID {
		t.Errorf("identity %s, want %s", id, wantID)
	}
	if diff, err := staged(t, d).Diff(); diff != wantDiff {
		t.Errorf("diff %q, %v; want %q", diff, err, wantDiff)
	}
}

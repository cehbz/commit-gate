package review_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cehbz/commit-gate/review"
)

const list = `{
  "instructions": "review/code.md",
  "rules": [{"file": "profile.md", "heading": "Design"}, {"file": "style.md"}],
  "self": {"instructions": "review/own.md", "rules": [{"file": "profile.md", "heading": "Voice"}]}
}`

const profile = `# Profile

## Design
Simplest first.

### Detail
Still design.

## Voice
Terse.
`

// rulesRepo is a rules repository holding list, what it names and more.
func rulesRepo(t *testing.T, more map[string]string) string {
	t.Helper()
	files := map[string]string{
		"review.json": list, "profile.md": profile, "style.md": "Whole file.\n",
		"review/code.md": "Review the code.\n", "review/own.md": "Review the rules.\n",
	}
	for k, v := range more {
		files[k] = v
	}
	return repo(t, files)
}

func load(t *testing.T, rules string, c review.Change) review.Sources {
	t.Helper()
	s, err := review.Load(rules, c)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// edited is a repo with files committed and one more edit staged.
func edited(t *testing.T, files map[string]string) string {
	t.Helper()
	d := repo(t, files)
	write(t, d, map[string]string{"f": "edit\n"})
	return d
}

func TestTheSourcesAreTheInstructionsAndTheListedRules(t *testing.T) {
	s := load(t, rulesRepo(t, nil), staged(t, edited(t, nil)))
	if !strings.Contains(s.Instructions, "Review the code.") {
		t.Errorf("instructions %q", s.Instructions)
	}
	if len(s.Rules) != 2 {
		t.Fatalf("rules %+v, want two", s.Rules)
	}
	if r := s.Rules[0]; r.File != "profile.md" || !strings.Contains(r.Text, "Simplest first.") ||
		!strings.Contains(r.Text, "Still design.") || strings.Contains(r.Text, "Terse.") {
		t.Errorf("a heading's rule is its section to the next heading of its level: %+v", r)
	}
	if r := s.Rules[1]; r.File != "style.md" || !strings.Contains(r.Text, "Whole file.") {
		t.Errorf("a rule with no heading is the whole file: %+v", r)
	}
}

func TestOnlyCommittedRulesAreSources(t *testing.T) {
	rules := rulesRepo(t, nil)
	write(t, rules, map[string]string{"style.md": "Staged, not committed.\n"})
	if err := os.WriteFile(filepath.Join(rules, "profile.md"), []byte("gone\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := load(t, rules, staged(t, edited(t, nil)))
	if len(s.Rules) != 2 || !strings.Contains(s.Rules[0].Text, "Simplest first.") || !strings.Contains(s.Rules[1].Text, "Whole file.") {
		t.Fatalf("rules %+v, want those of the rules repository's HEAD", s.Rules)
	}
}

func TestTheRulesRepositoryIsReviewedByItsOwnRules(t *testing.T) {
	rules := rulesRepo(t, nil)
	write(t, rules, map[string]string{"f": "edit\n"})
	link := filepath.Join(t.TempDir(), "knowledge") // reached by another path
	if err := os.Symlink(rules, link); err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(t.TempDir(), "worktree")
	git(t, rules, "worktree", "add", "-q", "--detach", tree)
	write(t, tree, map[string]string{"f": "edit\n"})
	for what, c := range map[string]review.Change{"the repository": staged(t, rules), "its worktree": staged(t, tree)} {
		s := load(t, link, c)
		if !strings.Contains(s.Instructions, "Review the rules.") || len(s.Rules) != 1 || !strings.Contains(s.Rules[0].Text, "Terse.") {
			t.Errorf("%s: sources %+v, want those under self", what, s)
		}
	}
}

func TestTheModelIsTheOneTheChangeLeaves(t *testing.T) {
	rules := rulesRepo(t, nil)
	d := edited(t, map[string]string{"DESIGN.md": "# D\n\n## Model\nOld model.\n\n## Tests\nNot model.\n"})
	if m := load(t, rules, staged(t, d)).Model; !strings.Contains(m, "Old model.") || strings.Contains(m, "Not model.") {
		t.Errorf("model %q, want the Model section alone", m)
	}
	write(t, d, map[string]string{"DESIGN.md": "# D\n\n## Model\nNew model.\n"})
	if m := load(t, rules, staged(t, d)).Model; !strings.Contains(m, "New model.") {
		t.Errorf("model %q, want the staged one", m)
	}
	if m := load(t, rules, staged(t, edited(t, nil))).Model; m != "" {
		t.Errorf("model %q in a repo with no DESIGN.md, want none", m)
	}
}

func TestAMissingSourceIsNamed(t *testing.T) {
	c := staged(t, edited(t, nil))
	for _, m := range []struct{ what, rules, want string }{
		{"the repository", filepath.Join(t.TempDir(), "none"), "none"},
		{"the list", repo(t, map[string]string{"x": "x\n"}), "review.json"},
		{"a listed file", rulesRepo(t, map[string]string{"review.json": strings.Replace(list, "style.md", "gone.md", 1)}), "gone.md"},
		{"a listed heading", rulesRepo(t, map[string]string{"review.json": strings.Replace(list, "Design", "Renamed", 1)}), "Renamed"},
		{"the instructions", rulesRepo(t, map[string]string{"review.json": strings.Replace(list, "review/code.md", "review/gone.md", 1)}), "review/gone.md"},
	} {
		if _, err := review.Load(m.rules, c); err == nil || !strings.Contains(err.Error(), m.want) {
			t.Errorf("without %s: error %v, want one naming %s", m.what, err, m.want)
		}
	}
}

func TestTheSourcesAreIdentifiedByTheirText(t *testing.T) {
	rules, d := rulesRepo(t, nil), edited(t, map[string]string{"DESIGN.md": "## Model\nM.\n"})
	first := load(t, rules, staged(t, d)).Identity()
	if first == "" {
		t.Fatal("sources have an identity")
	}
	write(t, rules, map[string]string{"profile.md": strings.Replace(profile, "Terse.", "Terser.", 1), "more.md": "x\n"})
	git(t, rules, "commit", "-q", "-m", "nothing the code's review is given")
	if id := load(t, rules, staged(t, d)).Identity(); id != first {
		t.Errorf("a commit that leaves the sources' text alone changed their identity")
	}
	write(t, d, map[string]string{"DESIGN.md": "## Model\nM2.\n"})
	second := load(t, rules, staged(t, d)).Identity()
	write(t, rules, map[string]string{"style.md": "Another rule.\n"})
	git(t, rules, "commit", "-q", "-m", "a rule")
	third := load(t, rules, staged(t, d)).Identity()
	write(t, rules, map[string]string{"review/code.md": "Review harder.\n"})
	git(t, rules, "commit", "-q", "-m", "the instructions")
	if fourth := load(t, rules, staged(t, d)).Identity(); second == first || third == second || fourth == third {
		t.Errorf("identities %s %s %s %s: the Model, a rule and the instructions each change it", first, second, third, fourth)
	}
}

func TestAHashLineInACodeFenceIsNoHeading(t *testing.T) {
	rules := rulesRepo(t, map[string]string{"profile.md": "## Design\n```sh\n# a comment\n```\nAfter the fence.\n\n## Voice\nTerse.\n"})
	s := load(t, rules, staged(t, edited(t, nil)))
	if len(s.Rules) != 2 || !strings.Contains(s.Rules[0].Text, "After the fence.") || strings.Contains(s.Rules[0].Text, "Terse.") {
		t.Fatalf("rules %+v, want the whole section under Design", s.Rules)
	}
}

func TestAListMissingAnEntryIsRefusedNamingTheEntry(t *testing.T) {
	pending(t)
	c := staged(t, edited(t, nil))
	for missing, list := range map[string]string{
		"instructions": `{"rules": [{"file": "style.md"}]}`,
		"rules":        `{"instructions": "review/code.md"}`,
		"file":         `{"instructions": "review/code.md", "rules": [{"heading": "Design"}]}`,
	} {
		_, err := review.Load(rulesRepo(t, map[string]string{"review.json": list}), c)
		if err == nil || !strings.Contains(err.Error(), "review.json") || !strings.Contains(err.Error(), `"`+missing+`"`) {
			t.Errorf("without %s: error %v, want one naming review.json and %q", missing, err, missing)
		}
	}
}

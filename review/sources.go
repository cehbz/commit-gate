package review

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cehbz/commit-gate/gatestate"
)

// listFile names the sources, at the root of the rules repository.
const listFile = "review.json"

// list is review.json: what every repo's changes are reviewed by, and under
// self what the rules repository's own are.
type list struct {
	selection
	Self *selection `json:"self"`
}

type selection struct {
	Instructions string `json:"instructions"`
	Rules        []struct {
		File    string `json:"file"`
		Heading string `json:"heading"` // "" is the whole file
	} `json:"rules"`
}

// Rule is one of the user's rules: a file of the rules repository, or the
// section of it under one heading.
type Rule struct {
	File string
	Text string
}

// Sources is what the reviewer is given besides the diff.
type Sources struct {
	Instructions string
	Rules        []Rule
	Model        string // the Model section of the repo's DESIGN.md, "" without one
}

// Load reads the sources for a change: the instructions and rules that
// review.json lists at the HEAD of the repository at rules, and the Model as
// the change leaves it.
func Load(rules string, c Change) (Sources, error) {
	committed := func(file string) (string, error) { return git(rules, "", "cat-file", "blob", "HEAD:"+file) }
	text, err := committed(listFile)
	if err != nil {
		return Sources{}, err
	}
	var l list
	if err := json.Unmarshal([]byte(text), &l); err != nil {
		return Sources{}, fmt.Errorf("%s in %s: %w", listFile, rules, err)
	}
	sel := l.selection
	if l.Self != nil {
		own, err := sameRepo(rules, c.Dir)
		if err != nil {
			return Sources{}, err
		}
		if own {
			sel = *l.Self
		}
	}
	var s Sources
	if s.Instructions, err = committed(sel.Instructions); err != nil {
		return Sources{}, err
	}
	for _, r := range sel.Rules {
		text, err := committed(r.File)
		if err != nil {
			return Sources{}, err
		}
		if r.Heading != "" {
			found := false
			if text, found = section(text, r.Heading); !found {
				return Sources{}, fmt.Errorf("%s in %s has no heading %q, which %s lists", r.File, rules, r.Heading, listFile)
			}
		}
		s.Rules = append(s.Rules, Rule{File: r.File, Text: text})
	}
	s.Model, err = model(c)
	return s, err
}

// sameRepo reports whether a and b are in one repository, worktrees
// included.
func sameRepo(a, b string) (bool, error) {
	ra, err := gatestate.Open(a)
	if err != nil {
		return false, err
	}
	rb, err := gatestate.Open(b)
	if err != nil {
		return false, err
	}
	return ra.Common == rb.Common, nil
}

// model is the Model section of the DESIGN.md the change leaves, "" when
// there is none.
func model(c Change) (string, error) {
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

// section is the part of a Markdown text under heading, its own line
// included, up to the next heading of its level or a higher one. A # line in
// a code fence is no heading.
func section(text, heading string) (string, bool) {
	var b strings.Builder
	level, fenced := 0, false
	for _, line := range strings.SplitAfter(text, "\n") {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}
		title := strings.TrimLeft(line, "#")
		if n := len(line) - len(title); !fenced && n > 0 && strings.HasPrefix(title, " ") {
			switch {
			case level == 0 && strings.TrimSpace(title) == heading:
				level = n
			case level > 0 && n <= level:
				return b.String(), true
			}
		}
		if level > 0 {
			b.WriteString(line)
		}
	}
	return b.String(), level > 0
}

// prompt is what the reviewer reads before the diff.
func (s Sources) prompt() string {
	var b strings.Builder
	b.WriteString(s.Instructions + "\n## Rules\n")
	for _, r := range s.Rules {
		fmt.Fprintf(&b, "\nFrom %s:\n\n%s", r.File, r.Text)
	}
	if s.Model != "" {
		b.WriteString("\n## Model\n\n" + s.Model)
	}
	return b.String()
}

// Identity names the sources by their text.
func (s Sources) Identity() string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s.prompt()))) }

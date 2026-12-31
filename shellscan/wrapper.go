package shellscan

import "strings"

// wrapper is how one wrapper command reads the words before the command it
// runs (DESIGN.md, Keeping the agent from going around): its options, their values, its
// assignments and its own operands, all skipped.
type wrapper struct {
	shortValue    string          // short options taking a value, attached (-n19) or as the next word (-n 19)
	shortOptional string          // short options taking a value only attached (xargs -i{}), never the next word
	longValue     map[string]bool // long options taking a value, attached (--signal=KILL) or as the next word
	assigns       bool            // NAME=value words before the command set the environment (env, sudo)
	operands      int             // the wrapper's own operands before the command (timeout's duration)
}

func longOpts(opts ...string) map[string]bool {
	m := make(map[string]bool, len(opts))
	for _, o := range opts {
		m[o] = true
	}
	return m
}

// wrappers are the wrappers the shell command follows, by basename.
var wrappers = map[string]wrapper{
	// timeout [-s SIG] [-k DUR] [--foreground] [--preserve-status] [-v] DURATION COMMAND
	"timeout": {shortValue: "ks", longValue: longOpts("--kill-after", "--signal"), operands: 1},
	// env [-i0v] [-u NAME] [-C DIR] [-P PATH] [-S STRING] [NAME=VALUE]... COMMAND
	"env": {shortValue: "CPSu", longValue: longOpts("--chdir", "--split-string", "--unset"), assigns: true},
	// nice [-n ADJ | -ADJ] COMMAND
	"nice": {shortValue: "n", longValue: longOpts("--adjustment")},
	// nohup COMMAND
	"nohup": {},
	// caffeinate [-dimsu] [-t SECONDS] [-w PID] COMMAND (macOS)
	"caffeinate": {shortValue: "tw"},
	// stdbuf [-i MODE] [-o MODE] [-e MODE] COMMAND
	"stdbuf": {shortValue: "eio", longValue: longOpts("--error", "--input", "--output")},
	// xargs: -a -d -E -I -L -n -P -s (GNU) and -J -R (BSD) take a value;
	// GNU's -e -i -l take one only attached.
	"xargs": {shortValue: "EIJLPRadns", shortOptional: "eil",
		longValue: longOpts("--arg-file", "--delimiter", "--max-args", "--max-chars", "--max-procs", "--process-slot-var")},
	// sudo [-u USER] [-g GROUP] [-C NUM] [-D DIR] [-h HOST] [-p PROMPT]
	// [-r ROLE] [-t TYPE] [-T TIMEOUT] [-U USER] [-c CLASS] [NAME=VALUE]... COMMAND
	"sudo": {shortValue: "CDTUcghprtu", assigns: true,
		longValue: longOpts("--chdir", "--close-from", "--command-timeout", "--group", "--host", "--login-class",
			"--other-user", "--prompt", "--role", "--type", "--user")},
}

// wrapped returns the invocation inv runs when inv is a wrapper, and false
// when it isn't one or runs no command (a bare env prints the
// environment). The wrapped invocation carries inv's prefix assignments and
// the wrapper's own NAME=value words, since a wrapper passes its
// environment on.
func (inv Invocation) wrapped() (Invocation, bool) {
	w, ok := wrappers[Basename(inv.Name)]
	if !ok || !inv.HasCommand {
		return Invocation{}, false
	}
	assigns := append([]Assign(nil), inv.Assigns...)
	operands := w.operands
	options := true
	args := inv.Args
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case options && a.Literal && a.Text == "--":
			options = false
		case options && strings.HasPrefix(a.Text, "-"):
			// A non-literal option word has its value attached, as an
			// expansion (-n$N) that Text leaves out, so only a literal one
			// takes the next word.
			if a.Literal && w.takesNext(a.Text) {
				i++
			}
		case w.assigns && isAssign(a.Text):
			name, _, _ := strings.Cut(a.Text, "=")
			assigns = append(assigns, Assign{Name: name, Value: a.After(len(name) + 1)})
		case operands > 0:
			operands--
		default:
			return Invocation{Name: a, Args: args[i+1:], Assigns: assigns, HasCommand: true}, true
		}
	}
	return Invocation{}, false
}

// takesNext reports whether the option word opt, as written, takes the
// next word as its value.
func (w wrapper) takesNext(opt string) bool {
	if strings.HasPrefix(opt, "--") {
		name, _, attached := strings.Cut(opt, "=")
		return w.longValue[name] && !attached
	}
	for j := 1; j < len(opt); j++ { // a cluster of short options
		c := opt[j]
		if strings.IndexByte(w.shortOptional, c) >= 0 {
			return false
		}
		if strings.IndexByte(w.shortValue, c) >= 0 {
			return j == len(opt)-1 // the value is the rest of the word, or the next word
		}
	}
	return false
}

// isAssign reports whether word is NAME=value with NAME a shell variable name.
func isAssign(word string) bool {
	name, _, ok := strings.Cut(word, "=")
	if !ok || name == "" {
		return false
	}
	for i, c := range name {
		letter := c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		digit := c >= '0' && c <= '9'
		if !letter && (i == 0 || !digit) {
			return false
		}
	}
	return true
}

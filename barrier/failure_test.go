package barrier

import (
	"strings"
	"testing"
)

func TestEachMeasuredFailureTextInALineIsAnAuthenticationFailure(t *testing.T) {
	for _, line := range []string{
		"me@203.0.113.7: Permission denied (publickey,password).",
		"git@github.com: Permission denied (publickey).",
		"Permission denied, please try again.",
		"Received disconnect from 203.0.113.7 port 22:2: Too many authentication failures",
		`sign_and_send_pubkey: signing failed for ED25519 "/Users/u/.ssh/id_ed25519" from agent: communication with agent failed`,
		"Host key verification failed.",
		"sudo: a password is required",
		"sudo: a terminal is required to read the password; either use the -S option to read from standard input or configure an askpass helper",
		"[ERROR] 2026/11/02 10:00:00 could not read secret 'op://vault/item/field': error initializing client: authorization timeout",
		"[ERROR] 2026/11/18 09:04:00 account is not signed in",
		"[ERROR] 2026/11/18 09:04:00 You are not currently signed in. Please run `op signin --help` for instructions",
		"fatal: could not read Username for 'https://github.com': terminal prompts disabled",
		"remote: Invalid username or token.\nfatal: Authentication failed for 'https://github.com/u/r.git/'",
	} {
		last := line[strings.LastIndex(line, "\n")+1:]
		output := "first line\n" + line + "\nlast line\n"
		got, ok := Failure(output)
		if !ok || got != last {
			t.Errorf("Failure(%q) = %q, %v; want %q, true", output, got, ok, last)
		}
	}
}

func TestTheFailureLineIsALineOfTheOutputHoldingAFailureText(t *testing.T) {
	// The live barrier of 2026-12-12: two failure lines in one output.
	output := `sign_and_send_pubkey: signing failed for ED25519 "/Users/u/.ssh/id_ed25519" from agent: communication with agent failed` + "\n" +
		"me@203.0.113.7: Permission denied (publickey,password).\n"
	got, ok := Failure(output)
	if !ok {
		t.Fatalf("Failure(%q): no failure", output)
	}
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	if got != lines[0] && got != lines[1] {
		t.Errorf("Failure(%q) = %q, want one of its lines %q", output, got, lines)
	}
}

func TestOrdinaryOutputIsNotAnAuthenticationFailure(t *testing.T) {
	for _, output := range []string{
		"",
		"Welcome to Ubuntu 24.04 LTS\n up 3 days, load average: 0.10\n",
		"rm: x: Permission denied\n",
		"ls: cannot open directory '/root': Permission denied\n",
		"bash: ./run.sh: Permission denied\n",
		"Authentication succeeded (publickey).\n",
		"Everything up-to-date\n",
	} {
		if got, ok := Failure(output); ok {
			t.Errorf("Failure(%q) = %q, true; want no failure", output, got)
		}
	}
	// A failure text among ordinary lines still counts.
	if _, ok := Failure("rm: x: Permission denied\nHost key verification failed.\n"); !ok {
		t.Error("a failure line after an ordinary Permission denied was not found")
	}
}

// A document or a test that quotes a failure text, printed beside a login
// command, is no failure.
func TestAQuotedFailureTextIsNotAnAuthenticationFailure(t *testing.T) {
	pending(t)
	for _, output := range []string{
		"- **Authentication failure:** one of the texts `Permission denied (publickey`, `Host key verification failed`.\n",
		`		"git@github.com: Permission denied (publickey).",`,
		`+	publickey = "me@203.0.113.7: Permission denied (publickey,password)."`,
		"grep -c 'sudo: a password is required' notes\n",
		"\t\t`[ERROR] 2026/11/02 10:00:00 could not read secret 'op://v/i/f': error initializing client: authorization timeout`,\n",
	} {
		if got, ok := Failure(output); ok {
			t.Errorf("Failure(%q) = %q, true; want no failure", output, got)
		}
	}
	// A quote closed before the text, or opened after it, quotes something else.
	for _, line := range []string{
		"[ERROR] 2026/11/02 10:00:00 could not read secret 'op://v/i/f': error initializing client: authorization timeout",
		`sign_and_send_pubkey: signing failed for ED25519 "/Users/u/.ssh/id_ed25519" from agent: communication with agent failed`,
		`the docs say "Host key verification failed" git@github.com: Permission denied (publickey).`,
		`the docs say "Host key verification failed"; Host key verification failed.`,
		"the docs say `Authentication failed`; sudo: a password is required",
	} {
		if got, ok := Failure("\"quoted\" and \"left open\n" + line + "\n"); !ok || got != line {
			t.Errorf("Failure with %q = %q, %v; want that line", line, got, ok)
		}
	}
}

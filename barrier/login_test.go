package barrier

import (
	"testing"

	"github.com/cehbz/commit-gate/shellscan"
)

func runsLogin(cmd string) bool {
	return RunsLogin(shellscan.Scan(cmd))
}

func TestTheProgramsThatAuthenticateAreLoginCommands(t *testing.T) {
	pending(t)
	for _, cmd := range []string{
		"ssh host1 uptime",
		"ssh -o BatchMode=yes -o ConnectTimeout=5 host1 true",
		"scp f host2:/tmp/",
		"sftp host1",
		"rsync -a x/ host1:/srv/x/",
		"mosh host1",
		"ssh-add -l",
		"op read op://vault/item/field",
		"sudo systemctl restart x",
		"/usr/bin/ssh host1 true",
	} {
		if !runsLogin(cmd) {
			t.Errorf("%q: not a login command", cmd)
		}
	}
}

func TestGitIsALoginCommandOnlyWithANetworkSubcommand(t *testing.T) {
	pending(t)
	for _, cmd := range []string{
		"git fetch origin",
		"git pull --rebase",
		"git push origin main",
		"git clone git@github.com:u/r.git",
		"git ls-remote https://github.com/u/r.git",
		"git -C ~/projects/x push",
	} {
		if !runsLogin(cmd) {
			t.Errorf("%q: not a login command", cmd)
		}
	}
	for _, cmd := range []string{"git log --oneline", "git commit -F /tmp/m", "git status", "git push-hook-test"} {
		if runsLogin(cmd) {
			t.Errorf("%q: a login command", cmd)
		}
	}
}

func TestAProgramThatRunsALoginCommandItselfIsNotOne(t *testing.T) {
	pending(t)
	for _, cmd := range []string{
		"cat ~/.ssh/config",
		"grep 'Permission denied' log.txt",
		"go run ./cmd/categorize run",
		"make deploy HOST=host1",
		"echo ssh host1",
		"man ssh",
	} {
		if runsLogin(cmd) {
			t.Errorf("%q: a login command", cmd)
		}
	}
	if !runsLogin("make deploy && ssh host1 true") {
		t.Error("ssh after make deploy: not a login command")
	}
}

func TestALoginCommandAnywhereInTheShellCommandCounts(t *testing.T) {
	pending(t)
	for _, cmd := range []string{
		"cd /x && ssh host1 uptime",
		"echo start; ssh host1 uptime | tail -1",
		"for h in host1 host2; do ssh $h uptime; done",
		"bash -c 'ssh host1 uptime'",
		`sh -c "git push origin main"`,
		"echo $(op read op://v/i/f)",
		"timeout 40 ssh host1 uptime",
		"timeout 60 ssh -o BatchMode=yes host1 true",
		"nice -n 19 ssh host1 true",
		"env -u X git push",
		"nohup rsync -a x/ host1:/x/ &",
		"caffeinate -i -t 600 scp f host1:/tmp/",
		"echo host1 | xargs -I {} ssh {} uptime",
	} {
		if !runsLogin(cmd) {
			t.Errorf("%q: not a login command", cmd)
		}
	}
}

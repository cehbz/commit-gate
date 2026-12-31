# commit-gate: design

"I" is the user. *(not yet)* marks what is decided and not built; the README's Roadmap gives the order.

## User scenarios

1. **Approving a commit.** An agent finishes a change and shows me the message. I approve that exact text, once, and the commit goes through.
   - If the message changes afterwards, the commit is refused and I'm shown it again.
2. **An agent tries to commit when I haven't approved it.** Nothing is committed, and I'm asked to approve it.
   - The agent can't approve for me, switch the gate off or go around it.
3. **A long job.** I approve all its messages together, before it starts or when I get back. Meanwhile the work goes on.
   - A commit nobody planned needs only its own message approved.
4. **Reviewing the change.** Before a commit, the change is checked against my written rules, and what it finds is fixed first.
   - If the reviewer is wrong or can't run, I can let that one change through anyway, told in plain words what I'd be accepting *(plain words: not yet)*.
5. **Pushing.** I approve one push along with the commits.
   - If the push fails, the approval is used up and I give another.
6. **Several repos.** One piece of work changes several repos. I approve all the commits and pushes together, once *(not yet: today I confirm each repo's commits, then its push)*.
   - If one repo is refused, the others still land and I'm told which is left.
7. **Several sessions in one repo.** I approve each session's commits separately, and no session can commit or push another's work *(not yet)*.
   - A push that would carry another session's commits is refused, unless I've approved that session's push too *(not yet)*.
8. **A plan changes.** When a session makes a new list of commits, any approval that isn't on it is cancelled then, before I'm shown the list. What I've already approved and hasn't changed stays approved *(not yet)*.
9. **A login fails.** That may mean something is wrong, so the agent stops and tells me what failed, and I decide what happens next.
   - Until I clear it, the session can read, edit files and talk to me and its subagents, but can't run commands or reach other systems *(not yet: today it can only read)*.
10. **Every repo is gated,** on every machine, from the moment I create or clone it, without any work from me. No repo is exempt *(not yet: today I can explicitly opt one out)*. A program saving its own undo history isn't covered.
    - If something takes the gate out of a repo, it is put back without my doing anything *(not yet: today a session started there tells me when a setting bypasses the gate)*.
11. **The gate itself breaks.** Commits are refused, never let through *(not yet where the gate's files are missing: git then runs no hook, and the commit lands)*.

## Model

```
                +-----------+
                |  Session  |
                +-----------+
            0..1 |         | 0..1
           plans |         | asks for
               * |         | *
+--------+ 0..1 1 +--------+ *    0..1 +------+
| Review |--------| Commit |-----------| Push |
+--------+ judges +--------+  carries  +------+
```

A commit or push without a session is one I make in a terminal, and it needs approval too.

| Object | Attributes | Behaviors |
|---|---|---|
| **Commit** | repo; message; change, which may not exist yet when the message is approved; state: planned, approved, landed, cancelled | `Commit.Approve()`, `Commit.Reword(message)`, `Commit.Land()`, `Commit.Cancel()` |
| **Review** | the change it judged; outcome: clean, findings, failed; waived | `Review.Run()`, `Review.Waive()` |
| **Push** | repo; state: planned, approved, used | `Push.Approve()`, `Push.Send()` |
| **Session** | its list of commits and pushes; the failed login that stopped it | `Session.Plan(commits)`, `Session.Ask()`, `Session.May(action)`, `Session.Stop(failedLogin)`, `Session.Clear()` |

- A commit lands only if I approved its exact message and its change has a clean or waived review. The few that need neither are under Landing a commit.
- Only I approve, waive or clear a stopped session.
- An approval is good for one commit in one repo, or one attempt to push from it.
- A review or waiver holds only for the change it was made on. Running it again can't make a finding go away.
- An approval belongs to one session *(not yet: today to the repo, for any session)*. `Commit.Cancel()` and `Session.Plan()` come with it.

## How it works
One Go program does everything. Its name on PATH is `commit-gate`, and git and Claude Code run it under their hooks' names:

| Hook | Run by | Does |
|---|---|---|
| `commit-msg` | git, on each commit | lands or refuses the commit |
| `pre-push` | git, on each push | sends or refuses the push |
| every other git hook | git | runs the repo's own hook of that name, from its `.git/hooks`, and nothing else |
| precheck | Claude Code, before each tool call | refuses what would go around the gate, and everything but reads in a stopped session |
| postcheck | Claude Code, after Bash and Read | notices a failed login |
| session check | Claude Code, at session start | tells me and the agent, with the fix, when the machine's global setting or the repo's own bypasses the gate; changes nothing |

The commands, the files the gate installs and where, release and deploy are in [docs/operation.md](docs/operation.md).

### Approving (scenarios 1, 3, 8)
- **What is approved** is a message in one repo, shared by its worktrees. The gate keeps its subject and the SHA-256 of its text. Carriage returns, trailing spaces and trailing blank lines don't count. The repo has to be enabled (Every repo gated, below).
- **Several at once:** `approve` takes a file of messages, or the one-line `git commit -m` messages in a plan. Given neither, it takes the repo's pending message, or standard input when there is none.
- **The pending message** is the last one refused in the repo for lack of approval, whichever session wrote it. It is cleared when it is approved this way or when any commit lands.
- **Confirming:** every message is printed in full, then I confirm in a macOS dialog or on the terminal. With neither available the command aborts. Nothing skips this. It covers `approve`, `approve-push`, `approve-deploy`, `waive`, `clear-barrier` and `disable`.
- **Blind pastes:** those same commands look at the shell command that launched them, and refuse if it runs anything besides `cd` and `commit-gate`, computes a name or argument, or can't be parsed. An interactive shell passes; a launching process that can't be read passes with a note.
- **Taking approvals back:** `clear-approvals` drops all of a repo's approvals, its push and deploy approvals included, until cancelling is automatic.

### Reviewing (scenario 4)
- **The change** is the difference between HEAD's files and the staged ones, identified by its content (`git patch-id --verbatim`, three lines of context). The same change on a different parent keeps its review.
- **The reviewer** is a headless Claude with no tools, hooks, plugins or settings of mine beyond the login, run in an empty directory. It gets the review instructions, my rules, the repo's Model as the change leaves it, and the diff with ten lines of context; a binary file is only named. Instructions and rules come from the last commit of my rules repository, so an uncommitted edit has no effect. That repository's own commits have their own rules.
- **The result** is clean; findings, each quoting the rule, the file and line, the breach and the fix; or failed: no `claude`, an error, no answer in 90 s, an unreadable answer or a missing source.
- **Reviewing again:** a clean or waived change isn't reviewed again. A change with findings is reviewed again only once the instructions, rules or Model have changed. A failed review can be run again at any time.
- **Waiving** shows me the findings or the failure first. It refuses a change that is clean or has no result.
- **Kept until** the commit lands. Anyone may run a review, the agent included.

### Landing a commit (scenarios 1, 2, 4)
- The repo's own `commit-msg` hook runs first, and its failure stops the commit.
- Then two questions: is the message approved, and is the change's review clean or waived? Both must hold. A refusal uses up nothing; a commit that lands uses the approval, and any duplicate of it, and the review.
- A message equal to the last commit's needs no approval, so that a commit can be amended. An empty change or a merge needs no review. An opted-out repo needs neither.
- A refusal gives every reason, each with the command that settles it: `commit message not approved`, `change not reviewed`, `review found breaches`, `review failed`. The commit check never runs a review itself.

### Pushing (scenarios 5–7)
- The repo's own `pre-push` hook runs first. Then the push goes if one is approved, and uses the approval whether or not the remote accepts it.
- Approving a commit cancels a push already approved in that repo, since that approval can't cover commits that came after it. So one session's approval can cancel another's push.

### Keeping the agent from going around (scenario 2)
The gate guards against an agent that talks itself into something, not against sabotage. A way around it that takes deliberate indirection isn't a bug; the known ones are in [TODO.md](TODO.md).

The precheck parses each Bash and Monitor command and checks file edits. In an enabled repo, a commit or push it lets through comes with a reminder of the workflow. It refuses:
- `--no-verify` on a commit or push;
- running `approve`, `approve-push`, `approve-deploy`, `waive`, `clear-barrier`, `disable` or `install`, by name or by path;
- opting a repo out, or pointing `core.hooksPath` anywhere but at the gate, including through `git -c`, `GIT_CONFIG_*`, or removing or renaming the `core` section;
- writing the gate's own files and state, a repo's `.git/config`, hooks or gate state, or the global git config; and, with the file tools, Claude Code's `settings.json`;
- a command it can't parse, or whose name, or whose word after `commit-gate`, it can't read, such as one held in a variable, since it could be a commit or an approval.

How it reads a command, which the blind-paste check and the postcheck share:
- It follows every statement, pipeline and subshell, `bash`, `sh` or `zsh -c` up to four deep, and what `timeout`, `env`, `nice`, `nohup`, `caffeinate`, `stdbuf`, `xargs` and `sudo` run.
- Strings and heredocs are data and never matched. The only variable it resolves is `$HOME`, in a path being written.
- A write is a redirect, `rm`, `mv`, `cp`, `tee`, `truncate` or `sed -i`. Copying out of a protected file is allowed; moving one isn't.

The gate's files change only through a deploy, which the agent may run and which needs my approval. The gate's source isn't protected.

### Stopping at a failed login (scenario 9)
- **A login command** is `ssh`, `scp`, `sftp`, `rsync`, `mosh`, `ssh-add`, `op`, `sudo`, or git's `fetch`, `pull`, `push`, `clone` or `ls-remote`, anywhere in a command. One run inside another program, such as `make deploy`, isn't seen.
- **It failed** when a line of its output holds one of these, with no quote mark, apostrophe or backtick left open before it on the line:
  - ssh: `Permission denied (publickey`, `Permission denied, please try again`, `Too many authentication failures`, `sign_and_send_pubkey: signing failed`, `Host key verification failed`
  - sudo: `sudo: a password is required`, `sudo: a terminal is required`
  - op: `authorization timeout`, `account is not signed in`, `not currently signed in`
  - git over HTTPS: `could not read Username`, `Authentication failed`
- **In the background:** the postcheck remembers the output file of a login command that runs in the background, however it got there, and treats a later read of it as that command's output. It knows the file by its name, whatever path leads to it, in Read or in a shell command.
- **The stop** covers the session and its subagents, and leaves them only Read, Grep and Glob. It keeps the failure line, the command and the time; a later failure replaces them. The agent is told to stop and pass the failure on, and I'm told the command that clears it. It never expires. The commands and code call it a `barrier`; that name goes *(not yet)*.
- **Clearing it** lifts the stop even if its record is damaged. The background output files stay remembered.

### Every repo gated (scenario 10)
- Each machine's global `core.hooksPath` names the gate, so a repo is gated from `git init` or clone on.
- A repo is in one of four states, read as git reads its settings, included files too:
  - **opted out**, by `disable`, which wins over the rest;
  - **enabled**, when the `core.hooksPath` git reads there names the gate;
  - **overridden**, when the repo's, a worktree's or a command line's own `core.hooksPath` names anything else, or is empty;
  - **ungated**, when no setting names the gate.
- `enable`, which the agent may run, clears a repo's opt-out and override. It changes nothing when the global setting isn't the gate, and reports a setting it can't clear, with the command that does. `disable` opts a repo out, and only I can run it.
- An opted-out repo's commits and pushes go through.
- A program that commits on its own passes `-c core.hooksPath=/dev/null` each time, which the agent may not.

### When the gate breaks (scenario 11)
- **It fails:** the precheck refuses the call, as it does a call it should judge and can't read. The postcheck tells me about input it can't read. A damaged program refuses the commit, since git stops when a hook fails.
- **It is missing:** git runs no hook and the commit lands. What Claude Code does when the precheck is missing is untested ([TODO.md](TODO.md)).
- **A repo's own hook fails** as it would under git: one with no `#!` line runs under `/bin/sh`, and one killed by a signal fails with 128 plus the signal.

### Releasing and deploying
A machine runs only released builds. The highest version tag on the public repository names the commit every machine should run; the Mac builds it and delivers it, each deploy needing my approval. A new build replaces the old in one step, so a machine never runs part of one. A build records the commit it came from and whether its source had uncommitted changes; `version` compares that with the release, and says it doesn't know when it can't read the release. My knowledge base's install script fails when `version` does. The steps, and what each refuses, are in [docs/operation.md](docs/operation.md#release).

## Design choices
- **Hooks for the whole machine, not repo by repo.** Hooks set in each repo, or through `init.templateDir`, miss repos made before the change, and husky and `git lfs install` overwrite them.
- **Approval happens outside the hook.** The agent controls the input of a prompt inside a hook and can answer it.
- **git's side decides, not the agent's side.** A check in the agent's session alone can't see a commit made inside an ssh heredoc.
- **No signing through the 1Password SSH agent.** It authorizes an application with all its subprocesses, so one approval would let the agent sign a forged one unseen.
- **Commands are parsed, not matched as text.** Matching couldn't tell a read from a write, or one clause from the next.
- **The agent's side isn't in root-owned settings.** That would stop the agent editing it, which only matters against sabotage.
- **A failed login stops the whole session, not only its login commands.** Agents have gone around a failed login by copying commits another way, using a connector to the same service, and running a script that logs in. A block on login commands alone would miss the last two.

## Tests
- Pending mark: `pending(t)`, defined in `pending_test.go` in each package with model-level tests (`barrier`, `cmd/cg`, `confirm`, `gatestate`, `harness`, `launchguard`, `policy`, `review`, `shellscan`), called first in a model-level test, skips it until its task removes the call; in the acceptance scripts, `pending` from `tests/pending.sh`, sourced by the script and put before the function that holds a case, does the same. `RUN_PENDING=1` in the environment runs pending tests.
- Model-level tests are every Go test in `*_test.go` except `*_unit_test.go`, run with `go test ./...` (`make test`), and the acceptance scripts `tests/test_*.sh`, run against a build tree with `make accept`. Every git they run reads a temporary global config naming the gate under test, never the user's, and a review they run reads a stand-in rules repository in a temporary home directory and asks a stand-in `claude` first on PATH. Where a test confirms, the gate it runs is built with the `testconfirm` tag, which takes the reply from `CG_TEST_CONFIRM`; a deploy never sets the tag, and the tests of an absent confirmation and of the install run a build without it. A unit test below a domain object's interface goes beside the code in `*_unit_test.go`.
- The acceptance test of install commits a copy of the working tree into a scratch repository and tags it, which serves as both the stand-in target and the source of the build under test, so it passes on a dirty tree and mid-plan. It runs with a temporary home directory, and its private global git config points the public address at the scratch repository (`url.<scratch>.insteadOf`), so the build under test is an ordinary build. The release test runs `make release` against a scratch repository and its scratch remote. The deploy test delivers to a host other than `mac` through stub `ssh` and `scp` on PATH that act on a second temporary home directory; one failing host of two leaves the other live and the deploy exits non-zero.

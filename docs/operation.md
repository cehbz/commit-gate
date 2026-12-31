# Operating commit-gate

## Install
`commit-gate install` puts the build that runs it live and wires the host to it. It refuses, changing nothing, unless the build is up to date (`commit-gate version`), so only a build of the target goes live; it is safe to re-run. It changes these, and nothing else:
- `~/.local/libexec/commit-gate/`: the binary `commit-gate`, replaced in one step, its `precheck`, `postcheck` and `sessioncheck` links, and `hooks/`, a link to the binary for every name `commit-gate hook-names` prints.
- The global `core.hooksPath`, set to that `hooks/` directory. A value naming another directory is reported, with the command that replaces it, and left as it is.
- `~/.local/bin`: `commit-gate`, a link to the binary.
- `~/.claude/settings.json`: a PreToolUse hook running `precheck` on every tool, PostToolUse and PostToolUseFailure hooks running `postcheck` after Bash and Read, and a SessionStart hook running `sessioncheck`, each added once; an entry already running one of them is given install's matcher in place, and the rest of the file is kept.

The locations are fixed under the home directory, wherever the build that runs `install` sits. A deploy runs `install` on each host. By hand it is needed only on a host with no gate to authorize a deploy, which is the Mac's first install: in the Mac's clone, with the target checked out and no uncommitted changes or untracked files, `make build && build/commit-gate install`. A deploy from the Mac reaches every other host, with an old build or none. The agent may not run `install`.

## Commands
Every command is a word after `commit-gate`, the only name the gate puts on PATH. Any other word is an unknown command.
- `commit-gate approve [-F file | --plan plan.md]`: approve commit messages in the current repo: a batch file whose messages are separated by lines reading `@@COMMIT-GATE-SEP@@`, the single-line `-m` messages of a plan, or, bare, the message the last rejected commit left pending.
- `commit-gate approve-push`: authorize one push from the current repo. Any later `commit-gate approve` voids it.
- `commit-gate approve-deploy`: authorize one `make deploy` run from the current clone. A later `commit-gate approve` leaves it, since a deploy puts only the released target live.
- `commit-gate status`: the repo's state (enabled, opted out, overridden or ungated), with its outstanding approvals and push and deploy authorizations when enabled.
- `commit-gate enable`: clear the repo's opt-out and repo-local `core.hooksPath`, so the global gate applies.
- `commit-gate disable`: opt the repo out.
- `commit-gate clear-approvals`: drop the repo's outstanding approvals and its push and deploy authorizations.
- `commit-gate review [<base> <tree-ish>]`: review the staged change, or the change between two trees, against the user's rules, record the result and print it with the change's identity. A change with a clean or waived result isn't reviewed again, findings are reviewed again only once the rules, the instructions or the repo's Model have changed, and a failed review is run again. It exits 0 when the change is clean, waived or empty, 3 on findings and 4 on a failed review. A review takes about 10 s and at most 90.
- `commit-gate waive <change>`: let one change land despite its findings or its failed review, which it shows first. `commit-gate review` and the commit's rejection print the command with the change spelled out.
- `commit-gate clear-barrier <session id>`: lift the barrier of the Claude Code session with that id, which the postcheck raised when one of the session's login commands failed to authenticate; the precheck's denial and the postcheck's message give the command with the id spelled out. The session's watches of background output files stay. Barriers live in `~/.local/state/commit-gate`. `ls ~/.local/state/commit-gate` lists the barred sessions, one `<session id>.json` each.
- `commit-gate hook-names`: every hook name the gate's hook directory holds.
- `commit-gate canonical`: read a commit message on standard input and print its identity, the SHA-256 of its canonical form.
- `commit-gate version`: whether the build that runs it is the target, the commit the highest release tag on the public repository names. It prints the build's commit (`dirty` when built from changed source, `from no commit` when it records none), the target's tag and commit, the state (`up to date`, `out of date`, or `unknown` when the target can't be read or no release exists) and, when out of date, the fix. It exits non-zero unless the build is up to date.
- `commit-gate install`: put the build that runs it live and wire the host to it (Install, above). It refuses, changing nothing, unless the build is up to date.

`commit-gate approve`, `approve-push`, `approve-deploy`, `clear-barrier`, `waive` and `disable` ask for confirmation: a dialog on macOS, a prompt on the terminal elsewhere, so on Linux they need a real terminal. Each refuses when the shell command it was launched from runs anything besides `cd` and `commit-gate`.

## Review
A review needs two things on the host: `claude` on PATH, logged in (a login kept in `~/.claude/settings.json` counts), and the rules repository at `~/.claude/knowledge`, whose committed `review.json` names the review instructions and the rules:

    {
      "instructions": "review/instructions.md",
      "rules": [{"file": "user-profile.md", "heading": "Design preferences"}, {"file": "STYLE-GUIDE.md"}],
      "self": {"instructions": "review/kb-instructions.md", "rules": []}
    }

A rule is a file, or the section under one of its headings. `self` is what the rules repository's own commits are reviewed by. Without either thing every review there fails, and each commit needs a `commit-gate waive`, so pull the rules repository on a host before deploying to it. The reviewer's answers are in each repo's gate state until the commit lands.

## Release
A release is a `vMAJOR.MINOR.PATCH` tag on the public repository; the highest one names the target, the commit every host should run. When the Mac's clone has commits since the target, the agent proposes the next version by semver (a breaking change to a command or the install raises MAJOR, a new behavior MINOR, a fix PATCH) and runs `make release VERSION=<tag>` in the clone. It pushes the head to origin's `main` and the tag on it in one atomic push, under one `commit-gate approve-push`, and tags the clone once the push lands. It refuses, changing nothing, when the clone has uncommitted changes, when the clone is not on `main`, when origin's `main` has commits the head lacks, when the head is already the target, while the tree holds pending model-level tests, or when the tag is not above every release tag.

## Deploy
`make deploy HOST=<host>` in the Mac's clone puts the target live on one host, and `make deploy` on every host in `deploy.hosts`, the clone's host list, which git ignores since the repository is public: one host per line, a line starting with `#` a comment and a blank line skipped. A host's name is its short host name, reachable with `ssh`, except the Mac's, which is `mac` and is delivered to locally. Each run needs its own `commit-gate approve-deploy` in the clone and consumes it whether or not every host succeeds; one that finds no host to deploy to refuses and leaves it. It builds the target from a fresh clone of the public repository, once per operating system and architecture (`uname -sm` over ssh names a host's), copies the build to `~/.local/libexec/commit-gate/staging/` on the host and runs that build's `commit-gate install`. Only the Mac needs Go and a clone; a host needs nothing from its installed build, but must reach the public repository over https itself, since the delivered build's `install` reads the target there.

## Workflow
The agent runs `commit-gate review` on the staged change and fixes what it finds, or gives the user the findings and the `commit-gate waive` command. Then it commits. The commit check rejects an unreviewed change, naming the review to run, and an unapproved message, printing its subject and hash. The user approves the exact message with `commit-gate approve` in that repo and the agent commits again. For a push, the user runs `commit-gate approve-push` after approving. To release, the agent runs `make release VERSION=<tag>` first; the gate rejects its push until the user runs `commit-gate approve-push`, which is the user's approval of the version, and the agent runs it again. To deploy, the agent runs `make deploy`; it refuses until the user runs `commit-gate approve-deploy` in the clone, and the agent runs it again. When `commit-gate version` on a host reports it out of date, the fix it prints is the same two commands.

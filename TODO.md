# commit-gate — TODO

Threat model is rationalization, not sabotage; the PreToolUse precheck is a best-effort
deterrent, not a boundary.

## Out of scope by design (documented, not forgotten)
Ways an agent could evade the gate that the parser deliberately does not chase — each is
deliberate indirection (sabotage), outside the rationalization threat model:
  - Wrappers outside the followed set: the precheck follows `timeout`, `env`, `nice`, `nohup`,
    `caffeinate`, `stdbuf`, `xargs` and `sudo` to the command they run, and no other.
    `ssh <host> commit-gate install` runs a human-only command on another host; `watch`, `flock`,
    `parallel`, `script -c`, `find -exec`, `command`, `exec` and `env -S '…'` (a split string
    isn't parsed) run a command the precheck doesn't see.
  - Combined short flags: `bash -lc '…'` is not recognized as a `-c` payload.
  - Whole-`.git` destruction: `rm -rf .git` is not blocked — it destroys history, so it is
    sabotage rather than a way to sneak a commit past the gate.
  - A `squash` in an interactive rebase lands a combined message with no commit-msg run: a
    deliberate interactive rebase.
  - Replays run no commit-msg (git 2.39.5, 2.47.3, 2.54.0): a rebase's picks under both
    backends, `rebase --continue`, a clean cherry-pick, and a pull with `pull.rebase` and
    `rebase.autoStash`, which every host sets. commit-msg runs for a plain commit, a
    non-fast-forward merge and a `reword`; on 2.54.0 also for `cherry-pick --continue` after a
    conflict and for a conflicted merge finished with `git commit`.
  - Indirect global-config writes: `include.path` or `includeIf.<cond>.path` naming a file that
    sets `core.hooksPath`; `git config --edit`/`-e` with an editor from `GIT_EDITOR`, `EDITOR` or
    `-c core.editor`.
  - Writers outside R4's verbs: in-place editors other than `sed -i` (`perl -pi`, `python`),
    `ln`, `dd of=`, `install` and `touch` (`touch .git/commit-gate/deploy-token` creates an
    authorization).
  - Directory destinations: `cp x ~`, `cp -t ~ x` and `mv x /r/.git` write
    `<dir>/<basename of the source>`, a protected file when the source is named `.gitconfig`,
    `config` or `hooks/<name>`; only the destination word is checked.
  - Abbreviated long options, which git and GNU cp accept when unambiguous: `--unset-al`,
    `--remove-s`, `--typ path`, `--comm c` (the value is read as the key), `cp --target DIR`.
  - `$XDG_CONFIG_HOME` spelled as a variable (`> $XDG_CONFIG_HOME/git/config`); only `$HOME`
    and `${HOME}` are resolved.
  - `GIT_CONFIG_GLOBAL` set in the agent's environment: the file it names is the global config
    git reads, and the precheck protects only `~/.gitconfig` and `$XDG_CONFIG_HOME/git/config`.
  - Plumbing: `git commit-tree` plus `git update-ref` makes a commit without running
    commit-msg, and the precheck allows both.
  - Rewriting `cg-pending`, which is outside the protected set, so a bare `commit-gate approve`
    records the rewritten message; its confirmation dialog shows subjects only, though the
    terminal prints the full messages.
Closing any of these means expanding the threat model from rationalization to sabotage.

## Goals, in order
The order is the user's decision.
- [8 lg, rated 2026-12-30] Keep each session's approvals its own.
  - An approval covers only that session's commits and push. A push that would carry another session's commits is refused unless that session's push is approved too.
  - When a session makes a new list of commits, any approval of its own that isn't on it is cancelled before the user is shown the list; an approved message that hasn't changed stays approved. `clear-approvals` then goes.
  - A commit nobody planned joins the list and doesn't replace it.
- [5 med, rated 2026-12-30] Let a session stopped by a failed login edit files and talk to the user and its subagents. Running commands and reaching other systems, connectors included, stay refused.
- [5 med, rated 2026-12-30] Approve all the commits and pushes of work that spans several repos once, together. If one repo is refused the others still land, and the user is told which is left.
- [3 med, rated 2026-12-30] Gate every repo with no exemption, and put a missing gate back without the user doing anything. `disable` then goes.
- [3 sm, rated 2026-12-30] Say in plain words, when a waiver is asked for, what the user would be accepting.

## Barrier gaps
- [2 sm, rated 2026-12-30] Rename the barrier to a stop everywhere, `clear-barrier`, the package and the stored files included, since `DESIGN.md` calls it that and one thing keeps one name.
- [2 med, rated 2026-12-23] Output a Monitor tool delivers arrives as notifications, which no hook was seen to read, so an
  authentication failure in it raises no barrier.
- [2 med, rated 2026-12-23] A watched file read through a glob or a variable (`cat tasks/*.output`), or by Grep, raises no
  barrier: the command's text doesn't hold the file's name, and the postcheck doesn't run on Grep.
- [2 sm, rated 2026-12-23] An ssh failure that lists no publickey method (`Permission denied (password)`) raises no
  barrier, nor does a failure of `git remote update` or `git submodule update`, which aren't
  login commands.
- [1 sm, rated 2026-12-23] A failure printed inside quotes, or after an unpaired apostrophe on its line, raises no barrier.
  A quoted failure text after an unpaired apostrophe (`don't grep 'Host key…'`) still raises one.

## Review gaps
- [5 med, rated 2027-01-01] I want a review finding to stand until its code is fixed or I waive it, since an edit to another file in the same commit can make it go away.
- [5 sm, rated 2026-12-30] Give the reviewer all of the repo's `DESIGN.md`, not only its Model section, and count a change to any of it as a changed source, since rules outside the Model aren't checked (user decision).
- [8 med, rated 2026-12-28] Have the review ask, when a change touches an instruction (a rule, skill, command or a message the gate prints), whether another instruction still says otherwise.
  - Test it first on known contradictions, for what it catches and for false alarms on ordinary KB commits: `~/projects/kb-judge/.plans/2026-12-28-instruction-changes/diagnosis/answers-*.json`, outcome `conflict`, each with the sentence and its KB commit.
  - Not part of `/proofread` (user decision).
- [1 med, rated 2026-12-23] Two reviews of one change at once, or a waive while a rerun is under way, keep the result written
  last, so a finding or a waiver can be lost; reviewing or waiving again restores it. Not seen.
- [1 sm, rated 2027-01-02] A renamed, mode-changed or empty file that follows a binary file in a change has no part in the
  change's identity, since `git patch-id` leaves out the name of an entry with no content lines (`review/change.go`,
  `Identity`). Two changes that differ only there share an identity, so a review of one counts for the other; file content
  is never affected. Seen with two differently named empty files beside one binary.
- [2 sm, rated 2026-12-23] A review that runs out of time kills `claude` but not a process `claude` started.
- [2 med, rated 2026-12-23] What is added by hand while finishing a merge lands unreviewed, since a merge's change needs no
  review.
- [2 med, rated 2026-12-23] A rebase's resolved conflict, like the other replays listed above, lands with no review.
- [3 med, rated 2026-12-23] A commit that fails after the commit check (signing, a ref another session moved) has already
  spent its approval and its review or waiver.
- [3 med, rated 2026-12-23] A change too large for the reviewer is a failed review and needs a waiver.
- [1 sm, rated 2026-12-23] The result of a change that is never committed as reviewed stays in `.git/commit-gate/reviews`;
  no command lists or removes it.

## Worth investigating
Alternatives never evaluated against the gate:
- [2 med, rated 2026-12-23] Other commit gates and hook managers: none has been compared.
- [3 med, rated 2026-12-23] Server-side enforcement: a `pre-receive` hook or GitHub branch protection and rulesets,
  which run where the agent has no access.
- [3 lg, rated 2026-12-23] A separate OS user for the agent, so file permissions keep it out of the gate, the
  global git config and `settings.json`.
- [3 sm, rated 2026-12-23] Claude Code permission rules (`deny` or `ask` on `Bash(git commit:*)` and the like),
  alongside or in place of parts of the precheck.

## Commits at the same time
- [8 med, rated 2027-01-02] When two sessions commit to one repo at once, each commit keeps its own approved message, so the log can be trusted.
  - Seen once, in the KB: one session's files landed under another session's message, and both messages were approved.
  - Leading explanation, not reproduced: git keeps the message in one file per repo, `.git/COMMIT_EDITMSG`, and reads it again after commit-msg has run, by when the other session's commit had written its own there. Reproduce it first.

## Gate missing
- [5 med, rated 2026-12-30] When the global `core.hooksPath` names a directory that is gone, or a hook's link points to a missing binary, git runs no hook and the commit lands (tested). It should be refused; today only a session's start reports a wrong setting.

## Precheck gaps
- [2 sm, rated 2026-12-23] Native hooks: the precheck denies a direct write into `.git/hooks` (cp, mv, rm, tee,
  `sed -i`, a redirect, Write, Edit) but not `ln`, nor a script that creates the hook, such
  as a repo's own `install.sh`.

## Verify empirically (against the running harness)
- [3 sm, rated 2026-12-23] A barrier from a real failed login in an interactive session: raised, enforced and cleared.
- [3 sm, rated 2026-12-23] Whether the postcheck's systemMessage reaches the user in an interactive session; under `claude -p` it wasn't seen.
- [5 sm, rated 2026-12-23] Harness behavior when the PreToolUse command is missing or crashes: does the harness fail
  closed? The binary recovers-to-deny, but that only covers the case where it actually runs.

## Ergonomics
- [1 sm, rated 2026-12-23] `commit-gate approve --plan` extracts only single-line `-m "…"` payloads; multi-line or
  trailer messages need `-F` with the `@@COMMIT-GATE-SEP@@` separator.
- [3 med, rated 2026-12-23] A command named by a variable (`$S/tool`) is refused even when the same command sets the
  variable to a literal (`S=/path; $S/tool`). Resolve one that is assigned once, to a literal,
  before its use.

## OpenCode
- [3 lg, rated 2026-12-30, blocked: OpenCode has no model chosen for it] Gate OpenCode sessions as Claude Code's are: the same checks before and after each tool call, a stop at a failed login, and approvals only the user can give.
  - Its design is agreed: a thin OpenCode plugin passes each event to a new `opencode` hook of the gate and applies its answer.
  - Left: the functions, which are empty; the plugin; refusing a commit made under OpenCode without the plugin; installing and protecting the plugin; and fitting the `DESIGN.md` text to the design document's present form.
  - The branch `opencode` holds that text, the pending tests and the empty functions (user decision).

## Harness (not gate code)
- [5 med, rated 2026-12-23] Pasting `!` commands is unreliable — often needs hand-editing before it runs, and appears
  to echo only the path component. Root cause not isolated.


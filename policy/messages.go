package policy

const (
	MsgNoVerify         = `commit-gate: --no-verify is not allowed for the agent. Get approval, or the human can re-run the command with --no-verify via '!'.`
	MsgDisabled         = `commit-gate: the agent may not opt a repo out (commit-gate.disabled is human-only).`
	MsgHooksPath        = `commit-gate: the agent may only set core.hooksPath to the gate (enable); not elsewhere, not --unset, not by removing or renaming the core section.`
	MsgWriteTarget      = `commit-gate: the agent may not modify gate state, native hooks, .git/config or the global git config.`
	MsgHumanOnly        = `commit-gate: the agent may not run commit-gate approve, approve-push, approve-deploy, clear-barrier, waive, disable or install — these are human-only (run via ! or a terminal); the agent installs only through make deploy.`
	MsgUnresolvable     = `commit-gate: unresolvable command in a guarded position — use a literal command name.`
	MsgParse            = `commit-gate: couldn't parse; simplify or split the command.`
	MsgEditGate         = `commit-gate: the agent may not edit gate state or scripts.`
	MsgEditHooks        = `commit-gate: the agent may not edit native git hooks.`
	MsgEditConfig       = `commit-gate: the agent may not edit .git/config.`
	MsgEditGlobalConfig = `commit-gate: the agent may not edit the global git config; its core.hooksPath gates every repo.`
	MsgEditSettings     = `commit-gate: the agent may not edit settings.json.`
	MsgEnvConfig        = `commit-gate: git config injection via GIT_CONFIG_* environment is not allowed for the agent.`
	MsgReminder         = "commit-gate is enabled in this repo. Workflow: ~/.claude/CLAUDE.md, \"Commits, pushes and publishing\". Messages go in this session's batch file `/tmp/cg-batch-<repo>-<sid>` (the repo directory's name; the last four hex digits of $CLAUDE_CODE_SESSION_ID), separated by lines reading @@COMMIT-GATE-SEP@@. Review first: `commit-gate review` on the staged change; fix what it finds, or show the user the findings and the `! commit-gate waive <change>` it prints. Then commit, with no pre-ask (`git commit -F` with the message from that file); on a rejection for the message show the messages in chat and hand the user a paste-ready `! commit-gate approve -F /tmp/cg-batch-<repo>-<sid>` with the path spelled out (then `! commit-gate approve-push` to push). Delete the file once its last message has committed."
)

// MsgBarrier denies every call but the reads of a session with a
// barrier. Args: the command that failed, its failure line, the command
// that lifts the barrier.
const MsgBarrier = "commit-gate: this session is barred: `%s` failed to authenticate: %s. Every tool but Read, Grep and Glob is denied. Stop and give the user the failure and the recorded way through it; only the user lifts the barrier, with: %s"

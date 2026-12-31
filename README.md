# commit-gate

Nothing a coding agent writes is committed or pushed under my name until I have approved its exact text.

## What
commit-gate sits between coding agents and git, in every repo on every machine I use. An agent can do all the work of a commit and can't land it: the commit goes through only when I have approved its exact message and its change has passed a review against my written rules. A push needs my approval too. The agent can't give either approval, and can't switch the gate off.

It also stops an agent whose login fails, since a failed login may mean that something is wrong, and what happens next is mine to decide.

## Why
Agents commit and push under my name. Telling an agent to wait for approval doesn't work: the agent decides whether approval happened, and the reasoning that concludes "this was approved" is the reasoning that makes the commit. commit-gate takes that decision away from the agent. Approval is something I do and the gate checks, not something the agent believes.

Claude Code can ask me before it runs a command, but it asks only about its own commands and doesn't judge the change. commit-gate stands at git itself, so it stops a commit whoever makes it, and has the change reviewed against my rules.

It guards against an agent that talks itself into something, not against one set on sabotage. That is why it runs as ordinary git and agent hooks under my own account, and not behind a separate user or server.

## Concepts
- **Commit:** a message and a change in one repo. I approve the message; the review judges the change.
- **Review:** another Claude, given only my rules, the design's Model and the change, says whether the change breaks a rule. What it finds is fixed, or I waive it for that change alone.
- **Push:** one attempt to publish commits. An approval covers one attempt, whether or not it succeeds.
- **Session:** one agent at work, with its subagents. A failed login stops the whole session until I clear it.

## Architecture
One Go program does everything, called from two sides:
- **git's side** decides. Hooks that git runs for every repo on the machine refuse a commit or push that isn't approved, whoever makes it.
- **the agent's side** keeps the agent from going around the first. Claude Code asks it before each tool call and shows it the result after; it refuses commands that would approve, disable or bypass the gate, and notices a failed login.

I approve in a dialog on the Mac or in a terminal elsewhere. A command the gate can't read is refused, and so is a commit when a check fails. The design is in [DESIGN.md](DESIGN.md).

## What it doesn't do
- Stop deliberate sabotage, such as rewriting git's files by hand. The known ways around it are in [TODO.md](TODO.md).
- Gate a program that saves its own undo history in git, as KiCad does.
- Notice a login that fails inside another program, such as a build script.
- Sign commits.

## Roadmap
In order:
1. **Each session's approvals are its own.** No session can commit or push another's work, and an approval for a commit no longer planned is cancelled automatically.
2. **A stopped session can still write and talk.** It can edit files and hear from its subagents, but can't run commands or reach other systems.
3. **Work across several repos is approved once,** commits and pushes together.
4. **No repo is exempt,** and a gate that goes missing is put back without my doing anything.
5. **A waiver says in plain words what I would be accepting.**

## More
- Install, commands, release and deploy: [docs/operation.md](docs/operation.md)
- Tests: `make test`, and `make accept` for the acceptance suite
- Known gaps and open work: [TODO.md](TODO.md)

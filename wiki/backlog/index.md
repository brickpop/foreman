# Backlog

**Current epics, side by side:** [Prove](./epics/prove.md) (the CEO runs the experiments that settle the five runtime facts) and [Terminal multiplexer](./epics/terminal-multiplexer.md). [Full UI on a demo client](./epics/full-ui-demo.md) is done: the UI went live on 2026-10-15, and what the server doesn't serve yet says "Not built yet".

The epics, in order:
0. [Prove](./epics/prove.md) and, alongside it, [Full UI on a demo client](./epics/full-ui-demo.md) (done)
1. [Terminal multiplexer](./epics/terminal-multiplexer.md)
2. [Messaging and hand-offs](./epics/messaging-handoffs.md) and, alongside it, [Install and first run](./epics/install-first-run.md)
3. [Git](./epics/git.md) and, beside it, [Projects anywhere](./epics/projects-anywhere.md) (done; the CEO, 2026-10-20: before the first Foundry projects)
4. [Workflow with the CEO](./epics/workflow.md)
5. [Director](./epics/director.md) (was Chief of Staff; the CEO, 2026-11-05): the agent above the teams. Its first card, [Create a team, hire, refine](./cos-create-team.md), was pulled ahead (2026-10-18); [Sleep after a quiet spell](./sleep-when-quiet.md) can go any time

Cards live in this folder (one `type: task` file each, naming its epic in its `epic:` field); retired ones in `archive/`. This page doesn't list them: browse the **Epics** and **Backlog** boards, or query them:

```sh
wiki --root wiki list --where epic=prove                                               # the cards of an epic
wiki --root wiki list --where type=task --where status!=done --prefix backlog/          # everything live
wiki --root wiki list --where type=task --where tags=decision --where status!=done      # decisions waiting on the CEO
wiki --root wiki list --where type=task --where status=todo --where priority=high       # what's next
wiki --root wiki list --where type=task --where status=in-progress                      # in flight
```

See `WORKFLOW.md` at the project root for the conventions.

## Not yet scheduled

Raised during design, no cards yet; they get one when an epic needs them.

- **What agent "skills" mean technically**: plain text in the session prompt, or the harness's own skills feature; it decides what the Agent page's skill chips actually change.
- **Resource lifecycle**: cleanup of logs, images, agent memory and stopped deployments, and what happens when the laptop sleeps or the Podman VM wakes; without it, disk use grows forever and agents may stall after a sleep.
- **Config changed outside Foreman, at startup** (the CEO's idea, low priority): a CLI prompt when the server starts, Keep mine / Take theirs, for team or settings files changed outside Foreman. What exactly it compares (uncommitted edits in the global repo?) is to be defined.
- **CI and how Foreman is installed** (Homebrew, signed macOS builds): tests on every push, a Homebrew formula, and macOS builds signed and notarized so a browser download opens. Release binaries on a `vX.Y.Z` tag are built: [Releases on a tag](./archive/release-on-tag.md); the binary itself (everything embedded, both CPU types) is the [Release build](./archive/release-build.md) card.
- **Reading a PR's comments** (the CEO, 2026-11-15, after [Remove the forge](./archive/remove-forge.md)): an agent's branch → its PR on the forge, its review comments sent to the lead, through the CEO's own forge CLI login (`gh`), with no token stored by Foreman.
- **History and debugging views** (past requests, past messages): when an agent misbehaves, the CEO needs to look back at what happened.
- **Hide git from agents entirely**: mount only the worktree, no `.git`, so agents can't read other branches; they would lose `diff`, `log` and `blame` unless Foreman offered them as tools ([Sandboxes and git policy → Agents and git](../product/architecture/sandboxes-and-git.md#agents-and-git)).
- **Review for `project.toml` edits by the lead**: it can change it, gates included, by committing in the live HQ; accepted for v1 ([Security](../product/architecture/security.md#accepted-limitations-v1)).
- **A worktree of the HQ per lead**: several leads (one per team deployed on a project) share the one live HQ checkout, so a lead's `commit()` can sweep another lead's unfinished edit into its own commit, and only the attribution suffers. Option: give each lead its own worktree and have Foreman merge each commit into `main` ([Sandboxes and git policy → Project knowledge base](../product/architecture/sandboxes-and-git.md#project-knowledge-base)).

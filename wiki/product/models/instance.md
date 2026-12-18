---
type: spec
status: planned
tags: [model, sessions, agents, runtime]
---

# Instance

One [agent soul](./agent-soul.md) running in one [deployment](./deployment.md): a live harness process attached to a terminal, in its own container and worktrees ([Session runner](../architecture/session-runner.md)). Also called a session. Identified as `agent@project` (e.g. `mara@ledger`). Its terminal is live in [Sessions](../features/sessions.md); its lifecycle is in [Agent runtime](../architecture/agent-runtime.md).

## Schema

Table `instances`.

| Field | Type | Required | Default | Constraints | Notes |
|---|---|---|---|---|---|
| `id` | String | yes | | `agent@project`, unique | Can't collide: one team works on a project at a time. A later team's agent of the same id takes the id over ([Team definition](./team-definition.md#schema)) |
| `deployment_id` | String → Deployment | yes | | | |
| `agent_id` | String | yes | | an agent of the deployment's team | |
| `status` | String | yes | `starting` | enum below | Set at creation: `asleep`, or `queued` for the lead on deploy |
| `task` | String | | | | Current task note (e.g. "Waiting for a card"). Used to restart after a server restart |
| `pid` | Number | | | | Harness process id (inside the container, or the container's) |
| `pty_id` | String | | | | Handle of the attached terminal in the session runner (e.g. container id) |
| `harness` | String | yes | its profile's harness | a supported harness | The harness it runs on: its [profile](../architecture/session-runner.md#which-profile-an-agent-runs-on)'s, set at deploy and again at each start |
| `profile` | String | yes | its override, else its project's profile | a profile name, or empty | The [profile](../architecture/session-runner.md#which-profile-an-agent-runs-on) its current run started on, set at deploy and at each start; empty for a run from before it was kept (2026-10-18), or one whose profile can't run here. A change of profile puts it to sleep, so it never runs on an old one |
| `harness_session_id` | String | | | | The harness's own session id, for native resume on restart ([Agent runtime](../architecture/agent-runtime.md#restarts)) |
| `prompt_hash` | String | yes | empty | | The hash (SHA-256) of the [session prompt](../architecture/session-prompt.md) its current run started with, set at each start; empty only for a run from before it was kept (2026-11-02), which counts as behind. Never sent to the UI: `GET /api/instances` gives `behind` instead, worked out on each list and never stored: the run is live and the prompt composed now differs ([Team definition → Reload](./team-definition.md#reload)) |
| `mounted_repos` | List of strings (JSON) | | null | | The code repos its current run has a mount of, set at each start: `open` refuses any other, a repo added to the project since, until a restart mounts it ([Sandboxes and git → Mounts](../architecture/sandboxes-and-git.md#mounts)). Null for a run on the Direct engine, which mounts nothing, and for a run from before it was kept (2026-11-28): either opens every repo. Never sent to the UI |
| `fresh` | Boolean | yes | false | | Its next start begins a new conversation instead of continuing its last one on the project: set at deploy on **Start fresh**, or when the agent's latest instance on the project wasn't of this team, was on another harness or never started ([Agent runtime → Restarts](../architecture/agent-runtime.md#restarts)); cleared once it starts. Never sent to the UI |
| `started_at` | Timestamp | | | | |
| `restarts` | Number | yes | `0` | ≥ 0 | |
| `stop_reason` | String | yes | empty | | Why Foreman stopped it on its own: `couldn't start: <why>` (its start failed, e.g. a repo without its default branch) or `it exited twice in a row (code <n>)`. Empty otherwise; any other status change, and each start, clears it. Shown in its stopped pane ([Sessions](../features/sessions.md)) (the CEO, 2026-10-21) |

Not stored either: the profile it runs on and why that one can't run here (`wanted` and `why` in the API: `""` when it can, `missing`, `unsupported` or `not-connected`), worked out on each list: its row shows why a start failed from them. Its **sandbox** (`sandboxPath` in the API), worked out on each list as `worktrees/<project>/<agent>/` in [Foreman's folder](./home.md#foremans-folder) as it is now (`home.Project.Sandbox`), its worktrees at `<sandbox>/<repo>`. Nor when it last sent a hook event, kept in memory to find a [stuck agent](../architecture/agent-runtime.md#stuck-agents). Not stored: its **activity line** (`doing`: a line and its time), what its harness last reported doing in the current run, kept in memory by the Instance manager and sent with the instances ([Harness adapters → Activity lines](../architecture/harness-adapters.md#activity-lines)). **Phasing:** `task` is never set yet, so it isn't shown.

## Statuses

| Status | Meaning | Color ([Design system](../design/design-system.md)) |
|---|---|---|
| `asleep` | No container: a member with no work yet (only the lead starts on deploy). Woken by the CEO's Start, or by a delivery to it ([Agent runtime → Lazy starts](../architecture/agent-runtime.md#lazy-starts)) | grey solid outline (`--tx4`) |
| `queued` | Waiting for a free slot (max running sessions reached) | grey dashed outline (`--tx4`) |
| `starting` | Container, worktrees and harness being set up | violet (`--team`) |
| `running` | Working | green (`--ok`) |
| `idle` | Waiting at its prompt with nothing assigned (and not right after a handoff) | grey (`--tx4`) |
| `awaiting` | Its harness waits for the user, at its own question or permission dialog: a question card (source harness) tells the CEO ([Protocol](../architecture/protocol.md#waiting-for-the-ceo)). An open `escalate` doesn't make an instance `awaiting` ([Request](./request.md#invariants)) | attention (`--attn`) |
| `done` | Just handed off, nothing assigned yet. Lasts until the next input or card assignment, then becomes `idle` (or `running`) | blue (`--info`) |
| `stopped` | Exited, crashed, rate-limited, or its deployment was stopped | red (`--err`) |

## Logs

The raw terminal byte stream is appended to `~/.foreman/logs/<agent>@<project>/<session-id>.log`, one file per session (a restart starts a new session id), split into parts when it grows. It is the session's history and audit trail, and, until the server-side screen lands ([Terminal state](../architecture/terminal-state.md)), what a newly opened terminal replays. Each agent's logs stay under a size cap ([Persistence](../architecture/persistence.md#session-logs)).

## Invariants

- One container and one worktree per code repo per instance; instances never share a working tree (they share each repo's `.git`, read-only to them).
- An instance in `awaiting` has an open request of source `harness`, but for the moment its card is being saved.
- A crash, exit or rate limit sets `stopped` and raises a blocked [request](../features/requests.md).
- Instances survive UI disconnects.

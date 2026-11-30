---
type: spec
status: partial
tags: [architecture, security]
---

# Security

Foreman runs autonomous coding agents with network access on the CEO's machine and serves a UI that can type into their terminals. This entry is the threat model: what is protected, how, and what is knowingly not.

v1 has **no user authentication** (one CEO, local machine). That makes the HTTP surface the most sensitive part: **anyone who can reach the API can type into an agent's terminal, which is code execution as the CEO's user** (inside a container, but with the project's code and the harness's model credentials).

## Assets

- The CEO's machine and home directory (credentials in `~/.config`, `~/.ssh`, the keychain).
- Harness credentials ([Session runner → Credentials](./session-runner.md#credentials)), the access token and the agent-link secret.
- Project code and the CEO's branches of every repo (every branch but an agent's: its default branch and any other).
- The integrity of decisions: only the CEO decides what reaches the CEO's branches (Foreman merges only on the CEO's Merge, and never pushes a code repo: the CEO does, with their own git; it pushes only the HQs, to their origins, [Home → Syncing the HQs](../models/home.md#syncing-the-hqs)) and answers approvals.

## Controls

### Access token

Listening on `127.0.0.1` alone is not enough: any website open in the CEO's browser can send requests and open WebSockets to it, and the agents' containers can reach the host. So every HTTP request and WebSocket upgrade needs a token, on localhost too (Jupyter-style):

1. On first start Foreman generates an unguessable per-install token and stores it in the home, `~/.foreman/access-token` (0600, never mounted into containers).
2. On every start it prints the URL with the token, `http://127.0.0.1:8888/?token=…`, and opens it in the default browser (`--no-open` skips that).
3. The server swaps the URL token for an HttpOnly, `SameSite=Strict` cookie and redirects to the same URL without it, so the token doesn't stay in the address bar or the history.
4. Missing or wrong token: `401` (and a page that says to use the URL printed in the terminal). Rotating the token (`foreman --new-token`, see [Starting Foreman](../models/home.md#starting-foreman)) logs every browser out.

Foreman binds `127.0.0.1` only, so the URL works on this machine alone (the CEO, 2026-10-30: no local-network mode). Anyone on the machine holding the URL still has full control.

### HTTP hardening

| Threat | Control |
|---|---|
| **CSRF from any website.** A page the CEO visits can POST to `http://localhost:8888` | Reject state-changing requests whose `Origin` isn't Foreman's own; require a JSON content type; plus the access token |
| **DNS rebinding.** A malicious domain re-resolves to 127.0.0.1 and reads the API as same-origin | **Host header allowlist** (`localhost`, `127.0.0.1`, `[::1]`, with the port) on every request |
| **WebSocket hijacking.** Browsers don't apply same-origin policy to WebSockets | Check `Origin` (and the token) on every upgrade to `/ws/pty/*` |
| **Another local user or a container** calling the API | The [access token](#access-token) |

### Opening folders

The Session header opens an agent's worktrees and the project's files in the desktop's file manager, and a worktree in a terminal ([Sessions → Agent shell, Worktrees and Project folders](../features/sessions.md#agent-shell-worktrees-and-project-folders)). The server runs a program on the CEO's machine for it, so:

- **The browser never names a path.** `POST /api/desktop/open` takes an instance, an instance and a repo, or a project and `inbox` or `shared`; `POST /api/desktop/terminal` takes an instance and a repo. The server works out the folder (the instance's sandbox, `<folder>/projects/<project>/files/<inbox or shared>`, `<sandbox>/<repo>` for a code repo of the instance's project). Nothing else can be opened.
- **Only a real folder.** An absolute path to a directory, not a symlink (an agent could point one anywhere). A worktree must also resolve to exactly `<sandbox>/<repo>`, so no link on the way leads out of the sandbox.
- **Only the worktree Foreman made.** A worktree is found the same way for both, with the same checks. An agent can rewrite its worktree's `.git` to point at a git folder whose config runs a command (`core.fsmonitor`) whenever git runs there. So the server checks, reading files only and never running git there (`git.OwnWorktree`), that the code repo's own git folder holds the worktree's record (the lookup Foreman's own git uses: [Agents and git](./sandboxes-and-git.md#agents-and-git)), and that `.git` is a plain file naming that record. Every other `.git` in the worktree must be a plain file naming a submodule's folder in the record's `modules/`, since git at the root goes into each submodule through its `.git` (`NOT_A_WORKTREE` otherwise). Agents can't forge a record: under Podman that git folder is mounted read-only ([Agent isolation](#agent-isolation)); under the `direct` engine nothing is isolated and the check proves nothing. It is a check before opening, not a guarantee after: see the accepted risk under Terminal below.
- **No shell, and no program of the agents'.** `open`, `xdg-open` or the terminal runs directly, started in the folder, the folder an argument of its own or inside one (`--working-directory=<folder>`). A program found inside Foreman's folder or its home, where agents write (their sandboxes and harness folders), or linking there, is skipped for the next one, even if the CEO's `PATH` names that folder.
- **Not from another website**: a POST behind the [access token and the HTTP hardening](#http-hardening), like every state-changing request.
- **File manager: never a bundle.** macOS's `open` runs a folder named `x.app` as a program rather than showing it, and hands a few other folder types to a program that installs or runs them (`.appex`, `.action`, `.bundle`, `.framework`, `.kext`, `.mdimporter`, `.mpkg`, `.pkg`, `.plugin`, `.prefPane`, `.qlgenerator`, `.saver`, `.workflow`, `.xpc`), in any case. Any other dotted name, a repo named `my.site`, opens as a folder. Where Foreman can't open a folder, it says so (`GET /api/desktop`) and the UI shows no Folder or Files button. On Linux, `xdg-open` opens a folder with whatever the CEO set for folders (a file manager, or an editor): the CEO's choice.
- **Terminal: what can run.** Only a terminal window at the worktree, never a command (the CEO, 2026-11-28):
  - No one chooses the program: there is no setting. Terminal (`open -a Terminal <folder>`) on macOS; on Linux, the first on the `PATH` of a fixed list, each with its own working-directory option: `x-terminal-emulator` (the system's default; it only starts in the folder), `gnome-terminal --working-directory=`, `konsole --workdir`, `xfce4-terminal --working-directory=`, `kitty --directory`, `alacritty --working-directory`, `wezterm start --cwd`, `foot --working-directory=`, `tilix --working-directory=`, `terminator --working-directory=`, `xterm` (it only starts in the folder). None found: no Terminal button, and `NO_TERMINAL`.
  - The body takes only `{instance, repo}`: any other field, or a second JSON value, is refused (`INVALID`), so nothing in a request can carry a command, an argument or a path.
  - The command line is fixed: the program found at start, its fixed options, and the folder as one absolute argument (it starts with `/`, so it is never read as an option). No option that runs a command (`-e`, `-x`, `--command`, `--hold`). A test checks each terminal's exact command line.
  - It starts in the folder (its working directory, and `PWD` set to it), which is all `x-terminal-emulator` and `xterm` go by.
  - Only a real folder reaches it, never a file: macOS's `open -a Terminal` runs a `.command` or `.sh` file it is given. A bundle is never launched as an app: the command names the program.
  - No shell anywhere: the program is executed directly, never through `sh -c`.
  - The access guard covers it like every route: Host allowlist, Origin check and token; a test posts from another site's page, another port, another host, and without the token.
  - **Accepted (the CEO, 2026-11-28): what the shell itself runs.** Foreman starts no command, but the CEO's shell does, in the agent's live worktree. A git-aware prompt runs git there, and the agent can change a `.git` after the server's check, so that git runs what the agent planted; the shell's git, unlike Foreman's, follows every `.git` it finds. Python venv auto-activation, a `.envrc` and other tools that run code in a folder do the same, as does any shell the CEO opens there by hand (a known limit, in the README's Security section too). While the agent is working, a line under the Worktrees ▾ rows says so: "Live worktrees: the agent is actively working on them.".

### Container shell

The Session header's Agent shell button copies a command for a shell inside an agent's container, in its sandbox (the folder holding its repos), for the CEO to paste into their own terminal ([Sessions → Agent shell, Worktrees and Project folders](../features/sessions.md#agent-shell-worktrees-and-project-folders)). Copy only, one per session, no tmux: Foreman never runs it (the CEO, 2026-11-28). It sees what the agent sees and runs nothing on the host but the CEO's own `podman`, so it avoids a host shell in the agent's folder ([Opening folders](#opening-folders)).

- **Built from Foreman's data alone** (`GET /api/instances/:id/shell`): the instance's container name, made from its process name by the same function that names the container at start (`containerName`, `foreman-<hash>-<agent>-<project>`), and its sandbox. Only on Podman, and while the instance is live (its container exists only then).
- **The command**, the shell part in one place (`internal/runner/podman/shell.go`): `podman exec -it --user 1000:1000 -w '<sandbox>' <container> /usr/bin/env -u FOREMAN_AGENT_TOKEN -u FOREMAN_AGENT_URL HOME=/nonexistent /bin/bash --norc --noprofile`. With `FOREMAN_PODMAN_SOCKET` set, `--url unix://<socket>` reaches the same service. No `--privileged`, no `--env-host`. Each part keeps something the agent wrote out of the CEO's shell:
  - `--user 1000:1000`: the agent's own user by uid and gid, so podman looks no name up in the container's `/etc/passwd`, which podman edits and the agent may too.
  - `/usr/bin/env` and `/bin/bash` by absolute path: the container's `PATH` puts folders the agent writes (`npm-global`, `go/bin`, `.bun/bin`) before `/usr/bin`, so a bare `bash` could be one the agent planted; `/usr/bin` and `/bin` are the image's, root-owned.
  - `--norc --noprofile`: no rc file or profile from the agent's home, so it can't set the prompt or aliases, or redefine commands such as `exit`.
  - `HOME=/nonexistent`: the agent's home is never read, so no dotfile of its reaches the shell: `~/.inputrc` (a key bound to type a command), `~/.terminfo` (ncurses looks there even with `TERMINFO` set, and a description could send the CEO's terminal escape sequences), `~/.gitconfig` (a command git runs), the history (none read, none written). A bare `cd` has nowhere to go.
- **Quoted for every shell, or refused.** A part that needs it goes in plain single quotes; a part holding a quote, a backslash, a newline or any control character is refused (`UNQUOTABLE`) rather than escaped, which fails closed in every shell, fish included.
- **The team-tool link is dropped** (`env -u`) so nothing typed there calls team tools as the agent by accident. Not a boundary: the shell can read the agent's environment from `/proc`.
- **Inside, it is the agent's sandbox**: the agent's user, mounts and network. What the agent changed inside its container (a binary on the `PATH`, say) affects that shell, never the host. But whatever the shell prints reaches the CEO's own terminal, escape sequences included: a file the agent wrote can, once printed, ask the terminal to set the clipboard (OSC 52) or the window title. The CEO chose no tmux wrapper (2026-11-28).

### Agent isolation

Decided: every instance runs in a rootless Podman container ([Session runner](./session-runner.md)).
- Mounted: the instance's own sandbox, i.e. its git worktrees (rw), each code repo's `.git` (**read-only**, shared by every agent of the project), its private harness config directory (rw), the project's HQ with `project.toml` and the wiki (files rw for the lead, else ro; its `.git` ro for everyone), the project's `files/inbox/` (ro) and `files/shared/` (rw), the login file of the project's profile, `~/.foreman/profiles/<name>/` (rw), and `~/.gitconfig` (ro, only if it exists) ([Credentials](./session-runner.md#credentials)).
- Never mounted: the home directory, `~/.config`, `~/.ssh`, the keychain, the rest of `~/.foreman/` (the access token, credentials, state, other agents' harness folders), the rest of Foreman's folder (Foreman's HQ, other projects), other agents' worktrees, the CEO's working files.
- **Foreman's own secrets are never mounted into containers** (the access token, the agent-link secret). The one credential agents hold is their harness's shared login. A misbehaving agent could log it out or corrupt it for every agent of that harness, which then raises "Reconnect" ([Credentials](./session-runner.md#credentials)). Accepted for v1; per-instance logins would contain it.
- **Git belongs to Foreman; agents only read it.** Every repo's `.git` is mounted read-only for every agent, the HQ's included (its only writer, the lead, edits its files and commits through `commit`), and every git write is a team tool (`switch`, `commit`, `merge`, `handoff`) that Foreman runs on the host, with the repo's hooks and fsmonitor turned off ([Sandboxes and git policy → Agents and git](./sandboxes-and-git.md#agents-and-git)). So the **branch policy** holds by construction, never by hooks in the repo ([where it is enforced](./sandboxes-and-git.md#where-the-policy-is-enforced)), and no agent can damage refs or plant a hook or a `.git/config` setting (`core.hooksPath`, `core.fsmonitor`) that would run a program on the host the next time the CEO or Foreman runs git there. Nor through its worktree's `.git` file, which sits in its sandbox: Foreman's git takes a worktree's git folder from the code repo's own record, never from that file ([Agents and git](./sandboxes-and-git.md#agents-and-git)). Foreman's review diffs also never run an external diff or textconv program, whoever configured one (the CEO's own config included), as hooks never run. Accepted: every agent can read every branch of the repo. Hiding `.git` entirely is a later option.
- **Team-tools identity** comes from the per-instance token, never from a field the caller sends ([Team tools](./team-tools.md#transport)). Team messaging is scoped to one deployment.

- **The CEO's git credentials, from Foreman's process.** Syncing the HQs fetches and pushes with the CEO's own git (SSH agent, credential helper), on the host, to each HQ's `origin` only, which only the CEO's git sets: an agent can't point it elsewhere (every `.git` is read-only to agents). Nothing is stored by Foreman, and no prompt ever waits (`GIT_TERMINAL_PROMPT=0`, no askpass, a session of its own). What a lead committed to its HQ is pushed as it is: the CEO's origin receives the agent's commits, unsigned. Origins written to `projects.toml` drop an https URL's user and password, as that file is committed and pushed. The Repos page's Fetch, Pull and Push ([Repos → Syncing with origin](../features/repos.md#syncing-with-origin)) run the same way, on the repo's configured remotes only, and only on the CEO's branches (an agent's is refused by the server, whatever the page sends): a pull is a fast-forward, never a merge made with the CEO's identity, and a push never forces; their errors are redacted as a clone's. Cloning a code repo from a typed URL runs the same hardened clone as an HQ's (only the usual transports, so no `ext::` command; never a prompt), and its folder comes from the URL's path checked part by part (no `..`, nothing hidden or empty), so a URL can't place a clone outside `repos/`, and no refusal or git message about it shows the URL's secrets: every clone entry point (a code repo, a missing one, an HQ, Restore, Bring here) redacts its error once (`git.Redact`: any password, also in a URL without its scheme, each query value, an https user) ([Add a project → Cloning a repo](../features/add-project.md#cloning-a-repo)). Restore and Bring here clone the same hardened way: a restore only into `.hq-restore`, then swapped into the HQ, and only while the HQ is pristine, so nothing of the CEO's is replaced; Bring here only into `projects/<id>/hq`, the id checked as every project id is, from the `hq` URL in `projects.toml` (the CEO's file, though a hand-edited or pulled one could name any URL: the transports allowed are the same as a typed one's).

Harness credentials are designed in [Session runner → Credentials](./session-runner.md#credentials) (the CEO's host login is shared, the host's harness config directories never are).

### Chief of Staff

The Chief of Staff can create teams, hire and refine agents, and changes nothing itself: it proposes with its one tool, `propose_team`; Foreman checks each proposal and shows it whole, and only the CEO's click writes it (one commit in Foreman's HQ). It sees Foreman's HQ's `teams/` read-only and nothing else of Foreman's folder or home but its own `~/.foreman/cos/`. Its powers and sandboxing are owned by [Chief of Staff](../features/chief-of-staff.md).

## Accepted limitations (v1)

- **Network exfiltration.** Containers need the network for model APIs, so an agent can send project code anywhere. Restricting container egress to each harness's API hosts (and package registries for checks) is future work, not v1.
- **Secrets in PTY logs.** Session logs are raw bytes; anything a harness prints (an env dump, a token in an error) is persisted. Known Foreman secrets are redacted on write; the rest is accepted.
- **Prompt injection between agents.** A reply's `output`, a handoff summary or a finding is text written into another agent's session. A confused or compromised agent (or a challenge team probing the build team) can inject instructions. Mitigations: injected text is framed as quoted data with its sender, length-capped, never crosses deployments ([Team tools](./team-tools.md#delivery)). The real backstop is that nothing reaches the CEO's branches without the CEO: agents make and write only their own branches (`wt/*`, `lead/*`), and every merge into one of the CEO's is the CEO's, on a review that shows all a branch brings along, whatever it started from or merged in.
- **Wiki as a shared channel.** Agents read the wiki that the lead writes; it is a prompt-injection path inside a deployment, and across deployments on the same project. Accepted: the wiki is the project's shared memory by design.
- **Shared files as a shared channel.** Every agent of a project reads and writes its `files/shared/`, whatever team is deployed: one agent can change or delete what another left there, without the lead and with no history, and a misled agent can leave instructions there for the others (the same path as the wiki, but with any agent as its writer). Accepted (the CEO, 2026-11-06): it is where the agents keep data that outlives a task and a team. The CEO's `files/inbox/` is read-only for every agent; on the Direct engine (no isolation) nothing is.
- **Model provider sees the code.** Inherent to cloud harnesses.
- **The lead can change `project.toml` without review.** Its rw mount of the project's HQ covers `project.toml`, gates (`always_ask_ceo`) and checks included, and its `commit()` lands on the HQ's `main` without review. Accepted for v1 ("v1 today is better than v1 in 10 years"); tracked in the [backlog](../../backlog/index.md#not-yet-scheduled).

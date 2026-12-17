<h1 align="center">Foreman</h1>

<p align="center">
  <b>Run teams of AI coding agents on your own machine, and stay the one who decides.</b><br>
  One web UI for your agents, their conversations, their tasks and your code reviews.
</p>

<p align="center">
  <a href="https://github.com/brickpop/foreman/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/brickpop/foreman"></a>
  <img alt="macOS and Linux" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux-lightgrey">
</p>

<p align="center">
  <img src="docs/screenshots/session.png" width="820" alt="A project's Session page: the team's agents as tabs above a live terminal, the project's sections in the rail on the left.">
</p>

One coding agent is a great helper. Several of them, on several projects, become hard work: you copy context between terminals, remember who works on what, sort out branches and review many changes. Foreman does that job for you. You give a goal to a team lead. The lead plans, hands work to its team, collects the results and asks you to review a branch when it is ready. You answer questions, review and merge. Nothing reaches your branches until you merge it. The one exception is the project's HQ (its wiki and board), which the lead commits to without review.

> **Status:** in active development, used every day to build Foreman itself.

## Why Foreman

Foreman is not a new agent. It runs the agents you already use, and adds what they lack when they work alone.

**Compared to one agent in a terminal**
- **A team, not one helper.** Each agent has a role (lead, architect, engineer, reviewer, designer, security auditor…), a personality and a job description. A reviewer checks the engineer's work before you ever see it.
- **You talk to one agent.** You give the goal to the lead. The lead splits it into cards, hands them out and follows them up. You don't relay messages between terminals.
- **Agents can't step on each other.** Each one works in its own git worktree, on its own branch, inside its own container. None of them touches your checkout.
- **Agents sleep when there is no work.** An agent starts when a message reaches it, and wakes with its conversation intact.

**Compared to several terminals, tmux or a chat app**
- **Every session is live in the browser**, with copy and paste. Close the tab, reload or restart Foreman: the agents keep their conversations and the screen comes back as it was.
- **The team talks in topics**, one per card or subject, which you can read and write in. Every message is kept, so you can see why a decision was made.
- **What needs you comes to you.** Questions, approvals, findings, reviews and stuck agents arrive in one Inbox, with a browser notification. Everything else can wait.

**Before GitHub**
- **A merge request is the step before your pull request.** The team's work reaches you as a merge request in Foreman. You review it, merge it into your branch, then push and open a pull request as you always do.
- **Review before your code leaves your machine.** A merge request shows the change file by file, with the checks that ran. Comment on lines, ask for changes (they go to the lead), or merge.
- **Agents have their own branches; only you merge.** No agent can write your branches. Foreman merges on your machine with your git, so each merge carries your name, and your signature if you sign commits. It never pushes your code on its own ([Security](#security)).
- **The history stays readable.** Work reaches your branch through one lead, one review at a time, not from five agents at once.

**Compared to a task manager**
- **Planning and code stay apart.** Each project gets its own HQ: a separate git repo for its board, wiki and decisions. Foreman puts no task files or agent notes in your code repos.
- **The board is the team's own wiki.** Cards are Markdown files in the HQ. Agents read them, write them and move them as they work, so the board is never out of date.
- **Knowledge stays with the project.** Designs, decisions and findings go in the same wiki, filed by the lead. A new agent, or you in six months, reads why things are the way they are.

**And around all of it**
- **Teams are reusable.** Describe a team in plain words and the built-in Chief of Staff drafts it for you. Deploy the same team on many projects.
- **Your machine, your data.** Foreman binds to localhost, needs a token for every request, and sends no telemetry. Agents do have the network ([Security](#security)).

## A look around

| | |
|---|---|
| <img src="docs/screenshots/review.png" width="420" alt="A project's Inbox: the merge request that needs you, then what was merged, and the merge request open beside the list, its diff and the Dismiss, Request changes and Merge to main buttons."> | **One Inbox, and your reviews.** Everything that needs you, in one list per project: reviews, questions, approvals, findings and stuck agents. Open a merge request, read it file by file, leave comments, and merge into `main` or any branch you choose. |
| <img src="docs/screenshots/topics.png" width="420" alt="The Topics page: the team's conversations by card and its direct messages on the left, one topic open with posts from the lead and the reviewer."> | **Topics.** Follow the team's conversation, one topic per card. Jump in when you want, with a message to anyone on the team. |
| <img src="docs/screenshots/board.png" width="420" alt="The Board: cards in In progress and Done columns, one card open on the right with the auditor's comment."> | **Board and wiki.** The cards and the knowledge base, read straight from the project's HQ. The agents keep them current. |
| <img src="docs/screenshots/repos.png" width="420" alt="The Repos page: a repo's files in a tree, one file open with its code, and Fetch, Pull and Push at the top."> | **Repos.** Browse your repos and every branch, the agents' included. Fetch, pull, push, and clean up merged branches in one place. |

## How it works

1. **Add a project:** a name and the git repos it uses, wherever they are on your disk. Nothing is cloned.
2. **Create a team** with the Chief of Staff, or reuse one you made before.
3. **Deploy the team** on the project and give its lead a goal in the Session.
4. **The lead plans** the work as cards in the project's wiki and hands them out in topics.
5. **Agents work** in their own worktrees and hand their branch back to the lead, who integrates and asks for a review.
6. **You review and merge.** Foreman merges on your machine. You push when you are ready.

## Install

You need:

- **[Podman](https://podman.io/docs/installation)**, where the agents run: `brew install podman` on macOS, `sudo dnf install podman` on Fedora. On Linux, also install your distribution's `catatonit` package if Podman didn't bring it. Foreman's setup checklist walks you through the rest.
- **[Git](https://git-scm.com/downloads) 2.44 or later.** Foreman refuses to start on an older one, where an agent's submodule could run a command on your machine. macOS ships an older one: `brew install git`, then open a new terminal.
- **A Claude Code or Codex account, or a model server for Pi** (a model you run yourself, or another provider). You set it up once from Foreman. The agents run in containers, so there is nothing else to install.

Download `foreman` from the [latest release](https://github.com/brickpop/foreman/releases/latest) for your machine (`darwin-arm64`, `darwin-amd64`, `linux-arm64` or `linux-amd64`), unpack it and put it on your `PATH`. `SHA256SUMS` in the release checks the download: `shasum -a 256 -c SHA256SUMS --ignore-missing`.

> [!IMPORTANT]
> The macOS builds are not signed by Apple yet, so macOS refuses to open a copy downloaded with a browser. Run `xattr -d com.apple.quarantine ./foreman` once, or open it from **System Settings → Privacy & Security → Open Anyway**. A copy downloaded with `curl` runs as is:
>
> ```sh
> curl -fsSLO https://github.com/brickpop/foreman/releases/latest/download/foreman-vX.Y.Z-darwin-arm64.tar.gz
> tar -xzf foreman-vX.Y.Z-darwin-arm64.tar.gz
> ```
>
> (`vX.Y.Z` is the release's version; `darwin-amd64` on an Intel Mac.)

## First run

1. Run `foreman`. It opens the UI in your browser, with an access token in the URL. Use that URL: without the token, every request is refused. Running `foreman` again while it runs prints the same URL.
2. Follow the setup checklist on the Dashboard: Podman, the agent image, and your Claude Code or Codex login, or your Pi model server.
3. Add a project, create a team, deploy it, and tell the lead what to build.

**Ctrl-C** stops Foreman, and the agents go to sleep. They wake with their conversation when work arrives on the next run.

## Where your things live

Foreman keeps what is yours in `~/foreman/`, as plain files and git repos:

| Folder | What it holds | Back it up? |
|---|---|---|
| `hq/` | Your teams and your instructions to every agent | Yes |
| `projects/<project>/hq/` | Each project's wiki, board and settings | Yes |
| `projects/<project>/files/` | Files you give the agents, and files they share | If you need them |
| `worktrees/` | The agents' working copies, where you can open and run their work | No: every commit is in your repos |

Your code repos stay where they are. Foreman's own machinery (settings, logins, state, logs) is in `~/.foreman/`. To move `~/foreman/`, stop Foreman, move the folder and set `foreman_folder` in `~/.foreman/settings.toml`.

## Security

- Foreman listens on localhost only, and every request needs the access token.
- Each agent runs in its own Podman container. It sees its own worktrees, the project's wiki and shared files, the files you give it and `~/.gitconfig` (read only), and its harness login. Nothing else of your machine. It can read every branch of the project's repos, but only Foreman writes git.
- With `engine = "direct"` in `~/.foreman/settings.toml` there is no container: agents run as you, with your whole machine. Use it only for development.
- Foreman never pushes your code on its own: you push with your own git or the Repos page's Push. It does push its own HQ (your teams and instructions) and each project's HQ (wiki and board) to their origin when it starts and when it stops, with the lead's commits as they are. It has no account on your forge: it uses your own git.
- Agents have the network, so they can send what they see anywhere, your code and their model login included. Foreman doesn't limit it yet.
- **Treat an agent's worktree as untrusted code**, as you would a stranger's pull request. Foreman checks the worktree's git links before it opens a terminal there, but a `.envrc`, an editor setting or a build script can still run code when you open or run it.

The full threat model is in [the security spec](./wiki/product/architecture/security.md).

## Learn more

- [The product](./wiki/product/index.md): what Foreman does and how it is built.
- [The end-to-end journey](./wiki/product/journey.md): one story through everything, from install to a merge.
- [The backlog](./wiki/backlog/index.md): what is being built now.

<details>
<summary><b>Build from source</b></summary>

| Tool | For | Install |
|---|---|---|
| [Go](https://go.dev/dl/) (current stable) | the server | `brew install go` · `sudo dnf install golang` |
| [Bun](https://bun.sh) | the UI (Bun only: never npm, yarn or node) | `curl -fsSL https://bun.sh/install \| bash` |
| [just](https://just.systems) | every command | `brew install just` · `sudo dnf install just` |
| [wiki](https://github.com/agentic-wiki/wiki) | the knowledge base | `brew install agentic-wiki/tap/wiki` |

```sh
just setup    # install the UI's dependencies (once, and after pulling)
just build    # one binary with everything inside: bin/foreman
bin/foreman   # run it
```

The build machine needs no Podman.

</details>

<details>
<summary><b>Develop</b></summary>

```sh
just dev       # rebuild the UI on change and run a scratch Foreman with a sample team (Podman and a login needed)
just dev fake  # the same with a fake agent that echoes: no Podman, no login, no tokens
just test      # all tests
just lint      # gofmt, go vet, staticcheck, Biome
just check     # wiki health check
just help      # everything else
```

How the work is organised is in [AGENTS.md](./AGENTS.md) and [WORKFLOW.md](./WORKFLOW.md).

</details>

<details>
<summary><b>Release</b></summary>

Push a tag like `v1.4.2`. GitHub Actions ([release.yml](./.github/workflows/release.yml)) runs `just lint` and `just test`, then `just release v1.4.2`, and publishes a release with one archive per platform and their `SHA256SUMS`. Only `vX.Y.Z` tags release.

</details>

# Foreman

Run several teams of AI coding agents across several projects on your own machine, from one web UI. What Foreman is and how it works lives in the [wiki](./wiki/index.md); start at [the product map](./wiki/product/index.md).

> Status: in development. Teams deploy and run Claude Code agents in Podman, which talk to each other and work through git. See the [backlog](./wiki/backlog/index.md).

## Install

Foreman is one binary with everything it needs inside: the web UI, the agent image's recipe, and the helper its agents use, for Apple silicon and for Intel or AMD machines. Beside it you need:

- [Podman](https://podman.io/docs/installation), where the agents run: `brew install podman` on macOS, `sudo dnf install podman` on Fedora. Foreman starts without it, and its setup checklist on the Dashboard walks you through the rest (on macOS, creating the Podman machine, sized for your agents). Each agent runs under catatonit, Podman's init, which cleans up the processes the agent leaves behind. Catatonit comes with Podman on most systems (`init_path` in `containers.conf`, by default `/usr/libexec/podman/catatonit`). Without it, every agent fails to start with "container init binary not found", and the setup checklist says so before the first deploy. On Linux, install your distribution's `catatonit` package.
- [Git](https://git-scm.com/downloads) 2.44 or later: Foreman refuses to start on an older one, which would let an agent's submodule run a command on your machine. macOS ships an older git: `brew install git`, then open a new terminal. On Linux, your package manager's git is usually recent enough (`git --version`).
- A Claude Code login, made once from Foreman (Settings → Agents → Profiles, or the setup checklist on the Dashboard) and shared by all your projects. Foreman keeps its machinery in its home, `~/.foreman/`, on macOS too: this machine's `settings.toml`, the agents' harness folders (their config and conversations), the profiles and their logins, and its state. What is yours is in its folder, `~/foreman/` (below). Claude Code itself runs in the agents' image: nothing to install on your machine.

Download `foreman` from the [latest release](https://github.com/brickpop/foreman/releases/latest): `darwin-arm64` for Apple silicon Macs, `darwin-amd64` for Intel Macs, `linux-amd64` or `linux-arm64` for Linux. Unpack it and put it on your `PATH`; `foreman --version` says which one you run. `SHA256SUMS` in the release checks the download (`shasum -a 256 -c SHA256SUMS --ignore-missing`). Or build it from source, as below.

### On macOS: opening an unsigned build

The macOS builds aren't signed by Apple yet. A copy downloaded with a browser is marked as from the internet, and macOS refuses to run it: "foreman cannot be opened because the developer cannot be verified" (or "Apple could not verify…"). Do one of these, once per download:

- **In a terminal** (simplest): remove the mark, then run it.

  ```sh
  xattr -d com.apple.quarantine ./foreman
  ./foreman --version
  ```

- **In System Settings:** run `./foreman` once and dismiss the warning, then open System Settings → Privacy & Security, scroll to "foreman was blocked…", click **Open Anyway**, and run it again, confirming with **Open**.

A copy downloaded with `curl` gets no mark and runs as is:

```sh
curl -fsSLO https://github.com/brickpop/foreman/releases/latest/download/foreman-vX.Y.Z-darwin-arm64.tar.gz
tar -xzf foreman-vX.Y.Z-darwin-arm64.tar.gz
./foreman --version
```

(`vX.Y.Z` is the release's version; `darwin-amd64` on an Intel Mac.)

## Build from source

| Tool | For | Install |
|---|---|---|
| [Go](https://go.dev/dl/) (current stable) | the server | `brew install go` · `sudo dnf install golang` |
| [Bun](https://bun.sh) | building the UI (Bun only: never npm, yarn or node) | `curl -fsSL https://bun.sh/install \| bash` |
| [just](https://just.systems) | every command | `brew install just` · `sudo dnf install just` |
| [wiki](https://github.com/agentic-wiki/wiki) | the knowledge base | `brew install agentic-wiki/tap/wiki` |

The build machine needs no Podman: Go cross-compiles the agents' helper for both CPU types.

## Run

```sh
just setup                # install the UI's dependencies (once, and after pulling)
just build                # one binary, everything embedded: bin/foreman (copy it anywhere)
bin/foreman               # serve, from ~/.foreman (one Foreman per machine)
```

Foreman prints a URL with an access token and opens it in your browser. Use that URL: without the token every request is refused. `bin/foreman -h` lists the flags. Run it again while it runs and it prints that URL.

Foreman's folder, `~/foreman/`, holds what is yours: `hq/`, Foreman's HQ (a git repo with your teams and `instructions.md`, your instructions to every agent); `projects/<project>/`, each project's HQ (`hq/`, a git repo with its wiki and `project.toml`) and its files for and from the agents (`files/`); and `worktrees/<project>/<agent>/`, the agents' worktrees, where you can look at their work and run it. Back up `hq/` and `projects/`; `worktrees/` can go (every commit is in your repos, and Foreman makes a worktree again when its agent needs it). To put the folder elsewhere, stop Foreman, move it, and set `foreman_folder` in `~/.foreman/settings.toml` (inside your home folder).

The Session header can open a terminal at an agent's worktree, on macOS and Linux. On macOS it uses Terminal. On Linux with a display, it uses the first of these on your `PATH`: `x-terminal-emulator` (your system's default), `gnome-terminal`, `konsole`, `xfce4-terminal`, `kitty`, `alacritty`, `wezterm`, `foot`, `tilix`, `terminator`, `xterm`. With none, there is no Terminal button. There is nothing to set up.

A project is its HQ plus a set of git repos anywhere in your home folder. Agents never work in your checkouts: each gets its own git worktree of each repo, and work reaches `main` only when you merge it.

Ctrl-C stops Foreman and its agents: they go to sleep, and wake with their conversation when work arrives on the next run (a second Ctrl-C leaves them running instead).

## Security

An agent can write anything in its worktree, its `.git` file included. Foreman's own git never follows that file: it takes the worktree's git folder from the code repo's record. Before Foreman opens a terminal there, it also checks that every `.git` in the worktree is still a link Foreman made: the root's to its record, a submodule's to its folder in that record. Otherwise, a git-aware shell prompt could run a command the agent planted in a git config. Under Podman, agents can't change the code repo's own git folder, so these checks hold. Under the `direct` engine there is no isolation, and they prove nothing.

Other files in a worktree can still run code when you open a shell or a tool there: a `.envrc` for direnv, an editor's project settings, a build script you run. Treat an agent's worktree as untrusted code, as you would a stranger's pull request.

## Develop

```sh
just dev       # rebuild the UI on change and serve a scratch home (.dev/real; its Foreman folder in .dev/real-folder, its repo in .dev/real-repos) with a sample team and project, agents on Claude Code (Podman; log in under Settings → Agents → Profiles)
just dev fake  # the same on the fake harness, a stand-in that echoes (.dev/fake and .dev/fake-folder; no Podman, no login, no tokens)
just test      # all tests
just lint      # gofmt, go vet, staticcheck, Biome
just check     # wiki health check
just help      # everything else
```

### Release

Push a tag like `v1.4.2` (`git tag v1.4.2 && git push origin v1.4.2`): GitHub Actions ([release.yml](./.github/workflows/release.yml)) runs `just lint` and `just test`, then `just release v1.4.2`, and publishes a GitHub Release with an archive per platform and their `SHA256SUMS`, its notes generated from the commits since the last one. `just release v1.4.2` builds the same into `dist/` on any machine. Only `vX.Y.Z` tags release: nothing else is matched.

How the work is organised (specs, backlog, conventions) is in [AGENTS.md](./AGENTS.md) and [WORKFLOW.md](./WORKFLOW.md).

---
type: task
status: done
priority: medium
tags: [feature, build]
epic: install-first-run
---

# Releases on a tag: GitHub Actions builds and publishes

**Why:** the CEO, 2026-11-29: "a GitHub CI/CD flow that compiles the app into a GH Release, when a v1.4.2 like tag is pushed". Until now `foreman` was built from source only ([Release build](./release-build.md)).

Decided with the CEO (2026-11-29): macOS and Linux, both CPU types, one archive each (the name says which: the Rosetta case of the release build); the quality gates before publishing; the tag stamped into the binary with `foreman --version`; macOS unsigned for now, the README saying how to open it.

Built 2026-11-29 ([Tech stack → Build, run and test](../../product/architecture/tech-stack.md#build-run-and-test)):

- `just release <version>`: refuses anything but `vX.Y.Z`; the UI and both foreman-agents built and their release tests run, then four `CGO_ENABLED=0` cross-builds with `-X main.version`, archived as `dist/foreman-<version>-<os>-<arch>.tar.gz`, and `dist/SHA256SUMS`. Checked locally: the four archives, `foreman --version` printing `foreman v1.4.2`, `1.4.2` refused.
- `cmd/foreman`: `version` (`dev` unless stamped), `--version` answering before git or the home are touched (`TestVersionFlag`), the start line `Foreman <version> is running from …`.
- `.github/workflows/release.yml`: on a `v[0-9]+.[0-9]+.[0-9]+` tag, one job: checkout, Go from `go.mod`, Bun pinned, just; `bun install --frozen-lockfile`; `just lint`; `just test`; `just release`; `gh release create --generate-notes --verify-tag`.
- README: Install downloads a release (and how to clear macOS's quarantine); Develop → Release says how to cut one.

**Not checked yet:** the workflow has never run (no runner here): the first tag is its test. `just test` on the runner skips what needs `wiki` (not installed there) and Podman (tagged).

**Left for later (Backlog → Not yet scheduled):** tests on every push and pull request, a Homebrew formula, signing and notarizing the macOS builds, pinning the actions by commit hash.

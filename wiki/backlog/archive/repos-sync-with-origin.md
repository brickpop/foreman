---
type: task
status: done
priority: medium
tags: [feature, ui, git]
epic: git
---

# Fetch, Pull and Push on the Repos section

**Why:** the CEO, 2026-11-29: "repos that are present: it would be nice to be able to fetch from origin, as well as pull and push the default branch". Decided with the CEO: on the repo's page, for the branch shown when it is the CEO's (never an agent's); Fetch, Pull and Push rather than one Sync now (a push publishes, so it stays deliberate); a pull is a fast-forward only and waits until the project's team is idle, then tells the lead; the same for the HQ; **Fetch all** in the Repos header beside Clean up branches; **Add a repo** became the grid's last card.

Built 2026-11-29 ([Repos → Syncing with origin](../../product/features/repos.md#syncing-with-origin)):

- `git.FastForward` (fetch origin, then a fast-forward where the branch is checked out, or of the ref alone; `ErrDiverged`), `git.Upstream` (ahead and behind origin's, as last fetched); Push was the HQ sync's.
- `workflow.FetchRepo`, `PullBranch`, `PushBranch` (`internal/workflow/upstream.go`): the CEO's branches only, a pull refused while an agent is at work but idle (`ErrBusy`), the idle desks freshened and the lead told when the default branch moved, git's errors redacted (`ErrNotSynced`). `Teams.Lead` (the instance manager) names a deployment's lead.
- `POST /api/projects/:id/repos/:repo/{fetch,pull,push}`; `GET …/repos` carries `origin` per repo and `upstream` per CEO branch.
- UI: `components/RepoSync.tsx` (`SyncBar` on the repo page, `FetchAll`, `upstreamWords` on each card).
- Tests: `git/sync_test.go` (fast-forward checked out or not, diverged, a change in the way, no origin, upstream counts), `workflow/upstream_test.go` (default branch: desks and lead; another branch: nobody told; waiting for the team; agents' branches refused; push and diverged; the origin's secret hidden), `server/pipeline_test.go` (routes and codes), `repos/repos_test.go` (upstream in the listing), `RepoSync.test.tsx`.

Accepted: the counts are as last fetched (the CEO, 2026-11-29); a pull doesn't wait for a team deployed on another project sharing the repo (its agents never have the CEO's branches checked out); a push doesn't wait for the team.

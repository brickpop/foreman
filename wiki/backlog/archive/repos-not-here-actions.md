---
type: task
status: done
priority: high
tags: [feature, ui]
epic: install-first-run
---

# Repos not here: clone or locate them from their card

**Why:** the CEO, 2026-11-29, after a Bring here: "this only brings the project itself, but I see no way to also clone the repos of the project". Cloning existed ([Portable projects](../portable-projects.md), part 3), but behind a repo card's `⋯` → Locate… → Clone it. What matters is that a repo isn't available here; cloning and locating are the two ways out.

Built 2026-11-29 ([Repos → The list](../../product/features/repos.md#the-list), [App shell → Badges](../../product/features/app-shell.md#badges)):

- A card with a problem shows **Clone it** (when its record keeps a remote) and **Locate it**; its remote in place of a path it hasn't here; a failed clone's reason under them. `Locate…` left the menu, and Clone it left the Locate modal.
- Above the cards: `N repos aren't available here: clone or locate each…`, with **Clone all N** when two or more keep a remote: one after the other, a failure on its card, the rest going on; one toast names those cloned.
- The rail's Repos icon has a badge with that count (`RailProject.unavailable`, a `{count, repos}` mark).
- The server's problem is `not on this machine yet` (no `: Locate it`: the card carries the actions).
- Bring here unchanged: it already opens Repos.
- Tests: `ui/src/screens/project/Repos.test.tsx` (actions with and without a remote, Clone all in order with a failure in the middle, retry clears it, the line's wording), `rail.test.ts` (the count and its words).
- Submodules: no recursive clone by default ([Submodules, everywhere](../submodules-everywhere.md), gap 1).

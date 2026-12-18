---
type: task
status: done
priority: medium
tags: [feature]
epic: install-first-run
---

# A profile per agent

**Why:** the CEO, 2026-10-18 and 2026-12-16. A project used one [profile](../../product/architecture/session-runner.md#credentials) for all its agents; the CEO wants one agent on another account or harness (a reviewer on Codex, the rest on Claude Code).

**Decided (the CEO, 2026-12-18):** an agent's profile is set on the project's Team page, as the project's **override** for that agent of that team; without one, the agent runs on the project's profile. No model per agent. A change to an override or to the project's profile puts the agents it switches to sleep, and their next use starts them on the new profile. A profile that can't run is never replaced: the agent's start fails, saying why. How it works: [Session runner → Which profile an agent runs on](../../product/architecture/session-runner.md#which-profile-an-agent-runs-on).

**Built (server, 2026-12-18):**
- `agent_profiles` in `state.db` (migration 037, which also drops the 036 columns of an early, unreleased version of per-agent profiles where a database has them, and deletes Foreman's questions about a profile; the 036 that ships is a comment only), `agentProfiles` on the project, `PUT /api/projects/{id}/agents/{agent}/profile`, and `PUT /api/projects/{id}/profile` checking the profile and stopping only the agents it switches;
- `instances`: what each agent runs on (`profile.go`), the deploy preview (`GET /api/deployments/preview`, with an optional `profile` for the one the dialog picked), `Sleep` (one path to asleep, the room's included) and `Switched` with the lead's notice (`switch.go`);
- team tools finish when their caller's run ends (a 10-minute limit);
- the setup checklist lists the profiles the overrides of deployed teams use;
- a soul's `profile` and `model` from that early version load, ignored, and go with the next save.

Effort, auto-compact and a model per agent stay in [Model, effort and auto-compact per agent](../agent-model-settings.md).

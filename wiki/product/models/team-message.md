---
type: spec
status: partial
tags: [model, team-tools, runtime]
---

# Team message

Every message between agents belongs to a **topic** of their project, and reaches the agents it **tags**, one row each. A tag wakes an agent the way a delivery always has, and that agent's next post in the topic answers it. Everything else is read on demand, as little as the reader needs ([Team tools](../architecture/team-tools.md), [Protocol → Messages](../architecture/protocol.md#messages)). Stored in `state.db`. The CEO reads and writes topics through the Topics page's API ([API](../architecture/api.md)).

## Topics

Table `topics`.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | Integer | yes | |
| `project_id` | String → Project | yes | |
| `deployment_id` | String → Deployment | a DM's | A DM belongs to its deployment, so a new team never inherits an old one's. Card, free and foreman topics belong to the project, so a card keeps its comments when the team changes |
| `kind` | String | yes | `card`, `free`, `dm`, `foreman`; stored once, when it is made |
| `name` | String | yes | Unique per project (a DM: per deployment). `card`: the card's slug, made by the lead, the CEO or a notice of Foreman's, only when `backlog/<slug>.md` or `backlog/archive/<slug>.md` exists, looked up inside the HQ (`os.Root`). `free`: `<opener-id>:<slug>`, so it never takes a card's name; the CEO's are `ceo:` and its title as a slug (`home.Slug`, cut between words to fit, `note` when nothing is left; `internal/messaging/testdata/topic-names.json` holds the cases the UI's preview is tested against too). `dm`: `dm:<a>+<b>`, the two agent ids sorted, for display and lookup only. `foreman`: one per project. A slug is lowercase letters and digits, single hyphens between them, at most 60 characters |
| `title` | String | | A free topic's |
| `member_a`, `member_b` | String → Instance | a DM's | Its two agents: these decide, never the name |
| `opened_by` | String | yes | An instance, or `foreman` / `ceo` |
| `created_at` | Timestamp | yes | |
| `ceo_read_id` | Integer | | The newest message the CEO has read in it: moved forward only, never past the newest message. A topic is unread when a message by someone else is newer: the CEO's own posts and Foreman's notices never are |

An agent sees its project's card, free and foreman topics, and the DMs it is in, of its own deployment: not its teammates' DMs, the lead's included. It finds names and posts only within that view.

**A topic can be empty.** Agents' topics are made by their first message. The CEO opens a topic alone (`Topics.Open`), with no post, and posts in it after (the CEO, 2026-12-10). The CEO's list shows it, active since its creation: a topic's `activeAt` is its newest message's time, else its `created_at`, and the list is sorted by it. Agents' `topics()` leaves an empty topic out, since it has nothing to read and no tag for anyone, and `read` on it answers `No posts yet in <name>.` The rules for posting don't change: a member posts in it only once a tag reaches it there; the lead may, as in any topic.

### Deleting a topic

A topic is deleted whole, never a single post (the CEO, 2026-12-08): its messages, their tags and its read position go with its row, in one transaction (`Topics.Delete`), so a failed delete changes nothing. An answer only answers within its topic, so nothing outside it points into it; if something did, a foreign key fails the transaction. Messages from before topics (no `topic_id`) are never touched.

- **Tags go too** (the CEO, 2026-12-08): no one waits on a waiting tag any more, the CEO or the agent that asked, and a queued one is never typed. A delivery already read before the delete is typed once.
- **The name is free again.** A later post to it does what a post to a name no topic has does: the DM's member, a topic's owner, the lead in a card's topic and Foreman's notices open a new topic, with no history; anyone else is refused, as before.
- **A post racing the delete** (its topic found, then deleted before it is stored) is refused as if the topic were never there: an agent gets `unknown_topic`, the CEO a 404, and a Foreman notice or a hand-off opens the topic again.
- **Agents aren't told.** The UI hears `topic.deleted`.

### The automatic delete

Foreman deletes a topic on its own once its `activeAt` is more than 30 days old (`messaging.QuietFor`): its newest message, else, empty, its creation (the CEO, 2026-12-08). Every kind, whether or not someone still owes an answer or the CEO hasn't read it. It runs when Foreman starts, then every hour: it lists the quiet topics, then deletes each in its own transaction, which checks again, so a post since the listing keeps the topic. Each delete logs one line (project, topic, kind, name, posts, last active) and sends `topic.deleted`; a run that fails logs why and tries again the next hour.

**The clock guard.** So the CEO sees what is there first, after Foreman was off or the clock jumped, the run keeps its clock in the one-row table `topic_sweep`:

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | Integer | yes | Always 1 |
| `last_at` | Timestamp | yes | The last run |
| `hold_until` | Timestamp | yes | No topic goes before it |

- A run more than a day after `last_at` holds as long as the gap: `hold_until` = min(max(`hold_until`, now) + gap, now + 30 days). So gaps add up, up to 30 days, and a second gap never shortens a hold. A shorter gap holds nothing.
- The first run, and a run whose clock is earlier than `last_at`, hold 30 days.
- A held run deletes nothing. It logs why when its hold starts or moves, not every hour.
- A topic whose newest message is dated in the future keeps only itself: it waits until that date is 30 days past, and doesn't hold the others.

## Messages

Table `team_messages`.

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | Integer | yes | A post's id, shown to agents as `#1234` |
| `deployment_id` | String → Deployment | yes | The project's active deployment when it was written: its author's team, and the scope of its tags |
| `topic_id` | Integer → Topic | yes, but an answer | The CEO's answer to an escalation is the one message with no topic |
| `ref` | String | | A message from before topics: its `msg-N`, shown with it. New messages have none |
| `from_instance` | String | yes | An instance, or `foreman` / `ceo` (reserved: no agent may have either id) |
| `kind` | String | yes | `post`, `handoff`, `contribute`, `notice`, `answer` |
| `request_id` | String | | The Inbox request it is about (an answer's escalation) |
| `body` | String | yes | At most 4,000 characters for a post and a handoff's summary (`MaxPost`), with no control character but a line break or a tab; the CEO's answers up to 8,000 |
| `artifact_ref` | String | | A branch one of the project's repos has (its HQ included), or a wiki entry; a contribution's draft path, which agents read and the CEO never sees (its text is `Contribution: <title>`; migration 032 dropped the path from older texts). Checked when an agent posts it: a name ending in `.md` is a wiki entry's only, never a branch's |
| `back` | Integer | yes | 0 to 10: how many earlier posts its readers need |
| `created_at` | Timestamp | yes | |

## Tags

Table `message_tags`: one row per agent a message reaches.

| Field | Type | Required | Notes |
|---|---|---|---|
| `message_id`, `instance` | | yes | The key |
| `waits` | Boolean | yes | 1: a tag that waits for an answer; 0: it only delivers (an answer, the asker tagged in an answer, a handoff, a contribution, a notice) |
| `state` | String | yes | `queued`, `delivered`, `expired`, `failed`, `stopped` (the CEO stopped waiting on its own tag, or a newer post of the same author waits instead; since migration 033) ([Protocol → Messages](../architecture/protocol.md#messages)) |
| `reason` | String | | Why it expired or failed, or `superseded`: stopped because a newer post of its author waits instead, and queued again if its delivery's typing fails. A tag the CEO stopped has none: that stop is final |
| `delivered_at` | Timestamp | | When its line reached the agent's session |
| `answered_by` | Integer → Message | | The post that answered it |

**Tags are read within a deployment.** An instance id (`agent@project`) repeats across teams, so every read of tags is the agent's own deployment's: what waits for it, what waits on its answer, `since: "mine"`. Stopping a deployment expires its queued tags and its tags still waiting for an answer.

**How a tag ends: the answer.** The tagged agent's next message in that topic answers every tag it waits on there, from its own deployment: every message in the topic answers, except a contribution. After a contribution, the agent still answers in the topic with a post, the gist and a pointer to the contribution, so the answer lands where it was asked, not in a DM (the CEO, 2026-12-07). The answer reaches those tags' authors (agents only: a tag of the CEO's ends the same way, and nothing goes back), as tags that don't wait; tags the answer carries reach those agents as usual, but a tag of one of those authors is only a **mention**: it is stored not waiting, so the asker gets the answer and nothing waits on them (the CEO, 2026-12-09). The CEO's own tags always wait. A post that answers nothing and tags no one reaches no one: it is there to be read. A message that answers a tag of the CEO's is **for the CEO** (the API's `forCeo`, worked out from `answered_by`, which is indexed; nothing stored), and a topic counts those after `ceo_read_id` (`unreadForCeo`): the UI's reply toast and window title (the CEO, 2026-12-07). "Waiting on X" is a tag that waits, unanswered, not expired and not stopped.

**Only the newest post waits.** When a newer post of the same author, in the same topic and deployment, tags an agent again, the older tag of that agent ends `stopped`: at once when it was delivered (or failed), else right after its delivery, so the agent still gets it. One answer ends them all anyway; this keeps one "Waiting on X" per author and agent in a topic. The CEO's "Stop waiting" on the newest also stops the older ones still waiting, so nothing waits behind it (the CEO, 2026-12-09).

**The CEO stops waiting.** A tag of the CEO's that will never be answered (one the agent doesn't take up) can be stopped by the CEO: its state becomes `stopped`, it stays unanswered and waits no more, and its agent is neither woken nor told; a queued one is never delivered, and a delivery already under way doesn't undo it. Only the CEO's own tags: agents have no way to stop a tag. The prompt asks agents to answer every tag anyway, one that isn't theirs in one line ("Not mine: this is Tic's"), so this is the CEO's way out, not the usual end (the CEO, 2026-12-07).

## Lengths

`MaxPost` (4,000), the `back` cap (10) and a read's page (20 posts, 16,000 characters, and always at least one whole post) are constants in `internal/messaging/limits.go`; nothing else defines them. `MaxBody` (8,000) stays for escalations, the CEO's answers, merge requests, reviews and contribution drafts.

## From before topics

Migration 031 kept every message, a deployment's whose project row is gone included (so `project_id` references no projects row, as `deployments.project_id` doesn't): each one's recipient and delivery state became its one tag, an ask's waiting and answered by its reply; messages between two agents went to their deployment's DM for the pair, Foreman's and the CEO's notices to the project's `foreman` topic, and the CEO's answers kept no topic. `ask` and `reply` became `post`; a migrated post shows its old `msg-N`. The CEO's read position starts at each topic's newest message. No old message moved into a card's topic: nothing recorded its card.

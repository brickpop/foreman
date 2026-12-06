---
type: spec
status: partial
tags: [feature, ui, messaging]
---

# Topics

Where the CEO follows and writes the team's messages, one topic per card or subject (the CEO's card: Topics, 2026-12-03). The design is Dessy's *Topics: the UI design* (revision 7) and the model and the API are Archy's *Topics ADR*, section 6, both in the project's HQ (`research/`). It replaced the Team section's Activity view.

**Status:** the UI is built against the API of ADR §6, with the server's types (`internal/messaging/types.go`); the server's routes and events come with the backend slice.

## Where it lives

**Topics** is a project section after Inbox, with its own rail icon (two speech bubbles): `/projects/<project>/topics?topic=<id>`. Its list sits in the [side panel](./app-shell.md#the-side-panel), which always shows and can't be closed; under 760px the list covers the page until a topic is picked. The rail icon shows a small accent dot (no count) while some topic has posts the CEO hasn't read: the count badge stays the Inbox's, the only one meaning "needs you". `/activity` and `team?view=activity` open Topics.

## The list

- **Header:** `Topics`, **New topic** (small; off with no team, its tooltip saying `No team is on <project>: deploy one to write here.`), and a filter (`Find a topic`) matching the title and the card's id.
- **Sections**, with the Inbox's divider titles and count chips, newest post first in each:
  1. **Topics**: cards, free topics and Foreman's.
  2. **Direct**: the active team's DMs, titled `Fronty · Revy`; left out when there are none.
  3. **Earlier**: topics with no post in 7 days, collapsed: `Show <n> more` shows them all (and goes, the first it brought taking the focus). While the filter holds words, Earlier's matches show at once.
  4. **Earlier teams**: collapsed, one row per stopped team: `<Team>`, then (11.5px `--tx4`) `stopped 2d ago`, and when Foreman stopped it ` · by Foreman: <reason>` in `--err` (the CEO's own Stop has no reason); cut, the whole line in the tooltip. Opening one lists that team's DMs under `← Topics`, read-only.
- **The open topic stays put** when a post arrives in it, so it doesn't jump under the pointer.
- **A row:** the title (13px; a card shows its id first, Mono), then `<Author>: <start of the last post>` and its time (11.5px), both cut. **Unread:** the title in 600 `--tx` with an accent dot, and `unread` for screen readers. **Waiting:** while a tag has no answer, `Waiting on <Agent>` (`--attnTx`) replaces the last post's line. A picked row is `--raised`, so its text is `--tx` and `--tx2` only ([design system](../design/design-system.md)).
- **Keyboard:** one Tab stop, ↑/↓ across every section (moving the preview while none is picked), Enter opens.
- **Empty:** `No topics yet`, then `Your team's messages show here, one topic per card or subject.`; a filter with no match: `No topic matches "<words>".`

## A topic

- **The bar:** `<project> · Topics · <title>`; a card topic adds **Open card** (the board's side sheet).
- **Under the bar:** who is in it (name labels: a DM's two agents, else whoever wrote or was tagged in the posts loaded), and for a card its id and status (its board column).
- **Posts, oldest at the top.** It opens at the first unread post under a `New` divider, else at the bottom; scrolling up loads older posts without moving what is in view, and a new post while at the bottom keeps the bottom in view.
- **A post:** its header, set by the server and never by its text: the author's label (`You` for the CEO; an agent of the active team opens its Session, an earlier team's is a label only, as its agent has no session now), the `lead` tag, an earlier team's name after it (`· Core team`), the time, and its tags as `@Name`. Then the text ([what it can show](#what-a-post-can-show)), then the in-app links as buttons, then how its tags stand: `Waiting on <Agent>: <why>` (`--attnTx`; the why while it waits to be delivered), `Couldn't deliver to <Agent>: <reason>.` or `The team stopped before <Agent> answered.` (`--err`). Nothing once answered.
- **Foreman's lines** (author `foreman` only) are centred, 12px `--tx3`, with no bubble.
- **Read:** once its newest post has been in view while the window shows (a post that comes while the tab is hidden stays unread until the CEO looks), the topic is marked read up to its newest post by someone else. The CEO's own posts never count as unread and don't move the read position.
- **Nothing picked:** the first topic with unread posts is previewed, and stays previewed once read. With none unread, `All read.`
- **Gone:** a topic in the URL the list doesn't have: `This topic is gone.` The list failing to load: `Couldn't load topics: <reason>` with **Try again**; a topic: `Couldn't load this topic: <reason>`; a card's comments: `Couldn't load the comments: <reason>` (the full stop added only when the reason lacks one).

## What a post can show

An agent's text, shown to the CEO, so it can only be text (Audy's review):
- Markdown as the wiki shows it, raw HTML as text, code as code.
- **Images are never loaded:** `![alt](url)` is a link, `<alt, else the URL> (image)`, opening in a new tab.
- **Links** to `http(s)` or `mailto` open in a new tab (`rel="noopener noreferrer"`), with the host after the text (as punycode when it isn't plain ASCII) unless the text is a plain-ASCII address with exactly that host: a text that only mentions a site, or names a look-alike (`gіthub.com`), can't hide where the link goes (Audy). An image's link has the same note. Any other link (a relative path, an anchor, another scheme, a full address of Foreman itself) stays plain text.
- **In-app links** come only from the post's checked fields, as buttons under the text: **Open branch** (`branch`: in the repo holding it, from the project's repos; `Open branch in <repo>` for each when several do; its name alone, Mono, when none does any more), **Open in wiki** (`wikiPath`) and **Review it** (`requestId`: a review's page, else the question in the Inbox).

## The composer

At the bottom of a topic, and under a card's comments.
- **To:** chips over the text: the lead by default, or both agents in a DM (following the team as it loads, until changed). × removes one; `@` in the text offers the team's agents and adds the one picked. With no chip, Send is off and `Tag at least one agent: type @ and a name.` shows under the row; the server's refusal of the tags shows there in `--err`.
- **Text:** grows to 8 lines; Enter sends, Shift+Enter starts a line. The draft is kept per topic while the app runs.
- **Length:** from 800 characters `<n> left` (12px `--tx3`); over 1,000 Send is off and `Too long: keep it to the outcome, and put the detail in the wiki.` (`--err`, read out).
- **Sending:** the post shows at once, `Sending…`. A refusal takes it out, puts the text back, and shows the server's sentence under the field it names (`details.field`: `tags` under To, `text` under the text), read out; any other error shows over Send.
- **No team:** `No team is on <project>: deploy one to write here.` with **Deploy a team**. An earlier team's DM: `<Team> has stopped: this is its record.` Foreman's topic has no composer: it holds only Foreman's notices.

## New topic

A dialog: **Title** (up to 80 characters; once it makes a name, under it `Its name: ceo:<slug>`, the name agents type, made by the server from the title: its slug, cut between words to fit 60 characters, `note` when nothing is left; the UI's preview follows the same rule, both tested against `internal/messaging/testdata/topic-names.json`), **First post** (with the composer's count and limit), and the To chips (the lead by default; `@` in the post adds one). A name another topic has is refused in the server's words under Title, the field marked invalid and Create off until the words change. Create opens the topic. A card's topic is never made here.

## Comments on a card

The board's [side sheet](./board.md#side-sheet) and the [Wiki reader](./wiki-reader.md) show a card's topic under its entry, so the card stays short; in the Wiki reader from 1280px wide it is a 320px column beside the entry. A card is `backlog/<slug>.md` or `backlog/archive/<slug>.md`, never an `index.md`.
- **Comments · <n>:** the 5 newest posts, `Show all <n> in Topics` (`Open in Topics` when all of them show), then the composer.
- **No topic yet:** `No comments yet.` and the composer; the first comment makes the card's topic.

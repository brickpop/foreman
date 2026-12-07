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

Every way from Topics to another page is a real link (a row, `← Topics`, an author's name, **Open card**, a post's in-app links): a plain click opens it in place, a Ctrl/Cmd or middle click in a new tab.

## The list

- **Header:** `Topics`, **New topic** (small; off with no team, its tooltip saying `No team is on <project>: deploy one to write here.`), and a filter (`Find a topic`) matching the title and the card's id.
- **Sections**, with the Inbox's divider titles and count chips, newest post first in each:
  1. **Topics**: cards, free topics and Foreman's.
  2. **Direct**: the active team's DMs, titled `Fronty · Revy`; left out when there are none.
  3. **Earlier**: topics with no post in 7 days, collapsed: `Show <n> more` shows them all (and goes, the first it brought taking the focus). While the filter holds words, Earlier's matches show at once.
  4. **Earlier teams**: collapsed, one row per stopped team: `<Team>`, then (11.5px `--tx4`) `stopped 2d ago`, and when Foreman stopped it ` · by Foreman: <reason>` in `--err` (the CEO's own Stop has no reason); cut, the whole line in the tooltip. Opening one lists that team's DMs under `← Topics`, read-only.
- **The open topic stays put** when a post arrives in it, so it doesn't jump under the pointer.
- **A row:** the title (13.5px, 500) with how long since its last post on the right (11.5px), then `<Author>: <start of the last post>` (12px), the author's name in its [colour](#who-is-who), both cut. A card's id isn't repeated in the row: the filter still finds it, and the topic shows it under its bar. **Unread:** the title in 600 `--tx`, the time in `--accTx`, an accent dot at the end of the second line, and `unread` for screen readers. **Waiting:** while a tag has no answer, `Waiting on <Agent>` (`--attnTx`) replaces the last post's line. A picked row is `--raised`, so its text is `--tx` and `--tx2` only ([design system](../design/design-system.md)).
- **Keyboard:** one Tab stop, ↑/↓ across every section (moving the preview while none is picked), Enter opens.
- **Empty:** `No topics yet`, then `Your team's messages show here, one topic per card or subject.`; a filter with no match: `No topic matches "<words>".`

## A topic

- **The bar:** `<project> · Topics · <title>`; a card topic adds **Open card** (the board's side sheet).
- **Under the bar:** who is in it (names in each one's [colour](#who-is-who), separated by `·`, not chips, as they don't click: a DM's two agents, else whoever wrote or was tagged in the posts loaded), and for a card its id (Mono) and status (its board column, as a pill).
- **Posts, oldest at the top,** in a column up to 760px wide, a divider naming each new day (`Today`, `Yesterday`, else `Tue, Dec 1`, with the year when not this one). It opens at the first unread post under a `New` divider, else at the bottom; scrolling up loads older posts without moving what is in view, and a new post while at the bottom keeps the bottom in view.
- **A post:** an avatar (28px, the author's first letter on its tint), then its header, set by the server and never by its text: the author's name (14px, 600, in its [colour](#who-is-who); `You` for the CEO; an agent of the active team opens its Session, an earlier team's is a label only, as its agent has no session now), the `lead` tag, an earlier team's name after it (`· Core team`), the time (12px `--tx3`), and whom it asks, `to @Name` (each name in its colour). Then the text ([what it can show](#what-a-post-can-show)), then the in-app links (links that look like buttons), then how its tags stand, each after a dot: `Waiting on <Agent>: <why>` (`--attnTx`; the why while it waits to be delivered), `Couldn't deliver to <Agent>: <reason>.` or `The team stopped before <Agent> answered.` (`--err`). Nothing once answered, or once the CEO stopped waiting (`stopped`). On the CEO's own posts, a tag that still waits (waiting or couldn't deliver) has **Stop waiting** (Tiny, named `Stop waiting on <Agent>` for screen readers) after its line: the tag is `stopped`, its agent isn't woken or told, its line goes and the topic no longer waits on it (`POST …/posts/:post/stop-waiting`, [API](../architecture/api.md)), the keyboard moving on to the post's next Stop waiting, else the composer. A refusal (answered or expired meanwhile) shows under the line in the server's sentence (`--err`, read out), and the post is read again either way, so it shows the tag as the server has it. No spinner: the button stays usable while it runs, as a second stop is harmless. No box around a post, and no hover colour (only a grouped post's time shows on hover); the CEO's own have a 3px accent bar on the left (`You` in the accent says the rest), their text on the page like any other's.
- **Grouped:** a post by the same author within 5 minutes of the one before, on the same day and not right after the `New` divider, leaves its avatar and header out of sight (screen readers still hear them; the name there is text, never a Tab stop), so a run of posts reads as one. Its time (`HH:MM`, 10.5px `--tx3`) shows in the avatar's place on hover and focus.
- **Foreman's lines** (author `foreman` only) are centred, 12px `--tx3`, with no bubble.
- **Read:** once its newest post has been in view while the window shows (a post that comes while the tab is hidden stays unread until the CEO looks), the topic is marked read up to its newest post by someone else. The CEO's own posts never count as unread and don't move the read position.
- **Nothing picked:** the first topic with unread posts is previewed, and stays previewed once read. With none unread, `All read.`
- **Gone:** a topic in the URL the list doesn't have: `This topic is gone.` The list failing to load: `Couldn't load topics: <reason>` with **Try again**; a topic: `Couldn't load this topic: <reason>`; a card's comments: `Couldn't load the comments: <reason>` (the full stop added only when the reason lacks one).

## Who is who

Each actor has a colour of its own, the same on every element (avatar, name, chips, `@Name`): the CEO the app's accent; each agent a hue, never the accent, so nobody is mistaken for the CEO. The team's first five agents each get their own, by their place in the team; any after them, and an agent its team doesn't list, take their id's hue among the same five. **A team of more than 5 repeats colours:** the name is what tells agents apart, the colour only helps. The hues are the project boxes' (never amber, which marks what needs the CEO), with their contrast-tested text on tint. Focus rings stay in the app's accent ([design system](../design/design-system.md#accessibility-v1-scope)).

## What a post can show

An agent's text, shown to the CEO, so it can only be text (Audy's review):
- Markdown with the wiki's own styles (lists with their numbers or dashes, code, quotes, tables that scroll on their own, headings, rules), at 14.5px in `--tx`, 12px between paragraphs; a single line break stays one, as agents write them. No callouts: `> [!WARNING]` is a plain quote, so an agent can't dress its text as the app's own boxes. Raw HTML stays text.
- **A long post** (over 1,500 characters, counted as the server counts) shows folded to its first 1,500, with **Show more** under it (13px `--tx3`, `aria-expanded`, naming the text it opens; read out with whose post it is, `Show more of Backy's post`, so several long posts' toggles differ by ear); open, **Show less** folds it back in place (the CEO, 2026-12-07). The cut is made in the parsed Markdown, never the source, so a link stays whole (its address and host as written) and a code block stays code. What starts past it is left out, and so is a block or link left with nothing in it; the text or code it falls in is cut there. The last text shown ends with `…`, even when the cut falls between two blocks. A link's or footnote's definition is kept wherever it is, so a reference before the cut still links. What is folded away isn't on the page, so neither Tab nor a screen reader reaches it.
- **Images are never loaded:** `![alt](url)` is a link, `<alt, else the URL> (image)`, opening in a new tab.
- **Links** to `http(s)` or `mailto` open in a new tab (`rel="noopener noreferrer"`), with the host after the text (as punycode when it isn't plain ASCII) unless the text is a plain-ASCII address with exactly that host: a text that only mentions a site, or names a look-alike (`gіthub.com`), can't hide where the link goes (Audy). An image's link has the same note; an image on Foreman's own origin stays text.
- **A Foreman address** (`http://127.0.0.1:9999/projects/<p>/wiki?entry=…`) opens its page in place (no reload), and in a new tab on a Ctrl/Cmd, Shift or middle click (the CEO, 2026-12-07). Where it goes is said in the app's words, from the page the router matched and never from the link's text: the section's label from the rail (`Wiki`, `Board`, `Repos`, `Inbox`, `Topics`, `Session`), its other ids, then only what the page opens (`entry`, `card`, `topic`, `request`, `branch` and `path`, `agent`; not a view or a flag): `Wiki › research/x.md`. The project, by its name, comes first when it isn't the one in view (`Payroll app › Board › backlog/x.md`); a project's own page reads as its name, and `/` as `Home`. Hidden characters show as codes. Past 60 characters the page (the project, the section, its ids) stays whole, so a long value can't hide where it goes (Audy), and the values are cut in their middle, in order (a repo's branch, then its path), only as much as needed: a path keeps its first folder and its name (`Wiki › research/…/topics-ui-design.md`), else its name, else both ends. A bare address, its text the address itself, shows only that, as the link (Dessy); one with its own text has it after, in `--tx3`: `the plan (Wiki › research/x.md)`. Audy's conditions (`app/appLinks.ts`): parsed as a URL; only `http(s)` on exactly Foreman's origin, with no user or password; only a known page, matched in full by the app's routes, so `/api/`, `/ws/` and unknown paths stay text, and so does a path whose id holds a slash (`%2F`), which names nothing; never `/chief-of-staff`, which acts as it opens; the router gets the parsed path, only the search its page reads (the route's own `validateSearch`: a value it ignores is dropped, from the link and its note) and the hash. Opening a `?topic=` address marks that topic read, as opening it from the list does. Foreman's page addresses carry no secret, and must stay so.
- Any other link (a relative path, an anchor, another scheme) stays plain text.
- **The post's links**, from its checked fields, as links under the text, looking like small buttons: **Open branch** (`branch`: in the repo holding it, from the project's repos; `Open branch in <repo>` for each when several do; its name alone, Mono, when none does any more), **Open in wiki** (`wikiPath`) and **Review it** (`requestId`: a review's page, else the question in the Inbox).
- **A contribution** shows `Contribution: <title>` and no link: its draft is a file in the project's shared files that nothing in Foreman opens yet, so no host path ever shows. The agent's answer is its next post in the topic, which carries the gist ([Team message → How a tag ends](../models/team-message.md)).

## The composer

At the bottom of a topic, and under a card's comments.
- **To:** every agent of the team as a chip over the text; one click tags or untags it (a toggle, `aria-pressed`). A tagged one is filled in its [colour](#who-is-who) with ✓, an untagged one dashed with +. The lead is tagged by default, or both agents in a DM (following the team as it loads, until changed); `@` in the text offers the team's agents and tags the one picked. A tag of an agent no longer in the team shows on its own, filled as tagged, with ×: a plain button, `Remove <agent>`. With no tag, Send is off and `Tag at least one agent: click a name, or type @.` shows under the row; the server's refusal of the tags shows there in `--err`.
- **Text:** one box holding the text, a hint and Send; it says whom it writes to (`Write to Leady, Revy`), grows to 8 lines, and rings like any field (2px `--focus` outline) while the text has the keyboard focus. Enter sends, Shift+Enter starts a line; the hint says so (`Enter to send · Shift+Enter for a new line · @ to tag`, 12px `--tx4`). The draft is kept per topic while the app runs.
- **Length:** from 3,200 characters `<n> left` in the hint's place; over 4,000 Send is off and `Too long: at most 4,000 characters.` (`--err`, read out).
- **Sending:** the post shows at once, `Sending…`. A refusal takes it out, puts the text back, and shows the server's sentence under the field it names (`details.field`: `tags` under To, `text` under the text), read out; any other error shows over Send.
- **No team:** `No team is on <project>: deploy one to write here.` with **Deploy a team**. An earlier team's DM: `<Team> has stopped: this is its record.` Foreman's topic has no composer: it holds only Foreman's notices.

## New topic

A dialog: **Title** (up to 80 characters; once it makes a name, under it `Its name: ceo:<slug>`, the name agents type, made by the server from the title: its slug, cut between words to fit 60 characters, `note` when nothing is left; the UI's preview follows the same rule, both tested against `internal/messaging/testdata/topic-names.json`), **First post** (with the composer's count and limit), and the To chips (as the composer's: one click tags an agent, the lead by default). A name another topic has is refused in the server's words under Title, the field marked invalid and Create off until the words change. Create opens the topic. A card's topic is never made here.

## Comments on a card

The board's [side sheet](./board.md#side-sheet) and the [Wiki reader](./wiki-reader.md) show a card's topic under its entry, so the card stays short; in the Wiki reader from 1280px wide it is a 320px column beside the entry. A card is `backlog/<slug>.md` or `backlog/archive/<slug>.md`, never an `index.md`.
- **Comments · <n>:** the 5 newest posts, `Show all <n> in Topics` (`Open in Topics` when all of them show), then the composer.
- **No topic yet:** `No comments yet.` and the composer; the first comment makes the card's topic.

import type { Card, Instance, Post, Team, Topic } from "../api/client";
import { agentOf, slug } from "./model";
import { hueOf, projectHues } from "./rail";
import { firstLine } from "./text";
import type { Accent } from "./theme";

// A project's topics (wiki/product/features/topics.md): how its list reads and orders them, and
// the rules of a post the CEO writes. The data is the server's (wiki/product/architecture/api.md).

/** A topic with no post in this long (none since it was made, for an empty one) goes under
 * Earlier. */
const earlierAfter = 7 * 24 * 60 * 60 * 1000;

/** The longest post, in characters (the server's MaxPost), and where the count starts showing. */
export const maxPost = 4000;
const countFrom = 3200;
/** What the composer says over the limit. */
export const tooLongText = `Too long: at most ${maxPost.toLocaleString("en-US")} characters.`;

/** A post longer than this, in characters, shows folded to its first ones, with Show more (the
 * CEO, 2026-12-07). */
export const foldAt = 1500;

export type TopicSections = {
  topics: Topic[];
  direct: Topic[];
  earlier: Topic[];
  archived: Topic[];
};

/** The list's sections, most recently active first in each (activeAt: its newest post, else when
 * it was made): Active topics (cards, free topics and
 * Foreman's), Direct (DMs), Earlier (no post in 7 days), then Archived topics (a done card's,
 * whatever its age: archived wins). `held` keeps the topic open in the page where it was when it
 * opened (its activeAt then), so it doesn't move under the pointer. */
export function topicSections(
  topics: Topic[],
  cards: Card[],
  now: Date,
  held?: { id: number; at: string },
): TopicSections {
  const at = (t: Topic) => Date.parse(held?.id === t.id ? held.at : t.activeAt);
  const sorted = [...topics].sort((a, b) => at(b) - at(a) || b.id - a.id);
  const old = (t: Topic) => now.getTime() - Date.parse(t.activeAt) > earlierAfter;
  const live = sorted.filter((t) => !isArchived(t, cards));
  return {
    topics: live.filter((t) => t.kind !== "dm" && !old(t)),
    direct: live.filter((t) => t.kind === "dm" && !old(t)),
    earlier: live.filter(old),
    archived: sorted.filter((t) => isArchived(t, cards)),
  };
}

/** Whether a topic is archived: a card's whose card is done (the CEO, 2026-12-10;
 * wiki/product/features/topics.md#the-list): its column on a board is `done`, it is retired under
 * backlog/archive/, or it is gone. Worked out from what the list already holds, nothing stored,
 * so it comes back by itself when the card reopens. Free topics, DMs and Foreman's never are. */
export function isArchived(topic: Topic, cards: Card[]): boolean {
  if (topic.kind !== "card") return false;
  if (isCardGone(topic)) return true;
  const path = topic.cardPath ?? "";
  return (
    path.startsWith("backlog/archive/") || cards.some((c) => c.path === path && c.column === "done")
  );
}

/** The topics a section open at first shows before its Show more (the CEO, 2026-12-09: the direct
 * messages sat far below). A section that starts collapsed shows them all once opened: opening it
 * is the deliberate act (the lead, 2026-12-10). */
export const sectionFirst = 10;

/** The sections open when the list opens (the CEO, 2026-12-10): Active topics and Direct; Earlier,
 * Archived topics and Earlier teams (`earlierTeams`) start collapsed. The one place the starting
 * states are set. */
export const openAtFirst: ReadonlySet<string> = new Set(["topics", "direct"]);

/** A section folded: its first `first` topics, and any after them that must show (`keep`: unread,
 * waiting on an answer, the one open), in their place. */
export function foldSection(topics: Topic[], first: number, keep: (t: Topic) => boolean): Topic[] {
  return topics.filter((t, i) => i < first || keep(t));
}

/** Whether a wiki path is a card, which can have comments: backlog/<slug>.md, or archived under
 * backlog/archive/ (where the server looks for it: wiki/product/models/team-message.md). A folder's
 * index.md is its navigation, never a card. */
export function isCardPath(path: string): boolean {
  const id = cardId(path);
  return (
    /^backlog\/(archive\/)?[a-z0-9]+(-[a-z0-9]+)*\.md$/.test(path) &&
    id !== "index" &&
    id.length <= 60
  );
}

/** A card's slug, from its wiki path: what agents name its topic. */
export function cardId(path: string): string {
  return path.replace(/^.*\//, "").replace(/\.md$/, "");
}

/** How an instance id, "ceo" or "foreman" reads: an agent by its name in the team of
 * `deployment`, the CEO as You, Foreman as itself, else the agent's id. */
export function authorName(teams: Team[], deployment: string, author: string): string {
  if (author === "ceo") return "You";
  if (author === "foreman") return "Foreman";
  return agentOf(teams, deployment, author)?.soul.name ?? author.split("@")[0];
}

/** A row's preview of a topic's last post, after its author's name: plain words (firstLine), and
 * for Foreman's without the "From Foreman:" its notices start with, as the row names it already. */
export function lastPreview(last: NonNullable<Topic["last"]>): string {
  const text = firstLine(last.text);
  return last.author === "foreman" ? text.replace(/^From Foreman:\s*/, "") : text;
}

/** How long after a post the same author's next one still reads as part of it. */
const groupFor = 5 * 60 * 1000;

/** Whether a post follows on from the one before it: the same author (Foreman's lines never),
 * within 5 minutes, on the same day; the page then leaves its avatar and header out of sight. */
export function continues(prev: Post | undefined, post: Post): boolean {
  if (!prev || post.authorKind === "foreman" || prev.author !== post.author) return false;
  const gap = Date.parse(post.at) - Date.parse(prev.at);
  return gap >= 0 && gap < groupFor && sameDay(prev.at, post.at);
}

function sameDay(a: string, b: string): boolean {
  return new Date(a).toDateString() === new Date(b).toDateString();
}

/** The day a post starts, as a divider names it: Today, Yesterday, else `Mon, Dec 7` (with the
 * year when it isn't this one); undefined when it is the same day as the post before. */
export function newDay(prev: Post | undefined, post: Post, now = new Date()): string | undefined {
  if (prev && sameDay(prev.at, post.at)) return undefined;
  const t = new Date(post.at);
  if (t.toDateString() === now.toDateString()) return "Today";
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  if (t.toDateString() === yesterday.toDateString()) return "Yesterday";
  const day = t.toLocaleDateString("en-US", { weekday: "short", month: "short", day: "numeric" });
  return t.getFullYear() === now.getFullYear() ? day : `${day}, ${t.getFullYear()}`;
}

/** The colour of who wrote or is tagged in a post, the same everywhere (avatar, name, chips):
 * none for the CEO, whose elements take the app's accent; each agent a hue, never the accent, so
 * nobody is mistaken for the CEO. The team's first five agents each get their own, by their place
 * in the team; any after them (and one the team doesn't list) gets its id's hue, so a larger team
 * repeats colours, and the name is what tells agents apart. */
export function actorHue(
  teams: Team[],
  deployment: string,
  author: string,
  accent: Accent,
): Accent | undefined {
  if (author === "ceo") return undefined;
  const hues = projectHues.filter((h) => h !== accent);
  const team = teams.find((t) => t.id === deployment.split("@")[0]);
  const at = team ? Object.keys(team.config.agents).indexOf(author.split("@")[0]) : -1;
  return at >= 0 && at < hues.length ? hues[at] : hueOf(author.split("@")[0], hues);
}

/** What a card topic's title says, in brackets after its slug, when the card is gone from the HQ
 * (Dessy, 2026-12-08: true however it went; brackets, as "·" separates the bar's levels). */
export const cardGone = "card removed";

/** Whether a topic is a card's whose card the HQ no longer has: the server sends no path for it,
 * and its name is the card's slug. */
export function isCardGone(topic: Topic): boolean {
  return topic.kind === "card" && !topic.cardPath && !!topic.name;
}

/** A topic's title as the list, its bar and a reply's toast show it, never empty: a card's title
 * from the board (its id when the board doesn't have it; its slug and `(card removed)` when the HQ
 * no longer has the card, so the server sends no path), a free topic's own, a DM's two agents
 * (`Fronty · Revy`), and Foreman's. Missing all that, its name, else its number. */
export function topicTitle(topic: Topic, cards: Card[], teams: Team[], deployment: string): string {
  return named(topic, cards, teams, deployment) || topic.name || `#${topic.id}`;
}

function named(topic: Topic, cards: Card[], teams: Team[], deployment: string): string {
  switch (topic.kind) {
    case "card": {
      // A card topic's name is its card's slug: what is left once the card is gone.
      if (isCardGone(topic)) return `${topic.name} (${cardGone})`;
      const path = topic.cardPath ?? "";
      return cards.find((c) => c.path === path)?.title || cardId(path);
    }
    case "free":
      return topic.title ?? "";
    case "dm":
      return topic.members
        .map((m) => authorName(teams, topic.deploymentId ?? deployment, m))
        .join(" · ");
    default:
      return "Foreman";
  }
}

/** Whether a topic matches the filter's words: in its title or its card's id, case aside. */
export function topicMatches(topic: Topic, title: string, words: string): boolean {
  const w = words.trim().toLowerCase();
  if (!w) return true;
  const id = topic.cardPath ? cardId(topic.cardPath) : "";
  return title.toLowerCase().includes(w) || id.includes(w);
}

/** An agent's status now, as the topic page shows it by its name (the CEO, 2026-12-07: now, not
 * when it posted): `stopped` with no instance, as on Team, so an earlier team's agent too. */
export function agentStatus(instances: Instance[], instance: string, deployment: string): string {
  return (
    instances.find((i) => i.id === instance && i.deploymentId === deployment)?.status ?? "stopped"
  );
}

/** The agents a topic waits on (tags with no answer yet), each once, by name. */
export function waitingOn(topic: Topic, teams: Team[], deployment: string): string[] {
  const names = topic.waiting.map((w) => authorName(teams, deployment, w.instance));
  return [...new Set(names)];
}

/** The To chips a new post starts with: a DM's two agents, else the team's lead (none without a
 * team). Instance ids. */
export function defaultTags(topic: Topic | undefined, lead: string | undefined): string[] {
  if (topic?.kind === "dm") return topic.members;
  return lead ? [lead] : [];
}

/** What the composer says about a text's length: the characters left from 3,200 on, and whether it
 * is over the limit. Counted as the server counts, in characters (code points). */
export function lengthNote(text: string): { left?: number; tooLong: boolean } {
  const n = [...text].length;
  return { left: n >= countFrom ? maxPost - n : undefined, tooLong: n > maxPost };
}

/** The name agents type for a free topic the CEO opens with this title, the server's rule
 * (internal/messaging, freeName; internal/messaging/testdata/topic-names.json keeps them the
 * same): `ceo:` and the title's slug, cut between words to fit 60 characters (inside the first
 * word only when it alone is longer), "note" when nothing is left. "" for an empty title. */
export function freeTopicName(title: string): string {
  if (!title.trim()) return "";
  const s = slug(title);
  if (!s) return "ceo:note";
  if (s.length <= 60) return `ceo:${s}`;
  const cut = s.slice(0, 61).lastIndexOf("-");
  return `ceo:${cut > 0 ? s.slice(0, cut) : s.slice(0, 60)}`;
}

/** The first post the CEO hasn't read, after `readId`; none when all are read. The CEO's own
 * posts are never unread, and don't move the read position. */
export function firstUnread(posts: Post[], readId: number): Post | undefined {
  return posts.find((p) => p.id > readId && p.authorKind !== "ceo");
}

/** The newest post the CEO can mark read up to: the newest by someone else, stored. */
export function newestToRead(posts: Post[]): Post | undefined {
  return [...posts].reverse().find((p) => p.authorKind !== "ceo" && p.id > 0);
}

/** The topic the Topics page shows now, picked or previewed, and its project: a reply there
 * needs no toast. None while the page isn't open. */
let shown: { project: string; topic: number } | undefined;

export function topicShown(): { project: string; topic: number } | undefined {
  return shown;
}

/** The Topics page shows this topic until the cleanup it returns runs. */
export function showTopic(project: string, topic: number): () => void {
  const mine = { project, topic };
  shown = mine;
  return () => {
    if (shown === mine) shown = undefined;
  };
}

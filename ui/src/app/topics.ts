import type { Card, Post, Team, Topic } from "../api/client";
import { agentOf, slug } from "./model";

// A project's topics (wiki/product/features/topics.md): how its list reads and orders them, and
// the rules of a post the CEO writes. The data is the server's (research/topics-adr.md §6).

/** A topic with no post in this long goes under Earlier. */
const earlierAfter = 7 * 24 * 60 * 60 * 1000;

/** The longest post, in characters (the server's MaxPost), and where the count starts showing. */
export const maxPost = 1000;
const countFrom = 800;

export type TopicSections = { topics: Topic[]; direct: Topic[]; earlier: Topic[] };

/** The list's sections, newest post first in each: Topics (cards, free topics and Foreman's),
 * Direct (DMs), then Earlier (no post in 7 days). `held` keeps the topic open in the page where
 * it was when it opened (its newest post then), so it doesn't move under the pointer. */
export function topicSections(
  topics: Topic[],
  now: Date,
  held?: { id: number; at: string },
): TopicSections {
  const at = (t: Topic) => Date.parse(held?.id === t.id ? held.at : t.last.at);
  const sorted = [...topics].sort((a, b) => at(b) - at(a) || b.id - a.id);
  const old = (t: Topic) => now.getTime() - Date.parse(t.last.at) > earlierAfter;
  return {
    topics: sorted.filter((t) => t.kind !== "dm" && !old(t)),
    direct: sorted.filter((t) => t.kind === "dm" && !old(t)),
    earlier: sorted.filter(old),
  };
}

/** Whether a wiki path is a card, which can have comments: backlog/<slug>.md, or archived under
 * backlog/archive/ (where the server looks for it: research/topics-adr.md §2, Names). A folder's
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

/** A topic's title as the list and its bar show it: a card's title from the board (its id when
 * the board doesn't have it), a free topic's own, a DM's two agents (`Fronty · Revy`), and
 * Foreman's. */
export function topicTitle(topic: Topic, cards: Card[], teams: Team[], deployment: string): string {
  switch (topic.kind) {
    case "card": {
      const path = topic.cardPath ?? "";
      return cards.find((c) => c.path === path)?.title || cardId(path);
    }
    case "free":
      return topic.title || topic.name;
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

/** What the composer says about a text's length: the characters left from 800 on, and whether it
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

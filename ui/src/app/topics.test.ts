import { describe, expect, it } from "vitest";
import topicNames from "../../../internal/messaging/testdata/topic-names.json";
import type { Card, Post, Team, Topic } from "../api/client";
import {
  authorName,
  defaultTags,
  firstUnread,
  freeTopicName,
  isCardPath,
  lengthNote,
  newestToRead,
  topicMatches,
  topicSections,
  topicTitle,
  waitingOn,
} from "./topics";

const now = new Date("2026-12-06T12:00:00Z");
const daysAgo = (d: number) => new Date(now.getTime() - d * 24 * 3600 * 1000).toISOString();

const topic = (id: number, kind: Topic["kind"], at: string, more: Partial<Topic> = {}): Topic => ({
  id,
  name: `t${id}`,
  kind,
  members: [],
  posts: 1,
  last: { author: "leady@ledger", text: "", at },
  unread: false,
  readId: 0,
  waiting: [],
  ...more,
});

const teams = [
  {
    id: "core",
    config: {
      lead: "leady",
      agents: { leady: { name: "Leady" }, fronty: { name: "Fronty" }, revy: { name: "Revy" } },
    },
  },
] as unknown as Team[];

describe("topicSections", () => {
  const list = [
    topic(1, "card", daysAgo(1)),
    topic(2, "dm", daysAgo(0.5)),
    topic(3, "free", daysAgo(0.1)),
    topic(4, "card", daysAgo(9)),
    topic(5, "dm", daysAgo(8)),
  ];

  it("splits topics, DMs and those quiet for 7 days, newest post first in each", () => {
    const s = topicSections(list, now);
    expect(s.topics.map((t) => t.id)).toEqual([3, 1]);
    expect(s.direct.map((t) => t.id)).toEqual([2]);
    expect(s.earlier.map((t) => t.id)).toEqual([5, 4]);
  });

  it("keeps the open topic where it was, though a new post came in it", () => {
    const moved = list.map((t) => (t.id === 1 ? { ...t, last: { ...t.last, at: daysAgo(0) } } : t));
    expect(topicSections(moved, now).topics.map((t) => t.id)).toEqual([1, 3]);
    expect(topicSections(moved, now, { id: 1, at: daysAgo(1) }).topics.map((t) => t.id)).toEqual([
      3, 1,
    ]);
  });
});

describe("names and titles", () => {
  const cards = [{ path: "backlog/topics-page.md", title: "The Topics page" }] as Card[];

  it("reads authors by their team's names, the CEO as You", () => {
    expect(authorName(teams, "core@ledger", "fronty@ledger")).toBe("Fronty");
    expect(authorName(teams, "core@ledger", "ceo")).toBe("You");
    expect(authorName(teams, "core@ledger", "foreman")).toBe("Foreman");
    // An agent the team no longer has keeps its id.
    expect(authorName(teams, "core@ledger", "gone@ledger")).toBe("gone");
  });

  it("titles a card by the board's title, else its id; a DM by its two agents", () => {
    const card = topic(1, "card", daysAgo(0), { cardPath: "backlog/topics-page.md" });
    expect(topicTitle(card, cards, teams, "core@ledger")).toBe("The Topics page");
    const archived = topic(2, "card", daysAgo(0), { cardPath: "backlog/archive/old-one.md" });
    expect(topicTitle(archived, cards, teams, "core@ledger")).toBe("old-one");
    const dm = topic(3, "dm", daysAgo(0), { members: ["fronty@ledger", "revy@ledger"] });
    expect(topicTitle(dm, cards, teams, "core@ledger")).toBe("Fronty · Revy");
    const free = topic(4, "free", daysAgo(0), { title: "Release plan", name: "ceo:release-plan" });
    expect(topicTitle(free, cards, teams, "core@ledger")).toBe("Release plan");
    expect(topicTitle(topic(5, "foreman", daysAgo(0)), cards, teams, "")).toBe("Foreman");
  });

  it("finds a topic by its title or its card's id", () => {
    const card = topic(1, "card", daysAgo(0), { cardPath: "backlog/topics-page.md" });
    expect(topicMatches(card, "The Topics page", "TOPICS")).toBe(true);
    expect(topicMatches(card, "Something else", "topics-pa")).toBe(true);
    expect(topicMatches(card, "The Topics page", "ledger")).toBe(false);
    expect(topicMatches(card, "The Topics page", "  ")).toBe(true);
  });

  it("names whom a topic waits on, each once", () => {
    const t = topic(1, "card", daysAgo(0), {
      waiting: [
        { instance: "revy@ledger", since: daysAgo(0), messageId: 3 },
        { instance: "revy@ledger", since: daysAgo(0), messageId: 4 },
        { instance: "fronty@ledger", since: daysAgo(0), messageId: 4 },
      ],
    });
    expect(waitingOn(t, teams, "core@ledger")).toEqual(["Revy", "Fronty"]);
  });
});

describe("reading a topic", () => {
  const p = (id: number, author: string) =>
    ({ id, author, authorKind: author === "ceo" ? "ceo" : "member" }) as Post;
  it("never counts the CEO's own posts as unread, nor reads up to them", () => {
    const posts = [p(10, "leady@ledger"), p(11, "ceo"), p(12, "revy@ledger"), p(13, "ceo")];
    expect(firstUnread(posts, 10)?.id).toBe(12);
    expect(firstUnread(posts, 12)).toBeUndefined();
    expect(newestToRead(posts)?.id).toBe(12);
    // A post still sending has no id yet.
    expect(newestToRead([p(10, "leady@ledger"), p(-1, "leady@ledger")])?.id).toBe(10);
  });
});

describe("isCardPath", () => {
  it("takes a backlog card, archived too, and nothing else", () => {
    expect(isCardPath("backlog/topics-page.md")).toBe(true);
    expect(isCardPath("backlog/archive/old-one.md")).toBe(true);
    expect(isCardPath("backlog/index.md")).toBe(false);
    expect(isCardPath("research/topics-adr.md")).toBe(false);
    expect(isCardPath("backlog/epics/topics.md")).toBe(false);
    expect(isCardPath("backlog/Topics Page.md")).toBe(false);
    expect(isCardPath(`backlog/${"a".repeat(61)}.md`)).toBe(false);
  });
});

describe("the composer's rules", () => {
  it("starts To with a DM's two agents, else the lead, else nobody", () => {
    const dm = topic(1, "dm", daysAgo(0), { members: ["fronty@ledger", "revy@ledger"] });
    expect(defaultTags(dm, "leady@ledger")).toEqual(["fronty@ledger", "revy@ledger"]);
    expect(defaultTags(topic(2, "card", daysAgo(0)), "leady@ledger")).toEqual(["leady@ledger"]);
    expect(defaultTags(undefined, "leady@ledger")).toEqual(["leady@ledger"]);
    expect(defaultTags(topic(2, "card", daysAgo(0)), undefined)).toEqual([]);
  });

  it("counts down from 800 characters and refuses over 1,000, by code point", () => {
    expect(lengthNote("x".repeat(799))).toEqual({ left: undefined, tooLong: false });
    expect(lengthNote("x".repeat(800))).toEqual({ left: 200, tooLong: false });
    expect(lengthNote("x".repeat(1000))).toEqual({ left: 0, tooLong: false });
    expect(lengthNote("x".repeat(1001))).toEqual({ left: -1, tooLong: true });
    // An emoji is one character, as the server counts it.
    expect(lengthNote("🙂".repeat(1000)).tooLong).toBe(false);
  });

  // The server's table too (internal/messaging): the preview never disagrees with it.
  it.each(topicNames)("names a free topic titled $title as $name", ({ title, name }) => {
    expect(freeTopicName(title)).toBe(name);
  });

  it("names nothing while the title is empty", () => {
    expect(freeTopicName("  ")).toBe("");
  });
});

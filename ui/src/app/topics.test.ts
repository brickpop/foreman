import { afterEach, describe, expect, it, vi } from "vitest";
import topicNames from "../../../internal/messaging/testdata/topic-names.json";
import type { Card, Post, Team, Topic } from "../api/client";
import {
  actorHue,
  authorName,
  continues,
  defaultTags,
  firstUnread,
  foldSection,
  freeTopicName,
  isArchived,
  isCardPath,
  lastPreview,
  lengthNote,
  newDay,
  newestToRead,
  showTopic,
  topicMatches,
  topicSections,
  topicShown,
  topicTitle,
  waitingOn,
} from "./topics";

const now = new Date("2026-12-06T12:00:00Z");
const daysAgo = (d: number) => new Date(now.getTime() - d * 24 * 3600 * 1000).toISOString();

const topic = (id: number, kind: Topic["kind"], at: string, more: Partial<Topic> = {}): Topic => ({
  id,
  name: `t${id}`,
  unreadForCeo: 0,
  kind,
  members: [],
  posts: 1,
  last: { author: "leady@ledger", text: "", at },
  activeAt: at,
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

describe("continues and newDay", () => {
  const post = (author: string, at: string, authorKind = "member") =>
    ({ id: 1, author, authorKind, at, text: "", tags: [] }) as unknown as Post;
  const at = (h: number, m: number, d = 6) => new Date(2026, 11, d, h, m).toISOString();

  it("groups the same author's posts within 5 minutes on one day, never Foreman's", () => {
    expect(continues(undefined, post("tac", at(10, 0)))).toBe(false);
    expect(continues(post("tac", at(10, 0)), post("tac", at(10, 4)))).toBe(true);
    expect(continues(post("tac", at(10, 0)), post("tac", at(10, 6)))).toBe(false);
    expect(continues(post("tac", at(10, 0)), post("toe", at(10, 1)))).toBe(false);
    expect(continues(post("tac", at(23, 58, 5)), post("tac", at(0, 1)))).toBe(false);
    const f = post("foreman", at(10, 1), "foreman");
    expect(continues(post("foreman", at(10, 0), "foreman"), f)).toBe(false);
  });

  it("names a new day once: Today, Yesterday, then the date, with the year when not this one", () => {
    const today = new Date(2026, 11, 6, 15, 0);
    expect(newDay(undefined, post("tac", at(10, 0)), today)).toBe("Today");
    expect(newDay(post("tac", at(9, 0)), post("tac", at(10, 0)), today)).toBeUndefined();
    expect(newDay(post("tac", at(9, 0, 4)), post("tac", at(10, 0, 5)), today)).toBe("Yesterday");
    expect(newDay(undefined, post("tac", at(10, 0, 1)), today)).toBe("Tue, Dec 1");
    expect(newDay(undefined, post("tac", new Date(2025, 0, 2).toISOString()), today)).toBe(
      "Thu, Jan 2, 2025",
    );
  });
});

describe("newDay across a clock change", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  // Calendar days, not 24 hours: Madrid's 29 March 2026 has 23 hours, so 24 hours before
  // 00:30 on the 30th is the 28th, yet a post at 01:00 on the 29th is still Yesterday.
  it("names yesterday by the calendar, not 24 hours back", () => {
    vi.stubEnv("TZ", "Europe/Madrid");
    const now = new Date(2026, 2, 30, 0, 30);
    expect(new Date(now.getTime() - 24 * 3600 * 1000).getDate()).toBe(28);
    const p = {
      id: 1,
      author: "tac",
      authorKind: "member",
      at: new Date(2026, 2, 29, 1, 0).toISOString(),
      text: "",
      tags: [],
    } as unknown as Post;
    expect(newDay(undefined, p, now)).toBe("Yesterday");
  });
});

describe("actorHue", () => {
  const big = [
    {
      id: "big",
      config: { agents: Object.fromEntries("abcdefgh".split("").map((a) => [a, { name: a }])) },
    },
  ] as unknown as Team[];

  it("gives the CEO no hue (the accent) and each of the first five agents its own, never the accent", () => {
    expect(actorHue(teams, "core@ledger", "ceo", "blue")).toBeUndefined();
    const five = "abcde".split("").map((a) => actorHue(big, "big@x", `${a}@x`, "blue"));
    expect(new Set(five).size).toBe(5);
    expect(five).not.toContain("blue");
  });

  it("never gives the accent, to agents after the fifth nor to one the team doesn't list", () => {
    for (const accent of ["blue", "green", "pink"] as const)
      for (const a of ["f", "g", "h", "ghost", "zed", "leady"])
        expect(actorHue(big, "big@x", `${a}@x`, accent)).not.toBe(accent);
  });

  it("keeps an agent's hue wherever it shows", () => {
    expect(actorHue(teams, "core@ledger", "revy@ledger", "blue")).toBe(
      actorHue(teams, "core@other", "revy@other", "blue"),
    );
  });
});

describe("topicSections", () => {
  const list = [
    topic(1, "card", daysAgo(1), { cardPath: "backlog/one.md" }),
    topic(2, "dm", daysAgo(0.5)),
    topic(3, "free", daysAgo(0.1)),
    topic(4, "card", daysAgo(9), { cardPath: "backlog/four.md" }),
    topic(5, "dm", daysAgo(8)),
  ];

  it("splits topics, DMs and those quiet for 7 days, newest post first in each", () => {
    const s = topicSections(list, [], now);
    expect(s.topics.map((t) => t.id)).toEqual([3, 1]);
    expect(s.direct.map((t) => t.id)).toEqual([2]);
    expect(s.earlier.map((t) => t.id)).toEqual([5, 4]);
  });

  it("keeps the open topic where it was, though a new post came in it", () => {
    const moved = list.map((t) => (t.id === 1 ? { ...t, activeAt: daysAgo(0) } : t));
    expect(topicSections(moved, [], now).topics.map((t) => t.id)).toEqual([1, 3]);
    expect(
      topicSections(moved, [], now, { id: 1, at: daysAgo(1) }).topics.map((t) => t.id),
    ).toEqual([3, 1]);
  });
});

describe("archived topics", () => {
  const card = (path: string, column: string) => ({ path, column }) as Card;
  const cardTopic = (id: number, path: string | undefined, at = daysAgo(1)) =>
    topic(id, "card", at, { name: `c${id}`, cardPath: path });

  it("archives a card's topic when its card is done, retired or gone, and nothing else", () => {
    const cards = [card("backlog/a.md", "done"), card("backlog/b.md", "in-progress")];
    expect(isArchived(cardTopic(1, "backlog/a.md"), cards)).toBe(true);
    expect(isArchived(cardTopic(2, "backlog/archive/old.md"), [])).toBe(true);
    // Gone: the server sends no path.
    expect(isArchived(cardTopic(3, undefined), [])).toBe(true);
    expect(isArchived(cardTopic(4, "backlog/b.md"), cards)).toBe(false);
    // Not on a board yet (the boards still loading): active.
    expect(isArchived(cardTopic(5, "backlog/c.md"), [])).toBe(false);
    for (const kind of ["free", "dm", "foreman"])
      expect(isArchived(topic(6, kind, daysAgo(1)), cards)).toBe(false);
  });

  it("brings a topic back when its card reopens", () => {
    const t = cardTopic(1, "backlog/a.md");
    expect(isArchived(t, [card("backlog/a.md", "done")])).toBe(true);
    expect(isArchived(t, [card("backlog/a.md", "todo")])).toBe(false);
  });

  it("puts an archived topic in Archived topics only, old or new, newest post first", () => {
    const cards = [card("backlog/a.md", "done"), card("backlog/b.md", "done")];
    const s = topicSections(
      [
        cardTopic(1, "backlog/a.md", daysAgo(9)),
        cardTopic(2, "backlog/b.md", daysAgo(0.5)),
        topic(3, "free", daysAgo(0.1)),
      ],
      cards,
      now,
    );
    expect(s.archived.map((t) => t.id)).toEqual([2, 1]);
    expect(s.topics.map((t) => t.id)).toEqual([3]);
    expect(s.earlier).toEqual([]);
  });
});

describe("foldSection", () => {
  const ids = (n: number) => Array.from({ length: n }, (_, i) => ({ id: i + 1 }) as Topic);

  it("shows a section's first ones, and any after them that must show, in their place", () => {
    const keep = (t: Topic) => t.id === 12;
    expect(foldSection(ids(13), 10, keep).map((t) => t.id)).toEqual([
      1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 12,
    ]);
    expect(foldSection(ids(4), 10, keep)).toHaveLength(4);
    expect(foldSection(ids(13), 0, keep).map((t) => t.id)).toEqual([12]);
  });
});

describe("lastPreview", () => {
  const last = (author: string, text: string) => ({ author, text, at: "" });

  it("shows the last post as plain words", () => {
    expect(lastPreview(last("revy@ledger", "**APPROVE** on `wt/x/y`"))).toBe("APPROVE on wt/x/y");
  });

  it("drops Foreman's own From Foreman:, which the row's name says already", () => {
    expect(lastPreview(last("foreman", "From Foreman: lead/x/y was merged into main"))).toBe(
      "lead/x/y was merged into main",
    );
    // Only Foreman's: an agent quoting it keeps it.
    expect(lastPreview(last("revy@ledger", "From Foreman: odd"))).toBe("From Foreman: odd");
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

  it("never titles a topic with nothing, whatever is missing", () => {
    const title = (kind: Topic["kind"], more: Partial<Topic>) =>
      topicTitle(topic(9, kind, daysAgo(0), more), cards, teams, "core@ledger");
    // A card gone from the HQ: the server sends no path; its slug is the topic's name.
    expect(title("card", { name: "admin-plugin-build" })).toBe("admin-plugin-build (card removed)");
    // A free topic with no title: its name.
    expect(title("free", { name: "ceo:release-plan" })).toBe("ceo:release-plan");
    expect(title("free", { name: "ceo:release-plan", title: "" })).toBe("ceo:release-plan");
    // A DM with no members listed: its name.
    expect(title("dm", { name: "dm:fronty@ledger+revy@ledger" })).toBe(
      "dm:fronty@ledger+revy@ledger",
    );
    // Nothing at all: its number.
    for (const kind of ["card", "free", "dm"] as const)
      expect(title(kind, { name: "" }), kind).toBe("#9");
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

  it("counts down from 3,200 characters and refuses over 4,000, by code point", () => {
    expect(lengthNote("x".repeat(3199))).toEqual({ left: undefined, tooLong: false });
    expect(lengthNote("x".repeat(3200))).toEqual({ left: 800, tooLong: false });
    expect(lengthNote("x".repeat(4000))).toEqual({ left: 0, tooLong: false });
    expect(lengthNote("x".repeat(4001))).toEqual({ left: -1, tooLong: true });
    // An emoji is one character, as the server counts it.
    expect(lengthNote("🙂".repeat(4000)).tooLong).toBe(false);
  });

  // The server's table too (internal/messaging): the preview never disagrees with it.
  it.each(topicNames)("names a free topic titled $title as $name", ({ title, name }) => {
    expect(freeTopicName(title)).toBe(name);
  });

  it("names nothing while the title is empty", () => {
    expect(freeTopicName("  ")).toBe("");
  });
});

describe("the topic shown", () => {
  it("is the page's until it goes, and a later page's cleanup doesn't clear another's", () => {
    expect(topicShown()).toBeUndefined();
    const first = showTopic("ledger", 1);
    const second = showTopic("ledger", 2);
    first(); // the old one leaving after the new one came
    expect(topicShown()).toEqual({ project: "ledger", topic: 2 });
    second();
    expect(topicShown()).toBeUndefined();
  });
});

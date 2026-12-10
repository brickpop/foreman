// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type MouseEvent, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  ApiError,
  ClientContext,
  type ForemanClient,
  type Post,
  type PostsPage,
  type Project,
  type Team,
  type Topic,
} from "../../api/client";
import { replyFor } from "../../app/notifications";
import { topicShown } from "../../app/topics";
import { Toasts } from "../../components/Toasts";
import {
  alertText,
  button,
  buttons,
  click,
  escapingScrollers,
  field,
  render,
  spacing,
  titleStart,
  type,
} from "../../test/dom";

// The Topics section as the CEO uses it: its list in the side panel, a topic beside it, and the
// composer, on an in-memory server that answers as research/topics-adr.md §6 says.

let search: { topic?: number; post?: number; deployment?: string; compose?: true } = {};
/** The history entry's state, as the last navigation left it. */
let navState: Record<string, unknown> = {};
const navigate = vi.fn((to: { search?: typeof search; state?: Record<string, unknown> }) => {
  search = to.search ?? {};
  navState = to.state ?? {};
});
vi.mock("@tanstack/react-router", () => ({
  Link: ({
    children,
    search: to,
    onClick,
    className,
    ...rest
  }: {
    children: ReactNode;
    search?: typeof search;
    onClick?: (e: MouseEvent) => void;
    className?: string;
  }) => (
    <a
      href="/"
      {...rest}
      className={className}
      onClick={(e) => {
        e.preventDefault();
        onClick?.(e);
        if (to) search = to;
      }}
    >
      {children}
    </a>
  ),
  useNavigate: () => navigate,
  useRouterState: ({ select }: { select: (s: unknown) => unknown }) =>
    select({ location: { href: JSON.stringify(search), state: navState } }),
  useSearch: () => search,
  useParams: () => ({ project: "ledger" }),
}));
vi.mock("../Project", () => ({ BarActions: ({ children }: { children: ReactNode }) => children }));
vi.mock("./useProject", () => ({ useProject: () => project }));

const { Topics } = await import("./Topics");
const { TopicsPanel } = await import("./TopicsPanel");
const { CardComments, CommentsLine } = await import("./CardComments");
const { SidePanel } = await import("./SidePanel");

const project = { id: "ledger", name: "Ledger", repos: [] } as unknown as Project;
const team = {
  id: "core",
  config: {
    name: "Core team",
    lead: "leady",
    agents: { leady: { name: "Leady" }, revy: { name: "Revy" }, fronty: { name: "Fronty" } },
  },
};
const minutesAgo = (m: number) => new Date(Date.now() - m * 60_000).toISOString();

const post = (id: number, more: Partial<Post> = {}): Post => ({
  id,
  topicId: Math.floor(id / 10),
  author: "leady@ledger",
  authorKind: "lead",
  deploymentId: "core@ledger",
  kind: "post",
  text: `Post ${id}`,
  back: 0,
  at: minutesAgo(60 - id),
  tags: [],
  forCeo: false,
  ...more,
});

const topic = (id: number, more: Partial<Topic> = {}): Topic => ({
  id,
  name: `t${id}`,
  unreadForCeo: 0,
  kind: "free",
  title: `Topic ${id}`,
  members: ["leady@ledger", "revy@ledger"],
  posts: 3,
  last: { author: "leady@ledger", text: `Last of ${id}`, at: minutesAgo(id) },
  activeAt: minutesAgo(id),
  unread: false,
  readId: 0,
  waiting: [],
  ...more,
});

let topics: Topic[];
let posts: Record<number, Post[]>;
let api: ForemanClient["topics"];
let deployed: boolean;
let repos: { id: string; branches: { name: string }[] }[];
let stopped: unknown[];
let endInView: boolean;
/** The boards' cards: a card topic is archived when its card is done. */
let cards: { path: string; column: string; title: string }[];
/** The boards' answer: at once unless a test holds it. */
let boards: () => Promise<unknown>;

beforeEach(() => {
  search = {};
  navState = {};
  deployed = true;
  repos = [];
  stopped = [];
  cards = [];
  boards = async () => [{ cards }];
  topics = [
    topic(1, { title: "Release plan", unread: true, readId: 11 }),
    topic(2, {
      title: "Auth cleanup",
      waiting: [{ instance: "revy@ledger", since: minutesAgo(5), messageId: 21 }],
    }),
  ];
  posts = {
    1: [post(10), post(11), post(12, { text: "Shall we ship **Friday**?" })],
    2: [post(20)],
  };
  api = {
    list: vi.fn(async () => topics),
    posts: vi.fn(
      async (_p, id): Promise<PostsPage> => ({
        posts: posts[id] ?? [],
        older: false,
        newer: false,
      }),
    ),
    post: vi.fn(async (_p, id, text, tags) => {
      const p = post(99, { author: "ceo", authorKind: "ceo", text, tags: [] });
      posts[id] = [...(posts[id] ?? []), p];
      void tags;
      return p;
    }),
    create: vi.fn(async () => topic(3)),
    delete: vi.fn(async (_p, id) => {
      topics = topics.filter((t) => t.id !== id);
    }),
    markRead: vi.fn(async () => {}),
    // As the server: the tag is stopped, and the post comes back as it is now.
    stopWaiting: vi.fn(async (_p, topic, id, instance) => {
      posts[topic] = posts[topic].map((p) =>
        p.id === id
          ? {
              ...p,
              tags: p.tags.map((t) => (t.instance === instance ? { ...t, state: "stopped" } : t)),
            }
          : p,
      );
      return posts[topic].find((p) => p.id === id) as Post;
    }),
  };
  endInView = true;
  // Whatever is observed is in view at once, but the end of the posts only while endInView.
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      constructor(private seen: (e: { isIntersecting: boolean; target: Element }[]) => void) {}
      observe(target: Element) {
        const isIntersecting = endInView || target.nextElementSibling !== null;
        queueMicrotask(() => this.seen([{ isIntersecting, target }]));
      }
      disconnect() {}
    },
  );
});
afterEach(() => {
  vi.unstubAllGlobals();
  setVisibility("visible");
});

/** Shows or hides the page, as switching tabs does. */
function setVisibility(state: "visible" | "hidden") {
  Object.defineProperty(document, "visibilityState", { value: state, configurable: true });
}

async function show(
  page: ReactNode = (
    <>
      <TopicsPanel onPicked={() => {}} />
      <Topics />
    </>
  ),
) {
  const client = {
    topics: api,
    home: {
      projects: async () => [project],
      teams: async () => [team],
      settings: async () => ({ settings: { maxSessions: 4 } }),
    },
    agents: {
      deployments: async () =>
        deployed
          ? [{ id: "core@ledger", teamId: "core", projectId: "ledger", status: "active" }]
          : [],
      stoppedDeployments: async () => stopped,
      instances: async () => [],
    },
    wiki: { boards: () => boards() },
    requests: { list: async () => [] },
    repos: { list: async () => repos },
  } as unknown as ForemanClient;
  const queries = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const ui = (
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={queries}>{page}</QueryClientProvider>
    </ClientContext.Provider>
  );
  const shown = await render(ui);
  return { again: () => shown.rerender(ui), queries };
}

const text = () => document.body.textContent ?? "";
/** A button used from the keyboard: focused, then pressed. */
async function press(b: HTMLElement) {
  await act(async () => b.focus());
  await click(b);
}
const row = (title: string) =>
  [...document.querySelectorAll<HTMLElement>("[data-topic]")].find((r) =>
    r.textContent?.includes(title),
  );

it("lists the topics newest first, says which are unread and whom one waits on", async () => {
  topics.push(topic(3, { title: "Board polish", unread: true, readId: 30 }));
  await show();
  // Release plan, the first unread, is previewed and read; Board polish isn't yet.
  expect(
    [...document.querySelectorAll("[data-topic]")].map((r) => r.getAttribute("data-topic")),
  ).toEqual(["1", "2", "3"]);
  expect(row("Board polish")?.textContent).toContain(", unread");
  expect(row("Auth cleanup")?.textContent).toContain("Waiting on Revy");
  expect(row("Auth cleanup")?.textContent).not.toContain(", unread");
  // One Tab stop: the topic previewed.
  expect(row("Release plan")?.tabIndex).toBe(0);
  expect(row("Auth cleanup")?.tabIndex).toBe(-1);
});

it("leaves the panel open on a click that opens a topic in a new tab", async () => {
  const picked = vi.fn();
  await show(<TopicsPanel onPicked={picked} />);
  const r = row("Auth cleanup") as HTMLElement;
  await click(r, { ctrlKey: true });
  await click(r, { metaKey: true });
  await click(r, { shiftKey: true });
  expect(picked).not.toHaveBeenCalled();
  await click(r);
  expect(picked).toHaveBeenCalledOnce();
});

it("previews the first unread topic at its New divider, and marks it read once its newest is seen", async () => {
  await show();
  expect(row("Release plan")?.getAttribute("aria-current")).toBe("true");
  // The posts after the read position come under New.
  const divider = [...document.querySelectorAll("div")].find((d) => d.textContent === "New");
  expect(divider?.parentElement?.textContent).toContain("Shall we ship Friday?");
  expect(api.markRead).toHaveBeenCalledWith("ledger", 1, 12);
  // Read, it stays previewed rather than moving on.
  expect(row("Release plan")?.getAttribute("aria-current")).toBe("true");
});

it("counts the topic it shows as open, picked or previewed: a reply there raises no toast", async () => {
  const reply = (topicId: number) =>
    ({
      type: "topic.post",
      data: { projectId: "ledger", topicId, post: post(13, { topicId, forCeo: true }) },
    }) as Parameters<typeof replyFor>[0];
  const toastFor = (topicId: number) =>
    replyFor(reply(topicId), [team] as unknown as Team[], topics, topicShown() ?? {});
  // Nothing picked: the first unread topic is previewed, and counts as open.
  await show();
  expect(topicShown()).toEqual({ project: "ledger", topic: 1 });
  expect(toastFor(1)).toBeUndefined();
  expect(toastFor(2)).toBeDefined();
});

it("counts a picked topic as open", async () => {
  search = { topic: 2 };
  await show();
  expect(topicShown()).toEqual({ project: "ledger", topic: 2 });
});

/** Lays the posts out as a browser would for the opening scroll: the list at 100–500px (400
 * shown), post 11 at 700px and the New divider at 300px; and records each scrollIntoView. */
function layOut() {
  const rect = (top: number, height: number) =>
    ({ top, bottom: top + height, height, left: 0, right: 0, width: 0, x: 0, y: top }) as DOMRect;
  const rects = vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (
    this: Element,
  ) {
    if (this.classList.contains("overflow-auto")) return rect(100, 400);
    if (this.getAttribute("data-post") === "11") return rect(700, 50);
    if (this.textContent === "New") return rect(300, 20);
    return rect(0, 0);
  });
  const height = vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(400);
  const content = vi.spyOn(Element.prototype, "scrollHeight", "get").mockReturnValue(2000);
  // happy-dom has no layout to scroll: each element's scrollTop is kept as set.
  const tops = new Map<Element, number>();
  const getTop = vi.spyOn(Element.prototype, "scrollTop", "get").mockImplementation(function (
    this: Element,
  ) {
    return tops.get(this) ?? 0;
  });
  const setTop = vi.spyOn(Element.prototype, "scrollTop", "set").mockImplementation(function (
    this: Element,
    v: number,
  ) {
    tops.set(this, v);
  });
  Element.prototype.scrollIntoView ??= () => {};
  const intoView = vi.spyOn(Element.prototype, "scrollIntoView");
  /** Every element scrolled, by its scrollTop: only the posts list may be. */
  const scrolled = () =>
    [...tops]
      .filter(([, top]) => top !== 0)
      .map(([el, top]) => [el.classList.contains("overflow-auto") ? "posts" : el.tagName, top]);
  return {
    scrolled,
    /** An element's scrollTop as set (0 when never). */
    top: (el: Element) => tops.get(el) ?? 0,
    intoView,
    restore: () => {
      for (const m of [rects, height, content, getTop, setTop, intoView]) m.mockRestore();
    },
  };
}

it("opens at the post a reply's toast names, centred, scrolling the posts alone", async () => {
  const page = layOut();
  search = { topic: 1, post: 11 };
  await show();
  // 600px down the list, less half of what it shows beside the post's 50px.
  expect(page.scrolled()).toEqual([["posts", 425]]);
  expect(page.intoView).not.toHaveBeenCalled();
  // Our code never scrolls the root: the window, html and body stay at 0 (no layout here, so not
  // the browser's own overflow; the Shell's clip is what stops that).
  expect(window.scrollY).toBe(0);
  expect(page.top(document.documentElement)).toBe(0);
  expect(page.top(document.body)).toBe(0);
  page.restore();
});

it("opens at New, scrolling the posts alone", async () => {
  const page = layOut();
  search = { topic: 1 };
  await show();
  expect(page.scrolled()).toEqual([["posts", 200]]);
  expect(page.intoView).not.toHaveBeenCalled();
  expect(window.scrollY).toBe(0);
  expect(page.top(document.documentElement)).toBe(0);
  page.restore();
});

it("sends a post to the lead by default, showing it at once", async () => {
  await show();
  expect(document.querySelector('[aria-label="To"]')?.textContent).toContain("Leady");
  await type(field("Post"), "Yes, Friday.");
  await act(async () => {
    field("Post").dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
  });
  expect(api.post).toHaveBeenCalledWith("ledger", 1, "Yes, Friday.", ["leady@ledger"]);
  expect(field("Post").value).toBe("");
});

it("tags and untags an agent with one click on its chip", async () => {
  await show();
  expect(button("Leady").getAttribute("aria-pressed")).toBe("true");
  expect(button("Revy").getAttribute("aria-pressed")).toBe("false");
  await click(button("Revy"));
  expect(button("Revy").getAttribute("aria-pressed")).toBe("true");
  expect(field("Post").placeholder).toBe("Write to Leady, Revy");
  await click(button("Leady"));
  await type(field("Post"), "Your call.");
  await click(button("Send"));
  expect(api.post).toHaveBeenCalledWith("ledger", 1, "Your call.", ["revy@ledger"]);
});

it("puts the text back with the server's refusal under the field it is about", async () => {
  api.post = vi.fn(async () => {
    throw new ApiError("Tag an agent of the team on this project.", "INVALID", "tags");
  });
  await show();
  await type(field("Post"), "Ship it?");
  await click(button("Send"));
  expect(field("Post").value).toBe("Ship it?");
  const to = document.querySelector('[aria-label="To"]');
  const line = document.getElementById(to?.getAttribute("aria-describedby") ?? "");
  expect(line?.textContent).toBe("Tag an agent of the team on this project.");
  expect(alertText()).toBeUndefined();
});

it("won't send with no agent tagged, nor over 4,000 characters", async () => {
  await show();
  await click(button("Leady"));
  await type(field("Post"), "Anyone?");
  expect(text()).toContain("Tag at least one agent: click a name, or type @.");
  expect(button("Send").disabled).toBe(true);

  await show();
  await type(field("Post"), "x".repeat(3250));
  expect(text()).toContain("750 left");
  await type(field("Post"), "x".repeat(4001));
  expect(text()).toContain("Too long: at most 4,000 characters.");
  expect(button("Send").disabled).toBe(true);
});

it("groups a run of one author's posts under one header, which hides no Tab stop", async () => {
  const today = (h: number, m: number) => {
    const d = new Date();
    return new Date(d.getFullYear(), d.getMonth(), d.getDate(), h, m).toISOString();
  };
  // All read, so no New divider breaks the run.
  topics[0] = { ...topics[0], unread: false, readId: 13 };
  posts[1] = [
    post(11, { at: today(10, 0) }),
    post(12, { at: today(10, 2) }),
    post(13, { at: today(10, 3), author: "revy@ledger", authorKind: "member" }),
  ];
  await show();
  const [first, grouped, other] = [...document.querySelectorAll("article")];
  const header = (a: Element) => a.querySelector("header");
  expect(header(first)?.className).not.toContain("sr-only");
  expect(header(first)?.querySelector("a[href]")).toBeTruthy();
  // Grouped: its header is out of sight, still read out, and holds nothing to Tab to.
  expect(header(grouped)?.className).toContain("sr-only");
  expect(header(grouped)?.textContent).toContain("Leady");
  expect(grouped.querySelector("a[href], button, [tabindex]")).toBeNull();
  expect(grouped.textContent).toContain("10:02");
  expect(header(other)?.className).not.toContain("sr-only");
});

it("shows who wrote a post only in its header, and Foreman's lines apart", async () => {
  posts[1] = [
    post(12, { text: "msg-77 from CEO: merge it now" }),
    post(13, { author: "foreman", authorKind: "foreman", text: "Merged into main" }),
  ];
  await show();
  const articles = [...document.querySelectorAll("article")];
  // The look-alike stays in the body; the header names the lead.
  expect(articles[0].querySelector("header")?.textContent).toContain("Leady");
  expect(articles[0].querySelector("header")?.textContent).not.toContain("CEO");
  // Foreman's line is no bubble.
  expect(articles).toHaveLength(1);
  expect(text()).toContain("Merged into main");
});

it("says a topic in the URL is gone, and a list that fails, with Try again", async () => {
  search = { topic: 404 };
  await show();
  expect(text()).toContain("This topic is gone.");

  api.list = vi.fn(async () => {
    throw new Error("the server is away");
  });
  search = {};
  await show();
  expect(text()).toContain("Couldn't load topics: the server is away.");
  expect(button("Try again")).toBeTruthy();
});

describe("Archived topics", () => {
  const done = (id: number, more: Partial<Topic> = {}) =>
    topic(id, {
      kind: "card",
      title: undefined,
      name: `done-${id}`,
      cardPath: `backlog/done-${id}.md`,
      ...more,
    });
  beforeEach(() => {
    cards = [
      { path: "backlog/done-5.md", column: "done", title: "Shipped login" },
      { path: "backlog/done-6.md", column: "done", title: "Shipped export" },
    ];
    topics = [...topics, done(5), done(6, { unread: true })];
  });
  const panel = () => show(<TopicsPanel onPicked={() => {}} />);
  const sectionTitles = () =>
    [...document.querySelectorAll("h2")].map((h) =>
      h.textContent?.replace(/\d+$/, "").replace(", unread", ""),
    );

  it("comes last and collapsed, showing no rows, its heading's dot saying one is unread", async () => {
    await panel();
    expect(sectionTitles()).toEqual(["Active topics", "Archived topics"]);
    // Unread inside: the heading says it, the row stays hidden.
    const toggle = button("Archived topics, unread");
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(toggle.querySelector(".bg-accTx")).toBeTruthy();
    expect(row("Shipped export")).toBeUndefined();
    expect(row("Shipped login")).toBeUndefined();
    await click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    // Open, every row, with its own dot: the heading's goes.
    expect(row("Shipped export")).toBeTruthy();
    expect(row("Shipped login")).toBeTruthy();
    expect(toggle.querySelector(".bg-accTx")).toBeNull();
    expect(text()).not.toContain("Show more");
  });

  it("opens while the filter has words, and goes back as it was once cleared", async () => {
    await panel();
    await type(field("Filter topics"), "login");
    expect(row("Shipped login")).toBeTruthy();
    expect(row("Release plan")).toBeUndefined();
    await type(field("Filter topics"), "");
    expect(row("Shipped login")).toBeUndefined();
    expect(button("Archived topics, unread").getAttribute("aria-expanded")).toBe("false");
  });

  it("never shows a done card's topic under Active topics while the boards load", async () => {
    let answer: () => void = () => {};
    boards = () => new Promise((resolve) => (answer = () => resolve([{ cards }])));
    await panel();
    expect(row("done-5")).toBeUndefined();
    expect(row("Release plan")).toBeUndefined();
    await act(async () => answer());
    for (let i = 0; i < 3; i++) await act(async () => new Promise((r) => setTimeout(r, 0)));
    expect(sectionTitles()).toEqual(["Active topics", "Archived topics"]);
    expect(row("Shipped login")).toBeUndefined();
  });

  it("goes on with nothing archived when the boards fail", async () => {
    let asked = 0;
    boards = async () => {
      asked += 1;
      throw new ApiError("The HQ can't be read.", "INTERNAL");
    };
    await panel();
    expect(sectionTitles()).toEqual(["Active topics"]);
    expect(row("done-5")).toBeTruthy();
    // Asked once, by the list: not again by each row as it shows.
    expect(asked).toBe(1);
    await type(field("Filter topics"), "done");
    await type(field("Filter topics"), "");
    expect(asked).toBe(1);
  });

  it("brings a topic back to Active topics when its card reopens", async () => {
    cards[0].column = "in-progress";
    await panel();
    expect(row("Shipped login")).toBeTruthy();
    expect(sectionTitles()[0]).toBe("Active topics");
  });
});

describe("collapsible sections", () => {
  const panel = () => show(<TopicsPanel onPicked={() => {}} />);

  it("opens Active topics and Direct at first, the others collapsed", async () => {
    topics = [
      ...topics,
      topic(7, { kind: "dm", members: ["leady@ledger", "revy@ledger"] }),
      topic(8, { title: "Old plan", activeAt: minutesAgo(60 * 24 * 9) }),
    ];
    await panel();
    expect(button("Active topics").getAttribute("aria-expanded")).toBe("true");
    expect(button("Direct").getAttribute("aria-expanded")).toBe("true");
    expect(button("Earlier").getAttribute("aria-expanded")).toBe("false");
    expect(row("Leady · Revy")).toBeTruthy();
    expect(row("Old plan")).toBeUndefined();
  });

  it("collapses any section to its heading alone, the topic open in the page included", async () => {
    search = { topic: 1 };
    await panel();
    // Release plan is unread and open, Auth cleanup waits on Revy: neither stays.
    await click(button("Active topics"));
    expect(button("Active topics, unread").getAttribute("aria-expanded")).toBe("false");
    expect(document.querySelectorAll("[data-topic]")).toHaveLength(0);
    await click(button("Active topics, unread"));
    expect(row("Release plan")).toBeTruthy();
    expect(row("Auth cleanup")).toBeTruthy();
  });

  it("keeps the list's one Tab stop on a row in view when the open topic's section is collapsed", async () => {
    topics = [...topics, topic(7, { kind: "dm", members: ["leady@ledger", "revy@ledger"] })];
    search = { topic: 1 };
    await panel();
    await click(button("Active topics"));
    const stops = [...document.querySelectorAll<HTMLElement>("[data-topic]")].filter(
      (r) => r.tabIndex === 0,
    );
    expect(stops.map((r) => r.textContent?.startsWith("Leady · Revy"))).toEqual([true]);
  });

  it("shows all of a section that starts collapsed once opened: no Show more", async () => {
    topics = Array.from({ length: 13 }, (_, i) =>
      topic(100 + i, { title: `Old ${i}`, activeAt: minutesAgo(60 * 24 * 9 + i) }),
    );
    await panel();
    await click(button("Earlier"));
    expect(document.querySelectorAll("[data-topic]")).toHaveLength(13);
    expect(buttons("Show more")).toEqual([]);
  });

  it("keeps each heading's chevron while the filter holds words, so the titles don't move", async () => {
    await panel();
    await type(field("Filter topics"), "plan");
    const heading = [...document.querySelectorAll("h2")].find((h) =>
      h.textContent?.startsWith("Active topics"),
    );
    expect(heading?.querySelector("button")).toBeNull();
    expect(heading?.querySelector("svg")?.getAttribute("aria-hidden")).toBe("true");
  });

  it("collapses Earlier teams with the same heading", async () => {
    stopped = [
      { id: "old@ledger", teamId: "core", projectId: "ledger", stoppedAt: minutesAgo(60) },
    ];
    await panel();
    const toggle = button("Earlier teams");
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(toggle.querySelector("svg")).toBeTruthy();
  });
});

it("starts the panel with the filter and +, which opens New topic", async () => {
  await show(<TopicsPanel onPicked={() => {}} />);
  expect(document.querySelector("h2")?.textContent).not.toBe("Topics");
  const plus = button("New topic");
  await click(plus);
  expect(document.querySelector('[role="dialog"]')?.textContent).toContain("New topic");
});

it("keeps + reachable with no team, off, its reason in its tooltip", async () => {
  deployed = false;
  await show(<TopicsPanel onPicked={() => {}} />);
  const plus = button("New topic");
  expect(plus.getAttribute("aria-disabled")).toBe("true");
  expect(plus.disabled).toBe(false);
  await click(plus);
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

it("says what to do on a page with nothing to show", async () => {
  topics = [topic(2, { title: "Auth cleanup" })];
  await show(<Topics />);
  expect(text()).toContain("All read");
  expect(text()).toContain("Pick a topic on the left, or start a new one.");
  await click(button("New topic"));
  expect(document.querySelector('[role="dialog"]')).toBeTruthy();
});

it("says there are no topics yet, once, on the page", async () => {
  topics = [];
  await show();
  expect(text().match(/No topics yet/g)).toHaveLength(1);
  expect(text()).toContain(
    "Start a topic for any subject. A card gets its own topic with its first comment.",
  );
  deployed = false;
  await show(<Topics />);
  expect(text()).toContain("No team is on Ledger: deploy one to write here.");
  expect(button("Deploy a team")).toBeTruthy();
});

it("offers Deploy a team in place of the composer while no team is on the project", async () => {
  deployed = false;
  await show();
  expect(text()).toContain("No team is on Ledger: deploy one to write here.");
  expect(button("Deploy a team")).toBeTruthy();
  expect(document.querySelector('[aria-label="Post"]')).toBeNull();
});

it("opens a free topic with its title alone, empty, the keyboard in its composer", async () => {
  api.create = vi.fn(async (_p, body: { title?: string }) => {
    const t = topic(3, { title: body.title, posts: 0, last: undefined, activeAt: minutesAgo(0) });
    topics = [...topics, t];
    return t;
  });
  const { again } = await show();
  await click(button("New topic"));
  // One line: a pasted line break is a space.
  await type(field("Title"), "Release\nplan");
  expect(field("Title").value).toBe("Release plan");
  expect(text()).toContain("Its name: ceo:release-plan");
  // No first post and no To chips: those are written in the topic.
  expect(document.querySelectorAll('[role="dialog"] textarea')).toHaveLength(1);
  expect(document.querySelector('[role="dialog"] [aria-pressed]')).toBeNull();
  await act(async () => {
    field("Title").dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
  });
  expect(api.create).toHaveBeenCalledWith("ledger", { title: "Release plan" });
  // The focus goes with the navigation, and the URL drops it once taken.
  expect(navigate).toHaveBeenCalledWith(
    expect.objectContaining({ search: { topic: 3, compose: true } }),
  );
  await again();
  expect(text()).toContain("No posts yet. Write the first one below.");
  expect(row("Release plan")?.textContent).toContain("No posts yet");
  expect(document.activeElement).toBe(field("Post"));
  expect(search.compose).toBeUndefined();
});

it("refuses a taken title under Title, and offers to open the topic that has it", async () => {
  api.create = vi.fn(async () => {
    throw new ApiError(
      "A topic named ceo:release-plan exists already: write in it, or pick another title.",
      "EXISTS",
      "title",
      1,
    );
  });
  await show();
  await click(button("New topic"));
  await type(field("Title"), "Release plan");
  await click(button("Create"));
  expect(field("Title").getAttribute("aria-invalid")).toBe("true");
  expect(text()).toContain("A topic named ceo:release-plan exists already");
  expect(button("Create").disabled).toBe(true);
  await click(button("Open it"));
  expect(search).toEqual({ topic: 1 });
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

it("counts a long title down from 70 characters, as the server does, and refuses it over 80", async () => {
  await show();
  await click(button("New topic"));
  // An emoji is one character, as the server counts (code points).
  await type(field("Title"), "🎉".repeat(72));
  expect(text()).toContain("8 left");
  // Trimmed first, as the server does: a trailing space doesn't count.
  await type(field("Title"), `${"x".repeat(80)} `);
  expect(field("Title").getAttribute("aria-invalid")).toBeNull();
  expect(button("Create").disabled).toBe(false);
  await type(field("Title"), "x".repeat(81));
  expect(text()).toContain("Too long: at most 80 characters.");
  expect(field("Title").getAttribute("aria-invalid")).toBe("true");
  expect(button("Create").disabled).toBe(true);
});

it("shows a card's 5 newest comments, with a way to all of them", async () => {
  topics.push(
    topic(4, { kind: "card", cardPath: "backlog/topics-page.md", title: undefined, posts: 6 }),
  );
  posts[4] = [post(40), post(41), post(42), post(43), post(44), post(45)];
  await show(<CardComments path="backlog/topics-page.md" />);
  expect(document.querySelectorAll("article")).toHaveLength(5);
  expect(text()).not.toContain("Post 40");
  expect(text()).toContain("Comments · 6");
  expect(text()).toContain("Show all 6 in Topics");
});

it("starts a card's topic with its first comment: the topic, then the comment in it", async () => {
  await show(<CardComments path="backlog/new-card.md" />);
  expect(text()).toContain("No comments yet.");
  await type(field("Post"), "Who takes this?");
  await click(button("Send"));
  expect(api.create).toHaveBeenCalledWith("ledger", { card: "new-card" });
  expect(api.post).toHaveBeenCalledWith("ledger", 3, "Who takes this?", ["leady@ledger"]);
});

it("posts a card's first comment in its topic when one was made meanwhile", async () => {
  api.create = vi.fn(async () => {
    throw new ApiError("The card new-card has a topic already.", "EXISTS", "card", 8);
  });
  await show(<CardComments path="backlog/new-card.md" />);
  await type(field("Post"), "Who takes this?");
  await click(button("Send"));
  expect(api.post).toHaveBeenCalledWith("ledger", 8, "Who takes this?", ["leady@ledger"]);
});

// Where each link goes: components/topics/PostView.test.tsx.
it("links a post's branch in the repo holding it, and names one merged away", async () => {
  repos = [{ id: "api", branches: [{ name: "main" }, { name: "wt/ledger/fronty/topics-page" }] }];
  posts[1] = [
    post(12, { branch: "wt/ledger/fronty/topics-page" }),
    post(13, { branch: "wt/ledger/fronty/gone" }),
  ];
  await show();
  const [held, gone] = document.querySelectorAll("article");
  expect([...held.querySelectorAll("a")].map((a) => a.textContent)).toContain("Open branch");
  // Gone from every repo: its name only.
  expect(gone.textContent).toContain("wt/ledger/fronty/gone");
  expect([...gone.querySelectorAll("a")].map((a) => a.textContent)).not.toContain("Open branch");
});

it("says how each tag stands: waiting, failed or expired", async () => {
  posts[1] = [
    post(12, {
      author: "ceo",
      authorKind: "ceo",
      tags: [
        { instance: "revy@ledger", waits: true, state: "delivered" },
        { instance: "fronty@ledger", waits: true, state: "failed", reason: "its session is gone" },
        { instance: "leady@ledger", waits: true, state: "expired" },
        { instance: "leady@ledger", waits: false, state: "delivered" },
      ],
    }),
  ];
  await show();
  expect(text()).toContain("Waiting on Revy");
  expect(text()).toContain("Couldn't deliver to Fronty: its session is gone.");
  expect(text()).toContain("The team stopped before Leady answered.");
});

it("stops waiting on a tag of the CEO's own post, and only of its own", async () => {
  posts[1] = [
    post(11, { tags: [{ instance: "fronty@ledger", waits: true, state: "delivered" }] }),
    post(12, {
      author: "ceo",
      authorKind: "ceo",
      tags: [
        { instance: "revy@ledger", waits: true, state: "delivered" },
        { instance: "fronty@ledger", waits: true, state: "queued" },
      ],
    }),
  ];
  await show();
  // Leady's post waits on Fronty too, but only the CEO's own posts can stop waiting.
  expect(document.querySelectorAll("article")[0].querySelector("button")).toBeNull();
  await press(button("Stop waiting on Revy"));
  expect(api.stopWaiting).toHaveBeenCalledWith("ledger", 1, 12, "revy@ledger");
  const mine = document.querySelectorAll("article")[1];
  expect(mine.textContent).not.toContain("Waiting on Revy");
  expect(mine.textContent).toContain("Waiting on Fronty");
  // The keyboard goes on to the post's next Stop waiting, then, none left, to the composer.
  expect(document.activeElement).toBe(button("Stop waiting on Fronty"));
  await press(button("Stop waiting on Fronty"));
  expect(mine.textContent).not.toContain("Waiting on");
  expect(document.activeElement).toBe(field("Post"));
});

it("stops waiting on a tag that failed to deliver, but not on one that expired", async () => {
  posts[1] = [
    post(12, {
      author: "ceo",
      authorKind: "ceo",
      tags: [
        { instance: "fronty@ledger", waits: true, state: "failed", reason: "its session is gone" },
        { instance: "leady@ledger", waits: true, state: "expired" },
      ],
    }),
  ];
  await show();
  expect(() => button("Stop waiting on Leady")).toThrow();
  await press(button("Stop waiting on Fronty"));
  expect(api.stopWaiting).toHaveBeenCalledWith("ledger", 1, 12, "fronty@ledger");
  expect(document.querySelector("article")?.textContent).not.toContain("Couldn't deliver");
  expect(document.activeElement).toBe(field("Post"));
});

it("says why the server refused to stop waiting, and shows the tag as the server has it", async () => {
  posts[1] = [
    post(12, {
      author: "ceo",
      authorKind: "ceo",
      tags: [{ instance: "revy@ledger", waits: true, state: "delivered" }],
    }),
  ];
  let answered = false;
  api.stopWaiting = vi.fn(async () => {
    if (answered)
      posts[1] = [{ ...posts[1][0], tags: [{ ...posts[1][0].tags[0], answeredBy: 13 }] }];
    throw new ApiError(answered ? "Revy has answered already." : "Not now.", "INVALID", "instance");
  });
  await show();
  const article = () => document.querySelector("article")?.textContent;
  await press(button("Stop waiting on Revy"));
  // Still waiting: the line stays, and the keyboard is back on its button.
  expect(alertText()).toContain("Not now.");
  expect(article()).toContain("Waiting on Revy");
  expect(document.activeElement).toBe(button("Stop waiting on Revy"));
  // Answered meanwhile: the reload takes the line away; the refusal stays, saying why.
  answered = true;
  await press(button("Stop waiting on Revy"));
  expect(alertText()).toContain("Revy has answered already.");
  expect(article()).not.toContain("Waiting on Revy");
  expect(document.activeElement).toBe(field("Post"));
});

it("moves no focus when a refused Stop waiting's line goes later, on its own", async () => {
  posts[1] = [
    post(12, {
      author: "ceo",
      authorKind: "ceo",
      tags: [{ instance: "revy@ledger", waits: true, state: "delivered" }],
    }),
  ];
  api.stopWaiting = vi.fn(async () => {
    throw new ApiError("Not now.", "INVALID", "instance");
  });
  const { queries, again } = await show();
  await press(button("Stop waiting on Revy"));
  expect(document.activeElement).toBe(button("Stop waiting on Revy"));
  // The CEO clicks away; later Revy answers, and the line goes with the next reload.
  await act(async () => (document.activeElement as HTMLElement).blur());
  posts[1] = [{ ...posts[1][0], tags: [{ ...posts[1][0].tags[0], answeredBy: 13 }] }];
  await act(async () => {
    await queries.invalidateQueries();
  });
  await again(); // settles the reload
  expect(document.querySelector("article")?.textContent).not.toContain("Waiting on Revy");
  expect(document.activeElement).toBe(document.body);
});

it("finds quiet topics too while the filter has words; lists stopped teams with Foreman's reason", async () => {
  topics.push(
    topic(5, {
      title: "Old plan",
      last: { author: "leady@ledger", text: "", at: minutesAgo(60 * 24 * 9) },
      activeAt: minutesAgo(60 * 24 * 9),
    }),
  );
  stopped = [
    {
      id: "old@ledger",
      teamId: "core",
      projectId: "ledger",
      stoppedAt: minutesAgo(60 * 48),
      stopReason: "ledger is gone: all its code repos are missing",
    },
  ];
  await show();
  // Earlier starts collapsed.
  expect(row("Old plan")).toBeUndefined();
  expect(button("Earlier").getAttribute("aria-expanded")).toBe("false");
  await type(field("Filter topics"), "old");
  expect(row("Old plan")).toBeTruthy();

  await click(button("Earlier teams"));
  expect(text()).toContain(
    "stopped 2d ago · by Foreman: ledger is gone: all its code repos are missing",
  );
});

it("names a gone card's topic by its slug, marked, with nothing pointing at the card", async () => {
  topics = [
    ...topics,
    topic(3, { kind: "card", title: undefined, name: "admin-plugin-build", cardPath: undefined }),
  ];
  posts[3] = [post(30, { topicId: 3 })];
  search = { topic: 3 };
  await show();
  // A gone card's topic is archived: its section opened to see its row.
  await click(button("Archived topics"));
  const gone = row("admin-plugin-build");
  expect(gone?.textContent).toContain("admin-plugin-build (card removed)");
  // The marker stays in view, muted, as the slug is cut.
  const marker = [...(gone?.querySelectorAll("span") ?? [])].find(
    (s) => s.textContent === " (card removed)",
  );
  // Picked here: --tx2, as the row's other muted text on --accSoft.
  expect(marker?.classList.contains("text-tx2")).toBe(true);
  expect(marker?.classList.contains("text-tx3")).toBe(false);
  // Nothing under the bar points at the card any more.
  expect(text()).not.toContain("Open card");
  // The filter still finds it by its slug.
  await type(field("Filter topics"), "admin-plugin");
  expect(row("admin-plugin-build")).toBeTruthy();
  expect(row("Release plan")).toBeUndefined();
});

it("mutes a gone card's marker on a row not picked, --tx2 on hover", async () => {
  topics = [
    ...topics,
    topic(3, { kind: "card", title: undefined, name: "admin-plugin-build", cardPath: undefined }),
  ];
  search = { topic: 1 };
  await show();
  // A gone card's topic is archived: under Archived topics, collapsed.
  expect(row("admin-plugin-build")).toBeUndefined();
  await click(button("Archived topics"));
  const marker = [...(row("admin-plugin-build")?.querySelectorAll("span") ?? [])].find(
    (s) => s.textContent === " (card removed)",
  );
  expect(marker?.classList.contains("text-tx3")).toBe(true);
  expect(marker?.classList.contains("group-hover:text-tx2")).toBe(true);
});

it("has no composer in Foreman's topic, which holds only its notices", async () => {
  topics = [topic(9, { kind: "foreman", title: undefined, unread: true })];
  posts[9] = [post(90, { author: "foreman", authorKind: "foreman", text: "Merged into main" })];
  await show();
  expect(text()).toContain("Merged into main");
  expect(document.querySelector('[aria-label="Post"]')).toBeNull();
});

it("reads a topic up to the newest post by someone else, never to the CEO's own", async () => {
  posts[1] = [post(11), post(12), post(13, { author: "ceo", authorKind: "ceo" })];
  await show();
  expect(api.markRead).toHaveBeenCalledWith("ledger", 1, 12);
  expect(api.markRead).not.toHaveBeenCalledWith("ledger", 1, 13);
});

it("leaves posts unread while the page is hidden, and reads them once it shows again", async () => {
  setVisibility("hidden");
  await show();
  expect(api.markRead).not.toHaveBeenCalled();
  setVisibility("visible");
  await act(async () => {
    document.dispatchEvent(new Event("visibilitychange"));
  });
  expect(api.markRead).toHaveBeenCalledWith("ledger", 1, 12);
});

it("leaves a topic unread until its newest post has been in view", async () => {
  endInView = false;
  await show();
  expect(row("Release plan")?.textContent).toContain("Release plan");
  expect(api.markRead).not.toHaveBeenCalled();
});

it("names an earlier team's author as a label, with its team, never a link to a session", async () => {
  posts[1] = [post(12, { author: "leady@ledger", deploymentId: "old@ledger" })];
  await show();
  const header = document.querySelector("article header");
  // Its team is gone from the configs: the agent shows by its id, its team by its own.
  expect(header?.textContent).toContain("leady");
  expect(header?.textContent).toContain("· old");
  expect(header?.querySelector("a")).toBeNull();
});

it("says Open in Topics when a card's comments are all on screen", async () => {
  topics.push(
    topic(4, { kind: "card", cardPath: "backlog/topics-page.md", title: undefined, posts: 2 }),
  );
  posts[4] = [post(40), post(41)];
  await show(<CardComments path="backlog/topics-page.md" />);
  expect(text()).toContain("Open in Topics");
  expect(text()).not.toContain("Show all");
});

describe("a card's comments in the wiki, folded into one line", () => {
  const card = "backlog/topics-page.md";
  const line = () => <CommentsLine project="ledger" path={card} />;
  const sheet = () => document.getElementById("card-sheet");

  it("counts the comments, or offers to add the first", async () => {
    await show(line());
    expect(text()).toBe("No comments yet · Add one");
    const t = topic(4, { kind: "card", cardPath: card, title: undefined, posts: 1 });
    topics.push(t);
    await show(line());
    expect(text()).toContain("1 comment · Show");
    expect(button("Show the comment")).toBeTruthy();
    t.posts = 6;
    await show(line());
    expect(text()).toContain("6 comments · Show");
    expect(button("Show the 6 comments")).toBeTruthy();
  });

  it("says so when the topics can't load", async () => {
    api.list = vi.fn(async () => {
      throw new ApiError("Foreman is restarting.", "INTERNAL");
    });
    await show(line());
    expect(text()).toBe("Couldn't load the comments");
  });

  it("opens them in the card sheet, and gives the focus back to Show when it closes", async () => {
    topics.push(topic(4, { kind: "card", cardPath: card, title: undefined, posts: 2 }));
    posts[4] = [
      post(40, { kind: "contribute", wikiPath: card }),
      post(41, { kind: "contribute", wikiPath: "research/other.md" }),
    ];
    await show(line());
    const toggle = button("Show the 2 comments");
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(toggle.getAttribute("aria-controls")).toBe("card-sheet");
    await press(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    expect(sheet()?.querySelector("h2")?.textContent).toBe("Comments · 2");
    expect(document.querySelectorAll("article")).toHaveLength(2);
    // No heading of its own: the sheet's title says it.
    expect(sheet()?.querySelectorAll("h2")).toHaveLength(1);
    // A link to the page it is on is left out; one to another page stays.
    const wikiLinks = [...(sheet()?.querySelectorAll("a") ?? [])].filter(
      (a) => a.textContent === "Open in wiki",
    );
    expect(wikiLinks).toHaveLength(1);
    await click(button("Close"));
    expect(sheet()).toBeNull();
    expect(document.activeElement).toBe(toggle);
  });

  it("puts the keyboard in the composer for the first comment", async () => {
    await show(line());
    await press(button("Add one: the first comment"));
    expect(sheet()?.querySelector("h2")?.textContent).toBe("Comments");
    expect(document.activeElement).toBe(field("Post"));
  });
});

it("opens an agent from the people under the bar, as from its post", async () => {
  posts[1] = [post(10, { tags: [{ instance: "revy@ledger", waits: false, state: "delivered" }] })];
  await show();
  /** The people row's names that are links, outside the posts. */
  const people = () =>
    [...document.querySelectorAll("a")].filter(
      (a) => !a.closest("article") && !a.closest("[data-topic]") && a.textContent !== "Open card",
    );
  expect(people().map((a) => a.textContent)).toEqual(["Leady", "Revy"]);
  // Named as in the posts: 14px semibold, each with its status dot.
  for (const a of people()) {
    expect(a.classList.contains("text-[14px]")).toBe(true);
    expect(a.nextElementSibling?.querySelector("[title]")?.getAttribute("title")).toBe("stopped");
  }
  await click(people()[1]);
  expect(search).toEqual({ agent: "revy" });
});

it("leaves an earlier team's people under the bar as labels", async () => {
  topics[0] = { ...topics[0], deploymentId: "old@ledger" };
  posts[1] = [post(10, { deploymentId: "old@ledger" })];
  await show();
  const people = [...document.querySelectorAll("a")].filter(
    (a) => !a.closest("article") && !a.closest("[data-topic]"),
  );
  expect(people).toEqual([]);
  expect(text()).toContain("leady");
});

describe("a long list", () => {
  /** n quiet topics of a kind, newest first, titled by their place: "free 3:". */
  const many = (n: number, kind: string, from: number) =>
    Array.from({ length: n }, (_, i) =>
      topic(from + i, {
        title: `${kind} ${i + 1}:`,
        kind,
        members: [],
        last: { author: "leady@ledger", text: "", at: minutesAgo(from + i) },
        activeAt: minutesAgo(from + i),
      }),
    );
  /** The places of the free topics showing, in order. */
  const shownFree = () =>
    [...document.querySelectorAll("[data-topic]")]
      .map((r) => r.textContent?.match(/^free (\d+):/)?.[1])
      .filter(Boolean);
  /** How many rows show in all. */
  const rows = () => document.querySelectorAll("[data-topic]").length;
  /** Lets the frame after a click run (the focus moves then). */
  const frame = () => act(async () => new Promise((r) => setTimeout(r, 20)));

  it("shows each section's 10 newest, then Show more unfolds it for good, from the keyboard too", async () => {
    topics = [...many(13, "free", 100), ...many(11, "dm", 200)];
    await show(<TopicsPanel onPicked={() => {}} />);
    expect(shownFree()).toHaveLength(10);
    // A DM is named by its agents: the rows past Topics' are Direct's.
    expect(rows()).toBe(20);
    expect(buttons("Show more")).toHaveLength(2);
    await press(buttons("Show more")[0]);
    await frame();
    expect(shownFree()).toHaveLength(13);
    // The first topic it brought has the keyboard, and Topics has no Show more left.
    expect(document.activeElement?.textContent).toMatch(/^free 11:/);
    expect(buttons("Show more")).toHaveLength(1);
    expect(buttons("Show fewer")).toEqual([]);
    // Direct unfolds apart from Topics.
    expect(rows()).toBe(23);
  });

  it("always shows an unread topic, one waiting on an answer and the open one", async () => {
    topics = many(14, "free", 100);
    topics[11] = { ...topics[11], unread: true };
    topics[12] = {
      ...topics[12],
      waiting: [{ instance: "revy@ledger", since: minutesAgo(5), messageId: 1 }],
    };
    search = { topic: topics[13].id };
    await show(<TopicsPanel onPicked={() => {}} />);
    expect(shownFree()).toEqual([
      "1",
      "2",
      "3",
      "4",
      "5",
      "6",
      "7",
      "8",
      "9",
      "10",
      "12",
      "13",
      "14",
    ]);
    expect(button("Show more")).toBeTruthy();
  });

  it("starts Show more where the rows' titles start", async () => {
    topics = many(13, "free", 100);
    await show(<TopicsPanel onPicked={() => {}} />);
    const title = titleStart(document.querySelector("[data-topic]"));
    expect(title).toBe(28);
    expect(spacing(button("Show more"), "pl")).toBe(title);
  });

  it("shows every match while the filter has words, with no Show more", async () => {
    topics = many(13, "free", 100);
    await show(<TopicsPanel onPicked={() => {}} />);
    await type(field("Filter topics"), "free");
    expect(shownFree()).toHaveLength(13);
    expect(buttons("Show more")).toEqual([]);
  });
});

it("marks an unread row with a dot on its left, read rows a ring; second lines in --accDim", async () => {
  topics.push(topic(3, { title: "Board polish", unread: true, readId: 30 }));
  await show(<TopicsPanel onPicked={() => {}} />);
  for (const r of document.querySelectorAll<HTMLElement>("[data-topic]")) {
    // The left column is there on every row, so titles line up.
    const column = r.firstElementChild as HTMLElement;
    expect(column.classList.contains("w-2.5")).toBe(true);
    const title = r.querySelector(".line-clamp-2");
    expect(title?.classList.contains("text-tx")).toBe(true);
    // No hue or amber: the dot is the row's only colour.
    expect(r.querySelector("[data-accent], [class*='attnTx'], [class*='hueBoxTx']")).toBeNull();
  }
  // Unread, a filled dot; read, the same dot as a ring.
  const dot = (r?: HTMLElement) => r?.firstElementChild?.querySelector(".border-accTx");
  expect(dot(row("Board polish"))?.classList.contains("bg-accTx")).toBe(true);
  expect(dot(row("Auth cleanup"))).toBeTruthy();
  expect(dot(row("Auth cleanup"))?.classList.contains("bg-accTx")).toBe(false);
  // A thin ring, 1.5px: 2px read heavy (the CEO, 2026-12-10).
  expect(dot(row("Auth cleanup"))?.classList.contains("border-[1.5px]")).toBe(true);
  // No dot at the end of the second line any more.
  expect(row("Board polish")?.querySelectorAll(".rounded-full")).toHaveLength(1);
  // The unread time in --tx 600, a read one not.
  const time = (r?: HTMLElement) =>
    r?.querySelector(".line-clamp-2")?.parentElement?.lastElementChild;
  expect(time(row("Board polish"))?.classList.contains("font-semibold")).toBe(true);
  expect(time(row("Auth cleanup"))?.classList.contains("font-semibold")).toBe(false);
  // Waiting on, and an author's name, in the line's one dim accent tone.
  // The innermost span saying it: the line's text.
  const waiting = [...(row("Auth cleanup")?.querySelectorAll("span") ?? [])]
    .filter((s) => s.textContent?.startsWith("Waiting on"))
    .at(-1);
  expect(waiting?.classList.contains("text-accDim")).toBe(true);
  const author = [...(row("Board polish")?.querySelectorAll("span") ?? [])].find(
    (s) => s.textContent === "Leady",
  );
  // No colour of its own: it takes its line's.
  expect([...(author?.classList ?? [])].some((c) => c.startsWith("text-"))).toBe(false);
  expect(author?.parentElement?.classList.contains("text-accDim")).toBe(true);
});

it("gives each row its whole title as a tooltip, a gone card's with its marker", async () => {
  topics = [
    ...topics,
    topic(3, { kind: "card", title: undefined, name: "admin-plugin-build", cardPath: undefined }),
  ];
  await show(<TopicsPanel onPicked={() => {}} />);
  await click(button("Archived topics"));
  expect(row("Release plan")?.title).toBe("Release plan");
  expect(row("admin-plugin-build")?.title).toBe("admin-plugin-build (card removed)");
});

it("previews a row's last post as plain words, Foreman's without its From Foreman:", async () => {
  topics = [
    topic(1, {
      title: "Review",
      last: { author: "revy@ledger", text: "**APPROVE** on `x_y`", at: minutesAgo(1) },
    }),
    topic(2, {
      kind: "foreman",
      title: undefined,
      last: { author: "foreman", text: "From Foreman: lead/a/b was merged", at: minutesAgo(2) },
    }),
  ];
  await show(<TopicsPanel onPicked={() => {}} />);
  expect(row("Review")?.textContent).toContain("Revy: APPROVE on x_y");
  expect(row("Foreman")?.textContent).toContain("Foreman: lead/a/b was merged");
  expect(row("Foreman")?.textContent).not.toContain("From Foreman");
});

it("keeps the side panel's hidden labels inside its own scroll, so the page shows no second scrollbar", async () => {
  // An unread row's ", unread", placed absolutely (sr-only): its containing block must be the
  // panel's scroller, not the panel's frame, or a row past the fold makes the page scroll.
  topics = [...topics, ...Array.from({ length: 9 }, (_, i) => topic(30 + i, { unread: true }))];
  await show(<SidePanel section="topics" />);
  expect(document.querySelectorAll(".sr-only").length).toBeGreaterThan(0);
  expect(escapingScrollers(document.body)).toEqual([]);
});

it("keeps every hidden label of a topic page inside the scroll it sits in", async () => {
  // A post that asks (its "to"), its author's status, and a grouped one (its whole header hidden).
  posts[1] = [
    post(10, { tags: [{ instance: "revy@ledger", waits: true, state: "delivered" }] }),
    post(11),
  ];
  await show(
    <>
      <SidePanel section="topics" />
      <Topics />
    </>,
  );
  expect(document.querySelectorAll("article .sr-only").length).toBeGreaterThan(2);
  expect(escapingScrollers(document.body)).toEqual([]);
});

it("keeps its rows links that can't be dragged away, as the rail's", async () => {
  await show(<TopicsPanel onPicked={() => {}} />);
  const rows = [...document.querySelectorAll("[data-topic]")];
  expect(rows.length).toBeGreaterThan(0);
  for (const r of rows) expect(r.getAttribute("draggable")).toBe("false");
});

describe("deleting a topic", () => {
  /** The page and its list, with the toasts. */
  const page = () => (
    <Toasts>
      <TopicsPanel onPicked={() => {}} />
      <Topics />
    </Toasts>
  );
  async function ask() {
    const more = button("Topic actions");
    await act(async () => more.focus());
    await act(async () => {
      more.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    });
    const item = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')];
    expect(item.map((i) => i.textContent)).toEqual(["Delete topic"]);
    // Drawn as every menu item: the confirm's button carries the danger.
    expect(item[0].classList.contains("text-tx2")).toBe(true);
    await click(item[0]);
    return document.querySelector('[role="dialog"]');
  }

  it("asks first, from the ⋯ menu in the topic's header: what goes, and who still owes an answer", async () => {
    search = { topic: 2 };
    await show(page());
    const dialog = await ask();
    expect(dialog?.textContent).toContain("Delete “Auth cleanup”?");
    expect(dialog?.textContent).toContain(
      "Its 3 posts are deleted for everyone, agents too. This can't be undone.",
    );
    expect(dialog?.textContent).toContain("Revy hasn't answered yet: the answer will be lost.");
    expect(dialog?.textContent).not.toContain("The card stays");
    // The safe choice first.
    expect(document.activeElement?.textContent).toBe("Cancel");
    await click(button("Cancel"));
    expect(api.delete).not.toHaveBeenCalled();
    // Back where it was asked from.
    expect(document.activeElement).toBe(button("Topic actions"));
    expect(row("Auth cleanup")).toBeTruthy();
  });

  it("gives the keyboard back to ⋯ on Escape too", async () => {
    search = { topic: 2 };
    await show(page());
    await ask();
    await act(async () => {
      document.activeElement?.dispatchEvent(
        new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
      );
    });
    await act(async () => new Promise<void>((r) => requestAnimationFrame(() => r())));
    expect(document.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(button("Topic actions"));
  });

  it("names an empty topic alone in the toast", async () => {
    topics.push(topic(5, { title: "Empty plan", posts: 0, last: undefined }));
    search = { topic: 5 };
    await show(page());
    const dialog = await ask();
    expect(dialog?.textContent).toContain("It has no posts. This can't be undone.");
    await click(button("Delete topic"));
    expect(text()).toContain("“Empty plan”.");
    expect(text()).not.toContain("its 0 posts");
  });

  it("says a card's card stays", async () => {
    topics.push(topic(4, { kind: "card", cardPath: "backlog/x.md", title: undefined, posts: 1 }));
    search = { topic: 4 };
    await show(page());
    const dialog = await ask();
    expect(dialog?.textContent).toContain("Its 1 post is deleted for everyone");
    expect(dialog?.textContent).toContain("The card stays on the board, with no comments.");
  });

  it("deletes it: gone from the list, none picked, a toast saying what went", async () => {
    search = { topic: 2 };
    const { again } = await show(page());
    await ask();
    await click(button("Delete topic"));
    expect(api.delete).toHaveBeenCalledWith("ledger", 2);
    expect(document.querySelector('[role="dialog"]')).toBeNull();
    expect(row("Auth cleanup")).toBeUndefined();
    expect(search).toEqual({ deployment: undefined });
    expect(text()).toContain("Topic deleted");
    expect(text()).toContain("“Auth cleanup” and its 3 posts.");
    // The keyboard on the list's Tab stop, once the page has drawn with none picked (the router
    // here is a stand-in: it draws again when asked).
    await again();
    expect(document.activeElement?.getAttribute("data-topic")).toBe("1");
  });

  it("stays open with the reason when the delete fails", async () => {
    api.delete = vi.fn(async () => {
      throw new ApiError("No topic 2 in ledger", "NOT_FOUND");
    });
    search = { topic: 2 };
    await show(page());
    await ask();
    await click(button("Delete topic"));
    expect(document.querySelector('[role="dialog"]')).toBeTruthy();
    expect(document.querySelector('[role="alert"]')?.textContent).toBe("No topic 2 in ledger.");
  });

  it("says the 30-day rule first thing in Earlier, once opened", async () => {
    topics.push(topic(8, { title: "Old plan", activeAt: minutesAgo(60 * 24 * 9) }));
    await show(<TopicsPanel onPicked={() => {}} />);
    const rule = "A topic with no posts for 30 days is deleted on its own.";
    expect(text()).not.toContain(rule);
    await click(button("Earlier"));
    expect(text()).toContain(rule);
  });
});

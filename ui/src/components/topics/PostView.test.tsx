// @vitest-environment happy-dom

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterContextProvider } from "@tanstack/react-router";
import { describe, expect, it } from "vitest";
import {
  ClientContext,
  type ForemanClient,
  type Instance,
  type Post,
  type Request,
} from "../../api/client";
import { router } from "../../app/router";
import { render } from "../../test/dom";
import { type PostContext, PostView } from "./PostView";

// A post's in-app links go to their pages as real links, with the app's own routes: a plain
// click opens them in place, a Ctrl/Cmd or middle click in a new tab.

const ctx: PostContext = {
  project: "ledger",
  teams: [],
  team: "core@ledger",
  instances: [],
  maxSessions: 4,
  requests: [
    { id: "q-1", kind: "question" },
    { id: "q-2", kind: "review", reviewId: "rev-7" },
  ] as Request[],
  hue: () => undefined,
  branchRepos: (branch) =>
    branch === "wt/ledger/fronty/two"
      ? [
          { id: "api", name: "API" },
          { id: "web", name: "Web" },
        ]
      : [{ id: "api", name: "API" }],
};

const post = (more: Partial<Post>): Post => ({
  id: 1,
  topicId: 1,
  forCeo: false,
  author: "fronty@ledger",
  authorKind: "agent",
  deploymentId: "core@ledger",
  kind: "post",
  text: "Done.",
  back: 0,
  at: new Date().toISOString(),
  tags: [],
  ...more,
});

async function links(p: Post): Promise<Record<string, string | null>> {
  await render(
    <RouterContextProvider router={router}>
      <PostView post={p} ctx={ctx} />
    </RouterContextProvider>,
  );
  return Object.fromEntries(
    [...document.querySelectorAll("a")].map((a) => [a.textContent, a.getAttribute("href")]),
  );
}

it("links a post's branch, wiki entry and question to their pages", async () => {
  expect(
    await links(
      post({ branch: "wt/ledger/fronty/one", wikiPath: "product/vision.md", requestId: "q-1" }),
    ),
  ).toEqual({
    fronty: "/projects/ledger/session?agent=fronty",
    "Open branch": "/projects/ledger/repos/api?branch=wt%2Fledger%2Ffronty%2Fone",
    "Open in wiki": "/projects/ledger/wiki?entry=product%2Fvision.md",
    "Review it": "/projects/ledger/inbox?request=q-1",
  });
});

it("links a review to its page, and a branch to each repo holding it", async () => {
  expect(await links(post({ branch: "wt/ledger/fronty/two", requestId: "q-2" }))).toMatchObject({
    "Open branch in API": "/projects/ledger/repos/api?branch=wt%2Fledger%2Ffronty%2Ftwo",
    "Open branch in Web": "/projects/ledger/repos/web?branch=wt%2Fledger%2Ffronty%2Ftwo",
    "Review it": "/projects/ledger/inbox/rev-7",
  });
});

it("names a long post's toggle by whose post it is", async () => {
  const long = "x".repeat(1501);
  await links(post({ text: long }));
  await links(post({ text: long, author: "ceo", authorKind: "ceo" }));
  expect(
    [...document.querySelectorAll("button[aria-expanded]")].map((b) =>
      b.getAttribute("aria-label"),
    ),
  ).toEqual(["Show more of fronty's post", "Show more of your post"]);
});

describe("an agent's post", () => {
  /** The status its dot shows beside the author's name, as heard; none without a dot. */
  async function status(p: Post, instances: Instance[] = []) {
    await render(
      <RouterContextProvider router={router}>
        <PostView post={p} ctx={{ ...ctx, instances }} />
      </RouterContextProvider>,
    );
    const dot = document.querySelector("header [title]");
    const heard = document.querySelector("header .sr-only")?.textContent;
    document.body.replaceChildren();
    return dot ? `${dot.getAttribute("title")}|${heard}` : undefined;
  }
  const running = { id: "fronty@ledger", deploymentId: "core@ledger", status: "running" };

  it("shows its agent's status now beside its name, heard by screen readers", async () => {
    expect(await status(post({}), [running as Instance])).toBe("working|, working");
    expect(await status(post({}), [{ ...running, status: "awaiting" } as Instance])).toBe(
      "needs you|, needs you",
    );
  });

  it("makes a working agent's dot breathe, and no other", async () => {
    const breathes = async (i: Instance) => {
      await render(
        <RouterContextProvider router={router}>
          <PostView post={post({})} ctx={{ ...ctx, instances: [i] }} />
        </RouterContextProvider>,
      );
      const on = document.querySelector("header [title]")?.classList.contains("breathe");
      document.body.replaceChildren();
      return on;
    };
    expect(await breathes(running as Instance)).toBe(true);
    expect(await breathes({ ...running, status: "idle" } as Instance)).toBe(false);
  });

  it("shows stopped for an agent with no instance, and for an earlier team's", async () => {
    expect(await status(post({}))).toBe("stopped|, stopped");
    expect(await status(post({ deploymentId: "old@ledger" }), [running as Instance])).toBe(
      "stopped|, stopped",
    );
  });

  it("shows no dot on the CEO's posts or Foreman's", async () => {
    expect(await status(post({ author: "ceo", authorKind: "ceo" }), [running as Instance])).toBe(
      undefined,
    );
    expect(await status(post({ authorKind: "foreman" }), [running as Instance])).toBe(undefined);
  });
});

it("puts the time at the header's right end, still heard after the name", async () => {
  await render(
    <ClientContext.Provider value={{} as ForemanClient}>
      <QueryClientProvider client={new QueryClient()}>
        <RouterContextProvider router={router}>
          <PostView
            post={post({ tags: [{ instance: "revy@ledger", waits: true, state: "delivered" }] })}
            ctx={ctx}
          />
        </RouterContextProvider>
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
  const header = document.querySelector("header");
  const parts = [...(header?.children ?? [])].map((el) => el.tagName);
  // Read in this order: who, when, whom it asks.
  expect(parts).toEqual(["SPAN", "TIME", "SPAN"]);
  // Shown last, pushed to the right end of the row.
  const time = header?.querySelector("time");
  expect(time?.classList.contains("order-last")).toBe(true);
  expect(time?.classList.contains("ml-auto")).toBe(true);
});

describe("every agent name in a post", () => {
  /** The post's links to a Session, as [text, href], each by where it sits. */
  async function sessionLinks(p: Post, continued = false) {
    await render(
      <ClientContext.Provider value={{} as ForemanClient}>
        <QueryClientProvider client={new QueryClient()}>
          <RouterContextProvider router={router}>
            <PostView post={p} ctx={ctx} continued={continued} />
          </RouterContextProvider>
        </QueryClientProvider>
      </ClientContext.Provider>,
    );
    const found = [...document.querySelectorAll("a")]
      .filter((a) => a.getAttribute("href")?.includes("/session"))
      .map((a) => [a.closest("header") ? "header" : "line", a.textContent, a.getAttribute("href")]);
    document.body.replaceChildren();
    return found;
  }
  const asks = post({
    author: "ceo",
    authorKind: "ceo",
    tags: [
      { instance: "revy@ledger", waits: true, state: "delivered" },
      { instance: "audy@ledger", waits: true, state: "failed", reason: "it crashed" },
    ],
  });

  it("names every agent one way: 14px semibold, no @, its status dot after it", async () => {
    const p = post({
      author: "leady@ledger",
      authorKind: "lead",
      tags: [
        { instance: "revy@ledger", waits: true, state: "delivered" },
        { instance: "audy@ledger", waits: true, state: "failed", reason: "it crashed" },
      ],
    });
    await render(
      <ClientContext.Provider value={{} as ForemanClient}>
        <QueryClientProvider client={new QueryClient()}>
          <RouterContextProvider router={router}>
            <PostView
              post={p}
              ctx={{
                ...ctx,
                instances: [
                  { id: "revy@ledger", deploymentId: "core@ledger", status: "running" },
                ] as Instance[],
              }}
            />
          </RouterContextProvider>
        </QueryClientProvider>
      </ClientContext.Provider>,
    );
    const names = [...document.querySelectorAll("a")].filter((a) =>
      a.getAttribute("href")?.includes("/session"),
    );
    // The author, the two it asks, and the two in their lines.
    expect(names.map((a) => a.textContent)).toEqual(["leady", "revy", "audy", "revy", "audy"]);
    expect(document.querySelector("header")?.textContent).not.toContain("@");
    for (const a of names) {
      expect(a.classList.contains("text-[14px]"), a.textContent ?? "").toBe(true);
      expect(a.classList.contains("font-semibold"), a.textContent ?? "").toBe(true);
      const dot = a.nextElementSibling?.querySelector("[title]");
      expect(dot?.getAttribute("title"), a.textContent ?? "").toBe(
        a.textContent === "revy" ? "working" : "stopped",
      );
    }
    document.body.replaceChildren();
  });

  it("opens the agent: whom a post asks, and whom it waits on or couldn't reach", async () => {
    expect(await sessionLinks(asks)).toEqual([
      ["header", "revy", "/projects/ledger/session?agent=revy"],
      ["header", "audy", "/projects/ledger/session?agent=audy"],
      ["line", "revy", "/projects/ledger/session?agent=revy"],
      ["line", "audy", "/projects/ledger/session?agent=audy"],
    ]);
  });

  it('shows whom a post asks after an arrow, heard as "to"', async () => {
    await render(
      <ClientContext.Provider value={{} as ForemanClient}>
        <QueryClientProvider client={new QueryClient()}>
          <RouterContextProvider router={router}>
            <PostView post={asks} ctx={ctx} />
          </RouterContextProvider>
        </QueryClientProvider>
      </ClientContext.Provider>,
    );
    const header = document.querySelector("header");
    expect(header?.querySelector("svg path")?.getAttribute("d")).toBe("M3 8h10M9 4l4 4-4 4");
    expect([...(header?.querySelectorAll(".sr-only") ?? [])].map((e) => e.textContent)).toContain(
      "to",
    );
    document.body.replaceChildren();
  });

  it("says a failed delivery in one sentence around the name", async () => {
    await render(
      <ClientContext.Provider value={{} as ForemanClient}>
        <QueryClientProvider client={new QueryClient()}>
          <RouterContextProvider router={router}>
            <PostView post={asks} ctx={ctx} />
          </RouterContextProvider>
        </QueryClientProvider>
      </ClientContext.Provider>,
    );
    expect(document.body.textContent).toContain("Couldn't deliver to audy: it crashed.");
    expect(document.body.textContent).toContain("Waiting on revy");
  });

  it("leaves an earlier team's agents as labels", async () => {
    const old = { ...asks, deploymentId: "old@ledger" };
    expect(await sessionLinks(old)).toEqual([]);
  });

  it("links no name in a grouped post's header, out of sight", async () => {
    expect((await sessionLinks(asks, true)).filter(([where]) => where === "header")).toEqual([]);
  });
});

it("keeps a tag line's colour on the agent's name, always underlined", async () => {
  await render(
    <ClientContext.Provider value={{} as ForemanClient}>
      <QueryClientProvider client={new QueryClient()}>
        <RouterContextProvider router={router}>
          <PostView
            post={post({ tags: [{ instance: "revy@ledger", waits: true, state: "delivered" }] })}
            ctx={{ ...ctx, hue: () => "teal" }}
          />
        </RouterContextProvider>
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
  const [inHeader, inLine] = [...document.querySelectorAll("a")].filter((a) =>
    a.textContent?.includes("revy"),
  );
  expect(inHeader.getAttribute("data-accent")).toBe("teal");
  expect(inLine.getAttribute("data-accent")).toBeNull();
  expect(inLine.classList.contains("!text-current")).toBe(true);
  expect(inLine.classList.contains("underline")).toBe(true);
});

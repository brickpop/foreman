// @vitest-environment happy-dom
import { RouterContextProvider } from "@tanstack/react-router";
import { expect, it } from "vitest";
import type { Post, Request } from "../../api/client";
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

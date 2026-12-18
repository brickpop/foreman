// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { expect, it, vi } from "vitest";
import {
  ApiError,
  ClientContext,
  type ForemanClient,
  type Project,
  type Repo,
} from "../api/client";
import { button, buttons, click, render } from "../test/dom";
import { FetchAll, PushTargets, SyncBar, upstreamWords } from "./RepoSync";
import { Toasts } from "./Toasts";

const project = { id: "ledger", name: "Ledger", repos: [] } as unknown as Project;

const repo = (id: string, origin: boolean, branches: Repo["branches"] = []): Repo => ({
  id,
  hq: id === "hq",
  defaultBranch: "main",
  origin: origin ? `git@example.com:ledger/${id}.git` : "",
  branches,
  idle: [],
});

const api = repo("api", true, [
  { name: "main", ahead: 0, uncommitted: false, agent: "", upstream: { ahead: 1, behind: 3 } },
  { name: "wt/ledger/tove/x", ahead: 2, uncommitted: false, agent: "tove" },
]);

async function show(client: Partial<ForemanClient["repos"]>, ui: ReactNode) {
  await render(
    <ClientContext.Provider value={{ repos: client } as unknown as ForemanClient}>
      <QueryClientProvider client={new QueryClient()}>
        <Toasts>{ui}</Toasts>
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
}

const text = () => document.body.textContent ?? "";

it("words how a branch stands with origin's", () => {
  expect(upstreamWords({ ahead: 1, behind: 3 })).toBe("3 to pull · 1 to push");
  expect(upstreamWords({ ahead: 0, behind: 2 })).toBe("2 to pull");
  expect(upstreamWords({ ahead: 0, behind: 0 })).toBe("");
  expect(upstreamWords(undefined)).toBe("");
});

it("offers Pull and Push, with their counts, only on the CEO's own branch", async () => {
  await show({}, <SyncBar project={project} repo={api} branch="main" />);
  expect(buttons("Fetch")).toHaveLength(1);
  expect(button("Pull: 3 commits").textContent).toBe("Pull↓3");
  expect(button("Push: 1 commit").textContent).toBe("Push↑1");
});

it("shows Push's ↑ alone on a branch origin hasn't yet, as a review's Push does", async () => {
  const fresh = repo("api", true, [{ name: "f/export", ahead: 0, uncommitted: false, agent: "" }]);
  await show({}, <SyncBar project={project} repo={fresh} branch="f/export" />);
  expect(button("Push: new branch").textContent).toBe("Push↑");
  // Nothing to pull from a branch origin hasn't.
  expect(buttons("Pull")).toHaveLength(1);
});

it("offers only Fetch on an agent's branch", async () => {
  await show({}, <SyncBar project={project} repo={api} branch="wt/ledger/tove/x" />);
  expect(buttons("Fetch")).toHaveLength(1);
  expect(buttons("Pull")).toHaveLength(0);
  expect(buttons("Push")).toHaveLength(0);
});

it("offers nothing for a repo without an origin", async () => {
  await show({}, <SyncBar project={project} repo={repo("api", false)} branch="main" />);
  expect(document.querySelectorAll("button")).toHaveLength(0);
});

it("pulls the branch shown and says what came in; the team at work says why it waits", async () => {
  const pull = vi
    .fn()
    .mockResolvedValueOnce({ pulled: 3 })
    .mockRejectedValueOnce(new ApiError("tove is running. Pull once the team is idle", "BUSY"));
  await show({ pull }, <SyncBar project={project} repo={api} branch="main" />);
  await click(button("Pull: 3 commits"));
  expect(pull).toHaveBeenLastCalledWith("ledger", "api", "main");
  expect(text()).toContain("3 commits pulled into main");
  await click(button("Pull: 3 commits"));
  expect(text()).toContain("Not pulled");
  expect(text()).toContain("tove is running. Pull once the team is idle");
});

it("fetches every repo with an origin; one that fails is named, the others fetched", async () => {
  const fetch = vi.fn(async (_: string, id: string) => {
    if (id === "web") throw new Error("could not read from remote repository");
    return { pulled: 0 };
  });
  const repos = [api, repo("docs", false), repo("web", true), repo("hq", true)];
  await show({ fetch }, <FetchAll project={project} repos={repos} />);
  await click(button("Fetch all"));
  expect(fetch.mock.calls.map((c) => c[1])).toEqual(["api", "web", "hq"]);
  expect(text()).toContain("2 of 3 repos fetched");
  expect(text()).toContain("Not fetched: Web: could not read from remote repository");
});

it("isn't there when no repo has an origin", async () => {
  await show({}, <FetchAll project={project} repos={[repo("api", false)]} />);
  expect(buttons("Fetch all")).toHaveLength(0);
});

it("pushes each branch a review lands on, one after the other, each with Push's toast", async () => {
  const push = vi
    .fn()
    .mockRejectedValueOnce(new ApiError("origin refused: not a fast-forward", "CONFLICT"))
    .mockResolvedValueOnce({});
  const targets = [
    { repo: "api", branch: "main", ahead: 2, fresh: false },
    { repo: "web", branch: "f/export", ahead: 1, fresh: false },
  ];
  await show({ push }, <PushTargets project={project} targets={targets} />);
  await click(button("Push branches: 3 commits"));
  expect(push.mock.calls).toEqual([
    ["ledger", "api", "main"],
    ["ledger", "web", "f/export"],
  ]);
  expect(text()).toContain("Not pushed");
  expect(text()).toContain("Api: origin refused: not a fast-forward");
  expect(text()).toContain("f/export pushed");
});

it("shows the commits to push over its branches as the repo page's Push does, ↑ alone for a new branch", async () => {
  const chip = async (
    targets: { repo: string; branch: string; ahead: number; fresh: boolean }[],
  ) => {
    await show({}, <PushTargets project={project} targets={targets} />);
    const b = document.querySelector("button");
    const found = [b?.getAttribute("aria-label"), b?.textContent];
    document.body.replaceChildren();
    return found;
  };
  expect(
    await chip([
      { repo: "api", branch: "main", ahead: 2, fresh: false },
      { repo: "web", branch: "main", ahead: 3, fresh: false },
    ]),
  ).toEqual(["Push branches: 5 commits", "Push branches↑5"]);
  expect(await chip([{ repo: "web", branch: "f/export", ahead: 0, fresh: true }])).toEqual([
    "Push branch: 1 new branch",
    "Push branch↑",
  ]);
  expect(
    await chip([
      { repo: "api", branch: "main", ahead: 1, fresh: false },
      { repo: "web", branch: "f/export", ahead: 0, fresh: true },
    ]),
  ).toEqual(["Push branches: 1 commit, 1 new branch", "Push branches↑1"]);
});

it("names what it pushes in a tooltip, on keyboard focus too", async () => {
  const targets = [
    { repo: "api", branch: "main", ahead: 1, fresh: false },
    { repo: "web", branch: "f/export", ahead: 0, fresh: true },
  ];
  await show({}, <PushTargets project={project} targets={targets} />);
  expect(text()).not.toContain("Push to origin");
  await act(async () => button("Push branches: 1 commit, 1 new branch").focus());
  expect(text()).toContain("Push to origin: main in Api, f/export in Web (new on origin)");
});

it("says Push branch for one, and shows nothing once all are in step", async () => {
  await show(
    {},
    <PushTargets
      project={project}
      targets={[{ repo: "api", branch: "main", ahead: 1, fresh: false }]}
    />,
  );
  expect(button("Push branch: 1 commit")).toBeTruthy();
  document.body.replaceChildren();
  await show({}, <PushTargets project={project} targets={[]} />);
  expect(document.querySelectorAll("button")).toHaveLength(0);
});

// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { expect, it, vi } from "vitest";
import { ApiError, ClientContext, type ForemanClient, type Project } from "../../api/client";
import { Toasts } from "../../components/Toasts";
import { button, buttons, click, field, render, type } from "../../test/dom";
import { Repos } from "./Repos";

// Repos brought from another machine's record (Bring here) aren't on this
// machine yet: each card offers Clone it (when it has a remote) and Locate it,
// and with two or more to clone, Clone all.

const repo = (id: string, remote: string) => ({
  id,
  name: "",
  path: "",
  defaultBranch: "main",
  remote,
  problem: "not on this machine yet",
});

let project: Project;
vi.mock("./useProject", () => ({ useProject: () => project }));
vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: ReactNode }) => <a href="/">{children}</a>,
}));

const withRepos = (repos: Project["repos"]) =>
  ({ id: "ledger", name: "Ledger", repos, config: {} }) as unknown as Project;

async function show(cloneMissingRepo: (project: string, repo: string) => Promise<Project>) {
  const client = {
    home: { cloneMissingRepo },
    repos: { list: async () => [] },
    deployments: { list: async () => [] },
  } as unknown as ForemanClient;
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={new QueryClient()}>
        <Toasts>
          <Repos />
        </Toasts>
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
}

it("offers Clone it only to a repo with a remote, Locate it to every one", async () => {
  project = withRepos([repo("api", "git@github.com:me/api.git"), repo("web", "")]);
  await show(vi.fn());

  expect(buttons("Clone it")).toHaveLength(1);
  expect(buttons("Locate it")).toHaveLength(2);
  // Where it clones from shows in place of a path it hasn't here.
  expect(document.body.textContent).toContain("git@github.com:me/api.git");
  // Adding is the grid's last card.
  expect(buttons("+ Add a repoClone one, or pick a folder.")).toHaveLength(1);
  // Both unavailable, one to clone: no Clone all.
  expect(document.body.textContent).toContain("2 repos aren't available here");
  expect(buttons("Clone all 1")).toHaveLength(0);
});

it("clones them all, one after the other; a failure stays on its card and the rest go on", async () => {
  project = withRepos([
    repo("api", "git@github.com:me/api.git"),
    repo("docs", ""),
    repo("web", "git@github.com:me/web.git"),
    repo("worker", "git@github.com:me/worker.git"),
  ]);
  let running = 0;
  const cloneMissingRepo = vi.fn(async (_: string, id: string) => {
    expect(++running).toBe(1); // never two at once
    await new Promise((r) => setTimeout(r, 0));
    running--;
    if (id === "web") throw new Error("git clone: repository not found");
    return project;
  });
  await show(cloneMissingRepo);

  // docs has no remote: unavailable, but not one to clone.
  expect(document.body.textContent).toContain(
    "4 repos aren't available here: clone or locate each for agents to use it.",
  );
  await click(button("Clone all 3"));

  expect(cloneMissingRepo.mock.calls).toEqual([
    ["ledger", "api"],
    ["ledger", "web"],
    ["ledger", "worker"],
  ]);
  const alerts = [...document.querySelectorAll("[role=alert]")].map((a) => a.textContent);
  expect(alerts).toEqual(["git clone: repository not found"]);
  expect(document.body.textContent).toContain("2 repos cloned");
  expect(document.body.textContent).toContain("Api, Worker");

  // Trying the failed one again clears its failure.
  cloneMissingRepo.mockClear();
  await click(buttons("Clone it")[1]);
  expect(cloneMissingRepo.mock.calls).toEqual([["ledger", "web"]]);
});

it("names a single clone in its toast", async () => {
  project = withRepos([repo("api", "git@github.com:me/api.git")]);
  await show(vi.fn(async () => project));
  expect(document.body.textContent).toContain("1 repo isn't available here: clone or locate it");
  await click(button("Clone it"));
  expect(document.body.textContent).toContain("1 repo cloned");
});

it("shows each card's path, then its origin's URL under it; a repo without an origin, its path only", async () => {
  project = {
    ...withRepos([
      { ...repo("api", ""), path: "/r/api", problem: "" },
      { ...repo("docs", ""), path: "/r/docs", problem: "" },
    ]),
    path: "/f/projects/ledger/hq",
  };
  const read = (id: string, origin: string, hq = false) => ({
    id,
    hq,
    defaultBranch: "main",
    origin,
    branches: [{ name: "main", ahead: 0, uncommitted: false, agent: "" }],
    idle: [],
  });
  const client = {
    repos: {
      list: async () => [
        read("api", "https://github.com/me/api.git"),
        read("docs", ""),
        read("hq", "git@github.com:me/ledger-hq.git", true),
      ],
    },
    deployments: { list: async () => [] },
  } as unknown as ForemanClient;
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={new QueryClient()}>
        <Repos />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
  const text = document.body.textContent;
  expect(text).toContain("/r/apihttps://github.com/me/api.gitmain (default)");
  expect(text).toContain("/r/docsmain (default)");
  expect(text).toContain(
    "/f/projects/ledger/hqgit@github.com:me/ledger-hq.gitproject.toml and the wiki",
  );
});

/** Opens Rename on the Docs card of a project with Store and Docs, the server's rename given. */
async function openRename(renameRepo: () => Promise<Project>) {
  project = withRepos([
    { ...repo("store", ""), name: "Store", path: "/r/store", problem: "" },
    { ...repo("docs", ""), path: "/r/docs", problem: "" },
  ]);
  const client = {
    home: { renameRepo },
    repos: { list: async () => [] },
    deployments: { list: async () => [] },
  } as unknown as ForemanClient;
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={new QueryClient()}>
        <Toasts>
          <Repos />
        </Toasts>
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
  await act(async () =>
    button("Change Docs").dispatchEvent(
      new KeyboardEvent("keydown", { key: "Enter", bubbles: true }),
    ),
  );
  const rename = [...document.querySelectorAll<HTMLElement>("[role=menuitem]")].find(
    (i) => i.textContent === "Rename…",
  );
  await click(rename as HTMLElement);
}

/** The text describing a field, read out as it changes: its refusal. */
const refusalOf = (input: HTMLElement) => {
  const ids = input.getAttribute("aria-describedby")?.split(" ") ?? [];
  const refusal = ids
    .map((id) => document.getElementById(id))
    .find((el) => el?.id.endsWith("-refusal"));
  return { text: refusal?.textContent, live: refusal?.getAttribute("aria-live") };
};

// The server decides whether another repo already shows as the new name: its Unicode case
// folding takes "ſtore" (long s) for "Store", where JavaScript's lowercase doesn't.
it("shows the server's refusal of the name under it, read out, the focus kept there", async () => {
  const shownAs = "Another repo shows as “Store” already: pick another name.";
  const renameRepo = vi.fn(async () => {
    throw new ApiError(shownAs, "EXISTS", "name");
  });
  await openRename(renameRepo);

  // Nothing to refuse while typing: the words make the id tore, which no repo has.
  await type(field("Name"), "ſtore");
  expect(field("Name").getAttribute("aria-invalid")).toBeNull();
  await click(button("Rename"));
  expect(renameRepo).toHaveBeenCalledWith("ledger", "docs", "ſtore");
  expect(refusalOf(field("Name"))).toEqual({ text: shownAs, live: "polite" });
  expect(field("Name").getAttribute("aria-invalid")).toBe("true");
  expect(document.activeElement).toBe(field("Name"));
  expect(document.querySelector("[role=alert]")).toBeNull();
  expect(button("Rename").disabled).toBe(true);

  // Other words clear it, and can be sent.
  await type(field("Name"), "Storage");
  expect(document.body.textContent).not.toContain(shownAs);
  expect(button("Rename").disabled).toBe(false);
});

it("shows any other refusal over the buttons, and Rename tries again as it is", async () => {
  const deployed = "Stop the team on this project first to rename a repo.";
  const renameRepo = vi.fn(async () => {
    throw new ApiError(deployed, "DEPLOYED");
  });
  await openRename(renameRepo);

  await type(field("Name"), "Handbook");
  await click(button("Rename"));
  expect(document.querySelector("[role=alert]")?.textContent).toBe(deployed);
  expect(field("Name").getAttribute("aria-invalid")).toBeNull();
  expect(button("Rename").disabled).toBe(false);
  await click(button("Rename"));
  expect(renameRepo).toHaveBeenCalledTimes(2);
});

// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { expect, it, vi } from "vitest";
import { ClientContext, type ForemanClient, type Project } from "../../api/client";
import { Toasts } from "../../components/Toasts";
import { button, buttons, click, render } from "../../test/dom";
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

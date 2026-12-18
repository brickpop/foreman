// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { act } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ClientContext, type ForemanClient, type Instance, type Project } from "../../api/client";
import { buttons, render } from "../../test/dom";
import { HeaderActions } from "./SessionHeader";

let here = true;
afterEach(() => {
  here = true;
});
vi.mock("./useProject", () => ({
  useProject: () => ({ id: "ledger", files: "/f", here, repos: [] }) as unknown as Project,
}));
// Show git branch is a router link: an anchor taking the menu item's props is enough here.
vi.mock("@tanstack/react-router", async () => {
  const { forwardRef } = await import("react");
  return {
    Link: forwardRef<HTMLAnchorElement, Record<string, unknown>>(
      ({ to, params, search, ...props }, ref) => <a ref={ref} href="#branch" {...props} />,
    ),
  };
});

const agent = (id: string, status: string) =>
  ({ id: `${id}@ledger`, agentId: id, deploymentId: "atlas@ledger", status }) as Instance;

it("shows one Agent shell however often the shown agent changes; none while its container is down", async () => {
  const client = {
    home: { settings: async () => ({ settings: { engine: "podman" }, version: "" }) },
    agents: { shell: async (id: string) => `podman exec -it ${id} sh` },
    desktop: { can: async () => ({ canOpen: false, canTerminal: false }) },
    repos: { list: async () => [] },
  } as unknown as ForemanClient;
  const queries = new QueryClient();
  const header = (shown: Instance) =>
    (
      <ClientContext.Provider value={client}>
        <QueryClientProvider client={queries}>
          <HeaderActions shown={shown} name={shown.agentId} />
        </QueryClientProvider>
      </ClientContext.Provider>
    ) as ReactNode;

  const { rerender } = await render(header(agent("tic", "running")));
  expect(buttons("Agent shell")).toHaveLength(1);
  for (const id of ["tac", "tic", "tac"]) {
    await rerender(header(agent(id, "running")));
    expect(buttons("Agent shell")).toHaveLength(1);
    expect(buttons("Worktrees")).toHaveLength(1);
  }
  await rerender(header(agent("toe", "asleep")));
  expect(buttons("Agent shell")).toHaveLength(0);
});

/** Presses a key on an element, as the keyboard does. */
async function press(el: Element, key: string) {
  await act(async () => {
    el.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
  });
}

const items = () => [...document.querySelectorAll('[role="menuitem"]')].map((e) => e.textContent);
/** Whether every item shows an icon before its name, hidden from screen readers. */
const iconsFirst = () =>
  [...document.querySelectorAll('[role="menuitem"]')].every(
    (e) => e.firstElementChild?.matches('svg[aria-hidden="true"]') ?? false,
  );

it("lists each worktree's actions under its repo's name, in one flat menu", async () => {
  const repo = (id: string) => ({
    id,
    hq: false,
    defaultBranch: "main",
    idle: [],
    branches: [{ name: "wt/x", agent: "tic", ahead: 1, uncommitted: false }],
  });
  const client = {
    home: { settings: async () => ({ settings: { engine: "direct" }, version: "" }) },
    desktop: { can: async () => ({ canOpen: true, canTerminal: true }) },
    repos: { list: async () => [repo("api"), repo("web")] },
  } as unknown as ForemanClient;
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={new QueryClient()}>
        <HeaderActions shown={agent("tic", "running")} name="tic" />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
  await press(buttons("Worktrees")[0], "Enter");
  // No submenus: each repo a group, named by its label, its actions in it.
  const groups = [...document.querySelectorAll('[role="group"]')];
  expect(groups.map((g) => g.getAttribute("aria-label"))).toEqual(["Api", "Web", "HQ"]);
  expect(
    groups.map((g) => [...g.querySelectorAll('[role="menuitem"]')].map((e) => e.textContent)),
  ).toEqual([
    ["Open in terminal", "Open folder", "Show git branch"],
    ["Open in terminal", "Open folder", "Show git branch"],
    ["Open folder"],
  ]);
  expect(iconsFirst()).toBe(true);
  expect(document.querySelectorAll('[role="separator"]')).toHaveLength(2);
  expect(document.querySelector('[role="menu"] [title]')).toBeNull();
});

it("ends with the HQ's folder, even with no branch checked out yet; none where folders can't open", async () => {
  const open = vi.fn(async () => {});
  const header = async (canOpen: boolean) => {
    const client = {
      home: { settings: async () => ({ settings: { engine: "direct" }, version: "" }) },
      desktop: { can: async () => ({ canOpen, canTerminal: false }), open },
      repos: { list: async () => [] },
    } as unknown as ForemanClient;
    await render(
      <ClientContext.Provider value={client}>
        <QueryClientProvider client={new QueryClient()}>
          <HeaderActions shown={agent("tic", "idle")} name="tic" />
        </QueryClientProvider>
      </ClientContext.Provider>,
    );
    await press(buttons("Worktrees")[0], "Enter");
  };

  await header(true);
  expect(document.querySelector('[role="menu"]')?.textContent).toContain(
    "No branch checked out yet",
  );
  const hq = document.querySelector('[role="group"][aria-label="HQ"]');
  expect(hq?.querySelector('[role="separator"]')).not.toBeNull();
  const item = hq?.querySelector('[role="menuitem"]') as HTMLElement;
  expect(item.textContent).toBe("Open folder");
  await act(async () => item.click());
  expect(open).toHaveBeenCalledWith({ project: "ledger", folder: "hq" });

  document.body.innerHTML = "";
  await header(false);
  expect(document.querySelector('[role="group"][aria-label="HQ"]')).toBeNull();
  expect(items()).toEqual([]);
});

it("has no HQ group while the project's HQ isn't on this machine", async () => {
  here = false;
  const client = {
    home: { settings: async () => ({ settings: { engine: "direct" }, version: "" }) },
    desktop: { can: async () => ({ canOpen: true, canTerminal: false }) },
    repos: { list: async () => [] },
  } as unknown as ForemanClient;
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={new QueryClient()}>
        <HeaderActions shown={agent("tic", "idle")} name="tic" />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
  await press(buttons("Worktrees")[0], "Enter");
  // Folders open here (Project folders shows), the HQ alone is missing.
  expect(buttons("Project folders")).toHaveLength(1);
  expect(document.querySelector('[role="menu"]')?.textContent).toBe("No branch checked out yet");
});

it("lists the project's folders, File inbox first", async () => {
  const client = {
    home: { settings: async () => ({ settings: { engine: "direct" }, version: "" }) },
    desktop: { can: async () => ({ canOpen: true, canTerminal: false }) },
    repos: { list: async () => [] },
  } as unknown as ForemanClient;
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={new QueryClient()}>
        <HeaderActions name="tic" />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
  await press(buttons("Project folders")[0], "Enter");
  expect(items()).toEqual(["File inbox", "Shared files"]);
  expect(iconsFirst()).toBe(true);
});

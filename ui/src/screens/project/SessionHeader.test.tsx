// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { act } from "react";
import { expect, it, vi } from "vitest";
import { ClientContext, type ForemanClient, type Instance, type Project } from "../../api/client";
import { buttons, render } from "../../test/dom";
import { HeaderActions } from "./SessionHeader";

vi.mock("./useProject", () => ({
  useProject: () => ({ id: "ledger", files: "/f", repos: [] }) as unknown as Project,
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

it("opens a worktree's actions in a submenu, by the keyboard", async () => {
  const client = {
    home: { settings: async () => ({ settings: { engine: "direct" }, version: "" }) },
    desktop: { can: async () => ({ canOpen: true, canTerminal: true }) },
    repos: {
      list: async () => [
        {
          id: "api",
          hq: false,
          defaultBranch: "main",
          idle: [],
          branches: [{ name: "wt/x", agent: "tic", ahead: 1, uncommitted: false }],
        },
      ],
    },
  } as unknown as ForemanClient;
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={new QueryClient()}>
        <HeaderActions shown={agent("tic", "running")} name="tic" />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
  await press(buttons("Worktrees")[0], "Enter");
  expect(items()).toEqual(["Api"]);
  await press(document.querySelector('[role="menuitem"]') as Element, "ArrowRight");
  expect(items()).toEqual(["Api", "Open in terminal", "Open folder", "Show git branch"]);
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
});

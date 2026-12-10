// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { type ReactNode, type Ref, useImperativeHandle } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ClientContext, type ForemanClient } from "../../api/client";
import { setUnsentLine } from "../../app/unsentLines";
import type { TerminalHandle } from "../../components/Terminal";
import { field, render } from "../../test/dom";

// Session reached by the section or project keys (Alt+↑/↓): the shown agent's terminal takes
// the keyboard, ready to type (wiki/product/features/sessions.md).

const terminal = { paste: vi.fn(), focus: vi.fn(), send: vi.fn(), text: () => "" };
vi.mock("../../components/Terminal", () => ({
  Terminal: ({ ref }: { ref?: Ref<TerminalHandle> }) => {
    useImperativeHandle(ref, () => terminal);
    return <div data-terminal="" />;
  },
}));
vi.mock("./useProject", () => ({ useProject: () => ({ id: "ledger", repos: [] }) }));
/** How the router says the page came: by the keys, or not, and the history entry's href. */
let byKey: boolean;
let href: string;
vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: ReactNode }) => <a href="/">{children}</a>,
  useParams: () => ({ project: "ledger" }),
  useSearch: () => ({ agent: "mara" }),
  useNavigate: () => vi.fn(),
  useRouterState: ({ select }: { select: (s: unknown) => unknown }) =>
    select({ location: { href, state: { byKey } } }),
}));

const { Session } = await import("./Session");

beforeEach(() => {
  vi.clearAllMocks();
  href = "/projects/ledger/session?agent=mara";
  status = "running";
  team = true;
});
afterEach(() => setUnsentLine("mara@core@ledger", ""));

/** The last show's cache, to read the server again. */
let queries: QueryClient;
/** The agent's status, and whether a team is on the project at all. */
let status: string;
let team: boolean;

async function show(): Promise<() => Promise<void>> {
  const client = {
    home: {
      projects: async () => [{ id: "ledger", name: "Ledger" }],
      teams: async () => [
        { id: "core", config: { name: "Core", agents: { mara: { name: "Mara" } } } },
      ],
      settings: async () => ({ settings: { engine: "direct" }, version: "" }),
    },
    agents: {
      instances: async () =>
        team
          ? [
              {
                id: "mara@core@ledger",
                agentId: "mara",
                deploymentId: "core@ledger",
                status,
                harness: "claude",
              },
            ]
          : [],
      stoppedDeployments: async () => [],
    },
    requests: { list: async () => [] },
    harnesses: { list: async () => [] },
    repos: { list: async () => [] },
    desktop: { can: async () => ({ canOpen: false, canTerminal: false }) },
  } as unknown as ForemanClient;
  queries = new QueryClient();
  // A new element each time, so a render again reads the router afresh.
  // Inside the section's area, as Project draws it.
  const ui = () => (
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={queries}>
        <section tabIndex={-1} aria-label="Session">
          <Session />
        </section>
      </QueryClientProvider>
    </ClientContext.Provider>
  );
  const shown = await render(ui());
  return () => shown.rerender(ui());
}

it("puts the keyboard in the terminal when the section keys land on Session", async () => {
  byKey = true;
  await show();
  expect(document.querySelector("[data-terminal]")).toBeTruthy();
  expect(terminal.focus).toHaveBeenCalledTimes(1);
});

it("leaves the keyboard alone when Session opens another way", async () => {
  byKey = false;
  await show();
  expect(document.querySelector("[data-terminal]")).toBeTruthy();
  expect(terminal.focus).not.toHaveBeenCalled();
});

it("takes the keyboard again on each new arrival by the keys, not on a render of the same one", async () => {
  byKey = true;
  const again = await show();
  expect(terminal.focus).toHaveBeenCalledTimes(1);
  await again();
  expect(terminal.focus).toHaveBeenCalledTimes(1);
  // Already on screen, reached again by the keys (a new history entry).
  href = "/projects/ledger/session?agent=mara&n=2";
  await again();
  expect(terminal.focus).toHaveBeenCalledTimes(2);
});

it("puts the keyboard in Line instead while it's open", async () => {
  setUnsentLine("mara@core@ledger", "draft");
  byKey = true;
  await show();
  expect(document.activeElement).toBe(field("Line input to Mara"));
  expect(terminal.focus).not.toHaveBeenCalled();
});

it("gives the keyboard to the section's area when there is nothing to type into", async () => {
  const area = () => document.querySelector('section[aria-label="Session"]');
  // No team on the project.
  team = false;
  byKey = true;
  await show();
  expect(document.activeElement).toBe(area());
  document.body.replaceChildren();
  // An agent asleep: no terminal, no Line.
  team = true;
  status = "asleep";
  await show();
  expect(document.querySelector("[data-terminal]")).toBeNull();
  expect(document.activeElement).toBe(area());
  expect(terminal.focus).not.toHaveBeenCalled();
});

it("decides once per arrival: an agent waking later doesn't take the keyboard", async () => {
  status = "asleep";
  byKey = true;
  const again = await show();
  const area = document.querySelector('section[aria-label="Session"]');
  expect(document.activeElement).toBe(area);
  // Mara wakes (a tag), the history entry the same.
  status = "running";
  await queries.invalidateQueries();
  await again();
  expect(document.querySelector("[data-terminal]")).toBeTruthy();
  expect(terminal.focus).not.toHaveBeenCalled();
  expect(document.activeElement).toBe(area);
});

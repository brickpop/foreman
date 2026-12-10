// @vitest-environment happy-dom
import type { ReactNode } from "react";
import { expect, it, vi } from "vitest";
import { render } from "../test/dom";

// The project's bar shows the section's actions (BarActions) at its right end, from the
// first render on and after moving between sections, without a reload.

let outlet: ReactNode = null;
let pathname = "/projects/ledger/repos";
let requests: unknown[] = [];
let topics: unknown[] = [];
// The location's history state: set when the section or project keys moved here.
let byKey = false;
vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: ReactNode }) => <a href="/">{children}</a>,
  Navigate: () => null,
  Outlet: () => outlet,
  useLocation: ({ select }: { select: (l: { pathname: string }) => string }) =>
    select({ pathname }),
  useParams: () => ({ project: "ledger" }),
  useRouterState: ({ select }: { select: (s: unknown) => unknown }) =>
    select({ location: { href: pathname, state: { byKey } } }),
}));
vi.mock("../app/queries", () => ({
  useProjects: () => ({ isPending: false, data: [{ id: "ledger", name: "Ledger", repos: [] }] }),
  useInstances: () => ({ data: [] }),
  useReview: () => ({ data: undefined }),
  useRequests: () => ({ data: requests }),
  useTopics: () => ({ data: topics }),
}));
vi.mock("./project/SidePanel", () => ({ SidePanel: () => null, PanelToggle: () => null }));
vi.mock("./project/ReviewTree", () => ({
  ReviewTreeProvider: ({ children }: { children: ReactNode }) => children,
}));

const { BarActions, Project } = await import("./Project");

const inBar = (name: string) =>
  [...document.querySelectorAll("header button")].some((b) => b.textContent === name);

it("shows a section's actions in the bar, also after moving to another section", async () => {
  outlet = (
    <BarActions>
      <button type="button">Fetch all</button>
    </BarActions>
  );
  const { rerender } = await render(<Project />);
  expect(inBar("Fetch all")).toBe(true);

  // To the Wiki (no actions), then a repo's page.
  pathname = "/projects/ledger/wiki";
  outlet = <p>wiki</p>;
  await rerender(<Project />);
  expect(document.querySelectorAll("header button")).toHaveLength(0);
  pathname = "/projects/ledger/repos/api";
  outlet = (
    <BarActions>
      <button type="button">Fetch</button>
    </BarActions>
  );
  await rerender(<Project />);
  expect(inBar("Fetch")).toBe(true);
});

it("survives StrictMode's double mount, and a bar Session drew itself before", async () => {
  const { StrictMode } = await import("react");
  const { ProjectBar } = await import("./Project");
  // Session without a team draws the bar inside the section.
  pathname = "/projects/ledger/session";
  outlet = <ProjectBar section="session" />;
  const { rerender } = await render(
    <StrictMode>
      <Project />
    </StrictMode>,
  );
  pathname = "/projects/ledger/repos";
  outlet = (
    <BarActions>
      <button type="button">Fetch all</button>
    </BarActions>
  );
  await rerender(
    <StrictMode>
      <Project />
    </StrictMode>,
  );
  expect(inBar("Fetch all")).toBe(true);
});

// The router may show the new section's bar a render before the old section goes: Session
// without a team draws its own bar, which then leaves last. Its leaving mustn't take the
// slot from the bar that stays.
it("keeps the slot when the bar that leaves goes after the one that stays", async () => {
  const { ProjectBar } = await import("./Project");
  pathname = "/projects/ledger/session";
  outlet = <ProjectBar section="session" />;
  const { rerender } = await render(<Project />);
  // The location moved first: the project's own bar shows, Session's still there.
  pathname = "/projects/ledger/repos";
  await rerender(<Project />);
  // Then Session goes and Repos comes.
  outlet = (
    <BarActions>
      <button type="button">Fetch all</button>
    </BarActions>
  );
  await rerender(<Project />);
  expect(inBar("Fetch all")).toBe(true);
});

it("says in the tab how many things wait on the CEO in the project, as they come and go", async () => {
  const open = (id: string) => ({
    id,
    kind: "question",
    projectId: "ledger",
    status: "open",
    createdAt: "2026-11-30T10:00:00Z",
  });
  pathname = "/projects/ledger/wiki";
  outlet = null;
  requests = [open("q1"), open("q2")];
  const { rerender } = await render(<Project />);
  expect(document.title).toBe("● 2 Ledger · Foreman");
  requests = [];
  await rerender(<Project />);
  expect(document.title).toBe("Ledger · Foreman");
  // A topic with a reply to the CEO unread counts, one per topic, until it is read.
  topics = [
    { id: 1, unread: true, unreadForCeo: 2 },
    { id: 2, unread: true, unreadForCeo: 0 },
  ];
  requests = [open("q1")];
  await rerender(<Project />);
  expect(document.title).toBe("● 2 Ledger · Foreman");
  topics = [{ id: 1, unread: false, unreadForCeo: 0 }];
  await rerender(<Project />);
  expect(document.title).toBe("● 1 Ledger · Foreman");
  topics = [];
});

it("gives the focus to the new section after a key moved there, unless it stayed elsewhere", async () => {
  pathname = "/projects/ledger/session";
  outlet = <textarea aria-label="Terminal input" />;
  const { rerender } = await render(<Project />);
  document.querySelector("textarea")?.focus();
  // Alt+↓: Session's content goes, and the focus with it.
  byKey = true;
  pathname = "/projects/ledger/inbox";
  outlet = <p>inbox</p>;
  await rerender(<Project />);
  const area = document.querySelector('section[aria-label="Inbox"]');
  expect(document.activeElement).toBe(area);
  // Focus still on something that stayed (a rail link): left there.
  const rail = document.body.appendChild(document.createElement("button"));
  rail.focus();
  pathname = "/projects/ledger/wiki";
  outlet = <p>wiki</p>;
  await rerender(<Project />);
  expect(document.activeElement).toBe(rail);
  // A move that wasn't by a key (a click): nothing taken.
  byKey = false;
  rail.remove();
  pathname = "/projects/ledger/board";
  await rerender(<Project />);
  expect(document.activeElement).toBe(document.body);
  rail.remove();
  // Landing on Session by a key: its area doesn't take the focus; the agent's terminal does
  // (Session, SessionKeys.test.tsx).
  byKey = true;
  pathname = "/projects/ledger/session";
  outlet = <p>session</p>;
  await rerender(<Project />);
  expect(document.activeElement).toBe(document.body);
});

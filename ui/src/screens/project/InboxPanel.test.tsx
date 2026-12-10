// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode, useState } from "react";
import { expect, it, vi } from "vitest";
import type { ForemanClient, Project, Request, Review } from "../../api/client";
import { ClientContext } from "../../api/client";
import type { Held } from "../../app/inbox";
import { button, click, render, spacing, titleStart } from "../../test/dom";
import { InboxPanel } from "./InboxPanel";

const shared = vi.hoisted(() => ({
  tree: {} as { held?: unknown; hold: (h?: unknown) => void },
  navigate: (() => {}) as (to: unknown) => void,
}));
vi.mock("./useProject", () => ({
  useProject: () => ({ id: "p", repos: [] }) as unknown as Project,
}));
vi.mock("./ReviewTree", () => ({ useReviewTree: () => shared.tree, FilesPane: () => null }));
// Entries are router links: anchors taking their props are enough here.
vi.mock("@tanstack/react-router", async () => {
  const { forwardRef } = await import("react");
  return {
    useParams: () => ({}),
    useSearch: () => ({}),
    useNavigate: () => shared.navigate,
    Link: forwardRef<HTMLAnchorElement, Record<string, unknown>>(
      ({ to, params, search, activeOptions, ...props }, ref) => (
        <a ref={ref} href="#e" {...props} />
      ),
    ),
  };
});

const Z = "2026-11-30T10:00:00Z";
const question = (id: string, summary: string) =>
  ({
    id,
    kind: "question",
    projectId: "p",
    status: "open",
    summary,
    createdAt: Z,
    reviewId: "",
    deploymentId: "",
    instanceId: "",
  }) as Request;
const done = (n: number) =>
  ({
    id: `v${n}`,
    projectId: "p",
    title: `Done ${n}`,
    status: "merged",
    lead: "tic",
    deploymentId: "",
    updatedAt: Z,
    mergeRequests: [],
  }) as unknown as Review;

/** The panel, its preview held as ReviewTreeProvider holds it. */
function Panel({ onPicked }: { onPicked: () => void }) {
  const [held, hold] = useState<Held>();
  shared.tree = { held, hold: (h) => hold(h as Held) };
  return <InboxPanel onPicked={onPicked} />;
}

async function show(requests: Request[], reviews: Review[], onPicked = () => {}) {
  const client = {
    requests: { list: async () => requests },
    reviews: { list: async () => reviews },
    home: { teams: async () => [], projects: async () => [] },
  } as unknown as ForemanClient;
  await render(
    (
      <ClientContext.Provider value={client}>
        <QueryClientProvider client={new QueryClient()}>
          <Panel onPicked={onPicked} />
        </QueryClientProvider>
      </ClientContext.Provider>
    ) as ReactNode,
  );
}

const entries = () => [...document.querySelectorAll<HTMLElement>("[data-entry]")];
const previewedTitle = () => document.querySelector('[aria-current="true"]')?.getAttribute("title");

async function press(key: string) {
  await act(async () => {
    document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
  });
}

it("previews Needs you's first on arrival; ↓ moves the focus, and the preview with it", async () => {
  await show([question("q1", "Which separator?"), question("q2", "Ship it?")], [done(1)]);
  expect(previewedTitle()).toBe("Which separator?");
  // One Tab stop: the entry previewed.
  expect(entries().map((e) => e.tabIndex)).toEqual([0, -1, -1]);
  await act(async () => entries()[0].focus());
  await press("ArrowDown");
  expect(document.activeElement?.getAttribute("title")).toBe("Ship it?");
  expect(previewedTitle()).toBe("Ship it?");
  await press("ArrowDown");
  expect(previewedTitle()).toBe("Done 1");
  await press("ArrowDown"); // the last: stays
  expect(previewedTitle()).toBe("Done 1");
});

it("leaves the panel open on a click that opens an entry in a new tab", async () => {
  const picked = vi.fn();
  await show([question("q1", "Ship it?")], [done(1)], picked);
  for (const entry of entries()) {
    await click(entry, { ctrlKey: true });
    await click(entry, { metaKey: true });
    await click(entry, { shiftKey: true });
  }
  expect(picked).not.toHaveBeenCalled();
  await click(entries()[0]);
  expect(picked).toHaveBeenCalledOnce();
});

it("shows Done open, its first 10, then Show more, which brings the rest and its first focused", async () => {
  await show(
    [question("q1", "Ship it?")],
    Array.from({ length: 14 }, (_, i) => done(i + 1)),
  );
  expect(entries()).toHaveLength(11);
  expect(previewedTitle()).toBe("Ship it?");
  // Show more starts where the rows' titles start, as in Topics.
  expect(titleStart(entries()[0])).toBe(28);
  expect(spacing(button("Show 4 more"), "pl")).toBe(28);
  await click(button("Show 4 more"));
  await act(async () => new Promise<void>((r) => requestAnimationFrame(() => r())));
  expect(entries()).toHaveLength(15);
  expect(document.activeElement?.getAttribute("title")).toBe("Done 11");
  // The focus moved, the preview didn't: only the arrows and picking move it.
  expect(previewedTitle()).toBe("Ship it?");
  expect(document.body.textContent).not.toContain("Show 4 more");
});

it("picks a question with Enter, saying so to the page, so its answer box takes the focus", async () => {
  const navigate = vi.fn();
  shared.navigate = navigate;
  await show([question("q1", "Ship it?")], []);
  await act(async () => entries()[0].focus());
  await press("Enter");
  expect(navigate).toHaveBeenCalledWith(
    expect.objectContaining({ search: { request: "q1" }, state: { answer: true } }),
  );
});

it("lays an entry out as a topic's row: a dot, filled in Needs you, then the title and its line", async () => {
  await show([question("q1", "Which separator?"), question("q2", "Ship it?")], [done(1)]);
  for (const entry of entries()) {
    const [column, text] = entry.children;
    const dot = column.querySelector(".border-accTx");
    expect(dot).toBeTruthy();
    const title = text.querySelector(".line-clamp-2");
    expect(title?.classList.contains("text-tx")).toBe(true);
    // The line under it: one line, --accDim (--tx2 on the picked or previewed row).
    const about = text.lastElementChild as HTMLElement;
    expect(about.classList.contains("truncate")).toBe(true);
    const shown = entry.hasAttribute("aria-current");
    expect(about.classList.contains(shown ? "text-tx2" : "text-accDim")).toBe(true);
  }
  const [q1, q2, d1] = entries();
  // Needs you: filled, and heard; Done: a ring.
  for (const e of [q1, q2]) {
    expect(e.querySelector(".border-accTx")?.classList.contains("bg-accTx")).toBe(true);
    expect(e.textContent).toContain(", needs you");
  }
  expect(d1.querySelector(".border-accTx")?.classList.contains("bg-accTx")).toBe(false);
  expect(d1.textContent).not.toContain("needs you");
});

it("shows only the sections holding some, each count on the right; nothing when none does", async () => {
  await show([], [done(1), done(2)]);
  const headings = () => [...document.querySelectorAll("h2")];
  expect(headings().map((h) => h.textContent)).toEqual(["Done2"]);
  // Title, rule, then the count, on the accent's tint.
  const [title, rule, count] = headings()[0].childNodes;
  expect(title.textContent).toBe("Done");
  expect((rule as HTMLElement).getAttribute("aria-hidden")).toBe("true");
  expect((count as HTMLElement).classList.contains("bg-accSoft")).toBe(true);
  document.body.replaceChildren();
  await show([], []);
  expect(headings()).toEqual([]);
  expect(document.body.textContent).toBe("");
});

it("keeps its rows links that can't be dragged away, as the rail's", async () => {
  await show([question("q1", "Which separator?")], [done(1)]);
  expect(entries().length).toBeGreaterThan(0);
  for (const e of entries()) expect(e.getAttribute("draggable")).toBe("false");
});

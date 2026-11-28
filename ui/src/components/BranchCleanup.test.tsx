// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { expect, it, vi } from "vitest";
import { type Cleanup, type CleanupBranch, ClientContext, type ForemanClient } from "../api/client";
import { alertText, button, click, render } from "../test/dom";
import { BranchCleanup } from "./BranchCleanup";

// Two merged agents' branches, one per repo: both ticked at first.
const list: CleanupBranch[] = [
  { repo: "api", branch: "wt/p/tove/x", agents: true, state: "merged", legacy: false },
  { repo: "web", branch: "wt/p/tove/y", agents: true, state: "merged", legacy: false },
];

/** The dialog open, on a client whose Delete answers `deleted`. */
async function open(deleted: () => Promise<Cleanup>) {
  const cleanupBranches = vi.fn(async () => list);
  const deleteBranches = vi.fn(deleted);
  const client = {
    home: { projects: async () => [] },
    pipeline: { cleanupBranches, deleteBranches },
  } as unknown as ForemanClient;
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider
        client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
      >
        <BranchCleanup project="ledger" />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
  await click(button("Clean up branches"));
  return { cleanupBranches, deleteBranches };
}

it("shows a partial result in the dialog, clears the ticks and reads the list again", async () => {
  const { cleanupBranches } = await open(async () => ({
    removed: [{ agent: "", repo: "api", what: "branch", branch: "wt/p/tove/x" }],
    kept: [],
    failed: [{ repo: "web", why: "Foreman couldn't read this repo" }],
  }));
  await click(button("Delete 2 branches"));
  expect(alertText()).toContain("Partly done: 1 of 2 branches deleted.");
  expect(alertText()).toContain("Failed in Web (Foreman couldn't read this repo): wt/p/tove/y.");
  expect(alertText()).toContain("The list is up to date. Tick what to try again.");
  expect(document.activeElement?.getAttribute("role")).toBe("alert");
  // Still open, nothing ticked: a retry is a fresh pick.
  expect(button("Delete 0 branches").disabled).toBe(true);
  expect(cleanupBranches).toHaveBeenCalledTimes(2);
});

it("closes on a run that removed nothing, with nothing failed, without throwing", async () => {
  await open(async () => ({ removed: [], kept: [], failed: [] }));
  await click(button("Delete 2 branches"));
  expect(() => button("Delete 0 branches")).toThrow();
  expect(alertText()).toBeUndefined();
});

it("says why nothing went on a network failure, and still reads the list again", async () => {
  const { cleanupBranches } = await open(async () => {
    throw new Error("Failed to fetch");
  });
  await click(button("Delete 2 branches"));
  expect(alertText()).toBe("Not deleted: Failed to fetch");
  expect(cleanupBranches).toHaveBeenCalledTimes(2);
  // The pick stays, for a retry.
  expect(button("Delete 2 branches").disabled).toBe(false);
});

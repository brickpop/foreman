// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { expect, it, vi } from "vitest";
import { ClientContext, type ForemanClient, type Maintenance } from "../api/client";
import { render } from "../test/dom";
import { NoIsolation } from "./NoIsolation";

// The Dashboard warns while agents run directly on this machine, and points to where that's set.

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children, params }: { children: ReactNode; params: { tab: string } }) => (
    <a href={`/settings/${params.tab}`}>{children}</a>
  ),
}));

async function show(running: string) {
  const status = async () => ({ running, engine: "", images: [] }) as unknown as Maintenance;
  await render(
    <ClientContext.Provider value={{ maintenance: { status } } as unknown as ForemanClient}>
      <QueryClientProvider client={new QueryClient()}>
        <NoIsolation />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
}

it("warns while agents run directly, with a link to Settings → Agents", async () => {
  await show("direct");
  expect(document.body.textContent).toContain("Agents run with no isolation");
  const link = document.querySelector("a");
  expect(link?.textContent).toBe("Settings → Agents");
  expect(link?.getAttribute("href")).toBe("/settings/agents");
});

it("says nothing while agents run in containers", async () => {
  await show("podman");
  expect(document.body.textContent).toBe("");
});

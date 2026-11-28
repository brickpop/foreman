// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { expect, it, vi } from "vitest";
import { ClientContext, type ForemanClient, type Instance, type Project } from "../../api/client";
import { buttons, render } from "../../test/dom";
import { HeaderActions } from "./SessionHeader";

vi.mock("./useProject", () => ({ useProject: () => ({ id: "ledger" }) as Project }));

const agent = (id: string, status: string) =>
  ({ id: `${id}@ledger`, agentId: id, deploymentId: "atlas@ledger", status }) as Instance;

it("shows one Enter shell however often the shown agent changes; none while its container is down", async () => {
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
  expect(buttons("Enter shell")).toHaveLength(1);
  for (const id of ["tac", "tic", "tac"]) {
    await rerender(header(agent(id, "running")));
    expect(buttons("Enter shell")).toHaveLength(1);
    expect(buttons("Worktrees")).toHaveLength(1);
  }
  await rerender(header(agent("toe", "asleep")));
  expect(buttons("Enter shell")).toHaveLength(0);
});

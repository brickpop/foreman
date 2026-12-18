// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { expect, it, vi } from "vitest";
import type { ForemanClient, PreviewAgent } from "../api/client";
import { ClientContext } from "../api/client";
import { button, click, field, render } from "../test/dom";
import { DeployDialog } from "./DeployDialog";
import { Toasts } from "./Toasts";

vi.mock("@tanstack/react-router", async () => {
  const { forwardRef } = await import("react");
  return {
    useNavigate: () => () => {},
    Link: forwardRef<HTMLAnchorElement, Record<string, unknown>>(
      ({ to, params, search, ...props }, ref) => <a ref={ref} href="#x" {...props} />,
    ),
  };
});

const row = (agent: string, more: Partial<PreviewAgent> = {}): PreviewAgent => ({
  agent,
  wanted: "default",
  harness: "claude-code",
  why: "",
  continues: false,
  ...more,
});

/** The dialog over the team Atlas (Tic and Revy), deploying to Ledger, whose profile, default,
 * is connected; so is work, but local isn't. */
async function open(
  rows: PreviewAgent[],
  deploy = vi.fn(async () => ({ id: "atlas@ledger", teamId: "atlas", projectId: "ledger" })),
) {
  previewed = () => false;
  const client = {
    home: {
      projects: async () => [
        { id: "ledger", name: "Ledger", profile: "default", repos: [], here: true },
      ],
      teams: async () => [
        {
          id: "atlas",
          config: {
            name: "Atlas",
            lead: "tic",
            agents: {
              tic: { name: "Tic", role: "team_lead" },
              revy: { name: "Revy", role: "reviewer" },
            },
          },
        },
      ],
      setProfile,
    },
    profiles: {
      list: async () => [
        { name: "default", harness: "claude-code", connected: true },
        { name: "work", harness: "claude-code", connected: true },
        { name: "local", harness: "claude-code", connected: false },
      ],
    },
    agents: {
      instances: async () => [],
      deployments: async () => [],
      preview: async () => {
        previewed = () => true;
        return { agents: rows };
      },
      deploy,
    },
    setup: { steps: async () => [] },
  } as unknown as ForemanClient;
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={new QueryClient()}>
        <Toasts>
          <DeployDialog open onClose={() => {}} team="atlas" project="ledger" />
        </Toasts>
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
  // The preview and the team come in: the dialog shows what each agent runs on.
  await vi.waitFor(() => expect(document.body.textContent).toContain("Ledger"));
  await vi.waitFor(() => expect(previewed()).toBe(true));
  return deploy;
}

const setProfile = vi.fn(async () => ({}));

/** Picks another profile in the dialog. */
async function pick(name: string) {
  await act(async () => {
    field("Profile").dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
  });
  const item = [...document.querySelectorAll<HTMLElement>('[role="menuitemradio"]')].find((e) =>
    e.textContent?.startsWith(name),
  ) as HTMLElement;
  await act(async () => item.click());
}

const deployButton = () => button("Deploy");
let previewed = () => true;
const text = () => document.body.textContent ?? "";

it("lists an agent whose override can't run, and still deploys, so it can be cleared", async () => {
  const deploy = await open([
    row("tic"),
    row("revy", { wanted: "codex", harness: "codex", why: "not-connected" }),
  ]);
  expect(text()).toContain("Revy won’t start: codex isn’t connected");
  expect(text()).not.toContain("Tic won’t start");
  expect(deployButton().disabled).toBe(false);
  await click(deployButton());
  expect(deploy).toHaveBeenCalledWith("atlas", "ledger", false);
});

it("lists nothing when every agent can run", async () => {
  await open([row("tic"), row("revy")]);
  expect(text()).not.toContain("won’t start");
  expect(deployButton().disabled).toBe(false);
});

it("never deploys on a project profile that can't run, without listing its agents one by one", async () => {
  await open([row("tic"), row("revy")]);
  await pick("local");
  await vi.waitFor(() => expect(text()).toContain("Not connected yet"));
  expect(deployButton().disabled).toBe(true);
});

it("says the profile picked was saved when Deploy is then refused", async () => {
  const deploy = vi.fn(async () => {
    throw new Error("Podman isn’t running");
  });
  await open([row("tic")], deploy);
  await pick("work");
  await vi.waitFor(() => expect(deployButton().disabled).toBe(false));
  await click(deployButton());
  expect(setProfile).toHaveBeenCalledWith("ledger", "work");
  await vi.waitFor(() =>
    expect(text()).toContain(
      "work is now the project’s profile, but it wasn’t deployed: Podman isn’t running",
    ),
  );
});

// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { expect, it, vi } from "vitest";
import {
  ApiError,
  ClientContext,
  type ForemanClient,
  type Instance,
  type Team,
} from "../../api/client";
import { Toasts } from "../../components/Toasts";
import { button, click, field, render } from "../../test/dom";
import { AgentRow } from "./ProjectTeam";

vi.mock("@tanstack/react-router", async () => {
  const { forwardRef } = await import("react");
  return {
    useParams: () => ({ project: "ledger" }),
    useNavigate: () => () => {},
    Link: forwardRef<HTMLAnchorElement, Record<string, unknown>>(
      ({ to, params, search, ...props }, ref) => (
        <a
          ref={ref}
          href={`${to}?${new URLSearchParams(search as Record<string, string>)}`}
          {...props}
        />
      ),
    ),
  };
});

const team = {
  id: "atlas",
  config: {
    name: "Atlas",
    lead: "tic",
    agents: { tic: { name: "Tic", role: "team_lead" }, revy: { name: "Revy", role: "reviewer" } },
  },
} as unknown as Team;

/** Revy's row (or Tic's) on Ledger, whose profile is default (Claude Code); work is on Claude
 * Code too, codex on Codex, local isn't connected. overrides are Ledger's for Atlas. */
async function show({
  agent = "revy",
  status = "asleep",
  overrides = {},
  save = vi.fn(async () => ({})),
}: {
  agent?: string;
  status?: string;
  overrides?: Record<string, string>;
  save?: (project: string, agent: string, profile: string) => Promise<unknown>;
} = {}) {
  const client = {
    home: {
      projects: async () => [
        {
          id: "ledger",
          name: "Ledger",
          profile: "default",
          repos: [{ id: "api" }],
          here: true,
          agentProfiles: { atlas: overrides },
        },
      ],
      allProjects: async () => [],
      setAgentProfile: save,
    },
    profiles: {
      list: async () => [
        { name: "default", harness: "claude-code", connected: true },
        { name: "work", harness: "claude-code", connected: true },
        { name: "codex", harness: "codex", connected: true },
        { name: "local", harness: "claude-code", connected: false },
        { name: "aider", harness: "aider", connected: true },
      ],
    },
    harnesses: { list: async () => [{ id: "claude-code" }, { id: "codex" }] },
  } as unknown as ForemanClient;
  const queries = new QueryClient();
  await queries.prefetchQuery({ queryKey: ["projects"], queryFn: client.home.projects });
  const instance = { id: `${agent}@ledger`, agentId: agent, status } as Instance;
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={queries}>
        <Toasts>
          <AgentRow
            agent={agent}
            instance={instance}
            worktree={{
              agent,
              branches: [
                {
                  repo: "api",
                  branch: { name: "wt/x", ahead: 1, uncommitted: false } as never,
                },
              ],
              idle: [],
            }}
            project="ledger"
            teams={[team]}
            deployment="atlas@ledger"
          />
        </Toasts>
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
  // This machine's profiles come in: the dropdown lists them.
  await openDropdown();
  await vi.waitFor(() => expect(options().length).toBeGreaterThan(1));
  await act(async () => {
    document.activeElement?.dispatchEvent(
      new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
    );
  });
  return save;
}

const dropdown = () => field(`Profile for ${document.querySelector("a")?.textContent}`);
const text = () => document.body.textContent ?? "";

/** The dropdown's entries, opened. */
function options(): HTMLElement[] {
  return [...document.querySelectorAll<HTMLElement>('[role="menuitemradio"]')];
}

async function openDropdown() {
  await act(async () => {
    dropdown().dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
  });
}

async function choose(label: string) {
  await openDropdown();
  const item = options().find((o) => o.textContent?.startsWith(label)) as HTMLElement;
  await act(async () => item.click());
}

it("opens the session from its name, which covers the row; the branch and the dropdown sit above it", async () => {
  await show();
  const links = [...document.querySelectorAll("a")];
  const session = links.find((a) => a.textContent === "Revy") as HTMLAnchorElement;
  expect(session.getAttribute("href")).toBe("/projects/$project/session?agent=revy");
  expect(session.className).toContain("after:inset-0");
  // Nothing interactive inside the session link; the branch link and the dropdown lift above it.
  expect(session.querySelector("a, button")).toBeNull();
  const branch = links.find((a) => a.textContent?.includes("wt/x")) as HTMLAnchorElement;
  expect(branch.getAttribute("href")).toContain("branch=wt%2Fx");
  expect(branch.className).toContain("z-10");
  expect(dropdown().closest(".z-10")).not.toBeNull();
  // The tab order: the name, the branch, the dropdown.
  const focusable = [...document.querySelectorAll<HTMLElement>("a, button")];
  expect(focusable).toEqual([session, branch, dropdown()]);
});

it("offers Project default, then this machine's profiles, those that can't run greyed with why", async () => {
  await show();
  await openDropdown();
  await vi.waitFor(() =>
    expect(options().map((o) => [o.textContent, o.hasAttribute("data-disabled")])).toEqual([
      ["Project default (default)", false],
      ["codexCodex CLI", false],
      ["defaultClaude Code", false],
      ["workClaude Code", false],
      ["aideraider · harness not supported", true],
      ["localClaude Code · not connected", true],
    ]),
  );
});

it("never picks a profile that can't run", async () => {
  const save = await show();
  await choose("local");
  expect(save).not.toHaveBeenCalled();
});

it("shows an override whose profile is gone as missing, and can't pick it again", async () => {
  await show({ overrides: { Revy: "gone" } });
  expect(dropdown().textContent).toBe("gone (missing)");
  await openDropdown();
  const gone = options().find((o) => o.textContent === "gone (missing)not on this machine");
  expect(gone?.hasAttribute("data-disabled")).toBe(true);
});

it("switches an agent that isn't up at once, with a toast", async () => {
  const save = await show({ status: "asleep" });
  await choose("codex");
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(save).toHaveBeenCalledWith("ledger", "revy", "codex");
  await vi.waitFor(() =>
    expect(text()).toContain(
      "Revy starts on codex the next time it’s needed. It starts a fresh conversation.",
    ),
  );
});

it("asks first while the agent is up: Cancel sends nothing and keeps the profile", async () => {
  const save = await show({ status: "running", overrides: { revy: "work" } });
  await choose("codex");
  expect(text()).toContain("Switch Revy to codex?");
  // The safe choice takes the focus.
  expect(document.activeElement).toBe(button("Cancel"));
  expect(text()).toContain(
    "Revy stops now and starts on codex the next time it’s needed. It starts a fresh conversation. Its current turn is cut, and your lead is told.",
  );
  await click(button("Cancel"));
  expect(save).not.toHaveBeenCalled();
  expect(dropdown().textContent).toBe("work");
});

it("switches once confirmed, and says it stopped", async () => {
  const save = await show({ status: "idle" });
  await choose("work");
  expect(text()).toContain("Revy stops now and starts on work the next time it’s needed.");
  expect(text()).not.toContain("fresh conversation");
  expect(text()).not.toContain("your lead is told");
  await click(button("Switch"));
  expect(save).toHaveBeenCalledWith("ledger", "revy", "work");
  await vi.waitFor(() =>
    expect(text()).toContain("Revy stopped. It starts on work the next time it’s needed."),
  );
});

it("asks nothing when the profile it runs on stays: it keeps the project's as its own", async () => {
  const save = await show({ agent: "tic", status: "running" });
  await choose("default");
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(save).toHaveBeenCalledWith("ledger", "tic", "default");
  await vi.waitFor(() =>
    expect(text()).toContain("Tic stays on default, even if the project’s profile changes."),
  );
});

it("asks nothing when an override of the project's profile is cleared", async () => {
  const save = await show({ status: "running", overrides: { revy: "default" } });
  await choose("Project default");
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(save).toHaveBeenCalledWith("ledger", "revy", "");
  await vi.waitFor(() => expect(text()).toContain("Revy follows the project’s profile again."));
});

it("tells no lead about the lead's own switch", async () => {
  await show({ agent: "tic", status: "awaiting" });
  await choose("work");
  expect(text()).toContain(" The question it is waiting on in its terminal is closed.");
  expect(text()).not.toContain("your lead is told");
});

it("shows a profile saved but an agent not stopped", async () => {
  const notStopped =
    "Saved. Revy couldn't be stopped (engine down): it runs on its old profile until it stops.";
  await show({
    status: "running",
    save: async () => {
      throw new ApiError(notStopped, "NOT_STOPPED");
    },
  });
  await choose("work");
  await click(button("Switch"));
  await vi.waitFor(() =>
    expect(document.querySelector("[role=alert]")?.textContent).toBe(notStopped),
  );
});

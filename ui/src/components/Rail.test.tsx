// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { beforeEach, expect, it, vi } from "vitest";
import { ClientContext, type ForemanClient } from "../api/client";
import { render } from "../test/dom";

// The rail's section keys as the CEO uses them: Alt+↓ / ↑ (Option on a Mac) to the next or
// previous section of the open project, wherever the focus is but a text field holding text.

let params: { project?: string } = {};
let pathname = "/";
const navigate = vi.fn();
vi.mock("@tanstack/react-router", () => ({
  // The props a link renders as attributes; the router's own are left out.
  Link: ({ children, to, params, search, activeOptions, ...props }: Record<string, unknown>) => (
    <a href="/" {...props}>
      {children as ReactNode}
    </a>
  ),
  useNavigate: () => navigate,
  useParams: () => params,
  useLocation: ({ select }: { select: (l: { pathname: string }) => string }) =>
    select({ pathname }),
}));

const { Rail } = await import("./Rail");
const { Drawer } = await import("./Overlays");

beforeEach(() => {
  navigate.mockClear();
  params = { project: "ledger" };
  pathname = "/projects/ledger/board";
});

async function show(extra?: ReactNode) {
  const client = {
    home: { projects: async () => [{ id: "ledger", name: "Ledger", repos: [], here: true }] },
    agents: { instances: async () => [] },
    requests: { list: async () => [] },
    topics: { list: async () => [] },
  } as unknown as ForemanClient;
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={new QueryClient()}>
        <Rail onNewProject={() => {}} />
        {extra}
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
}

/** Presses Alt+an arrow (and any other modifiers) where the focus is: whether Foreman took it. */
async function press(
  code: "ArrowDown" | "ArrowUp",
  at: Element = document.body,
  keys: KeyboardEventInit = {},
) {
  let taken = false;
  await act(async () => {
    const e = new KeyboardEvent("keydown", {
      code,
      altKey: true,
      bubbles: true,
      cancelable: true,
      ...keys,
    });
    at.dispatchEvent(e);
    taken = e.defaultPrevented;
  });
  return taken;
}

const went = () => navigate.mock.calls.at(-1)?.[0];

it("moves to the next and previous section", async () => {
  await show();
  expect(await press("ArrowDown")).toBe(true);
  expect(went()).toEqual({
    to: "/projects/$project/repos",
    params: { project: "ledger" },
    state: { byKey: true },
  });
  await press("ArrowUp");
  expect(went()).toEqual({
    to: "/projects/$project/topics",
    params: { project: "ledger" },
    state: { byKey: true },
  });
});

it("goes round the ends: from the last section, to the first", async () => {
  pathname = "/projects/ledger/settings";
  await show();
  await press("ArrowDown");
  expect(went()).toEqual({
    to: "/projects/$project/session",
    params: { project: "ledger" },
    state: { byKey: true },
  });
});

it("switches from an empty text field, and leaves one holding text its key", async () => {
  await show(
    <>
      <input aria-label="Find" />
      <textarea aria-label="Post" defaultValue="Ship it?" />
    </>,
  );
  const [input, textarea] = [document.querySelector("input"), document.querySelector("textarea")];
  expect(await press("ArrowDown", input as Element)).toBe(true);
  expect(navigate).toHaveBeenCalledTimes(1);
  expect(await press("ArrowDown", textarea as Element)).toBe(false);
  expect(navigate).toHaveBeenCalledTimes(1);
});

it("takes the key in the Session terminal too: it never reaches the agent", async () => {
  await show(
    <div data-terminal="">
      <textarea aria-label="Terminal input" defaultValue="git status" />
    </div>,
  );
  // Even with text in the terminal's own input, which is no text field of the CEO's.
  expect(await press("ArrowDown", document.querySelector("textarea") as Element)).toBe(true);
  expect(went()).toEqual({
    to: "/projects/$project/repos",
    params: { project: "ledger" },
    state: { byKey: true },
  });
});

it("does nothing off a project page", async () => {
  params = {};
  pathname = "/settings/teams";
  await show();
  expect(await press("ArrowDown")).toBe(false);
  expect(navigate).not.toHaveBeenCalled();
});

it("can't be dragged: no rail link starts a drag", async () => {
  await show();
  const links = [...document.querySelectorAll("a")];
  // The Dashboard, the open project, its 8 sections and Foreman settings.
  expect(links.length).toBeGreaterThanOrEqual(11);
  for (const a of links) expect(a.getAttribute("draggable"), a.textContent ?? "").toBe("false");
});

it("switches from a checkbox: only a text field holding text keeps the key", async () => {
  await show(<input type="checkbox" aria-label="Pin" defaultChecked />);
  expect(await press("ArrowDown", document.querySelector("input") as Element)).toBe(true);
});

it("leaves Alt+↓ to what opens a list or moves in one, as the platform has it", async () => {
  await show(
    <>
      <input role="combobox" aria-expanded="false" aria-controls="x" aria-label="Find a project" />
      <button type="button" aria-haspopup="menu">
        Profile
      </button>
      <select aria-label="Harness">
        <option>Claude Code</option>
      </select>
      <div role="listbox" aria-label="Agents">
        <div role="option" aria-selected="false" tabIndex={-1}>
          Revy
        </div>
      </div>
    </>,
  );
  for (const at of document.querySelectorAll(
    "[role=combobox], [aria-haspopup], select, [role=option]",
  ))
    expect(await press("ArrowDown", at), at.outerHTML).toBe(false);
  expect(navigate).not.toHaveBeenCalled();
});

it("waits while a dialog or a menu is open: the section keys and the project keys alike", async () => {
  // New topic, a title typed, the focus in its empty First post.
  await show(
    <div role="dialog" aria-modal="true" aria-label="New topic">
      <input aria-label="Title" defaultValue="Release plan" />
      <textarea aria-label="First post" />
    </div>,
  );
  const post = document.querySelector("textarea") as Element;
  expect(await press("ArrowDown", post)).toBe(false);
  for (const keys of [{ ctrlKey: true }, { metaKey: true }])
    expect(await press("ArrowDown", post, keys), JSON.stringify(keys)).toBe(false);
  expect(navigate).not.toHaveBeenCalled();
});

it("works while the board's card sheet is open: it isn't modal", async () => {
  pathname = "/projects/ledger/board";
  await show(
    <Drawer open onClose={() => {}} title="Card" width={480}>
      <textarea aria-label="Comment" />
    </Drawer>,
  );
  expect(await press("ArrowDown", document.querySelector("textarea") as Element)).toBe(true);
  expect(went()).toEqual({
    to: "/projects/$project/repos",
    params: { project: "ledger" },
    state: { byKey: true },
  });
});

it("waits while a menu is open, and works again once it closes", async () => {
  await show();
  const menu = document.body.appendChild(document.createElement("div"));
  menu.setAttribute("role", "menu");
  expect(await press("ArrowDown")).toBe(false);
  expect(navigate).not.toHaveBeenCalled();
  // Closed, the keys are back.
  menu.remove();
  expect(await press("ArrowDown")).toBe(true);
});

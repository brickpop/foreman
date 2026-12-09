// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type Ref, useImperativeHandle } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  ApiError,
  ClientContext,
  type ForemanClient,
  type InboxFile,
  type Instance,
} from "../../api/client";
import { setUnsentLine } from "../../app/unsentLines";
import type { TerminalHandle } from "../../components/Terminal";
import { button, click, field, render } from "../../test/dom";

// An image dropped or pasted on an agent's Session (wiki/product/features/sessions.md): its path
// goes to the prompt through the terminal's paste, or into Line while it's open.

const terminal = { paste: vi.fn(), focus: vi.fn(), send: vi.fn(), text: () => "" };
vi.mock("../../components/Terminal", () => ({
  Terminal: ({ ref }: { ref?: Ref<TerminalHandle> }) => {
    useImperativeHandle(ref, () => terminal);
    return <div data-terminal="" />;
  },
}));
vi.mock("./useProject", () => ({ useProject: () => ({ id: "ledger", repos: [] }) }));

const { AgentSession } = await import("./Session");

const inbox = "/home/ceo/foreman/projects/ledger/files/inbox";
const instance = {
  id: "mara@core@ledger",
  agentId: "mara",
  deploymentId: "core@ledger",
  status: "running",
  harness: "claude",
} as Instance;
let addToInbox: ReturnType<typeof vi.fn>;

beforeEach(() => {
  vi.clearAllMocks();
  addToInbox = vi.fn(async (): Promise<InboxFile> => ({ name: "x.png", path: `${inbox}/x.png` }));
});
afterEach(() => setUnsentLine(instance.id, ""));

async function show(status = "running") {
  const client = {
    home: { addToInbox },
    harnesses: { list: async () => [] },
  } as unknown as ForemanClient;
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={new QueryClient()}>
        <AgentSession
          instance={{ ...instance, status } as Instance}
          teams={[]}
          focusAsk={{ id: "", n: 0 }}
          controls={null}
          lineHeld={{ current: false }}
        />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
}

const png = () => new File(["png"], "x.png", { type: "image/png" });
const screen = () => document.querySelector("[data-terminal]") as HTMLElement;

/** Files dropped on an element. */
async function drop(on: Element, files: File[]) {
  const e = new Event("drop", { bubbles: true, cancelable: true });
  Object.defineProperty(e, "dataTransfer", { value: { types: ["Files"], files } });
  await act(async () => on.dispatchEvent(e));
}

/** An image pasted on an element; returns whether a listener there (as xterm's) heard it. */
async function paste(on: Element): Promise<boolean> {
  let heard = false;
  const own = () => {
    heard = true;
  };
  on.addEventListener("paste", own);
  const e = new Event("paste", { bubbles: true, cancelable: true });
  Object.defineProperty(e, "clipboardData", {
    value: { files: [png()], types: ["Files"], getData: () => "" },
  });
  await act(async () => on.dispatchEvent(e));
  on.removeEventListener("paste", own);
  return heard;
}

it("types a dropped image's path at the prompt, Line closed", async () => {
  await show();
  await drop(screen(), [png()]);
  expect(addToInbox).toHaveBeenCalledWith("ledger", expect.any(File), "drop");
  expect(terminal.paste).toHaveBeenCalledWith(` ${inbox}/x.png `);
  expect(terminal.focus).toHaveBeenCalled();
});

it("takes an image pasted in the terminal before the terminal's own paste hears it", async () => {
  await show();
  expect(await paste(screen())).toBe(false);
  expect(addToInbox).toHaveBeenCalledWith("ledger", expect.any(File), "paste");
  expect(terminal.paste).toHaveBeenCalledWith(` ${inbox}/x.png `);
});

it("puts the path into Line while it's open, wherever on the agent's area it's dropped", async () => {
  setUnsentLine(instance.id, "see");
  await show();
  const line = field("Line input to mara");
  line.setSelectionRange(3, 3);
  // Dropped on the terminal, Line open: Line takes it.
  await drop(screen(), [png()]);
  expect(line.value).toBe(`see ${inbox}/x.png `);
  expect(terminal.paste).not.toHaveBeenCalled();
  // Pasted in the terminal too.
  expect(await paste(screen())).toBe(false);
  expect(terminal.paste).not.toHaveBeenCalled();
  expect(addToInbox).toHaveBeenCalledTimes(2);
});

it("says why the image wasn't added under the terminal, until Dismiss", async () => {
  addToInbox.mockRejectedValue(
    new ApiError("x.png isn't a PNG, JPEG, GIF, WebP or SVG image.", "NOT_AN_IMAGE"),
  );
  await show();
  await drop(screen(), [png()]);
  const status = document.querySelector("[aria-live]") as HTMLElement;
  expect(status.textContent).toContain("x.png isn't a PNG, JPEG, GIF, WebP or SVG image.");
  expect(status.classList.contains("text-err")).toBe(true);
  expect(terminal.paste).not.toHaveBeenCalled();
  await click(button("Dismiss"));
  expect(status.textContent).toBe("");
  expect(status.classList.contains("sr-only")).toBe(true);
});

it("takes no image while the session is starting: its path would go nowhere", async () => {
  await show("starting");
  await drop(screen(), [png()]);
  expect(await paste(screen())).toBe(true);
  expect(addToInbox).not.toHaveBeenCalled();
  expect(terminal.paste).not.toHaveBeenCalled();
});

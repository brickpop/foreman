// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { beforeEach, expect, it, vi } from "vitest";
import {
  ApiError,
  ClientContext,
  type ForemanClient,
  type InboxFile,
  type Topic,
} from "../../api/client";
import { button, click, field, render, type } from "../../test/dom";
import { Composer } from "./Composer";

// An image dropped or pasted on the composer (wiki/product/features/topics.md): saved by
// the server, its path typed at the cursor, or why not said under the text.

const inbox = "/home/ceo/foreman/projects/ledger/files/inbox";
/** The server's answers, one per upload, in turn; each upload waits for its own. */
let answers: { resolve: (f: InboxFile) => void; reject: (e: unknown) => void }[];
let addToInbox: ReturnType<typeof vi.fn>;
/** The server's answer to a post. */
let postToTopic: ReturnType<typeof vi.fn>;

beforeEach(() => {
  answers = [];
  addToInbox = vi.fn(
    () => new Promise<InboxFile>((resolve, reject) => answers.push({ resolve, reject })),
  );
  postToTopic = vi.fn(async () => {
    throw new ApiError("The text holds a control character.", "INVALID", "text");
  });
});

/** Each test writes in a topic of its own: the composer keeps drafts per topic. */
let topicId = 0;

async function show() {
  topicId += 1;
  const client = {
    home: { addToInbox },
    topics: { post: postToTopic },
  } as unknown as ForemanClient;
  const queries = new QueryClient();
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={queries}>
        <Composer
          project="ledger"
          target={{ topic: { id: topicId } as Topic }}
          teammates={[{ instance: "revy@core", name: "Revy" }]}
          initialTags={["revy@core"]}
        />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
}

const png = (name = "shot.png") => new File(["png"], name, { type: "image/png" });
const box = () => field("Post").parentElement as HTMLElement;
/** What the text is described by: the hint in the box, then why it can't go, under the box. */
const described = () =>
  (field("Post").getAttribute("aria-describedby") ?? "")
    .split(" ")
    .map((id) => document.getElementById(id));
const hint = () => described()[0];
const error = () => described()[1];

/** A drag event over the composer's box, carrying files (or other types). */
async function drag(
  kind: "dragenter" | "dragover" | "dragleave" | "drop",
  files: File[],
  types = ["Files"],
) {
  const e = new Event(kind, { bubbles: true, cancelable: true });
  Object.defineProperty(e, "dataTransfer", { value: { types, files, dropEffect: "none" } });
  await act(async () => box().dispatchEvent(e));
  return e;
}

/** A paste into the text: its files, and its plain text and other types beside them. */
async function paste(files: File[], plain = "", types: string[] = []) {
  const e = new Event("paste", { bubbles: true, cancelable: true });
  Object.defineProperty(e, "clipboardData", {
    value: {
      files,
      types: [...types, ...(plain ? ["text/plain"] : []), ...(files.length ? ["Files"] : [])],
      getData: (type: string) => (type === "text/plain" ? plain : ""),
    },
  });
  await act(async () => field("Post").dispatchEvent(e));
  return e;
}

async function answer(path: string) {
  await act(async () => answers.shift()?.resolve({ name: path.split("/").pop() ?? "", path }));
}

it("shows where a dragged file would go, and stops showing it when the drag leaves", async () => {
  await show();
  await drag("dragenter", [png()]);
  expect(hint()?.textContent).toBe("Drop to add the image");
  expect(box().classList.contains("border-dashed")).toBe(true);
  await drag("dragleave", []);
  expect(box().classList.contains("border-dashed")).toBe(false);
  expect(hint()?.textContent).not.toContain("Drop");
});

it("ignores a drag that carries no files: a card, or text", async () => {
  await show();
  const e = await drag("dragover", [], ["text/plain"]);
  expect(e.defaultPrevented).toBe(false);
  expect(box().classList.contains("border-dashed")).toBe(false);
});

it("adds a dropped image, then types its escaped path at the cursor", async () => {
  await show();
  await type(field("Post"), "see  now");
  field("Post").setSelectionRange(4, 4);
  const e = await drag("drop", [png()]);
  expect(e.defaultPrevented).toBe(true);
  expect(addToInbox).toHaveBeenCalledWith("ledger", expect.any(File), "drop");
  expect(hint()?.textContent).toBe("Adding the image…");
  // A post never leaves without its path.
  expect(button("Send").disabled).toBe(true);
  expect(document.activeElement).toBe(field("Post"));
  await answer(`${inbox}/my shot.png`);
  // No second space: one follows already.
  expect(field("Post").value).toBe(`see ${inbox}/my\\ shot.png now`);
  expect(button("Send").disabled).toBe(false);
  expect(hint()?.textContent).toContain("Image added");
});

it("adds a pasted image, its HTML beside it dropped; plain text pastes as usual", async () => {
  await show();
  // A browser's Copy image: the image, and HTML.
  const copied = await paste([png("image.png")], "", ["text/html"]);
  expect(copied.defaultPrevented).toBe(true);
  expect(addToInbox).toHaveBeenCalledWith("ledger", expect.any(File), "paste");
  await answer(`${inbox}/pasted-2026-12-09-143205.png`);
  // At the start too, a space before it.
  expect(field("Post").value).toBe(` ${inbox}/pasted-2026-12-09-143205.png `);
  // A spreadsheet's cells: plain text, and a picture of them. The text wins.
  const cells = await paste([png("image.png")], "Q1\t120\nQ2\t140", ["text/html"]);
  expect(cells.defaultPrevented).toBe(false);
  expect((await paste([], "hello")).defaultPrevented).toBe(false);
  expect(addToInbox).toHaveBeenCalledTimes(1);
});

it("adds a file copied in Finder, whose plain text is only its name", async () => {
  await show();
  const copied = await paste([png("shot.png")], "shot.png");
  expect(copied.defaultPrevented).toBe(true);
  expect(addToInbox).toHaveBeenCalledWith("ledger", expect.any(File), "paste");
  await answer(`${inbox}/shot.png`);
  // Text that only starts with the name is text.
  expect((await paste([png("shot.png")], "shot.png is broken")).defaultPrevented).toBe(false);
  expect(addToInbox).toHaveBeenCalledTimes(1);
});

it("does nothing for a drop with no file in it, a folder in some browsers", async () => {
  await show();
  await drag("drop", []);
  expect(addToInbox).not.toHaveBeenCalled();
  expect(error()?.textContent).toBe("");
});

it("refuses two files, too big or not an image before sending; the next edit clears it", async () => {
  await show();
  await drag("drop", [png(), png("b.png")]);
  expect(error()?.textContent).toBe("You can add one image at a time.");
  expect(error()?.classList.contains("text-err")).toBe(true);
  // Under the box, on the page: --err isn't AA on the box's fill.
  expect(box().contains(error())).toBe(false);
  expect(box().classList.contains("border-err")).toBe(true);
  await drag("drop", [new File(["%PDF"], "notes.pdf", { type: "application/pdf" })]);
  expect(error()?.textContent).toBe("notes.pdf isn't a PNG, JPEG, GIF, WebP or SVG image.");
  const big = png("huge.png");
  Object.defineProperty(big, "size", { value: 5 * 1024 * 1024 + 1 });
  await paste([big]);
  expect(error()?.textContent).toBe("The pasted file is too big: the limit is 5 MB per image.");
  expect(addToInbox).not.toHaveBeenCalled();
  await type(field("Post"), "x");
  expect(error()?.textContent).toBe("");
});

it("shows the server's refusal as it is, and says so when Foreman doesn't answer", async () => {
  await show();
  await drag("drop", [png("x.png")]);
  const said = "x.png isn't a PNG, JPEG, GIF, WebP or SVG image.";
  await act(async () => answers.shift()?.reject(new ApiError(said, "NOT_AN_IMAGE")));
  expect(error()?.textContent).toBe(said);
  await drag("drop", [png()]);
  await act(async () => answers.shift()?.reject(new TypeError("Failed to fetch")));
  expect(error()?.textContent).toBe("The image wasn't added: Foreman didn't answer. Try again.");
  expect(field("Post").value).toBe("");
});

it("types nothing for a saved path holding a control character", async () => {
  await show();
  await drag("drop", [png()]);
  await answer(`${inbox}/a\x1b[201~b.png`);
  expect(field("Post").value).toBe("");
  expect(error()?.textContent).toBe(
    "The image was saved in the inbox, but its path can't be typed here.",
  );
});

it("takes no second image while one is being added, and shows no highlight for it", async () => {
  await show();
  await drag("drop", [png()]);
  const over = await drag("dragover", [png("b.png")]);
  expect(over.defaultPrevented).toBe(false);
  expect(box().classList.contains("border-dashed")).toBe(false);
  await drag("drop", [png("b.png")]);
  await paste([png("c.png")]);
  expect(addToInbox).toHaveBeenCalledTimes(1);
});

it("says why the text can't go under the box, and keeps saying it while an image is dragged over", async () => {
  await show();
  await type(field("Post"), "x".repeat(4001));
  expect(error()?.textContent).toBe("Too long: at most 4,000 characters.");
  expect(box().contains(error())).toBe(false);
  expect(box().classList.contains("border-err")).toBe(true);
  expect(field("Post").getAttribute("aria-invalid")).toBe("true");
  await drag("dragenter", [png()]);
  expect(hint()?.textContent).toBe("Drop to add the image");
  expect(error()?.textContent).toBe("Too long: at most 4,000 characters.");
});

it("shows the server's refusal of the text under the box", async () => {
  await show();
  await type(field("Post"), "hello");
  await click(button("Send"));
  expect(postToTopic).toHaveBeenCalled();
  expect(error()?.textContent).toBe("The text holds a control character.");
  expect(box().contains(error())).toBe(false);
  expect(box().classList.contains("border-err")).toBe(true);
  expect(field("Post").value).toBe("hello");
});

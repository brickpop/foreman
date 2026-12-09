import type { ImageSource } from "../api/client";

// The CEO drops or pastes an image on a Session or a topic's composer
// (wiki/product/features/sessions.md, topics.md#the-composer). The server saves it in the
// project's files/inbox, and its path is typed where the cursor is. This file holds the checks
// made before sending, their sentences (the server's own), and the function that writes the path.

/** The largest image, in bytes: 5 MB (the CEO, 2026-12-09). */
export const maxImageBytes = 5 * 1024 * 1024;

/** The browser types an image may have. An empty type is left to the server, which checks the
 * content. */
const imageTypes = ["image/png", "image/jpeg", "image/gif", "image/webp", "image/svg+xml"];

/** How a refusal names the file, as the server does: a browser names a pasted image `image.png`,
 * a name the CEO never chose, and a paste may hold a file that is no image. */
export const imageName = (file: File, source: ImageSource) =>
  source === "paste" ? "The pasted file" : file.name || "The dropped file";

export const imageSentences = {
  tooMany: "You can add one image at a time.",
  tooLarge: (name: string) =>
    `${name} is too big: the limit is ${maxImageBytes / 1024 / 1024} MB per image.`,
  notAnImage: (name: string) => `${name} isn't a PNG, JPEG, GIF, WebP or SVG image.`,
  noAnswer: "The image wasn't added: Foreman didn't answer. Try again.",
  cantType: "The image was saved in the inbox, but its path can't be typed here.",
};

/** Why the files (one at least) can't be sent, checked before sending: the count, then the size,
 * then the type. Undefined when the one file may go. */
export function imageRefusal(files: File[], source: ImageSource): string | undefined {
  if (files.length > 1) return imageSentences.tooMany;
  const [file] = files;
  const name = imageName(file, source);
  if (file.size > maxImageBytes) return imageSentences.tooLarge(name);
  if (file.type !== "" && !imageTypes.includes(file.type)) return imageSentences.notAnImage(name);
  return undefined;
}

/** A control character (Unicode's Cc: C0, DEL and C1): typed into a terminal, one could end the
 * bracketed paste or submit the prompt. */
const control = /\p{Cc}/u;

/** The text typed for a saved path: no quotes, a `\` before every character outside
 * `A–Z a–z 0–9 / . _ -`, one space before and one after, never a newline. Claude Code attaches
 * a pasted path written so, apostrophes, spaces and non-ASCII included, where a single-quoted one
 * with a `'` stays text (Backy's probes, 2026-12-09); the leading space keeps it from starting
 * with `/`. Undefined when a path holds a control character: nothing is typed then.
 * The one place the escaping lives. */
export function pathText(path: string): string | undefined {
  if (control.test(path)) return undefined;
  return ` ${path.replace(/[^A-Za-z0-9/._-]/gu, "\\$&")} `;
}

/** Text put into a text box's value at the selection, without doubling a space: its leading space
 * goes after a space (kept at the start, so Line, typed as keys, never starts with `/`), its
 * trailing one before a space. Gives the new value and where the cursor goes. */
export function insertAt(
  value: string,
  start: number,
  end: number,
  text: string,
): { value: string; caret: number } {
  const before = value.slice(0, start);
  const after = value.slice(end);
  const lead = /\s$/.test(before) ? text.trimStart() : text;
  const body = /^\s/.test(after) ? lead.trimEnd() : lead;
  return { value: before + body + after, caret: before.length + body.length };
}

/** Whether a drag carries files (not a card, not text). */
export const carriesFiles = (data: DataTransfer | null) => data?.types.includes("Files") ?? false;

/** Stops a file dropped anywhere Foreman takes none from opening in the tab, leaving Foreman and
 * its unsent drafts. A target takes its drop first (it cancels the event); card drags and text
 * dragged into inputs carry no files, so they work as before. Returns the cleanup. */
export function refuseStrayFileDrops(win: Window): () => void {
  const refuse = (e: DragEvent) => {
    if (e.defaultPrevented || !carriesFiles(e.dataTransfer)) return;
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = "none";
  };
  win.addEventListener("dragover", refuse);
  win.addEventListener("drop", refuse);
  return () => {
    win.removeEventListener("dragover", refuse);
    win.removeEventListener("drop", refuse);
  };
}

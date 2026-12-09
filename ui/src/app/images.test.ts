// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import {
  imageRefusal,
  imageSentences,
  insertAt,
  maxImageBytes,
  pathText,
  refuseStrayFileDrops,
} from "./images";

/** A file of that size, without allocating it. */
function file(name: string, type: string, size = 10): File {
  const f = new File(["x"], name, { type });
  Object.defineProperty(f, "size", { value: size });
  return f;
}

describe("imageRefusal", () => {
  it("lets one image of the limit or under go", () => {
    expect(imageRefusal([file("a.png", "image/png", maxImageBytes)], "drop")).toBeUndefined();
    for (const type of ["image/jpeg", "image/gif", "image/webp", "image/svg+xml"])
      expect(imageRefusal([file("a", type)], "drop")).toBeUndefined();
  });

  it("refuses more than one file first, then the size, then the type", () => {
    const big = file("big.pdf", "application/pdf", maxImageBytes + 1);
    expect(imageRefusal([big, big], "drop")).toBe(imageSentences.tooMany);
    expect(imageRefusal([big], "drop")).toBe("big.pdf is too big: the limit is 5 MB per image.");
    expect(imageRefusal([file("notes.pdf", "application/pdf")], "drop")).toBe(
      "notes.pdf isn't a PNG, JPEG, GIF, WebP or SVG image.",
    );
  });

  it("leaves a file the browser gives no type to the server", () => {
    expect(imageRefusal([file("shot.heic", "")], "drop")).toBeUndefined();
  });

  it("names a drop with no name the dropped file", () => {
    expect(imageRefusal([file("", "application/pdf")], "drop")).toBe(
      "The dropped file isn't a PNG, JPEG, GIF, WebP or SVG image.",
    );
  });

  it("names a paste the pasted file, whatever the browser called it", () => {
    expect(imageRefusal([file("image.png", "image/png", maxImageBytes + 1)], "paste")).toBe(
      "The pasted file is too big: the limit is 5 MB per image.",
    );
    expect(imageRefusal([file("notes.pdf", "application/pdf")], "paste")).toBe(
      "The pasted file isn't a PNG, JPEG, GIF, WebP or SVG image.",
    );
  });
});

describe("pathText", () => {
  it("types the path unquoted, a space before and after", () => {
    expect(pathText("/home/ceo/inbox/shot.png")).toBe(" /home/ceo/inbox/shot.png ");
  });

  it("escapes a folder's space and ' with a backslash", () => {
    expect(pathText("/Users/Mary O'Brien/foreman/inbox/shot-1_a.png")).toBe(
      " /Users/Mary\\ O\\'Brien/foreman/inbox/shot-1_a.png ",
    );
  });

  it("escapes every character past A–Z a–z 0–9 / . _ -, a backslash too", () => {
    expect(pathText("/in/a\\b$c(d)é😀.png")).toBe(" /in/a\\\\b\\$c\\(d\\)\\é\\😀.png ");
  });

  it("never starts with /, a slash command at an empty prompt", () => {
    expect(pathText("/x.png")?.startsWith("/")).toBe(false);
  });

  it("types nothing for a path with a control character", () => {
    for (const bad of ["\x1b[201~", "\n", "\r", "\t", "\x00", "\x7f", "\x9b"])
      expect(pathText(`/inbox/a${bad}b.png`), JSON.stringify(bad)).toBeUndefined();
  });
});

describe("insertAt", () => {
  const text = " /a.png ";

  it("puts the text at the cursor, the cursor after it", () => {
    expect(insertAt("see this", 4, 4, text)).toEqual({ value: "see /a.png this", caret: 11 });
  });

  it("replaces the selection", () => {
    expect(insertAt("see X now", 4, 6, text).value).toBe("see /a.png now");
  });

  it("keeps the space before it, at the start too, and drops it after a space", () => {
    expect(insertAt("see", 3, 3, text)).toEqual({ value: "see /a.png ", caret: 11 });
    // Line is typed as keys: it never starts with /, a slash command at an empty prompt.
    expect(insertAt("", 0, 0, text)).toEqual({ value: " /a.png ", caret: 8 });
    expect(insertAt("see ", 4, 4, text).value).toBe("see /a.png ");
    expect(insertAt("a\nb", 2, 2, text).value).toBe("a\n/a.png b");
  });

  it("adds no second space when one follows", () => {
    expect(insertAt("a  b", 1, 1, text)).toEqual({ value: "a /a.png  b", caret: 8 });
    expect(insertAt("a\nb", 1, 1, text).value).toBe("a /a.png\nb");
  });
});

describe("refuseStrayFileDrops", () => {
  /** A drag event carrying those types, as the browser sends it. */
  function drag(kind: "dragover" | "drop", types: string[]): DragEvent {
    const e = new Event(kind, { bubbles: true, cancelable: true }) as DragEvent;
    const data = { types, dropEffect: "copy" };
    Object.defineProperty(e, "dataTransfer", { value: data });
    return e;
  }

  it("cancels a file dragged or dropped where no target took it", () => {
    const stop = refuseStrayFileDrops(window);
    for (const kind of ["dragover", "drop"] as const) {
      const e = drag(kind, ["Files"]);
      document.body.dispatchEvent(e);
      expect(e.defaultPrevented, kind).toBe(true);
      expect(e.dataTransfer?.dropEffect).toBe("none");
    }
    stop();
    const after = drag("drop", ["Files"]);
    document.body.dispatchEvent(after);
    expect(after.defaultPrevented).toBe(false);
  });

  it("leaves card drags and text alone", () => {
    const stop = refuseStrayFileDrops(window);
    for (const types of [["text/plain"], ["application/x-card"]]) {
      const e = drag("drop", types);
      document.body.dispatchEvent(e);
      expect(e.defaultPrevented).toBe(false);
    }
    stop();
  });

  it("leaves a target's drop effect as the target set it", () => {
    const stop = refuseStrayFileDrops(window);
    const e = drag("dragover", ["Files"]);
    e.preventDefault(); // the target took it
    document.body.dispatchEvent(e);
    expect(e.dataTransfer?.dropEffect).toBe("copy");
    stop();
  });
});

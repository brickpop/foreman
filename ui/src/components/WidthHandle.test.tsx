// @vitest-environment happy-dom
import { act } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { storedWidth, type Widths } from "../app/widths";
import { render } from "../test/dom";
import { WidthHandle } from "./WidthHandle";

// A dragged edge, by the keyboard: 16px a key, toward the panel's outside widening it, within its
// bounds, kept in this browser.

const widths: Widths = { min: 460, max: 900, start: 460, key: "test.width" };

afterEach(() => localStorage.clear());

async function handle(side: "left" | "right", width: number) {
  const set: number[] = [];
  const kept: number[] = [];
  await render(
    <WidthHandle
      widths={widths}
      width={width}
      max={600}
      side={side}
      label="The width"
      onWidth={(px) => set.push(px)}
      onKept={(px) => kept.push(px)}
    />,
  );
  const edge = document.querySelector<HTMLElement>('[role="separator"]');
  if (!edge) throw new Error("no handle");
  const press = (key: string) =>
    act(() => {
      edge.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
    });
  return { edge, set, kept, press };
}

describe("a width's handle", () => {
  it("widens a sheet on the right as its left edge moves left, and keeps the width", async () => {
    const { edge, set, kept, press } = await handle("left", 500);
    expect(edge.getAttribute("aria-valuenow")).toBe("500");
    expect(edge.getAttribute("aria-valuemin")).toBe("460");
    expect(edge.getAttribute("aria-valuemax")).toBe("600");
    await press("ArrowLeft");
    await press("ArrowRight");
    expect(set).toEqual([516, 484]);
    expect(storedWidth(widths)).toBe(484);
    // Each move ends there: the page hears of each width kept (the Board brings its card out).
    expect(kept).toEqual([516, 484]);
  });

  it("widens a panel on the left as its right edge moves right", async () => {
    const { set, press } = await handle("right", 500);
    await press("ArrowRight");
    expect(set).toEqual([516]);
  });

  it("stays within its bounds: its narrowest, and the widest the window allows", async () => {
    const narrow = await handle("left", 460);
    await narrow.press("ArrowRight");
    expect(narrow.set).toEqual([460]);
    document.body.replaceChildren();
    const wide = await handle("left", 596);
    await wide.press("ArrowLeft");
    expect(wide.set).toEqual([600]);
  });
});

describe("a width's handle, dragged", () => {
  it("widens a sheet by as much as its left edge moves left, kept once let go", async () => {
    // happy-dom has no pointer capture: what the browser does with it doesn't matter here.
    HTMLElement.prototype.setPointerCapture ??= () => {};
    const { edge, set, kept } = await handle("left", 500);
    const pointer = (type: string, clientX: number) =>
      act(() => {
        edge.dispatchEvent(new PointerEvent(type, { clientX, pointerId: 1, bubbles: true }));
      });
    await pointer("pointerdown", 800);
    await pointer("pointermove", 760);
    expect(set).toEqual([540]);
    expect(kept).toEqual([]);
    expect(storedWidth(widths)).toBe(460);
    await pointer("lostpointercapture", 760);
    expect(kept).toEqual([540]);
    expect(storedWidth(widths)).toBe(540);
  });
});

describe("a stored width", () => {
  it("starts at its start, and comes back within its bounds", () => {
    expect(storedWidth(widths)).toBe(460);
    localStorage.setItem(widths.key, "wide");
    expect(storedWidth(widths)).toBe(460);
    localStorage.setItem(widths.key, "700");
    expect(storedWidth(widths)).toBe(700);
    localStorage.setItem(widths.key, "5000");
    expect(storedWidth(widths)).toBe(900);
  });
});

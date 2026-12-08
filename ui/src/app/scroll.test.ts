// @vitest-environment happy-dom
import { expect, it } from "vitest";
import { scrollingParent, scrollWithin } from "./scroll";

// A list of 400px shown from 100px down the window, scrolled 50px; the item 50px tall.
function list(itemTop: number) {
  let top = 50;
  const box = { top: 100, bottom: 500 } as DOMRect;
  const item = { top: itemTop, bottom: itemTop + 50, height: 50 } as DOMRect;
  const el = { getBoundingClientRect: () => item } as Element;
  const scroller = {
    getBoundingClientRect: () => box,
    clientHeight: 400,
    get scrollTop() {
      return top;
    },
    set scrollTop(v: number) {
      top = v;
    },
  } as unknown as Element;
  return { el, scroller, top: () => top };
}

it("scrolls the list alone to put an item at its top, in its middle, or just in view", () => {
  const at = (itemTop: number, place: Parameters<typeof scrollWithin>[2]) => {
    const l = list(itemTop);
    scrollWithin(l.scroller, l.el, place);
    return l.top();
  };
  expect(at(700, "start")).toBe(650);
  expect(at(700, "center")).toBe(475);
  // Nearest: below the view, just enough to show it; above, to its top; in view, no move.
  expect(at(700, "nearest")).toBe(300);
  expect(at(40, "nearest")).toBe(-10);
  expect(at(200, "nearest")).toBe(50);
});

it("finds the ancestor that scrolls", () => {
  const outer = document.body.appendChild(document.createElement("div"));
  outer.style.overflowY = "auto";
  const inner = outer.appendChild(document.createElement("p"));
  const button = inner.appendChild(document.createElement("button"));
  expect(scrollingParent(button)).toBe(outer);
  outer.remove();
});

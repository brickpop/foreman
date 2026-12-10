import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach } from "vitest";

// What a DOM test (one starting with `// @vitest-environment happy-dom`) does as the CEO does:
// render a component, find a field by its label or a button by its name, type, click. Each
// step runs inside React's act(), so the screen is up to date after it.

// Tells React it runs under a test that wraps updates in act().
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: Root[] = [];

afterEach(async () => {
  for (const root of roots.splice(0)) await act(async () => root.unmount());
  document.body.replaceChildren();
});

/** Renders ui into the page; rerender renders it again with new props, as a parent would. */
export async function render(
  ui: ReactNode,
): Promise<{ rerender: (next: ReactNode) => Promise<void> }> {
  const host = document.body.appendChild(document.createElement("div"));
  const root = createRoot(host);
  roots.push(root);
  await act(async () => root.render(ui));
  await settle();
  return {
    rerender: async (next) => {
      await act(async () => root.render(next));
      await settle();
    },
  };
}

/** The control a label names: by its <label>, else its aria-label. */
export function field(label: string): HTMLInputElement {
  for (const l of document.querySelectorAll("label")) {
    if (l.textContent?.trim() === label && l.htmlFor) {
      const el = document.getElementById(l.htmlFor);
      if (el) return el as HTMLInputElement;
    }
  }
  const named = document.querySelector(`[aria-label="${label}"]`);
  if (named) return named as HTMLInputElement;
  throw new Error(`No field labelled "${label}"`);
}

/** The button with that name: its text or its aria-label. */
export function button(name: string): HTMLButtonElement {
  for (const b of document.querySelectorAll("button")) {
    if (b.textContent?.trim() === name || b.getAttribute("aria-label") === name) return b;
  }
  throw new Error(`No button named "${name}"`);
}

/** The buttons showing that text. */
export function buttons(text: string): HTMLButtonElement[] {
  return [...document.querySelectorAll("button")].filter((b) => b.textContent?.trim() === text);
}

/** The text of the alert shown (role="alert"), if any. */
export function alertText(): string | undefined {
  return document.querySelector("[role=alert]")?.textContent ?? undefined;
}

/** Types text into an input or a textarea, as a person replacing what it held. */
export async function type(
  input: HTMLInputElement | HTMLTextAreaElement,
  text: string,
): Promise<void> {
  // React tracks the value it set: the native setter makes this one count as typed.
  const proto =
    input instanceof HTMLTextAreaElement
      ? HTMLTextAreaElement.prototype
      : HTMLInputElement.prototype;
  const setValue = Object.getOwnPropertyDescriptor(proto, "value")?.set;
  await act(async () => {
    setValue?.call(input, text);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await settle();
}

/** Clicks an element, then waits for what it started (a request, its result) to show. */
export async function click(el: HTMLElement, keys?: MouseEventInit): Promise<void> {
  await act(async () => {
    if (keys) el.dispatchEvent(new MouseEvent("click", { bubbles: true, ...keys }));
    else el.click();
  });
  await settle();
}

/** Lets pending promises and timers run (TanStack Query notifies on the next tick). */
async function settle(): Promise<void> {
  for (let i = 0; i < 3; i++) await act(async () => new Promise((r) => setTimeout(r, 0)));
}

const positioned = /(^|\s)(relative|absolute|fixed|sticky)(\s|$)/;
const scrolls = /(^|\s)overflow(-[xy])?-(auto|scroll|hidden|clip)(\s|$)/;

/** The absolutely placed elements under root (an sr-only label, say) that escape the scroller
 * they sit in: their containing block, the nearest positioned ancestor, lies above that scroller,
 * under root or above it, so they count in an outer box's overflow and can make it scroll (the
 * CEO's double scrollbar, 2026-12-09). Every scroll area is positioned, so none should. happy-dom has no layout: it reads the
 * classes, base ones only (a `max-[760px]:` variant is left out). */
export function escapingScrollers(root: Element): Element[] {
  const base = (el: Element) => [...el.classList].filter((c) => !c.includes(":")).join(" ");
  return [...root.querySelectorAll(".sr-only, .absolute")].filter((el) => {
    let passed = false;
    for (let a = el.parentElement; a && a !== root.parentElement; a = a.parentElement) {
      const cls = base(a);
      if (positioned.test(cls)) return passed;
      if (scrolls.test(cls)) passed = true;
    }
    // No positioned ancestor at all: past a scroller, it escapes to the page itself.
    return passed;
  });
}

/** A Tailwind spacing class's pixels on an element (`pl-7` is 28), 0 without one. It reads
 * spacing-scale classes only (number × 4): happy-dom has no layout, and an arbitrary value such as
 * `w-[10px]` gives NaN. */
export function spacing(el: Element | null | undefined, prefix: string): number {
  const c = [...(el?.classList ?? [])].find((k) => k.startsWith(`${prefix}-`));
  return c ? Number(c.slice(prefix.length + 1)) * 4 : 0;
}

/** Where a side list row's title starts, in pixels: the row's padding, its RowDot column's width
 * and room, the row's gap (Inbox and Topics rows; ShowMore starts there too). */
export function titleStart(row: Element | null | undefined): number {
  const dot = row?.firstElementChild;
  return spacing(row, "px") + spacing(dot, "w") + spacing(dot, "mr") + spacing(row, "gap");
}

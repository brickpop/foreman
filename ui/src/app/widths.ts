import { useSyncExternalStore } from "react";
import { railWidth } from "./rail";

// A width the CEO sets by dragging an edge (components/WidthHandle): the side panel's, the Board's
// card sheet's. Each has its bounds and is kept in this browser under its own key.

export type Widths = {
  min: number;
  /** The widest in any window; a narrower window holds it narrower (widest). */
  max: number;
  /** Before the CEO sets one. */
  start: number;
  /** Where this browser keeps it. */
  key: string;
};

/** What the page beside a dragged width keeps at least, the rail aside (Dessy, 2026-11-28). */
const pageRoom = 480;

/** The widest it goes in a window this wide: the page keeps 480px at least, the rail aside;
 * never under its narrowest. */
export function widest(w: Widths, windowWidth: number): number {
  return Math.max(w.min, Math.min(w.max, windowWidth - railWidth - pageRoom));
}

/** A width from a drag or a stored value: within the bounds (up to `max`), the start width when
 * it isn't a number (nothing stored, or something else). */
export function within(w: Widths, px: number | string | null, max = w.max): number {
  const n = typeof px === "string" ? Number.parseFloat(px) : px;
  if (n === null || !Number.isFinite(n)) return Math.min(w.start, max);
  return Math.round(Math.min(max, Math.max(w.min, n)));
}

/** The width kept in this browser. */
export function storedWidth(w: Widths): number {
  try {
    return within(w, localStorage.getItem(w.key));
  } catch {
    return w.start; // Storage blocked: the start width.
  }
}

/** Keeps the width the CEO set, for the next page and the next visit. */
export function keepWidth(w: Widths, px: number) {
  try {
    localStorage.setItem(w.key, String(px));
  } catch {
    // Storage blocked: the start width next time.
  }
}

/** The window's width, followed as it changes. */
export function useWindowWidth(): number {
  return useSyncExternalStore(
    (changed) => {
      window.addEventListener("resize", changed);
      return () => window.removeEventListener("resize", changed);
    },
    () => window.innerWidth,
  );
}

// Each width as set while the app runs, by its key: one store, so only what draws a width
// re-renders as it is dragged (the Board's room and its sheet, not every card).
const now = new Map<string, number>();
const listeners = new Set<() => void>();

/** The width set now, else the one kept in this browser. */
function current(w: Widths): number {
  let px = now.get(w.key);
  if (px === undefined) {
    px = storedWidth(w);
    now.set(w.key, px);
  }
  return px;
}

function setCurrent(w: Widths, px: number) {
  now.set(w.key, px);
  for (const l of listeners) l();
}

/** A dragged width as shown now in a window this wide: the one set, held to what the window
 * allows (the one set kept for a wider window). */
export function shownWidth(w: Widths, windowWidth: number): number {
  return Math.min(current(w), widest(w, windowWidth));
}

/** A dragged width as shown now, followed as it is dragged and as the window changes, and how to
 * set it. */
export function useDraggedWidth(w: Widths): {
  width: number;
  max: number;
  setWidth: (px: number) => void;
} {
  const set = useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => current(w),
  );
  const max = widest(w, useWindowWidth());
  return { width: Math.min(set, max), max, setWidth: (px) => setCurrent(w, px) };
}

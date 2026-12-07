import { useParams, useSearch } from "@tanstack/react-router";
import { useSyncExternalStore } from "react";
import { inboxPicked } from "./inbox";
import type { Section } from "./project";
import { railWidth } from "./rail";
import { narrowQuery } from "./screen";

// The side panel beside the rail (wiki/product/features/app-shell.md#the-side-panel):
// the Wiki's and the Repos' file trees, the Inbox's and Topics' lists. Always shown beside the page; under
// 760px it opens over the page once asked for, one state for all.

/** The panel's element id, for the controls that open it (aria-controls). */
export const sidePanelId = "side-panel";
/** The narrow screens' toggle's id: the focus comes back to it as the panel closes. */
export const sidePanelToggleId = "side-panel-toggle";
const listeners = new Set<() => void>();
const notify = () => {
  for (const l of listeners) l();
};
// One object, replaced on each change, so a change of any part re-renders.
// - open: opened over the page (under 760px), where it shows only once asked for.
// - touched: opened or closed since the page loaded (the Inbox and Topics open with their list
//   until then).
// - narrow: the window under 760px now, followed as it crosses the line.
let state = { open: false, touched: false, narrow: false };
if (typeof window !== "undefined") {
  const narrow = window.matchMedia(narrowQuery);
  state.narrow = narrow.matches;
  narrow.addEventListener("change", (e) => {
    state = { ...state, narrow: e.matches };
    notify();
  });
}

function setOpen(next: boolean) {
  state = { ...state, open: next, touched: true };
  notify();
}

export type SidePanel = {
  /** Whether it shows on this section now. */
  shown: boolean;
  /** Whether it can't be closed now (pinned). */
  pinned: boolean;
  setOpen: (open: boolean) => void;
};

export function useSidePanel(section: Section | undefined): SidePanel {
  const now = useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => state,
  );
  const params = useParams({ strict: false });
  const search: { request?: string; topic?: string } = useSearch({ strict: false });
  const fixed = pinned(section, now.narrow);
  // Over the page, the Inbox and Topics open with their list until the CEO closes the panel or
  // picks something, as nothing else is on the page then.
  const picked =
    section === "inbox" ? inboxPicked({ ...params, ...search }) : search.topic !== undefined;
  const covering =
    now.narrow && (section === "inbox" || section === "topics") && !now.touched && !picked;
  const shown = fixed || covering || (now.open && hasPanel(section));
  return { shown, pinned: fixed, setOpen };
}

/** Whether the panel always shows and can't be closed: on Wiki, Repos, the Inbox and Topics,
 * whose rail icons only go to their section (the CEO, 2026-11-28). Not over the page
 * (under 760px), where it would hide the page and the menu button for good. */
export function pinned(section: Section | undefined, narrow: boolean): boolean {
  return hasPanel(section) && !narrow;
}

/** The sections with a panel. */
export function hasPanel(section: Section | undefined): boolean {
  return section === "wiki" || section === "repos" || section === "inbox" || section === "topics";
}

/** The panel's width bounds, in px (the CEO, 2026-11-28): dragged within them, one width for
 * every section's panel, remembered in this browser. */
export const panelWidths = { min: 180, max: 560, start: 260 };

const widthKey = "foreman.sidePanelWidth";

/** The widest the panel goes in a window this wide: the page beside it keeps 480px at least,
 * the rail aside (Dessy, 2026-11-28); never under the narrowest. */
export function widestPanel(windowWidth: number): number {
  return Math.max(panelWidths.min, Math.min(panelWidths.max, windowWidth - railWidth - 480));
}

/** A width for the panel, from a drag or a stored value: within the bounds (up to `max`), the
 * start width when it isn't a number (nothing stored, or something else). */
export function panelWidth(px: number | string | null, max = panelWidths.max): number {
  const n = typeof px === "string" ? Number.parseFloat(px) : px;
  if (n === null || !Number.isFinite(n)) return Math.min(panelWidths.start, max);
  return Math.round(Math.min(max, Math.max(panelWidths.min, n)));
}

/** The width kept in this browser. */
export function storedWidth(): number {
  try {
    return panelWidth(localStorage.getItem(widthKey));
  } catch {
    return panelWidths.start; // Storage blocked: the start width.
  }
}

/** Keeps the width the CEO set, for the next page and the next visit. */
export function keepWidth(px: number) {
  try {
    localStorage.setItem(widthKey, String(px));
  } catch {
    // Storage blocked: the start width next time.
  }
}

/** A click that opens a link elsewhere (a new tab or window, a download) and leaves this page as
 * it is, as the router's links do: a pick that does so doesn't close the panel either. */
export function isNewTabClick(e: {
  button: number;
  metaKey: boolean;
  ctrlKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
}): boolean {
  return e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey;
}

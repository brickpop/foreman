import { useParams, useSearch } from "@tanstack/react-router";
import { useSyncExternalStore } from "react";
import { inboxPicked } from "./inbox";
import type { Section } from "./project";
import { railWidth } from "./rail";
import { narrowQuery } from "./screen";

// The side panel beside the rail (wiki/product/features/app-shell.md#the-side-panel):
// the Wiki's and the Repos' file trees, the Inbox's list. Open or closed, one state for all,
// remembered in this browser (under 760px, shown only once asked for).

const key = "foreman.sidePanel";

/** The panel's element id, for the controls that open it (aria-controls). */
export const sidePanelId = "side-panel";
/** The narrow screens' toggle's id: the focus comes back to it as the panel closes. */
export const sidePanelToggleId = "side-panel-toggle";
const listeners = new Set<() => void>();
const notify = () => {
  for (const l of listeners) l();
};
// One object, replaced on each change, so a change of any part re-renders.
// - open: as stored.
// - touched: opened or closed since the page loaded. Under 760px the panel covers the
//   page, so it shows only once asked for, never on its own at a load.
// - narrow: the window under 760px now, followed as it crosses the line.
let state = { open: stored(), touched: false, narrow: false };
if (typeof window !== "undefined") {
  const narrow = window.matchMedia(narrowQuery);
  state.narrow = narrow.matches;
  narrow.addEventListener("change", (e) => {
    state = { ...state, narrow: e.matches };
    notify();
  });
}

function stored(): boolean {
  try {
    return localStorage.getItem(key) !== "closed";
  } catch {
    return true; // Storage blocked: open, as on a first visit.
  }
}

function setOpen(next: boolean) {
  state = { ...state, open: next, touched: true };
  try {
    localStorage.setItem(key, next ? "open" : "closed");
  } catch {
    // Storage blocked: it holds until the page reloads.
  }
  notify();
}

export type SidePanel = {
  /** Whether it shows on this section now. */
  shown: boolean;
  /** Whether it can't be closed now (pinned). */
  pinned: boolean;
  /** Open or closed, as stored: what the other sections' clicks leave alone. */
  open: boolean;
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
  const search: { request?: string } = useSearch({ strict: false });
  const fixed = pinned(section, now.narrow);
  // Over the page, the Inbox opens with its list until the CEO closes the panel or picks an
  // entry, as nothing else is on the page then.
  const covering =
    now.narrow && section === "inbox" && !now.touched && !inboxPicked({ ...params, ...search });
  const shown =
    fixed || covering || (now.open && hasPanel(section) && (now.touched || !now.narrow));
  return { shown, pinned: fixed, open: now.open, setOpen };
}

/** Whether the panel shows whatever was stored, and can't be closed: on the Inbox, its list
 * living there only (the CEO, 2026-11-28), an entry picked or not. Not over the page (under
 * 760px), where it would hide the page and the menu button for good. */
export function pinned(section: Section | undefined, narrow: boolean): boolean {
  return section === "inbox" && !narrow;
}

/** The sections with a panel. */
export function hasPanel(section: Section | undefined): boolean {
  return section === "wiki" || section === "repos" || section === "inbox";
}

/** The sections whose rail icon also opens and closes the panel. Not the Inbox: its panel
 * always shows, and its icon only goes to it (the CEO, 2026-11-28). */
export function togglesPanel(section: Section | undefined): boolean {
  return section === "wiki" || section === "repos";
}

/** What a click on a rail icon does, given whether the panel shows: Wiki or Repos from
 * another section opens it with its panel; clicked again there, it opens or closes the panel
 * and stays on the page (a wiki entry or a repo's file stays open). The other icons, the
 * Inbox's included, go to their section and leave the panel as it was (open: undefined). */
export function railClick(
  target: Section,
  here: Section | undefined,
  shown: boolean,
): { navigate: boolean; open?: boolean } {
  if (!togglesPanel(target)) return { navigate: true };
  if (target === here) return { navigate: false, open: !shown };
  return { navigate: true, open: true };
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

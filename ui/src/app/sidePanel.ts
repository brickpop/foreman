import { useSyncExternalStore } from "react";
import type { Section } from "./project";
import { narrowQuery } from "./screen";

// The side panel beside the rail (wiki/product/features/app-shell.md#the-side-panel):
// the Wiki's and the Repos' file trees. Open or closed, one state for both,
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
  const shown = now.open && hasPanel(section) && (now.touched || !now.narrow);
  return { shown, open: now.open, setOpen };
}

/** The sections with a panel. */
export function hasPanel(section: Section | undefined): boolean {
  return section === "wiki" || section === "repos";
}

/** What a click on a rail icon does, given whether the panel shows: Wiki or Repos from
 * another section opens it with its panel; clicked again there, it opens or closes the
 * panel and stays on the page (a wiki entry or a repo's file stays open). The other
 * icons leave the panel as it was (open: undefined). */
export function railClick(
  target: Section,
  here: Section | undefined,
  shown: boolean,
): { navigate: boolean; open?: boolean } {
  if (!hasPanel(target)) return { navigate: true };
  if (target === here) return { navigate: false, open: !shown };
  return { navigate: true, open: true };
}

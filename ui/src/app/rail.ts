import type { Instance, Project, Request } from "../api/client";
import { openRequests } from "./inbox";
import { projectName } from "./model";
import { type Section, sections } from "./project";
import { deploymentStatus, foremanKeys, isMac } from "./sessions";
import type { Accent } from "./theme";

// What the rail and the project switcher show (wiki/product/features/app-shell.md#the-rail):
// each project's needs-you count and busy status, the one mark each place shows, and the keys
// that switch projects.

/** The rail's width, in px (the CEO, 2026-11-28): the grid's first column, and what the side
 * panel and the rail's menus are placed by. */
export const railWidth = 56;

/** The width of each rail item, centered in the rail. */
export const railItemWidth = 40;

export type RailProject = {
  id: string;
  /** How it shows (projectName). */
  name: string;
  /** What waits on the CEO there: its open requests, reviews included (its Inbox's count). */
  inbox: number;
  /** Its code repos agents can't use here (not on this machine yet, moved…): its Repos
   * icon's badge. */
  unavailable: number;
  /** Its team's status while it is busy (its liveliest agent's: awaiting, running,
   * starting, queued); none at rest. */
  busy?: string;
};

export type RailModel = {
  /** The visible projects, in the order given (by name). */
  projects: RailProject[];
  /** The hidden ones: in the rail's footer menu, and last in the project switcher. */
  hidden: RailProject[];
};

const busy = ["awaiting", "running", "starting", "queued"];

/** Every project's counts, from the projects (sorted by name), instances and requests. */
export function railModel(
  projects: Project[],
  instances: Instance[],
  requests: Request[],
): RailModel {
  const row = (p: Project): RailProject => {
    const on = instances.filter((i) => i.deploymentId.split("@")[1] === p.id);
    const status = deploymentStatus(on);
    return {
      id: p.id,
      name: projectName([p], p.id),
      inbox: openRequests(requests, p.id).length,
      unavailable: p.repos.filter((r) => r.problem).length,
      ...(on.length > 0 && busy.includes(status) && { busy: status }),
    };
  };
  return {
    projects: projects.filter((p) => !p.hidden).map(row),
    hidden: projects.filter((p) => p.hidden).map(row),
  };
}

/** A badge counts what needs the CEO: open requests, or with `repos` the repos agents
 * can't use; a status is a busy dot; `unread` is Topics' dot, with no count (only the Inbox
 * means "needs you"). */
export type Mark =
  | { count: number; repos?: true }
  | { status: string }
  | { unread: true }
  | undefined;

/** Where a project's box (or its row in More projects) opens: its Inbox while its badge counts
 * something needing the CEO (the CEO, 2026-11-30), else its Session. */
export function landingOf(
  p: RailProject,
): "/projects/$project/inbox" | "/projects/$project/session" {
  return p.inbox > 0 ? "/projects/$project/inbox" : "/projects/$project/session";
}

/** A project's one mark: the needs-you badge wins over the busy dot. */
export function markOf(p: RailProject): Mark {
  if (p.inbox > 0) return { count: p.inbox };
  if (p.busy) return { status: p.busy };
  return undefined;
}

/** The More projects menu's one mark: the total badge if any hidden project needs the
 * CEO, else the first busy one's dot. */
export function groupMark(projects: RailProject[]): Mark {
  const count = projects.reduce((n, p) => n + p.inbox, 0);
  if (count > 0) return { count };
  const first = projects.find((p) => p.busy);
  return first?.busy ? { status: first.busy } : undefined;
}

/** A project's box in the rail: 2 initials of how it shows, the first letters of its first
 * two words (split on spaces, "-", "_", "."), or the first two letters of its only word.
 * Letters and digits only; with none, the id's first two. */
export function projectInitials(name: string, id: string): string {
  const words = name
    .split(/[\s\-_.]+/)
    .map((w) => w.replace(/[^\p{L}\p{N}]/gu, ""))
    .filter(Boolean);
  // Each letter uppercased on its own, keeping one ("ß" uppercases to "SS").
  const letters = (w: string, n: number) =>
    Array.from(w)
      .slice(0, n)
      .map((c) => Array.from(c.toUpperCase())[0])
      .join("");
  if (words.length > 1) return letters(words[0], 1) + letters(words[1], 1);
  // One word gives its first two letters (the CEO, 2026-11-29).
  return letters(words[0] ?? id.replace(/[^\p{L}\p{N}]/gu, ""), 2);
}

/** The boxes' hues, fixed: never amber, which marks what needs the CEO. */
export const projectHues: readonly Accent[] = ["blue", "green", "purple", "teal", "orange", "pink"];

/** A project's or an agent's hue, the same every time: its id hashed (FNV-1a) onto the hues
 * (a project's six, or those given). */
export function hueOf(id: string, hues: readonly Accent[] = projectHues): Accent {
  let h = 0x811c9dc5;
  for (const byte of new TextEncoder().encode(id)) h = Math.imul(h ^ byte, 0x01000193);
  return hues[(h >>> 0) % hues.length];
}

/** A badge's text: the count, capped at 9+. */
export function badgeText(count: number): string {
  return count > 9 ? "9+" : String(count);
}

/** A needs-you count in words: "3 requests need you". */
function needsYou(count: number): string {
  return `${count} ${count === 1 ? "request needs" : "requests need"} you`;
}

/** A mark in words, e.g. "3 requests need you", "2 repos aren't available", "running",
 * "unread posts". */
export function markWords(mark: NonNullable<Mark>): string {
  if ("status" in mark) return mark.status;
  if ("unread" in mark) return "unread posts";
  return mark.repos ? unavailable(mark.count) : needsYou(mark.count);
}

/** Repos agents can't use, in words: "1 repo isn't available". */
export function unavailable(count: number): string {
  return `${count} ${count === 1 ? "repo isn't" : "repos aren't"} available`;
}

/** What a screen reader hears after an item's name, e.g. ". 3 requests need you". */
export function markLabel(mark: Mark): string {
  return mark ? `. ${markWords(mark)}` : "";
}

/** A rail item's tooltip: its name, then its mark, e.g. "Acme Web · 3 requests need you". */
export function railTip(name: string, mark: Mark): string {
  return mark ? `${name} · ${markWords(mark)}` : name;
}

/** The project `step` (1 next, -1 previous) moves to from `open`, by name among the
 * visible ones, round the ends. From a hidden project or none, the first visible one. */
export function cycle(
  model: RailModel,
  open: string | undefined,
  step: 1 | -1,
): string | undefined {
  const ids = model.projects.map((p) => p.id);
  const at = open === undefined ? -1 : ids.indexOf(open);
  if (at < 0) return ids[0];
  return ids[(at + step + ids.length) % ids.length];
}

type Keys = Pick<KeyboardEvent, "code" | "ctrlKey" | "altKey" | "shiftKey" | "metaKey">;

// By key position (e.code), so any layout works, and Alt's special characters on a Mac too.

/** The next and previous project keys' modifiers: Cmd+Alt on a Mac, Ctrl+Alt elsewhere (the
 * CEO, 2026-11-28). */
const projectKeys = (e: Keys, mac: boolean) =>
  (mac ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey) && e.altKey && !e.shiftKey;

/** Cmd+Shift+K on a Mac, Ctrl+Shift+K elsewhere, opens the project switcher from anywhere
 * (the CEO, 2026-11-28: some macOS browsers take Cmd+Alt+P and Cmd+Shift+P in their own bar). */
export function isSwitcherShortcut(e: Keys, mac = isMac): boolean {
  return foremanKeys(e, mac) && e.code === "KeyK";
}

/** Cmd+Alt+↓ / ↑ on a Mac, Ctrl+Alt+↓ / ↑ elsewhere, cycles to the next (1) or previous (-1)
 * project; 0 for any other key. */
export function cycleStep(e: Keys, mac = isMac): 1 | -1 | 0 {
  if (!projectKeys(e, mac)) return 0;
  return e.code === "ArrowDown" ? 1 : e.code === "ArrowUp" ? -1 : 0;
}

/** Option+↓ / ↑ on a Mac, Alt+↓ / ↑ elsewhere, moves to the next (1) or previous (-1) section of
 * the open project (the CEO, 2026-12-07); 0 for any other key. */
export function sectionStep(e: Keys): 1 | -1 | 0 {
  if (!e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return 0;
  return e.code === "ArrowDown" ? 1 : e.code === "ArrowUp" ? -1 : 0;
}

/** The section `step` moves to from `at`, in the rail's order, round the ends; from the
 * project's own page (no section), the first or the last. */
export function nextSection(at: Section | undefined, step: 1 | -1): Section {
  const paths = sections.map((s) => s.path);
  const i = at === undefined ? (step === 1 ? -1 : paths.length) : paths.indexOf(at);
  return paths[(i + step + paths.length) % paths.length];
}

/** Inputs that hold text: one with text keeps the section keys (they move its cursor). Any other
 * (a checkbox, a radio) lets them switch. */
const textInputs = new Set(["text", "search", "email", "url", "password", "number"]);

/** Where Alt+↓ / ↑ is the platform's own key: it opens a list (a combobox, a menu button, a
 * select) or moves in one. */
const lists = '[role="combobox"], [aria-haspopup], [role="listbox"], [role="menu"], select';

/** Whether a section key pressed where `target` is goes to Foreman: in a terminal (every one, the
 * Session's and the login's), yes, so it never reaches the agent (the CEO, 2026-12-07; Claude
 * Code scrolls /diff's file list with Ctrl+↑/↓ too); in a list or what opens one, no; in a text
 * field, only while it is empty. */
export function sectionKeysFree(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return true;
  if (target.closest("[data-terminal]")) return true;
  if (target.closest(lists)) return false;
  if (target instanceof HTMLTextAreaElement) return target.value === "";
  if (target instanceof HTMLInputElement && textInputs.has(target.type)) return target.value === "";
  if (target instanceof HTMLElement && target.isContentEditable)
    return (target.textContent ?? "") === "";
  return true;
}

/** Whether a modal, a dialog or an open menu is in the page: the page's own keys (the section and
 * project keys) wait while it is, so what is open there never loses its context. A non-modal
 * sheet (aria-modal="false", the board's card) lets them through, as a rail click does; Radix's
 * modal dialogs set no aria-modal, so role=dialog catches them. */
export function overlayUp(): boolean {
  return (
    document.querySelector(
      '[aria-modal="true"], [role="dialog"]:not([aria-modal="false"]), [role="menu"]',
    ) !== null
  );
}

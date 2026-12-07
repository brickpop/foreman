// Foreman's keyboard shortcuts (spec/keyboard-shortcuts.md, wiki/product/features/app-shell.md),
// the one list: the handlers match keys with `matches` and `step`, and the Keyboard tab and every
// tooltip show them with `keyLabel` and `keyParts`. Keys are matched by position (`e.code`), so any
// layout works, and Alt's special characters on a Mac too. A control's own keys (Enter to send,
// Esc, the arrows in a list) are listed for the page; their handlers keep their plain checks.

/** Whether this is a Mac, where shortcuts use Cmd instead of Ctrl. */
export const isMac = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);

export type ShortcutGroup = "anywhere" | "session" | "lists" | "writing";

export const shortcutGroups: { group: ShortcutGroup; title: string }[] = [
  { group: "anywhere", title: "Anywhere" },
  { group: "session", title: "In a session" },
  { group: "lists", title: "In the Inbox and Topics lists" },
  { group: "writing", title: "When writing (Topics, Line)" },
];

type Keys = {
  /** Cmd on a Mac, Ctrl elsewhere (on a Mac, Ctrl is the terminal's). */
  mod?: boolean;
  alt?: boolean;
  shift?: boolean;
  /** The key, by position (`e.code`), or a character typed (`@`); none for a click. */
  code?: string;
  /** For a pair, the key that goes the other way (`step` gives -1). */
  back?: string;
  /** With a click, not a key. */
  click?: boolean;
};

export type Shortcut = {
  id: string;
  group: ShortcutGroup;
  label: string;
  keys: Keys;
  /** A control's own key, listed for the page: its handler keeps its plain check, so `matches`
   * and `step` don't take it. */
  shownOnly?: true;
};

export const shortcuts = [
  // The CEO, 2026-11-28: some macOS browsers take Cmd+Alt+P and Cmd+Shift+P in their own bar.
  {
    id: "findProject",
    group: "anywhere",
    label: "Find a project",
    keys: { mod: true, shift: true, code: "KeyK" },
  },
  {
    id: "cycleProject",
    group: "anywhere",
    label: "Next / previous project",
    keys: { mod: true, alt: true, code: "ArrowDown", back: "ArrowUp" },
  },
  {
    id: "cycleSection",
    group: "anywhere",
    label: "Next / previous section",
    keys: { alt: true, code: "ArrowDown", back: "ArrowUp" },
  },
  {
    id: "close",
    group: "anywhere",
    label: "Close a menu or a dialog",
    keys: { code: "Escape" },
    shownOnly: true,
  },
  // The CEO, 2026-10-30.
  {
    id: "cycleAgent",
    group: "session",
    label: "Next / previous agent",
    keys: { mod: true, shift: true, code: "ArrowRight", back: "ArrowLeft" },
  },
  // Ctrl+L alone (and on a Mac, every Ctrl key) still reaches the agent.
  {
    id: "line",
    group: "session",
    label: "Open or close Line",
    keys: { mod: true, shift: true, code: "KeyL" },
  },
  {
    id: "listMove",
    group: "lists",
    label: "Move through the list",
    keys: { code: "ArrowDown", back: "ArrowUp" },
    shownOnly: true,
  },
  {
    id: "newTab",
    group: "lists",
    label: "Open in a new tab",
    keys: { mod: true, click: true },
    shownOnly: true,
  },
  { id: "send", group: "writing", label: "Send", keys: { code: "Enter" }, shownOnly: true },
  {
    id: "newLine",
    group: "writing",
    label: "New line",
    keys: { shift: true, code: "Enter" },
    shownOnly: true,
  },
  {
    id: "tag",
    group: "writing",
    label: "Tag or name an agent",
    keys: { code: "@" },
    shownOnly: true,
  },
] as const satisfies readonly Shortcut[];

export type ShortcutId = (typeof shortcuts)[number]["id"];
/** The shortcuts Foreman's own handlers match: not a control's keys, shown only. */
export type HandledId = Exclude<(typeof shortcuts)[number], { shownOnly: true }>["id"];

function keysOf(id: ShortcutId): Keys {
  return (shortcuts.find((s) => s.id === id) as Shortcut).keys;
}

type Pressed = {
  code: string;
  ctrlKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
  metaKey: boolean;
};

/** Whether a key press is this shortcut (either way, for a pair): its modifiers exactly, no
 * other. */
export function matches(id: HandledId, e: Pressed, mac = isMac): boolean {
  const k = keysOf(id);
  const mod = mac ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey;
  return (
    (k.mod ? mod : !e.metaKey && !e.ctrlKey) &&
    !!k.alt === e.altKey &&
    !!k.shift === e.shiftKey &&
    (e.code === k.code || e.code === k.back)
  );
}

/** For a pair: 1 its key (next), -1 the one back (previous), 0 any other press. */
export function step(id: HandledId, e: Pressed, mac = isMac): 1 | -1 | 0 {
  if (!matches(id, e, mac)) return 0;
  return e.code === keysOf(id).code ? 1 : -1;
}

/** Each key as shown and as heard: on a Mac, then elsewhere. A letter key is its letter. */
const names: Record<string, [shownMac: string, shown: string, heardMac: string, heard: string]> = {
  mod: ["⌘", "Ctrl", "Command", "Control"],
  alt: ["⌥", "Alt", "Option", "Alt"],
  shift: ["⇧", "Shift", "Shift", "Shift"],
  ArrowDown: ["↓", "↓", "Down arrow", "Down arrow"],
  ArrowUp: ["↑", "↑", "Up arrow", "Up arrow"],
  ArrowLeft: ["←", "←", "Left arrow", "Left arrow"],
  ArrowRight: ["→", "→", "Right arrow", "Right arrow"],
  Escape: ["Esc", "Esc", "Escape", "Escape"],
  Enter: ["Enter", "Enter", "Enter", "Enter"],
  "@": ["@", "@", "At sign", "At sign"],
};

function name(key: string, mac: boolean, heard = false): string {
  const n = names[key];
  if (!n) return key.replace(/^Key/, "");
  return n[(heard ? 2 : 0) + (mac ? 0 : 1)];
}

/** A shortcut's keys, modifiers first, by name. */
function keysIn(k: Keys): string[] {
  return [...(["mod", "alt", "shift"] as const).filter((m) => k[m]), ...(k.code ? [k.code] : [])];
}

/** A shortcut's keys as this computer shows them, one chip each, and the key back for a pair:
 * `{ keys: ["⌘", "⌥", "↓"], back: "↑" }`; with a click, `click`. */
export function keyParts(
  id: ShortcutId,
  mac = isMac,
): { keys: string[]; back?: string; click?: boolean } {
  const k = keysOf(id);
  return {
    keys: keysIn(k).map((key) => name(key, mac)),
    back: k.back && name(k.back, mac),
    click: k.click,
  };
}

/** A shortcut as text, for a tooltip or a label: `⌘⇧L` on a Mac, `Ctrl+Shift+L` elsewhere; a pair
 * `⌘⌥↓ / ↑`, a click `⌘ + click`. */
export function keyLabel(id: ShortcutId, mac = isMac): string {
  const { keys, back, click } = keyParts(id, mac);
  const text = `${keys.join(mac ? "" : "+")}${click ? " + click" : ""}`;
  return back ? `${text} / ${back}` : text;
}

/** A shortcut as screen readers hear it: "Command Option Down arrow or Up arrow". */
export function keySpoken(id: ShortcutId, mac = isMac): string {
  const k = keysOf(id);
  const words = [...keysIn(k).map((key) => name(key, mac, true)), ...(k.click ? ["click"] : [])];
  return k.back ? `${words.join(" ")} or ${name(k.back, mac, true)}` : words.join(" ");
}

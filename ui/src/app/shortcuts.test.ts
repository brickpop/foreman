import { describe, expect, it } from "vitest";
import {
  keyLabel,
  keyParts,
  keySpoken,
  matches,
  shortcutGroups,
  shortcuts,
  step,
} from "./shortcuts";

// The list the handlers match and the Keyboard tab shows (rail.test.ts and sessions.test.ts test
// each handler's keys through it).

describe("the shortcuts list", () => {
  it("gives each shortcut a unique id, a label and one of the page's groups", () => {
    const ids = shortcuts.map((s) => s.id);
    expect(new Set(ids).size).toBe(ids.length);
    const groups = shortcutGroups.map((g) => g.group);
    for (const s of shortcuts) {
      expect(s.label, s.id).not.toBe("");
      expect(groups, s.id).toContain(s.group);
      expect(keyLabel(s.id, true), s.id).not.toBe("");
      expect(keyLabel(s.id, false), s.id).not.toBe("");
    }
  });

  it("shows each one with this computer's keys: symbols on a Mac, words joined by + elsewhere", () => {
    const labels = (mac: boolean) =>
      Object.fromEntries(shortcuts.map((s) => [s.id, keyLabel(s.id, mac)]));
    expect(labels(true)).toEqual({
      findProject: "⌘⇧K",
      cycleProject: "⌘⌥↓ / ↑",
      cycleSection: "⌥↓ / ↑",
      close: "Esc",
      cycleAgent: "⌘⇧→ / ←",
      line: "⌘⇧L",
      listMove: "↓ / ↑",
      newTab: "⌘ + click",
      send: "Enter",
      newLine: "⇧Enter",
      tag: "@",
    });
    expect(labels(false)).toEqual({
      findProject: "Ctrl+Shift+K",
      cycleProject: "Ctrl+Alt+↓ / ↑",
      cycleSection: "Alt+↓ / ↑",
      close: "Esc",
      cycleAgent: "Ctrl+Shift+→ / ←",
      line: "Ctrl+Shift+L",
      listMove: "↓ / ↑",
      newTab: "Ctrl + click",
      send: "Enter",
      newLine: "Shift+Enter",
      tag: "@",
    });
  });

  it("gives the page one chip per key, the key back apart", () => {
    expect(keyParts("cycleProject", true)).toMatchObject({ keys: ["⌘", "⌥", "↓"], back: "↑" });
    expect(keyParts("line", false)).toMatchObject({ keys: ["Ctrl", "Shift", "L"] });
    expect(keyParts("newTab", true)).toEqual({ keys: ["⌘"], back: undefined, click: true });
  });

  it("says each one in words for screen readers", () => {
    expect(keySpoken("cycleProject", true)).toBe("Command Option Down arrow or Up arrow");
    expect(keySpoken("cycleProject", false)).toBe("Control Alt Down arrow or Up arrow");
    expect(keySpoken("newLine", true)).toBe("Shift Enter");
    expect(keySpoken("newTab", false)).toBe("Control click");
    expect(keySpoken("tag", true)).toBe("At sign");
    expect(keySpoken("close", true)).toBe("Escape");
  });

  it("matches only the shortcuts Foreman handles, never a control's own keys", () => {
    const enter = { code: "Enter", ctrlKey: false, shiftKey: false, altKey: false, metaKey: false };
    // @ts-expect-error: Enter is the composer's own key, shown only: no handler may match it.
    expect(() => matches("send", enter)).not.toThrow();
    // @ts-expect-error: the same for a pair.
    expect(() => step("listMove", enter)).not.toThrow();
    const handled = shortcuts.filter((s) => !("shownOnly" in s)).map((s) => s.id);
    expect(handled).toEqual(["findProject", "cycleProject", "cycleSection", "cycleAgent", "line"]);
  });
});

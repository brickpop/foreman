// @vitest-environment happy-dom
import { expect, it } from "vitest";
import { shortcutGroups, shortcuts } from "../../app/shortcuts";
import { render } from "../../test/dom";
import { KeyboardTab } from "./KeyboardTab";

// Settings → Keyboard: every shortcut in the list, under its group, with this computer's keys.

/** Each row: its label, what shows, and what screen readers hear. */
async function rows(mac: boolean) {
  await render(<KeyboardTab mac={mac} />);
  return [...document.querySelectorAll("li")].map((li) => {
    const keys = li.querySelector('[aria-hidden="true"]');
    return {
      label: li.firstChild?.textContent,
      shown: keys?.textContent,
      heard: li.querySelector(".sr-only")?.textContent,
    };
  });
}

it("lists every shortcut in the list, under its group's title", async () => {
  const got = await rows(true);
  expect(got.map((r) => r.label)).toEqual(
    shortcutGroups.flatMap((g) => shortcuts.filter((s) => s.group === g.group).map((s) => s.label)),
  );
  expect([...document.querySelectorAll("h2")].map((h) => h.textContent?.trim())).toEqual([
    "Keyboard shortcuts",
    ...shortcutGroups.map((g) => g.title),
  ]);
});

it("shows a Mac's keys as symbols, heard as words", async () => {
  const got = await rows(true);
  expect(got.find((r) => r.label === "Next / previous project")).toEqual({
    label: "Next / previous project",
    shown: "⌘⌥↓ / ↑",
    heard: "Command Option Down arrow or Up arrow",
  });
  expect(got.find((r) => r.label === "Open in a new tab")?.shown).toBe("⌘ + click");
  expect(document.body.textContent).toContain("Shortcuts with ⌘ use Ctrl on Windows and Linux.");
});

it("shows other computers' keys as words", async () => {
  const got = await rows(false);
  expect(got.find((r) => r.label === "Open or close Line")).toEqual({
    label: "Open or close Line",
    shown: "Ctrl+Shift+L",
    heard: "Control Shift L",
  });
  expect(document.body.textContent).toContain("Shortcuts with Ctrl use ⌘ on a Mac.");
});

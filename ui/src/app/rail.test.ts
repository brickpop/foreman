import { describe, expect, it } from "vitest";
import type { Instance, Project, Request } from "../api/client";
import {
  badgeText,
  cycle,
  groupMark,
  hueOf,
  landingOf,
  markLabel,
  markOf,
  nextSection,
  projectHues,
  projectInitials,
  type RailProject,
  railModel,
  railTip,
} from "./rail";
import { matches, step } from "./shortcuts";

const project = (id: string, name = "", repos: Project["repos"] = []) =>
  ({ id, name, repos }) as Project;
const instance = (deploymentId: string, status: string) => ({ deploymentId, status }) as Instance;
const request = (projectId: string, status = "open", kind = "question") =>
  ({ projectId, status, kind }) as Request;
const row = (id: string, inbox = 0, busy?: string): RailProject => ({
  id,
  name: id,
  inbox,
  unavailable: 0,
  busy,
});

describe("railModel", () => {
  it("counts each project's Inbox: its open requests, reviews included", () => {
    const m = railModel(
      [project("ledger"), project("relay"), project("harbor")],
      [],
      [
        request("ledger"),
        request("ledger", "open", "review"),
        request("relay", "resolved", "review"),
        request("elsewhere"),
      ],
    );
    expect(m.projects).toEqual([
      { id: "ledger", name: "Ledger", inbox: 2, unavailable: 0 },
      { id: "relay", name: "Relay", inbox: 0, unavailable: 0 },
      { id: "harbor", name: "Harbor", inbox: 0, unavailable: 0 },
    ]);
  });

  it("counts each project's repos agents can't use: its Repos badge", () => {
    const repo = (id: string, problem = "") => ({ id, problem }) as Project["repos"][number];
    const m = railModel(
      [
        project("ledger", "", [
          repo("api", "not on this machine yet"),
          repo("web", "x is missing"),
          repo("ok"),
        ]),
      ],
      [],
      [],
    );
    expect(m.projects[0].unavailable).toBe(2);
  });

  it("puts the hidden projects in their own group, still marked when they need the CEO", () => {
    const m = railModel(
      [
        project("ledger"),
        { ...project("relay"), hidden: true },
        { ...project("harbor"), hidden: true },
      ],
      [],
      [request("harbor")],
    );
    expect(m.projects).toEqual([{ id: "ledger", name: "Ledger", inbox: 0, unavailable: 0 }]);
    expect(m.hidden).toEqual([
      { id: "relay", name: "Relay", inbox: 0, unavailable: 0 },
      { id: "harbor", name: "Harbor", inbox: 1, unavailable: 0 },
    ]);
  });

  it("shows a project by the name the CEO gave it, else by its id made readable", () => {
    const m = railModel([project("ledger", "Ledger · EUR"), project("big-ledger")], [], []);
    expect(m.projects.map((p) => p.name)).toEqual(["Ledger · EUR", "Big ledger"]);
  });

  it("marks a project's Session while its team is busy, not at rest", () => {
    const m = railModel(
      [project("ledger"), project("relay"), project("harbor"), project("big-ledger")],
      [
        instance("atlas@ledger", "idle"),
        instance("atlas@ledger", "running"),
        instance("orion@relay", "idle"),
        instance("orion@relay", "asleep"),
        instance("vesper@big-ledger", "awaiting"),
      ],
      [],
    );
    expect(m.projects.map((p) => p.busy)).toEqual(["running", undefined, undefined, "awaiting"]);
  });
});

describe("an item's one mark", () => {
  it("is the needs-you badge when something waits, busy or not", () => {
    expect(markOf(row("a", 2, "running"))).toEqual({ count: 2 });
  });

  it("else the busy dot, else nothing", () => {
    expect(markOf(row("a", 0, "queued"))).toEqual({ status: "queued" });
    expect(markOf(row("a"))).toBeUndefined();
  });

  it("folds the hidden projects into one: the badge total, else the first busy dot", () => {
    expect(groupMark([row("a", 0, "running"), row("b", 2), row("c", 1)])).toEqual({ count: 3 });
    expect(groupMark([row("a"), row("b", 0, "queued"), row("c", 0, "running")])).toEqual({
      status: "queued",
    });
    expect(groupMark([row("a")])).toBeUndefined();
    expect(groupMark([])).toBeUndefined();
  });

  it("caps the badge at 9+", () => {
    expect(badgeText(9)).toBe("9");
    expect(badgeText(10)).toBe("9+");
  });

  it("is heard in the item's name", () => {
    expect(markLabel({ count: 1 })).toBe(". 1 request needs you");
    expect(markLabel({ count: 3 })).toBe(". 3 requests need you");
    expect(markLabel({ count: 1, repos: true })).toBe(". 1 repo isn't available");
    expect(markLabel({ count: 2, repos: true })).toBe(". 2 repos aren't available");
    expect(markLabel({ status: "running" })).toBe(". running");
    expect(markLabel({ unread: true })).toBe(". unread posts");
    expect(markLabel(undefined)).toBe("");
  });

  it("puts an item's mark after its name in its tooltip", () => {
    expect(railTip("Wiki", undefined)).toBe("Wiki");
    expect(railTip("Acme Web", { count: 3 })).toBe("Acme Web · 3 requests need you");
    expect(railTip("Session", { status: "running" })).toBe("Session · running");
  });
});

describe("cycling projects", () => {
  const model = { projects: [row("a"), row("b"), row("c")], hidden: [row("h")] };

  it("moves to the next or previous visible project, round the ends", () => {
    expect(cycle(model, "a", 1)).toBe("b");
    expect(cycle(model, "c", 1)).toBe("a");
    expect(cycle(model, "a", -1)).toBe("c");
  });

  it("goes to the first visible one from a hidden project, or from none", () => {
    expect(cycle(model, "h", 1)).toBe("a");
    expect(cycle(model, "h", -1)).toBe("a");
    expect(cycle(model, undefined, 1)).toBe("a");
  });

  it("has nowhere to go with no visible project", () => {
    expect(cycle({ projects: [], hidden: [row("h")] }, "h", 1)).toBeUndefined();
  });
});

describe("the project keys", () => {
  const none = { code: "KeyP", ctrlKey: false, altKey: false, shiftKey: false, metaKey: false };
  const ctrlAlt = { ...none, ctrlKey: true, altKey: true };

  it("opens the switcher on Ctrl+Shift+K, Cmd+Shift+K on a Mac, by key position", () => {
    const ctrlShift = { ...none, code: "KeyK", ctrlKey: true, shiftKey: true };
    const cmdShift = { ...none, code: "KeyK", metaKey: true, shiftKey: true };
    expect(matches("findProject", ctrlShift, false)).toBe(true);
    expect(matches("findProject", cmdShift, true)).toBe(true);
    // Ctrl+K alone is the shells'; Alt or the other platform's key isn't it.
    expect(matches("findProject", { ...ctrlShift, shiftKey: false }, false)).toBe(false);
    expect(matches("findProject", { ...ctrlShift, altKey: true }, false)).toBe(false);
    expect(matches("findProject", ctrlShift, true)).toBe(false);
    expect(matches("findProject", cmdShift, false)).toBe(false);
    expect(matches("findProject", { ...ctrlShift, code: "KeyP" }, false)).toBe(false);
    // The old keys no longer open it.
    expect(matches("findProject", { ...ctrlAlt, code: "KeyP" }, false)).toBe(false);
  });

  it("cycles on Ctrl+Alt+↓ / ↑, Cmd+Alt on a Mac, and leaves other keys alone", () => {
    expect(step("cycleProject", { ...ctrlAlt, code: "ArrowDown" }, false)).toBe(1);
    expect(step("cycleProject", { ...ctrlAlt, code: "ArrowUp" }, false)).toBe(-1);
    expect(step("cycleProject", { ...ctrlAlt, code: "ArrowLeft" }, false)).toBe(0);
    expect(step("cycleProject", { ...none, ctrlKey: true, code: "ArrowDown" }, false)).toBe(0);
    expect(step("cycleProject", { ...ctrlAlt, shiftKey: true, code: "ArrowDown" }, false)).toBe(0);
    const cmdAlt = { ...none, metaKey: true, altKey: true };
    expect(step("cycleProject", { ...cmdAlt, code: "ArrowDown" }, true)).toBe(1);
    expect(step("cycleProject", { ...cmdAlt, code: "ArrowUp" }, true)).toBe(-1);
    // On a Mac, Ctrl+Alt is the terminal's; elsewhere, Cmd (the Windows key) isn't Foreman's.
    expect(step("cycleProject", { ...ctrlAlt, code: "ArrowDown" }, true)).toBe(0);
    expect(step("cycleProject", { ...cmdAlt, code: "ArrowDown" }, false)).toBe(0);
  });
});

describe("a project's box", () => {
  it("takes the first letters of the first two words", () => {
    expect(projectInitials("Acme Web", "acme-web")).toBe("AW");
    expect(projectInitials("acme-web_app.v2", "x")).toBe("AW");
  });

  it("takes the first two letters of a single word, or one when that's all it has", () => {
    expect(projectInitials("productivity", "productivity")).toBe("PR");
    expect(projectInitials("Go2", "x")).toBe("GO");
    expect(projectInitials("X", "x")).toBe("X");
  });

  it("skips symbols, and falls back to the id's first letters when nothing is left", () => {
    expect(projectInitials("(Acme) & Web!", "x")).toBe("AW");
    expect(projectInitials("Ünïcode 2go", "x")).toBe("Ü2");
    expect(projectInitials("*** !!", "ledger")).toBe("LE");
    expect(projectInitials("", "my-app")).toBe("MY");
  });

  it("gives one letter per word, even one that uppercases to two", () => {
    expect(projectInitials("ßeta", "x")).toBe("SE");
    expect(projectInitials("ßeta ßeta", "x")).toBe("SS");
  });

  it("keeps a project's hue, never amber, and spreads projects over the hues", () => {
    expect(hueOf("ledger")).toBe(hueOf("ledger"));
    const seen = new Set(Array.from({ length: 60 }, (_, i) => hueOf(`project-${i}`)));
    expect(projectHues).toEqual(["blue", "green", "purple", "teal", "orange", "pink"]);
    expect([...seen].sort()).toEqual([...projectHues].sort());
  });
});

describe("landingOf", () => {
  it("opens a project's Inbox while its badge counts, else its Session", () => {
    expect(landingOf(row("a", 1))).toBe("/projects/$project/inbox");
    expect(landingOf(row("a", 0, "running"))).toBe("/projects/$project/session");
    expect(landingOf(row("a"))).toBe("/projects/$project/session");
  });
});

describe("the section keys", () => {
  const none = { code: "KeyP", ctrlKey: false, altKey: false, shiftKey: false, metaKey: false };
  const alt = { ...none, altKey: true };

  it("are Alt+↓ / ↑ (Option on a Mac) alone, by key position", () => {
    expect(step("cycleSection", { ...alt, code: "ArrowDown" })).toBe(1);
    expect(step("cycleSection", { ...alt, code: "ArrowUp" })).toBe(-1);
    expect(step("cycleSection", { ...alt, code: "ArrowLeft" })).toBe(0);
    expect(step("cycleSection", { ...none, code: "ArrowDown" })).toBe(0);
    // The project keys (Ctrl+Alt, Cmd+Alt) and Shift+Alt aren't these.
    expect(step("cycleSection", { ...alt, ctrlKey: true, code: "ArrowDown" })).toBe(0);
    expect(step("cycleSection", { ...alt, metaKey: true, code: "ArrowDown" })).toBe(0);
    expect(step("cycleSection", { ...alt, shiftKey: true, code: "ArrowDown" })).toBe(0);
  });

  it("move in the rail's order, round the ends; from the project's own page, to an end", () => {
    expect(nextSection("session", 1)).toBe("inbox");
    expect(nextSection("inbox", -1)).toBe("session");
    expect(nextSection("settings", 1)).toBe("session");
    expect(nextSection("session", -1)).toBe("settings");
    expect(nextSection(undefined, 1)).toBe("session");
    expect(nextSection(undefined, -1)).toBe("settings");
  });
});

import { describe, expect, it } from "vitest";
import type { RailProject } from "./rail";
import { firstPick, switcherRows } from "./switcher";

const p = (id: string, name: string): RailProject => ({ id, name, inbox: 0, unavailable: 0 });
const model = {
  projects: [p("acme", "Acme Web"), p("ledger", "Ledger"), p("web-app", "Old Web")],
  hidden: [p("cafe", "Café Notes"), p("wiki", "Webby")],
};
const names = (query: string) => switcherRows(model, query).map((r) => r.project.name);

describe("switcherRows", () => {
  it("lists every project with no query: the rail's order, then the hidden ones", () => {
    expect(switcherRows(model, "  ").map((r) => [r.project.id, r.hidden])).toEqual([
      ["acme", false],
      ["ledger", false],
      ["web-app", false],
      ["cafe", true],
      ["wiki", true],
    ]);
  });

  it("ranks a name's start, then a word's start, then inside it, then the id", () => {
    // Webby starts with it; Acme Web and Old Web have a word starting with it, in the
    // rail's order; none holds it inside; no id holds it otherwise.
    expect(names("web")).toEqual(["Webby", "Acme Web", "Old Web"]);
    expect(names("dg")).toEqual(["Ledger"]);
    // Only in its id.
    expect(names("wiki")).toEqual(["Webby"]);
    expect(names("zz")).toEqual([]);
  });

  it("matches case and accents aside, and marks the matched part of the name", () => {
    expect(switcherRows(model, "CAFE")[0]).toMatchObject({
      project: { id: "cafe" },
      hidden: true,
      match: [0, 4],
    });
    expect(switcherRows(model, "é n")[0].match).toEqual([3, 6]);
    expect(switcherRows(model, "web")[1].match).toEqual([5, 8]);
    expect(switcherRows(model, "wiki")[0].match).toBeUndefined();
  });

  it("marks a name with accents written apart, and one beyond the BMP, by its own characters", () => {
    const odd = { projects: [p("x", "Café 𝔸pp")], hidden: [] };
    // "é" as e + a combining accent: the accent is part of the match.
    expect(switcherRows(odd, "cafe")[0].match).toEqual([0, 5]);
    expect(switcherRows(odd, "𝔸")[0].match).toEqual([6, 8]);
  });
});

describe("firstPick", () => {
  const rows = switcherRows(model, "");
  it("starts on the first project that isn't the open one, with no query", () => {
    expect(firstPick(rows, "acme", "")).toBe(1);
    expect(firstPick(rows, "ledger", "")).toBe(0);
    expect(firstPick(rows, undefined, "")).toBe(0);
    expect(firstPick(switcherRows({ projects: [p("a", "A")], hidden: [] }, ""), "a", "")).toBe(0);
  });
  it("starts on the first match with a query, even the open project; none with no rows", () => {
    expect(firstPick(switcherRows(model, "acme"), "acme", "acme")).toBe(0);
    expect(firstPick([], undefined, "zz")).toBe(-1);
  });
});

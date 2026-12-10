import { describe, expect, it } from "vitest";
import type { Board, Card, MergeRequest, Node, Request } from "../../api/client";
import { agentBranch, linkLine } from "../../app/model";
import { railWidth } from "../../app/rail";
import { widest, within } from "../../app/widths";
import { cellLook, columnLabel, laneLabel, lanesShown, moveOf, revealBy } from "./Board";
import { sheetWidths } from "./CardSheet";
import { sourceLabel } from "./Pipeline";
import { treeLabel } from "./WikiFiles";

const card = (path: string, column: string, lane: string) => ({ path, column, lane }) as Card;
const board = (cards: Card[], lanes: string[] = []) =>
  ({ columns: ["todo", "done"], lanes, cards }) as unknown as Board;

describe("Board", () => {
  it("labels columns", () => {
    expect(["todo", "in-progress", "review", "done", "blocked_on_ceo"].map(columnLabel)).toEqual([
      "To do",
      "In progress",
      "Review",
      "Done",
      "Blocked on ceo",
    ]);
  });

  it("labels the cells for no value", () => {
    expect(columnLabel("")).toBe("No status");
    expect(laneLabel("", "priority")).toBe("No priority");
    expect(laneLabel("high", "priority")).toBe("High priority");
  });

  it("writes what a drop changes, and nothing to a cell for no value", () => {
    const flat = board([card("a", "todo", "")]);
    expect(moveOf(flat, flat.cards[0], "done", "")).toEqual({ column: "done", lane: "" });
    expect(moveOf(flat, flat.cards[0], "todo", "")).toBeUndefined(); // where it is
    expect(moveOf(flat, flat.cards[0], "", "")).toBeUndefined(); // removing the status isn't a move

    const lanes = board([card("a", "todo", "high"), card("b", "", "")], ["high", "low", ""]);
    const [a, b] = lanes.cards;
    expect(moveOf(lanes, a, "todo", "low")).toEqual({ column: "todo", lane: "low" });
    expect(moveOf(lanes, a, "done", "high")).toEqual({ column: "done", lane: "" }); // lane kept
    expect(moveOf(lanes, a, "done", "")).toBeUndefined(); // removing the lane isn't either
    expect(moveOf(lanes, b, "todo", "")).toEqual({ column: "todo", lane: "" }); // gets a status
    expect(moveOf(lanes, b, "todo", "high")).toEqual({ column: "todo", lane: "high" });
  });

  it("lists in a column only the lanes with its cards, in lane order, and every lane while dragging", () => {
    const lanes = ["high", "medium", "low", ""];
    const cards = [card("a", "todo", "low"), card("b", "todo", ""), card("c", "todo", "high")];
    expect(lanesShown(lanes, cards, false)).toEqual(["high", "low", ""]);
    expect(lanesShown(lanes, [], false)).toEqual([]);
    expect(lanesShown(lanes, [], true)).toEqual(lanes);
  });

  it("keeps a drop cell's size while a card is over it: only its color changes", () => {
    const size = (look: string) => look.split(" ").filter((c) => !c.startsWith("border"));
    expect(size(cellLook(true, true))).toEqual(size(cellLook(true, false)));
    expect(cellLook(true, false)).toContain("min-h-12");
    expect(cellLook(true, true)).toContain("border-acc");
    expect(cellLook(false, false)).toBe("border-transparent"); // no drag, or a cell that takes none
  });

  it("scrolls an opened card out from under the sheet, 16px clear of it", () => {
    // A 1600px window: the 460px sheet leaves 1124px, so a card may end at 1124.
    expect(revealBy(1000, 1600, 460)).toBe(0); // already beside it
    expect(revealBy(1124, 1600, 460)).toBe(0); // exactly at the edge
    expect(revealBy(1400, 1600, 460)).toBe(276); // under it
    expect(revealBy(1400.2, 1600, 460)).toBe(277); // never short of a pixel
    // A sheet dragged to 700px: a card may end at 884.
    expect(revealBy(884, 1600, 700)).toBe(0);
    expect(revealBy(1000, 1600, 700)).toBe(116);
  });

  it("drags the sheet from 460px up to what leaves the board 480px", () => {
    expect(within(sheetWidths, null)).toBe(460);
    expect(within(sheetWidths, 300)).toBe(460);
    expect(widest(sheetWidths, 1600)).toBe(1600 - railWidth - 480);
    expect(within(sheetWidths, 5000, widest(sheetWidths, 1600))).toBe(1600 - railWidth - 480);
    // A window too narrow for both: the sheet keeps its 460px.
    expect(widest(sheetWidths, 900)).toBe(460);
  });
});

describe("Changes", () => {
  it("names each request's source", () => {
    const r = (kind: string, source = "agent") => ({ kind, source }) as Request;
    expect(
      [
        r("approval"),
        r("question"),
        r("finding"),
        r("review"),
        r("blocked", "foreman"),
        r("question", "harness"),
      ].map(sourceLabel),
    ).toEqual([
      "escalate(approval)",
      "escalate(question)",
      "escalate(finding)",
      "request_merge()",
      "raised by Foreman",
      "waiting in its session",
    ]);
  });

  it("writes a merge request's link line, its repo as it shows", () => {
    const mr = {
      repo: "web",
      branch: "lead/ledger/atlas/integration",
      target: "main",
      checksStatus: "pass",
    } as MergeRequest;
    expect(linkLine(mr, "Web")).toBe("Web · lead/ledger/atlas/integration → main · checks pass");
    expect(linkLine({ ...mr, conflicting: true }, "Web")).toBe(
      "Web · lead/ledger/atlas/integration → main · conflicts with main",
    );
    expect(linkLine({ ...mr, checksStatus: "" }, "Web")).toBe(
      "Web · lead/ledger/atlas/integration → main",
    );
    expect(linkLine({ ...mr, checksStatus: "running", target: "develop" }, "Web")).toBe(
      "Web · lead/ledger/atlas/integration → develop · checks running",
    );
    expect(linkLine({ ...mr, conflicting: true, target: "develop" }, "Web")).toBe(
      "Web · lead/ledger/atlas/integration → develop · conflicts with develop",
    );
    // Landing on a branch of its own: there, from its target.
    expect(linkLine({ ...mr, landing: "f/csv" }, "Web")).toBe(
      "Web · lead/ledger/atlas/integration → f/csv (from main) · checks pass",
    );
  });
});

describe("agent branches", () => {
  it("tells an agent's branch by its namespace only", () => {
    expect(["wt/x", "lead/x", "wt", "leader/x", "feature/wt/x", "main"].map(agentBranch)).toEqual([
      true,
      true,
      false,
      false,
      false,
      false,
    ]);
  });
});

describe("the wiki tree's names", () => {
  const node = (path: string, title: string) => ({ path, title }) as Node;

  it("says which entry is a folder's page, the root's too", () => {
    expect(treeLabel(node("backlog/index.md", "Backlog"))).toBe("Backlog - index.md");
    expect(treeLabel(node("index.md", "Home"))).toBe("Home - index.md");
  });

  it("names other entries by their title alone, or their path without one", () => {
    expect(treeLabel(node("backlog/reindex.md", "Reindex"))).toBe("Reindex");
    expect(treeLabel(node("notes/index.md.md", "Odd"))).toBe("Odd");
    expect(treeLabel(node("notes/x.md", ""))).toBe("notes/x.md");
    expect(treeLabel(node("notes/index.md", ""))).toBe("notes/index.md");
  });
});

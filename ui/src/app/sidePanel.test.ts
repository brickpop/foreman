import { describe, expect, it } from "vitest";
import { railWidth } from "./rail";
import {
  hasPanel,
  panelWidth,
  panelWidths,
  pinned,
  railClick,
  togglesPanel,
  widestPanel,
} from "./sidePanel";

describe("the side panel", () => {
  it("belongs to Wiki, Repos and Inbox only", () => {
    expect(hasPanel("wiki")).toBe(true);
    expect(hasPanel("repos")).toBe(true);
    expect(hasPanel("inbox")).toBe(true);
    expect(hasPanel("board")).toBe(false);
    expect(hasPanel(undefined)).toBe(false);
  });

  it("opens with its section when reached from another one, closed or not", () => {
    expect(railClick("wiki", "board", false)).toEqual({ navigate: true, open: true });
    expect(railClick("repos", "wiki", false)).toEqual({ navigate: true, open: true });
    expect(railClick("wiki", undefined, false)).toEqual({ navigate: true, open: true });
  });

  it("opens or closes, staying on the page, when its section is clicked again", () => {
    expect(railClick("wiki", "wiki", true)).toEqual({ navigate: false, open: false });
    expect(railClick("repos", "repos", false)).toEqual({ navigate: false, open: true });
  });

  it("always shows on the Inbox, its list living there only; not pinned over the page", () => {
    expect(pinned("inbox", false)).toBe(true);
    expect(pinned("inbox", true)).toBe(false);
    expect(pinned("wiki", false)).toBe(false);
    expect(pinned(undefined, false)).toBe(false);
  });

  it("is never opened or closed by the Inbox's icon: it goes to the Inbox, from anywhere", () => {
    expect(togglesPanel("inbox")).toBe(false);
    expect(togglesPanel("wiki")).toBe(true);
    expect(railClick("inbox", "inbox", true)).toEqual({ navigate: true });
    expect(railClick("inbox", "board", false)).toEqual({ navigate: true });
  });

  it("is left as it was by the other icons", () => {
    expect(railClick("board", "wiki", true)).toEqual({ navigate: true });
    expect(railClick("team", "repos", false)).toEqual({ navigate: true });
    // From a section without a panel (where it doesn't show), it stays open.
    expect(railClick("team", "board", false)).toEqual({ navigate: true });
  });
});

describe("the side panel's width", () => {
  it("keeps a width within the bounds, rounded", () => {
    expect(panelWidth(300)).toBe(300);
    expect(panelWidth(300.6)).toBe(301);
    expect(panelWidth("412")).toBe(412);
  });

  it("clamps a width past either bound", () => {
    expect(panelWidth(10)).toBe(panelWidths.min);
    expect(panelWidth(5000)).toBe(panelWidths.max);
    expect(panelWidth("9999")).toBe(panelWidths.max);
  });

  it("starts at 260px when nothing usable is stored", () => {
    expect(panelWidth(null)).toBe(260);
    expect(panelWidth("")).toBe(260);
    expect(panelWidth("wide")).toBe(260);
    expect(panelWidth(Number.POSITIVE_INFINITY)).toBe(260);
  });
});

describe("the side panel's widest", () => {
  it("leaves the page 480px at least, beside the rail", () => {
    expect(widestPanel(1600)).toBe(560);
    expect(widestPanel(1000)).toBe(1000 - railWidth - 480);
    expect(widestPanel(700)).toBe(panelWidths.min);
  });

  it("holds a wider width to it", () => {
    expect(panelWidth(500, widestPanel(1000))).toBe(1000 - railWidth - 480);
    expect(panelWidth(null, 200)).toBe(200);
  });
});

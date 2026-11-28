import { describe, expect, it } from "vitest";
import { hasPanel, railClick } from "./sidePanel";

describe("the side panel", () => {
  it("belongs to Wiki and Repos only", () => {
    expect(hasPanel("wiki")).toBe(true);
    expect(hasPanel("repos")).toBe(true);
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

  it("is left as it was by the other icons", () => {
    expect(railClick("board", "wiki", true)).toEqual({ navigate: true });
    expect(railClick("inbox", "repos", false)).toEqual({ navigate: true });
    // From a section without a panel (where it doesn't show), it stays open.
    expect(railClick("inbox", "board", false)).toEqual({ navigate: true });
  });
});

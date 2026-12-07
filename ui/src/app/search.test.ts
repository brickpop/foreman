import { describe, expect, it } from "vitest";
import { flag, numberId } from "./search";

describe("URL search values", () => {
  it("reads a flag as on for 1 or true, as parsed or as text, and off otherwise", () => {
    for (const on of [1, true, "1", "true"]) expect(flag(on)).toBe(true);
    for (const off of [undefined, 0, false, "", "0", "false", "yes", 2])
      expect(flag(off)).toBe(false);
  });

  it('reads a numbered id as parsed (?topic=6) or quoted by an old link (?topic="6")', () => {
    expect(numberId(6)).toBe(6);
    expect(numberId("6")).toBe(6);
    for (const none of [
      undefined,
      "",
      "x",
      0,
      -1,
      1.5,
      "6x",
      "0x10",
      "1e1",
      " 6",
      "06",
      true,
      Number.MAX_VALUE,
    ])
      expect(numberId(none), String(none)).toBeUndefined();
  });
});

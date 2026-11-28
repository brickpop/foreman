import { describe, expect, it } from "vitest";
import { flag } from "./search";

describe("URL search values", () => {
  it("reads a flag as on for 1 or true, as parsed or as text, and off otherwise", () => {
    for (const on of [1, true, "1", "true"]) expect(flag(on)).toBe(true);
    for (const off of [undefined, 0, false, "", "0", "false", "yes", 2])
      expect(flag(off)).toBe(false);
  });
});

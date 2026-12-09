import { describe, expect, it } from "vitest";
import { asciiHost, firstLine, shownUrl, visible } from "./text";

describe("asciiHost", () => {
  it("shows a host that isn't plain ASCII as punycode, in both URL forms, the rest as written", () => {
    expect(asciiHost("https://g\u0456thub.com/acme/x.git")).toBe(
      "https://xn--gthub-n2e.com/acme/x.git",
    );
    expect(asciiHost("https://me@g\u0456thub.com:8443/x.git")).toBe(
      "https://me@xn--gthub-n2e.com:8443/x.git",
    );
    expect(asciiHost("git@g\u0456thub.com:acme/x.git")).toBe("git@xn--gthub-n2e.com:acme/x.git");
    expect(asciiHost("https://github.com@evil.example/caf\u00e9.git")).toBe(
      "https://github.com@evil.example/caf\u00e9.git",
    );
    expect(asciiHost("git@github.com:acme/x.git")).toBe("git@github.com:acme/x.git");
    expect(asciiHost("../x.git")).toBe("../x.git");
    // The URL parser drops these from a host: left as written, for visible() to show.
    expect(asciiHost("https://g\u0456t\u200Dhub.com/x.git")).toBe(
      "https://g\u0456t\u200Dhub.com/x.git",
    );
    expect(asciiHost("https://g\u0456t\thub.com/x.git")).toBe("https://g\u0456t\thub.com/x.git");
  });
});

describe("visible", () => {
  it("escapes every control and invisible formatting character, and keeps the rest", () => {
    expect(visible("a\u202Eb\u2066c\u061Cd\uFEFFe\u0000f")).toBe(
      "a\\u202Eb\\u2066c\\u061Cd\\uFEFFe\\u0000f",
    );
    expect(visible("https://café.example/ä/x.git")).toBe("https://café.example/ä/x.git");
    expect(visible("a\u2028b\u2029c")).toBe("a\\u2028b\\u2029c");
  });
});

describe("shownUrl", () => {
  it("shows a lookalike host as punycode and an invisible character as its code", () => {
    expect(shownUrl("https://g\u0456thub.com/a\u202Eb")).toBe(
      "https://xn--gthub-n2e.com/a\\u202Eb",
    );
  });
});

describe("firstLine", () => {
  it("drops the Markdown marks, trimmed", () => {
    expect(firstLine("  **APPROVE**: `just test` passes, see [the run](https://x.dev)  ")).toBe(
      "APPROVE: just test passes, see the run",
    );
    expect(firstLine("_Done_, *mostly*, __all__ ~~not~~ checked")).toBe(
      "Done, mostly, all not checked",
    );
    expect(firstLine("![shot](/a.png) is broken")).toBe("shot is broken");
  });

  it("keeps a _ or * inside words: names, branches, sums", () => {
    expect(firstLine("Merged wt/ledger/fronty/row_preview into main")).toBe(
      "Merged wt/ledger/fronty/row_preview into main",
    );
    expect(firstLine("snake_case and SCREAMING_CASE, 2 * 3 * 4")).toBe(
      "snake_case and SCREAMING_CASE, 2 * 3 * 4",
    );
    expect(firstLine("`my_file.go` changed")).toBe("my_file.go changed");
  });

  it("keeps a code span's text as it is", () => {
    expect(firstLine("Edit `__init__.py` and `**kwargs`")).toBe("Edit __init__.py and **kwargs");
  });

  it("drops the half of a pair a cut left", () => {
    // Cut inside a code span, and inside a bold: no mark shows.
    expect(firstLine("**APPROVE** on `wt/productivity/fronty/row-preview-cl")).toBe(
      "APPROVE on wt/productivity/fronty/row-preview-cl",
    );
    expect(firstLine("Merged `x`, then **all the tests pa")).toBe(
      "Merged x, then all the tests pa",
    );
    expect(firstLine("See ~~the old")).toBe("See the old");
  });
});

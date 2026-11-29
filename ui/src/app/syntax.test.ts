import { describe, expect, it } from "vitest";
import { diffFiles } from "./diff";
import { highlight, type Lines, languageOf } from "./syntax";

/** Each line's runs as `text` or `text:type` (the innermost token), to compare at a glance. */
function shown(lines: Lines): string[][] {
  return lines.map((pieces) =>
    pieces.map((p) => {
      const inner = p.classes.at(-1)?.replace(/^token /, "");
      return inner ? `${p.text}:${inner}` : p.text;
    }),
  );
}

describe("languageOf", () => {
  it.each([
    ["ui/src/App.tsx", "tsx"],
    ["a/b.jsx", "tsx"],
    ["index.js", "tsx"],
    ["x.mjs", "tsx"],
    ["x.cjs", "tsx"],
    ["ui/src/app/diff.ts", "typescript"],
    ["vite.config.mts", "typescript"],
    ["x.cts", "typescript"],
    ["internal/workflow/prune.go", "go"],
    ["contracts/Token.sol", "solidity"],
    ["App.swift", "swift"],
    ["Main.kt", "kotlin"],
    ["build.gradle.kts", "kotlin"],
    ["Main.java", "java"],
    ["scripts/run.sh", "bash"],
    ["x.bash", "bash"],
    ["x.zsh", "bash"],
    ["Makefile", "makefile"],
    ["sub/GNUmakefile", "makefile"],
    ["rules.mk", "makefile"],
    ["justfile", "just"],
    ["Justfile", "just"],
    [".justfile", "just"],
    ["sub/tasks.just", "just"],
  ])("%s is %s", (path, lang) => expect(languageOf(path)).toBe(lang));

  it.each(["README.md", "go.mod", "styles.css", "Dockerfile", "noext", "a.ts/README", "x.TSX.bak"])(
    "leaves %s plain",
    (path) => expect(languageOf(path)).toBeUndefined(),
  );
});

describe("highlight", () => {
  it("highlights a file line by line, keeping a comment over lines one", async () => {
    const lines = await highlight("/* one\n   two */\nconst n = 1;\n", "typescript");
    expect(shown(lines)).toEqual([
      ["/* one:comment"],
      ["   two */:comment"],
      ["const:keyword", " n ", "=:operator", " ", "1:number", ";:punctuation"],
    ]);
  });

  it("reads a TypeScript assertion as a type, not a JSX tag", async () => {
    const [line] = await highlight("const n = <number>value;", "typescript");
    expect(shown([line]).flat()).not.toContain("<:punctuation");
    expect(line.some((p) => p.classes.some((c) => c.includes("tag")))).toBe(false);
  });

  it("highlights each side of a hunk as one text, the marker plain", async () => {
    const [file] = diffFiles(
      [
        "diff --git a/x.go b/x.go",
        "--- a/x.go",
        "+++ b/x.go",
        "@@ -1,3 +1,3 @@",
        " /* a comment",
        "-   old */",
        "+   new */",
        " x := 1",
        "@@ -10,1 +10,1 @@",
        "-return 1",
        "+return 2",
      ].join("\n"),
    );
    expect(shown(await highlight(file.lines, "go"))).toEqual([
      [],
      [" ", "/* a comment:comment"],
      ["-", "   old */:comment"],
      ["+", "   new */:comment"],
      [" ", "x ", ":=:operator", " ", "1:number"],
      [],
      ["-", "return:keyword", " ", "1:number"],
      ["+", "return:keyword", " ", "2:number"],
    ]);
  });

  it("highlights a justfile", async () => {
    const lines = await highlight(
      [
        "# Build it",
        'set shell := ["bash", "-c"]',
        'out := "dist"',
        "[group('dev')]",
        "build target='ui': deps",
        "    echo {{out}}/{{target}}",
      ].join("\n"),
      "just",
    );
    const tokens = shown(lines).map((l) =>
      l.filter((r) => r.includes(":") && !r.endsWith(":punctuation")),
    );
    expect(tokens).toEqual([
      ["# Build it:comment"],
      ["set:keyword", ":=:operator", '"bash":string', '"-c":string'],
      ["out:variable", ":=:operator", '"dist":string'],
      ["[group('dev')]:attribute constant"],
      ["build:function", "'ui':string"],
      ["out:interpolation", "/:operator", "target:interpolation"],
    ]);
  });
});

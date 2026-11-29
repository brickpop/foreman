import { describe, expect, it } from "vitest";
import { diffFiles } from "./diff";
import { highlight, type Lines, languageOf } from "./syntax";

/** Each line's runs as `text` or `text:type` (the innermost token), to compare at a glance. */
function shown(lines: Lines): string[][] {
  return lines.map((pieces) =>
    pieces.map((p) => {
      const inner = p.classes.at(-1)?.replaceAll("syn-", "");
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
    ["src/main.rs", "rust"],
    ["wiki/index.md", "markdown"],
    ["README.markdown", "markdown"],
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
    [".github/workflows/ci.yaml", "yaml"],
    ["compose.yml", "yaml"],
    ["Cargo.toml", "toml"],
    ["wiki/wiki.toml", "toml"],
    ["package.json", "json"],
    ["ui/tsconfig.json", "json"],
    [".vscode/settings.jsonc", "json"],
  ])("%s is %s", (path, lang) => expect(languageOf(path)).toBe(lang));

  it.each(["go.mod", "styles.css", "Dockerfile", "noext", "a.ts/README", "x.TSX.bak"])(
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

  it.each([
    ["rust", "fn main() {}"],
    ["java", "public class A {}"],
    ["kotlin", "fun main() {}"],
    ["swift", "func main() {}"],
    ["makefile", "ifeq ($(A),1)\nendif"],
  ])("highlights %s, a grammar loaded on demand", async (lang, code) => {
    const [line] = await highlight(code, lang);
    expect(line.some((p) => p.classes.some((c) => c.includes("syn-keyword")))).toBe(true);
  });

  it("highlights YAML", async () => {
    const lines = await highlight("# CI\nname: test\nretries: 3\non: [push]", "yaml");
    expect(shown(lines)).toEqual([
      ["# CI:comment"],
      ["name:key atrule", "::punctuation", " test"],
      ["retries:key atrule", "::punctuation", " ", "3:number"],
      ["on:key atrule", "::punctuation", " ", "[:punctuation", "push", "]:punctuation"],
    ]);
  });

  it("highlights TOML", async () => {
    const lines = await highlight('[package]\nname = "foreman" # the app\nedition = 2024', "toml");
    expect(shown(lines)).toEqual([
      ["[:punctuation", "package:table class-name", "]:punctuation"],
      [
        "name:key property",
        " ",
        "=:punctuation",
        " ",
        '"foreman":string',
        " ",
        "# the app:comment",
      ],
      ["edition:key property", " ", "=:punctuation", " ", "2024:number"],
    ]);
    // Never Prism's bare names: `table` is also Tailwind's display: table.
    const classes = lines.flat().flatMap((p) => p.classes.flatMap((c) => c.split(" ")));
    expect(classes.filter((c) => !c.startsWith("syn-"))).toEqual([]);
  });

  it("highlights Markdown", async () => {
    const lines = await highlight(
      "---\ntitle: x\n---\n# Title\n\nSome **bold** and `code`.",
      "markdown",
    );
    const classes = lines.flat().flatMap((p) => p.classes.flatMap((c) => c.split(" ")));
    // The front matter, as YAML (a wiki entry's header).
    expect(classes).toEqual(
      expect.arrayContaining(["syn-key", "syn-title", "syn-bold", "syn-code-snippet"]),
    );
  });

  it("highlights JSON", async () => {
    const lines = await highlight('{\n  "private": true,\n  "port": 8888\n}', "json");
    expect(shown(lines)).toEqual([
      ["{:punctuation"],
      ["  ", '"private":property', "::operator", " ", "true:boolean", ",:punctuation"],
      ["  ", '"port":property', "::operator", " ", "8888:number"],
      ["}:punctuation"],
    ]);
  });

  it("highlights a justfile", async () => {
    const lines = await highlight(
      [
        '# Build it, "quoted"',
        'set shell := ["bash", "-c"]',
        'out := "dist"',
        'color := "#fff"',
        'url := "https://x/#top"',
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
      ['# Build it, "quoted":comment'],
      ["set:keyword", ":=:operator", '"bash":string', '"-c":string'],
      ["out:variable", ":=:operator", '"dist":string'],
      ["color:variable", ":=:operator", '"#fff":string'],
      ["url:variable", ":=:operator", '"https://x/#top":string'],
      ["[group('dev')]:attribute constant"],
      ["build:function", "'ui':string"],
      ["out:interpolation", "/:operator", "target:interpolation"],
    ]);
  });
});

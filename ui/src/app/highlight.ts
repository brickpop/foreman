import type { Element, Root, RootContent } from "hast";
import bash from "refractor/bash";
import { refractor, type Syntax } from "refractor/core";
import go from "refractor/go";
import json from "refractor/json";
import markdown from "refractor/markdown";
import solidity from "refractor/solidity";
import toml from "refractor/toml";
import tsx from "refractor/tsx";
import typescript from "refractor/typescript";
import yaml from "refractor/yaml";
import type { DiffLine } from "./diff";
import { just } from "./justGrammar";
import type { Lines, Piece } from "./syntax";

// The highlighter, a chunk of its own (app/syntax.ts loads it): refractor, the grammars it
// holds, and the code turned into lines of text runs, which React shows as text, never HTML.

for (const g of [tsx, typescript, go, solidity, bash, just, yaml, toml, json, markdown])
  refractor.register(g);

/** The less common languages, each a chunk of its own, loaded the first time a file needs it
 * (the CEO, 2026-11-29). The grammars above are in nearly every repo. */
const onDemand: Record<string, () => Promise<{ default: Syntax }>> = {
  rust: () => import("refractor/rust"),
  java: () => import("refractor/java"),
  kotlin: () => import("refractor/kotlin"),
  swift: () => import("refractor/swift"),
  makefile: () => import("refractor/makefile"),
};

/** Makes sure a language's grammar is registered. */
export async function ready(lang: string) {
  const load = onDemand[lang];
  if (load && !refractor.registered(lang)) refractor.register((await load()).default);
}

/** A file's text, highlighted, one entry per line. */
export function textLines(text: string, lang: string): Lines {
  return split(refractor.highlight(text.replace(/\n$/, ""), lang));
}

/** A file's diff, highlighted. Within each hunk, its old side (the lines kept and removed) and
 * its new side (kept and added) are each highlighted as one text, so a comment or a string over
 * several lines stays one. A line's first character (+, - or a space) stays plain. Hunk headers
 * and notes have no pieces. */
export function diffLines(lines: DiffLine[], lang: string): Lines {
  const out: Lines = lines.map(() => []);
  let start = 0;
  const flush = (end: number) => {
    for (const side of ["old", "new"] as const) {
      const at: number[] = [];
      for (let i = start; i < end; i++) {
        const k = lines[i].kind;
        if (k === "ctx" || k === (side === "old" ? "del" : "add")) at.push(i);
      }
      if (at.length === 0) continue;
      const code = at.map((i) => lines[i].text.slice(1)).join("\n");
      split(refractor.highlight(code, lang)).forEach((pieces, n) => {
        out[at[n]] = [{ text: lines[at[n]].text[0], classes: [] }, ...pieces];
      });
    }
  };
  lines.forEach((l, i) => {
    if (l.kind === "hunk") {
      flush(i);
      start = i + 1;
    }
  });
  flush(lines.length);
  return out;
}

/** A highlighted tree as lines of text runs: a token over several lines is cut at each. */
function split(root: Root): Lines {
  const lines: Lines = [[]];
  const walk = (nodes: RootContent[], classes: string[]) => {
    for (const n of nodes) {
      if (n.type === "element") walk(n.children, [...classes, classOf(n)]);
      else if (n.type === "text")
        n.value.split("\n").forEach((text, i) => {
          if (i > 0) lines.push([]);
          if (text) lines[lines.length - 1].push({ text, classes } satisfies Piece);
        });
    }
  };
  walk(root.children, []);
  return lines;
}

/** An element's token types as our classes, `token keyword` as `syn-keyword`: Prism's own names
 * (`table`, `italic`, …) would also be Tailwind's utilities. */
function classOf(e: Element): string {
  const c = e.properties.className;
  return (Array.isArray(c) ? c : [c])
    .filter((name) => name && name !== "token")
    .map((name) => `syn-${name}`)
    .join(" ");
}

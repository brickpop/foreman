import type { DiffLine } from "./diff";

// Syntax highlighting for source files (wiki/product/features/repos.md, reviews.md): which
// language a file is in, picked by its name. The highlighter itself (app/highlight.ts) is a
// chunk of its own, loaded the first time a file needs it.

/** A file's language, by its whole name (lowercase) or its extension. Adding a language is one
 * line here, plus its grammar in app/highlight.ts (bundled, or in `onDemand`). TypeScript
 * files use `typescript`, not `tsx`: TSX reads a type assertion such as `<number>value` as a
 * tag. */
const languages: Record<string, string> = {
  ".js": "tsx",
  ".jsx": "tsx",
  ".tsx": "tsx",
  ".mjs": "tsx",
  ".cjs": "tsx",
  ".ts": "typescript",
  ".mts": "typescript",
  ".cts": "typescript",
  ".go": "go",
  ".rs": "rust",
  ".sol": "solidity",
  ".swift": "swift",
  ".kt": "kotlin",
  ".kts": "kotlin",
  ".java": "java",
  ".sh": "bash",
  ".bash": "bash",
  ".zsh": "bash",
  makefile: "makefile",
  gnumakefile: "makefile",
  ".mk": "makefile",
  ".yaml": "yaml",
  ".yml": "yaml",
  ".toml": "toml",
  ".json": "json",
  ".jsonc": "json",
  ".md": "markdown",
  ".markdown": "markdown",
  justfile: "just",
  ".justfile": "just",
  ".just": "just",
};

/** The language to highlight a file in, or none: it stays plain text. */
export function languageOf(path: string): string | undefined {
  const name = path.slice(path.lastIndexOf("/") + 1).toLowerCase();
  const dot = name.lastIndexOf(".");
  return languages[name] ?? (dot >= 0 ? languages[name.slice(dot)] : undefined);
}

/** Past this many lines, a file or a diff stays plain text: highlighting it would take more than
 * about 150 ms. */
export const maxLines = 5000;

/** A run of text and the token classes it sits in, outermost first (as styles.css names them,
 * "syn-keyword"); none for plain text. */
export type Piece = { text: string; classes: string[] };

/** Highlighted text, one entry per line. */
export type Lines = Piece[][];

/** What gets highlighted: a file's text, or a file's diff. */
export type Source = string | DiffLine[];

/** Highlights a file's text or diff once its grammar is loaded. */
export async function highlight(source: Source, lang: string): Promise<Lines> {
  const h = await import("./highlight");
  await h.ready(lang);
  return typeof source === "string" ? h.textLines(source, lang) : h.diffLines(source, lang);
}

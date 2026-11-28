import type { RailModel, RailProject } from "./rail";

// The project switcher's list (wiki/product/features/app-shell.md#the-project-switcher):
// every project, hidden ones included, filtered and ranked by what the CEO types.

export type SwitcherRow = {
  project: RailProject;
  hidden: boolean;
  /** The part of its name the query matched, [start, end), to show in bold. */
  match?: [number, number];
};

/** Text folded for matching, case and accents aside, with where each of its characters came
 * from in the original: at[i] is the original's index of folded character i. */
function fold(text: string): { text: string; at: number[] } {
  let out = "";
  const at: number[] = [];
  let i = 0;
  for (const ch of text) {
    const f = ch.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
    out += f;
    for (let k = 0; k < f.length; k++) at.push(i);
    i += ch.length;
  }
  return { text: out, at };
}

const wordChar = /[\p{L}\p{N}]/u;

/** Where in `name` (folded) `q` starts a word, after the first character: -1 if nowhere. */
function wordStart(name: string, q: string): number {
  for (let i = name.indexOf(q, 1); i > 0; i = name.indexOf(q, i + 1)) {
    if (!wordChar.test(name[i - 1])) return i;
  }
  return -1;
}

/** How a project matches `q` (folded, not empty): its rank (0 its name starts with it, 1 a
 * word of its name does, 2 its name holds it, 3 its id does) and the part of its name. */
function matchOf(
  p: RailProject,
  q: string,
): { rank: number; match?: [number, number] } | undefined {
  const name = fold(p.name);
  const word = wordStart(name.text, q);
  const inside = name.text.indexOf(q);
  const [rank, at] = name.text.startsWith(q) ? [0, 0] : word > 0 ? [1, word] : [2, inside];
  if (at >= 0) {
    // From the first matched character's start to the last one's end, in the original.
    const last = name.at[at + q.length - 1];
    let end = last + String.fromCodePoint(p.name.codePointAt(last) ?? 0).length;
    // With its accents written apart, as combining marks.
    while (/\p{M}/u.test(p.name[end] ?? "")) end++;
    return { rank, match: [name.at[at], end] };
  }
  return fold(p.id).text.includes(q) ? { rank: 3 } : undefined;
}

/** The switcher's rows for `query`: with none, every project in the rail's order, then the
 * hidden ones; else those that match, best first, ties in that same order. */
export function switcherRows(model: RailModel, query: string): SwitcherRow[] {
  const all = [
    ...model.projects.map((project) => ({ project, hidden: false })),
    ...model.hidden.map((project) => ({ project, hidden: true })),
  ];
  const q = fold(query.trim()).text;
  if (!q) return all;
  return all
    .flatMap((row) => {
      const m = matchOf(row.project, q);
      return m ? [{ ...row, ...m }] : [];
    })
    .sort((a, b) => a.rank - b.rank)
    .map(({ rank: _, ...row }) => row);
}

/** The row selected at first: with no query, the first that isn't the open project; with
 * one, the first match. -1 when there are none. */
export function firstPick(rows: SwitcherRow[], open: string | undefined, query: string): number {
  if (rows.length === 0) return -1;
  if (query.trim()) return 0;
  return Math.max(
    0,
    rows.findIndex((r) => r.project.id !== open),
  );
}

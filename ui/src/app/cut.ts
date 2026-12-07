import type { Nodes, Parent, Root, RootContent } from "mdast";

/**
 * Keeps a Markdown text's first `chars` characters (code points), cut in its parsed tree rather
 * than in its source, so the cut never leaves half a link, an unclosed code block or a table
 * without its header: what starts past the cut is dropped, and the text or code it falls in is
 * cut there. The last text shown ends with "…", the cut between two blocks too, so it never
 * looks finished. A text no longer than `chars` is kept whole.
 */
export function remarkCut(chars: number) {
  return () => (tree: Root, file: { value: unknown }) => {
    const source = String(file.value);
    // The tree's offsets count UTF-16 units: the cut's, after `chars` code points.
    const at = [...source].slice(0, chars).join("").length;
    if (at >= source.length) return;
    cut(tree, at);
    ellipsis(tree);
  };
}

/** A link's or a footnote's definition: kept wherever it is, so a reference before the cut
 * still finds it. It shows nothing where it stands. */
const definition = (n: Nodes) => n.type === "definition" || n.type === "footnoteDefinition";

const start = (n: Nodes) => n.position?.start.offset ?? 0;

function cut(node: Parent, at: number): void {
  node.children = node.children.filter((c) => start(c) < at || definition(c));
  const last = lastShown(node, (c) => start(c) < at);
  if (!last || (last.position?.end.offset ?? 0) <= at) return;
  if ("children" in last) {
    cut(last, at);
    // The cut fell before its first child (a list item's text, a link's): nothing left to show.
    if (last.children.length === 0) node.children = node.children.filter((c) => c !== last);
  }
  // A text, inline code or code block: its value from its start, near enough (its marks and
  // escapes aren't in it).
  else if ("value" in last) last.value = last.value.slice(0, Math.max(at - start(last), 1));
}

/** "…" after the last text or code shown in a node. */
function ellipsis(node: Nodes): void {
  const last = "children" in node ? lastShown(node, () => true) : undefined;
  if (last) ellipsis(last);
  else if ("value" in node) node.value += "…";
}

/** A node's last child that shows where it stands (not a definition) and passes `keep`. */
function lastShown(node: Parent, keep: (n: RootContent) => boolean): RootContent | undefined {
  return [...node.children].reverse().find((c) => !definition(c) && keep(c));
}

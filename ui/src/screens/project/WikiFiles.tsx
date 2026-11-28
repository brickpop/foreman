import { useNavigate, useSearch } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import type { Node } from "../../api/client";
import { useTree } from "../../app/queries";
import { TreeChildren, TreeRow } from "../../components/FileTree";
import { WarningIcon } from "../../components/icons";
import { Dot, Loading } from "../../components/ui";
import { useProject } from "./useProject";

// The Wiki's file tree, in the side panel (wiki/product/features/wiki-reader.md):
// the entries by title, folders folded but the one holding the entry open, a dot
// on what changed since the CEO last looked.

/** The tree; picking an entry opens it in the Wiki section. */
export function WikiFiles({ onPicked }: { onPicked: () => void }) {
  const { id: project } = useProject();
  const { entry } = useSearch({ from: "/projects/$project/wiki" });
  const navigate = useNavigate();
  const tree = useTree(project);
  if (tree.error) return <p className="m-0 px-1.5 text-[12.5px] text-err">{tree.error.message}</p>;
  if (tree.isPending) return <Loading rows={6} />;
  const open = (path: string) => {
    navigate({ to: "/projects/$project/wiki", params: { project }, search: { entry: path } });
    onPicked();
  };
  return <Tree nodes={tree.data} current={entry ?? "index.md"} onOpen={open} />;
}

function hasChanged(nodes: Node[]): boolean {
  return nodes.some((n) => n.changed || hasChanged(n.children));
}

/** Whether a folder holds the current entry: those start expanded. */
function holds(n: Node, path: string): boolean {
  return n.children.some((c) => c.path === path || holds(c, path));
}

/** An entry's name in the tree: its title, and a folder's page says it is one
 * (the CEO, 2026-11-05: a folder's index.md went unnoticed). */
export function treeLabel(n: Node): string {
  if (!n.title) return n.path;
  return n.path === "index.md" || n.path.endsWith("/index.md") ? `${n.title} - index.md` : n.title;
}

/** An entry whose header couldn't be read, named with the reason: the entry
 * still opens, so amber, a thing to fix. */
export function UnreadableMark({ error }: { error: string }) {
  const name = `Frontmatter couldn't be read: ${error}`;
  return (
    <span role="img" aria-label={name} title={name} className="text-attnTx">
      <WarningIcon />
    </span>
  );
}

function Tree({
  nodes,
  current,
  onOpen,
}: {
  nodes: Node[];
  current: string;
  onOpen: (path: string) => void;
}) {
  return nodes.map((n) =>
    n.folder ? (
      <Folder key={n.path} node={n} current={current} onOpen={onOpen} />
    ) : (
      <TreeRow
        key={n.path}
        current={n.path === current}
        onClick={() => onOpen(n.path)}
        after={
          <>
            {n.frontmatterError && <UnreadableMark error={n.frontmatterError} />}
            {n.changed && <Dot size={6} title="Changed since you last looked" />}
          </>
        }
      >
        {treeLabel(n)}
      </TreeRow>
    ),
  );
}

function Folder({
  node,
  current,
  onOpen,
}: {
  node: Node;
  current: string;
  onOpen: (path: string) => void;
}) {
  const [open, setOpen] = useState(holds(node, current));
  // Following a link into a collapsed folder opens it; a folder the CEO opened stays open.
  // biome-ignore lint/correctness/useExhaustiveDependencies: when the current entry changes
  useEffect(() => {
    if (holds(node, current)) setOpen(true);
  }, [current]);
  // The whole row toggles, and only that: its index.md is a row inside.
  return (
    <>
      <TreeRow
        folder
        open={open}
        onClick={() => setOpen(!open)}
        after={
          !open &&
          hasChanged(node.children) && <Dot size={6} title="Changed since you last looked" />
        }
      >
        {node.title || node.path}
      </TreeRow>
      {open && (
        <TreeChildren>
          <Tree nodes={node.children} current={current} onOpen={onOpen} />
        </TreeChildren>
      )}
    </>
  );
}

import { useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { byName, repoName, repoTitle } from "../../app/model";
import { useRepos, useRepoTree } from "../../app/queries";
import { crumbs, folderOf, shownAt } from "../../app/repos";
import { TreeChildren, TreeRow } from "../../components/FileTree";
import { RepoIcon } from "../../components/icons";
import { Loading } from "../../components/ui";
import { useProject } from "./useProject";

// The Repos' file trees, in the side panel (wiki/product/features/repos.md): the
// project's repos, its HQ last; each repo opened unfolds into its files on its branch.

type At = { repo: string; branch: string };

/** The repos, each opened one unfolded on its branch (the CEO, 2026-11-28): a click on
 * another repo goes to its page and unfolds it too; a click on an open repo folds it.
 * Picking a file opens it in the page, on its repo and branch. */
export function RepoFiles({ onPicked }: { onPicked: () => void }) {
  const project = useProject();
  const repos = useRepos(project.id);
  const navigate = useNavigate();
  const current = useParams({ strict: false }).repo;
  const search: { branch?: string; path?: string } = useSearch({ strict: false });
  // The repos opened, each at the branch last shown on its page, and those folded since.
  // Going to another repo, or another branch, opens it.
  const [opened, setOpened] = useState(new Map<string, string | undefined>());
  const [folded, setFolded] = useState(new Set<string>());
  const [shown, setShown] = useState<string>();
  const now = current && `${current}@${search.branch ?? ""}`;
  if (now !== shown) {
    setShown(now);
    if (current) {
      setOpened(new Map(opened).set(current, search.branch));
      setFolded(without(folded, current));
    }
  }
  if (repos.isError)
    return <p className="m-0 px-1.5 text-[12.5px] text-err">{repos.error.message}</p>;
  if (repos.isPending) return <Loading rows={4} />;
  const list = repos.data;
  const hq = list.find((r) => r.hq);
  const ids = [...byName(project.repos).map((r) => r.id), ...(hq ? [hq.id] : [])].filter((id) =>
    list.some((r) => r.id === id),
  );
  return ids.map((id) => {
    const open = opened.has(id) && !folded.has(id);
    const at = open && shownAt(list, id, opened.get(id));
    return (
      <div key={id} className="flex flex-col">
        <TreeRow
          folder
          open={open}
          current={id === current && !search.path}
          title={repoTitle(project, id)}
          icon={<RepoIcon />}
          onClick={() => {
            if (open) setFolded(new Set(folded).add(id));
            else if (id === current) setFolded(without(folded, id));
            else
              navigate({
                to: "/projects/$project/repos/$repo",
                params: { project: project.id, repo: id },
                search: { branch: opened.get(id) },
              });
          }}
        >
          {repoName(project, id)}
        </TreeRow>
        {at && (
          <TreeChildren>
            {/* Keyed by branch: another branch's tree starts folded. */}
            <Tree
              key={at.branch}
              project={project.id}
              at={at}
              path={id === current ? (search.path ?? "") : ""}
              onPick={(path) => {
                navigate({
                  to: "/projects/$project/repos/$repo",
                  params: { project: project.id, repo: id },
                  search: { branch: opened.get(id), path },
                });
                onPicked();
              }}
            />
          </TreeChildren>
        )}
      </div>
    );
  });
}

/** A copy of a set, without one entry. */
function without(set: Set<string>, id: string): Set<string> {
  const next = new Set(set);
  next.delete(id);
  return next;
}

/** The branch's files as a tree: a folder opens in place (read when opened),
 * a file opens in the page. The folders above the file open are open. */
function Tree({
  project,
  at,
  path,
  onPick,
}: {
  project: string;
  at: At;
  path: string;
  onPick: (path: string) => void;
}) {
  const [open, setOpen] = useState(() => new Set(above(path)));
  // A link to a file far down opens its folders; the CEO's folding stays.
  useEffect(() => {
    setOpen((now) => new Set([...now, ...above(path)]));
  }, [path]);
  const toggle = (folder: string) =>
    setOpen((now) => {
      const next = new Set(now);
      if (!next.delete(folder)) next.add(folder);
      return next;
    });
  return (
    <div className="flex flex-col">
      <Folder
        project={project}
        at={at}
        path=""
        depth={0}
        open={open}
        selected={path}
        onToggle={toggle}
        onPick={onPick}
      />
    </div>
  );
}

/** The folders a path is in, outermost first. */
const above = (path: string) => crumbs(folderOf(path)).map((c) => c.path);

function Folder({
  project,
  at,
  path,
  depth,
  open,
  selected,
  onToggle,
  onPick,
}: {
  project: string;
  at: At;
  path: string;
  depth: number;
  open: Set<string>;
  selected: string;
  onToggle: (folder: string) => void;
  onPick: (path: string) => void;
}) {
  const tree = useRepoTree(project, at.repo, at.branch, path);
  if (tree.isPending) return <Loading rows={depth === 0 ? 6 : 1} />;
  if (tree.isError)
    return <p className="m-0 px-1.5 py-1 text-[12.5px] text-err">{tree.error.message}</p>;
  if (tree.data.length === 0 && depth === 0)
    return <p className="m-0 px-2 text-[13px] text-tx4">Nothing committed here yet.</p>;
  return tree.data.map((e) => {
    const to = path ? `${path}/${e.name}` : e.name;
    if (e.kind === "module")
      return (
        <TreeRow key={e.name} mono after={<span className="font-sans text-[11px]">submodule</span>}>
          {e.name}
        </TreeRow>
      );
    if (e.kind === "dir") {
      const isOpen = open.has(to);
      return (
        <div key={e.name} className="flex flex-col">
          <TreeRow folder mono open={isOpen} onClick={() => onToggle(to)}>
            {e.name}
          </TreeRow>
          {isOpen && (
            <TreeChildren>
              <Folder
                project={project}
                at={at}
                path={to}
                depth={depth + 1}
                open={open}
                selected={selected}
                onToggle={onToggle}
                onPick={onPick}
              />
            </TreeChildren>
          )}
        </div>
      );
    }
    return (
      <TreeRow
        key={e.name}
        mono
        current={to === selected}
        onClick={() => onPick(to)}
        after={e.kind === "link" && <span className="font-sans text-[11px] text-tx4">link</span>}
      >
        {e.name}
      </TreeRow>
    );
  });
}

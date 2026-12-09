import { useParams, useSearch } from "@tanstack/react-router";
import {
  createContext,
  type ReactNode,
  type RefObject,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import type { RepoDiff } from "../../api/client";
import { diffFiles, type FileDiff } from "../../app/diff";
import { fileTree, type TreeNode, treeOrder } from "../../app/fileTree";
import type { Held } from "../../app/inbox";
import { useRepoName, useReview, useReviewDiff } from "../../app/queries";
import { decidedAs, hasSince } from "../../app/reviews";
import { TreeChildren, TreeRow } from "../../components/FileTree";
import { Chevron, FileChangeIcon, FolderIcon } from "../../components/icons";

// A review's changed files, read in two places at once (wiki/product/features/reviews.md):
// the side panel's file tree and the page's diffs. What the CEO folded and which file they
// are reading live here, once, for both.

/** A file's id: its box's in the diffs, and its row's in the tree. */
export const fileId = (repo: string, path: string) => `file:${repo}/${path}`;

/** A repo of the review with its changed files, in the tree's order. */
export type ReviewRepo = RepoDiff & { files: FileDiff[] };

type Tree = {
  /** The review shown: the URL's, else the one previewed. */
  id: string;
  /** Shows a review on the Inbox while nothing is picked (none: stop). */
  preview: (review?: string) => void;
  review: ReturnType<typeof useReview>;
  diff: ReturnType<typeof useReviewDiff>;
  /** The change since the CEO's last review, instead of against its target. */
  since: boolean;
  repos: ReviewRepo[];
  /** The CEO's fold or unfold of each file, by fileId; one not touched yet is as
   * foldedAtFirst has it. */
  folds: Map<string, boolean>;
  fold: (file: string, on: boolean) => void;
  /** The repos folded: their files leave the tree and the diffs (the CEO, 2026-11-05). */
  shut: Set<string>;
  shutRepo: (repo: string, on: boolean) => void;
  /** The tree's folders folded, by repo and path: every other one is open. */
  folded: Set<string>;
  toggleFolder: (key: string) => void;
  /** The file being read, by fileId: lit in the tree (the CEO, 2026-11-07). */
  reading?: string;
  setReading: (file?: string) => void;
  /** The diffs' scrolling pane, and the file a click in the tree pinned there until the
   * diffs scroll on (a short last file never reaches the top). */
  pane: RefObject<HTMLDivElement | null>;
  pin: RefObject<{ id: string; scroll: number } | undefined>;
  /** Goes to a file from the tree: unfolds it and its repo, and scrolls the diffs to it. */
  open: (repo: string, path: string) => void;
  /** The Inbox entry previewed while nothing is picked (app/inbox.ts previewed): kept here,
   * around the sections, as the panel's list and the page both show it; a review opened
   * becomes it, so back from its page the Inbox previews it. */
  held?: Held;
  hold: (held?: Held) => void;
};

const TreeContext = createContext<Tree | undefined>(undefined);

/** The open review's tree, for the panel and the page; around a project's sections. */
export function ReviewTreeProvider({ children }: { children: ReactNode }) {
  // The review in the URL, else the one the Inbox previews while nothing is picked.
  const routed = useParams({ strict: false }).review ?? "";
  const [previewing, preview] = useState<string>();
  const id = routed || previewing || "";
  const search: { since?: true } = useSearch({ strict: false });
  const review = useReview(id);
  const v = review.data;
  const since = search.since === true && v !== undefined && hasSince(v);
  const diff = useReviewDiff(v ? id : "", since);
  // Worked out once per diff: a big review has tens of thousands of lines.
  const repos = useMemo(
    () => (diff.data ?? []).map((d) => ({ ...d, files: treeOrder(diffFiles(d.diff)) })),
    [diff.data],
  );
  const [folds, setFolds] = useState<Map<string, boolean>>(new Map());
  const [shut, setShut] = useState<Set<string>>(new Set());
  const [folded, setFolded] = useState<Set<string>>(new Set());
  const [reading, setReading] = useState<string>();
  // Another review starts as it first shows.
  const [shown, setShown] = useState(id);
  const [held, hold] = useState<Held | undefined>(routed ? { id: routed } : undefined);
  if (shown !== id) {
    setShown(id);
    if (routed) hold({ id: routed });
    setFolds(new Map());
    setShut(new Set());
    setFolded(new Set());
    setReading(undefined);
  }
  const pane = useRef<HTMLDivElement>(null);
  const pin = useRef<{ id: string; scroll: number }>(undefined);
  const fold = useCallback(
    (file: string, on: boolean) => setFolds((now) => new Map(now).set(file, on)),
    [],
  );
  const shutRepo = useCallback(
    (repo: string, on: boolean) =>
      setShut((now) => {
        const next = new Set(now);
        if (on) next.add(repo);
        else next.delete(repo);
        return next;
      }),
    [],
  );
  const toggleFolder = useCallback(
    (key: string) =>
      setFolded((now) => {
        const next = new Set(now);
        if (!next.delete(key)) next.add(key);
        return next;
      }),
    [],
  );
  const open = useCallback(
    (repo: string, path: string) => {
      const file = fileId(repo, path);
      shutRepo(repo, false);
      fold(file, false);
      // After the unfold renders, so the file is where it will stay.
      requestAnimationFrame(() => {
        document.getElementById(file)?.scrollIntoView({ block: "start" });
        pin.current = { id: file, scroll: pane.current?.scrollTop ?? 0 };
        setReading(file);
      });
    },
    [shutRepo, fold],
  );
  const tree = useMemo(
    () => ({
      id,
      preview,
      review,
      diff,
      since,
      repos,
      folds,
      fold,
      shut,
      shutRepo,
      folded,
      toggleFolder,
      reading,
      setReading,
      pane,
      pin,
      open,
      held,
      hold,
    }),
    [
      id,
      review,
      diff,
      since,
      repos,
      folds,
      fold,
      shut,
      shutRepo,
      folded,
      toggleFolder,
      reading,
      open,
      held,
    ],
  );
  return <TreeContext value={tree}>{children}</TreeContext>;
}

export function useReviewTree(): Tree {
  const tree = useContext(TreeContext);
  if (!tree) throw new Error("useReviewTree outside ReviewTreeProvider");
  return tree;
}

/** The changed files, under each repo's row, as a folder tree (the CEO, 2026-11-11): chains of
 * lone folders compacted into one row, folders open at first. The list scrolls down as one,
 * each repo's row sticking at its top while its files pass under it; sideways, each repo's
 * files scroll on their own (the CEO, 2026-11-11). */
export function FilesPane() {
  const { review, repos, shut, shutRepo, folded, toggleFolder, reading, open } = useReviewTree();
  const v = review.data;
  const trees = useMemo(() => repos.map((r) => fileTree(r.files)), [repos]);
  const nav = useRef<HTMLElement>(null);
  // A lit row out of the tree's sight comes into it, the tree moving the least it can.
  // biome-ignore lint/correctness/useExhaustiveDependencies: on a change of the file read only
  useEffect(() => {
    nav.current?.querySelector("[aria-current]")?.scrollIntoView({ block: "nearest" });
  }, [reading]);
  if (!v) return null;
  // A review's only repo doesn't fold (the CEO, 2026-11-07).
  const onShut = repos.length > 1 ? shutRepo : undefined;

  const rows = (repo: string, nodes: TreeNode<FileDiff>[]): ReactNode =>
    nodes.map((n) => {
      if (n.kind === "file") {
        const f = n.item;
        return (
          <TreeRow
            key={f.path}
            current={fileId(repo, f.path) === reading}
            title={f.from ? `${f.from} → ${f.path}` : f.path}
            onClick={() => open(repo, f.path)}
            // How it changed, in the file icon's place (the CEO, 2026-11-28).
            icon={<FileChangeIcon change={f.change} />}
          >
            {n.name}
          </TreeRow>
        );
      }
      const key = `${repo}/${n.path}`;
      const isOpen = !folded.has(key);
      return (
        <div key={`${n.path}/`} className="flex flex-col">
          <TreeRow
            folder
            open={isOpen}
            // Folded over the file being read, the folder is lit in its place.
            current={!isOpen && reading?.startsWith(fileId(repo, `${n.path}/`))}
            title={n.path}
            // A plain folder, neutral grey even when lit (the CEO, 2026-11-28).
            icon={
              <span className="flex text-tx4">
                <FolderIcon open={false} />
              </span>
            }
            onClick={() => toggleFolder(key)}
          >
            {n.name}
          </TreeRow>
          {isOpen && <TreeChildren>{rows(repo, n.children)}</TreeChildren>}
        </div>
      );
    });

  return (
    <nav
      ref={nav}
      className="relative flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto overflow-x-hidden pb-3 text-[13px]"
    >
      {repos.map((r, i) => (
        <div key={r.repo} className="flex shrink-0 flex-col gap-0.5 first:pt-2">
          {/* On the panel's background, so rows passing under it never show at its corners. */}
          <div className="sticky top-0 z-10 flex flex-col bg-side pb-0.5">
            <RepoRow
              project={v.projectId}
              repo={r}
              decided={decidedAs(v, r.repo)}
              open={!shut.has(r.repo)}
              onToggle={onShut && (() => onShut(r.repo, !shut.has(r.repo)))}
            />
          </div>
          {!shut.has(r.repo) && r.files.length > 0 && (
            <div className="overflow-x-auto">
              {/* As wide as its widest row, so a long name scrolls its repo's files, not its row. */}
              <div className="flex w-max min-w-full flex-col">{rows(r.repo, trees[i])}</div>
            </div>
          )}
          {r.files.length === 0 && !shut.has(r.repo) && (
            <span className={`px-1.5 ${r.targetGone ? "text-err" : "text-tx4"}`}>
              {r.targetGone ? `${r.target} is gone.` : r.gone ? "Can't show it." : "No changes."}
            </span>
          )}
        </div>
      ))}
    </nav>
  );
}

/** A repo's head, in the tree and over its diffs: `<repo> → <target>` on its own raised band, so
 * one repo reads apart from the next (the CEO, 2026-11-05), and a click folds all its files.
 * Only with two repos or more: a review's only repo doesn't fold (the CEO, 2026-11-07). */
export function RepoRow({
  project,
  repo: r,
  decided,
  open,
  onToggle,
  big = false,
}: {
  project: string;
  repo: { repo: string; target: string; files: FileDiff[] };
  /** How it was decided (merged, dismissed…), or nothing while open. */
  decided: string;
  open: boolean;
  /** Folds or unfolds its files; none when it doesn't fold. */
  onToggle?: () => void;
  /** Over the diffs: roomier, with its counts. */
  big?: boolean;
}) {
  const repoName = useRepoName(project);
  const added = r.files.reduce((n, f) => n + f.added, 0);
  const removed = r.files.reduce((n, f) => n + f.removed, 0);
  const look = `flex min-w-0 shrink-0 items-center gap-2 rounded-md border border-line2 bg-raised text-left text-tx ${onToggle ? "hover:border-line3" : ""} ${big ? "px-3 py-2 text-[13.5px]" : "px-2 py-1.5 text-[12.5px]"}`;
  const inside = (
    <>
      {onToggle && <Chevron open={open} />}
      <span className="min-w-0 flex-1 truncate font-semibold" title={repoName.title(r.repo)}>
        {repoName.name(r.repo)} → <span className="font-mono">{r.target}</span>
        {decided && <span className="font-normal"> · {decided}</span>}
      </span>
      {big && r.files.length > 0 && (
        <span className="shrink-0 text-[12px] font-normal text-tx3">
          {r.files.length} {r.files.length === 1 ? "file" : "files"}{" "}
          <span className="text-ok">+{added}</span> <span className="text-err">−{removed}</span>
        </span>
      )}
    </>
  );
  if (!onToggle) return <div className={look}>{inside}</div>;
  return (
    <button
      type="button"
      aria-expanded={open}
      onClick={onToggle}
      title={open ? "Fold its files" : "Show its files"}
      className={look}
    >
      {inside}
    </button>
  );
}

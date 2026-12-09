import * as Menu from "@radix-ui/react-dropdown-menu";
import * as Popover from "@radix-ui/react-popover";
import { useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { memo, type ReactNode, useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { NewComment, RepoDiff, ReviewComment, Review as ReviewData } from "../../api/client";
import { type DiffLine, type FileDiff, foldedAtFirst } from "../../app/diff";
import { agentBranch, agentOf, linkLine, projectName, when } from "../../app/model";
import { reviewOf, sessionOf } from "../../app/project";
import {
  keys,
  useCommentChange,
  useDeployments,
  useProjects,
  useRepoName,
  useRepos,
  useReviewChange,
  useTeams,
} from "../../app/queries";
import {
  commentAt,
  type DismissChoice,
  decidedAs,
  diffKey,
  dismissChoices,
  dismissLabel,
  dismissRequest,
  drafts,
  hasSince,
  isOpen,
  keptLines,
  landsOn,
  lineKey,
  lostDrafts,
  lostNote,
  mergeHeads,
  mergeLabel,
  openRepos,
  placeComments,
  readingFile,
  reviewTeam,
  statusLabel,
  submoduleBlocks,
  toPush,
} from "../../app/reviews";
import { TextBox } from "../../components/AgentText";
import { HighlightedLine, useHighlighted } from "../../components/Highlighted";
import { Chevron, FileChangeIcon, TickBox } from "../../components/icons";
import { Confirm, Modal } from "../../components/Overlays";
import { RepoName } from "../../components/RepoName";
import { PushTargets } from "../../components/RepoSync";
import { useToast } from "../../components/Toasts";
import {
  Button,
  CopyButton,
  Empty,
  Loading,
  SectionLabel,
  SectionTitle,
  Segmented,
} from "../../components/ui";
import { BarActions } from "../Project";
import { fileId, RepoRow, useReviewTree } from "./ReviewTree";
import { useProject } from "./useProject";

// One review of a lead's branch (wiki/product/features/reviews.md): its files
// by repo, each file's diff with the CEO's comments on its lines, the general
// and outdated comments, and the decision: merge the repos ticked, request
// changes (sending the draft comments), or dismiss it.

/** The comments a screen part changes, and how. Where the CEO is writing a
 * new one goes to that file only (FileBox's writing), so opening a comment
 * box redraws one file, never the whole review. */
type Comments = {
  compose: (c?: NewComment) => void;
  add: (c: NewComment) => void;
  edit: (c: ReviewComment, body: string) => void;
  remove: (c: ReviewComment) => void;
  /** The review is open: comments can be written. */
  open: boolean;
  /** A new comment is on its way: kept, then shown. */
  adding: boolean;
};

/** A review's page: the one in the URL, or the one the Inbox previews (its body while nothing
 * is picked, the URL staying /inbox; its own links then pick it). */
export function Review() {
  const navigate = useNavigate();
  const repoName = useRepoName(useProject().id);
  const { id, review, diff, since, repos, folds, fold, shut, shutRepo, setReading, pane, pin } =
    useReviewTree();
  const v = review.data;
  const projects = useProjects();
  const teams = useTeams();
  const deployments = useDeployments();
  const toast = useToast();
  const failed = (e: Error) => toast({ title: "Not done", body: e.message, color: "var(--err)" });
  const [composing, compose] = useState<NewComment>();
  const add = useCommentChange(id, (c, n: NewComment) => c.reviews.addComment(id, n), failed);
  const edit = useCommentChange(
    id,
    (c, e: { comment: string; body: string }) => c.reviews.editComment(id, e.comment, e.body),
    failed,
  );
  const remove = useCommentChange(
    id,
    (c, comment: string) => c.reviews.deleteComment(id, comment),
    failed,
  );
  // Worked out once per change of the comments, not on each render: a big review has
  // tens of thousands of lines.
  const placed = useMemo(() => {
    const shown = new Set(
      repos.flatMap((r) =>
        r.files.flatMap((f) =>
          f.lines.map((l) => diffKey(r.repo, f.path, l)).filter((k) => k !== undefined),
        ),
      ),
    );
    return placeComments(v?.comments ?? [], since, shown);
  }, [repos, v?.comments, since]);
  // The file the CEO is reading, lit in the tree (the CEO, 2026-11-07). A click in the tree
  // pins its file until the diffs scroll on: a short last file never reaches the top.
  const findReading = useCallback(() => {
    const el = pane.current;
    if (!el) return;
    if (pin.current) {
      if (el.scrollTop === pin.current.scroll) return;
      pin.current = undefined;
    }
    const view = el.getBoundingClientRect();
    const files = [...el.querySelectorAll<HTMLElement>("section[id^='file:']")].map((box) => {
      const { top, bottom } = box.getBoundingClientRect();
      return { id: box.id, top, bottom };
    });
    setReading(readingFile(files, view.top, view.bottom));
  }, [pane, pin, setReading]);
  // Folding moves the files without a scroll.
  // biome-ignore lint/correctness/useExhaustiveDependencies: on a change of what the diffs show
  useEffect(findReading, [findReading, repos, folds, shut]);
  const open = v !== undefined && isOpen(v);
  const comments: Comments = useMemo(
    () => ({
      compose,
      add: (n) => add.mutate(n, { onSuccess: () => compose(undefined) }),
      edit: (c, body) => edit.mutate({ comment: c.id, body }),
      remove: (c) => remove.mutate(c.id),
      open,
      adding: add.isPending,
    }),
    [add.mutate, add.isPending, edit.mutate, remove.mutate, open],
  );

  if (review.error)
    return (
      <Page>
        <p className="text-err">{review.error.message}</p>
      </Page>
    );
  if (!v)
    return (
      <Page>
        <Loading rows={6} />
      </Page>
    );
  const lead = agentOf(teams.data ?? [], v.deploymentId, v.lead);
  // With one repo, its name on every file is noise.
  const manyRepos = new Set(v.mergeRequests.map((m) => m.repo)).size > 1;
  // Two panes under the header, each scrolling on its own: going to a file
  // moves the diffs, never the tree.
  return (
    <div className="flex h-full flex-col">
      <header className="flex shrink-0 flex-col gap-2 border-b border-line px-6 pt-5 pb-4">
        <h1
          className="min-w-0 truncate text-[22px] font-semibold tracking-[-0.02em]"
          title={v.title || v.branch}
        >
          {v.title || v.branch}
        </h1>
        {/* In the project's bar, at its right end (the CEO, 2026-11-30: the very top bar). */}
        <BarActions>
          <PushBranches review={v} />
        </BarActions>
        <p className="flex flex-wrap items-center gap-2 text-[14px] text-tx3">
          <span>
            {lead?.soul.name ?? v.lead} ·{" "}
            <Link
              to="/projects/$project/repos/$repo"
              params={{ project: v.projectId, repo: v.mergeRequests[0]?.repo ?? "" }}
              search={{ branch: v.branch }}
              title="Read the branch in Repos"
              className="font-mono text-tx2 hover:text-tx"
            >
              {v.branch}
            </Link>
            <CopyButton
              text={() => v.branch}
              label="Copy the branch name"
              className="-my-1 ml-0.5 size-6 align-middle"
            />{" "}
            · {statusLabel(v.status)} · {when(v.updatedAt)} · card{" "}
            <Link
              to="/projects/$project/wiki"
              params={{ project: v.projectId }}
              search={{ entry: v.entry }}
              title={v.entry}
              className="text-tx2 hover:text-tx"
            >
              {v.entryTitle || v.entry}
            </Link>
          </span>
        </p>
        <TextBox text={v.body} label="Description" />
        {v.withdrawnReason && (
          <p className="text-[14px] text-tx3">
            Withdrawn: {v.withdrawnReason}.
            {v.supersededBy && (
              <>
                {" "}
                Superseded by{" "}
                <Link
                  {...reviewOf(v.projectId, v.supersededBy)}
                  className="font-mono text-tx2 hover:text-tx"
                >
                  {v.supersededBy}
                </Link>
                .
              </>
            )}
          </p>
        )}
        {hasSince(v) && (
          <Segmented
            label="Which change"
            value={since ? "since" : "target"}
            onChange={(to) =>
              navigate({
                ...reviewOf(v.projectId, id),
                search: to === "since" ? { since: true } : {},
              })
            }
            options={[
              { value: "target", label: "Against its target" },
              { value: "since", label: "Since your last review" },
            ]}
          />
        )}
      </header>
      {/* The files' tree is the side panel's (InboxPanel). */}
      <div className="flex min-h-0 flex-1">
        {/* The padding is inside, not on the scrolling pane: a pane's own padding
            would hold a stuck file header 20px below its top, lines showing above. */}
        <div
          ref={pane}
          onScroll={findReading}
          className="relative min-w-0 flex-1 overflow-auto px-8"
        >
          <div className="flex flex-col gap-5 py-5">
            {diff.error && <p className="text-err">{diff.error.message}</p>}
            {diff.isPending && <Loading rows={8} />}
            {diff.data?.length === 0 && <Empty>Nothing to read: the review has no repo.</Empty>}
            <SubmoduleNotice project={v.projectId} diffs={repos} />
            {repos
              .filter((r) => r.targetGone)
              .map((r) => (
                <Empty key={r.repo}>
                  <RepoName project={v.projectId} id={r.repo} />: the branch it merges into,{" "}
                  {r.target}, is gone (deleted outside Foreman). Pick another branch for it below to
                  see its change and merge it.
                </Empty>
              ))}
            {repos
              .filter((r) => r.gone)
              .map((r) => (
                <Empty key={r.repo}>
                  <RepoName project={v.projectId} id={r.repo} />: the change can't be shown. It
                  wasn't recorded when the review was decided, or git no longer has its commits.
                </Empty>
              ))}
            {repos.map((r) => (
              <section key={r.repo} className="flex flex-col gap-5">
                {/* Each repo heads its files, so one reads apart from the next. */}
                <RepoRow
                  project={v.projectId}
                  repo={r}
                  decided={decidedAs(v, r.repo)}
                  open={!shut.has(r.repo)}
                  onToggle={
                    repos.length > 1 ? () => shutRepo(r.repo, !shut.has(r.repo)) : undefined
                  }
                  big
                />
                {!shut.has(r.repo) &&
                  r.files.map((f) => (
                    <FileBox
                      key={`${r.repo}/${f.path}`}
                      repo={r.repo}
                      repoLabel={manyRepos ? repoName.name(r.repo) : undefined}
                      head={r.head}
                      file={f}
                      since={since}
                      at={placed.at}
                      comments={comments}
                      writing={
                        composing?.repo === r.repo && composing.path === f.path
                          ? composing
                          : undefined
                      }
                      folded={folds.get(fileId(r.repo, f.path)) ?? foldedAtFirst(f) !== undefined}
                      onFold={fold}
                    />
                  ))}
              </section>
            ))}
            <Conversation
              general={placed.general}
              apart={[
                { label: "Outdated: their line changed since", list: placed.outdated },
                { label: "Not in this view", list: placed.elsewhere },
              ]}
              comments={comments}
            />
          </div>
        </div>
      </div>
      {isOpen(v) && (
        <DecisionBar
          review={v}
          lead={lead?.soul.name ?? "the lead"}
          diffs={diff.data}
          dismissAs={dismissChoices(
            reviewTeam(v, deployments.data ?? [], teams.data ?? []),
            projectName(projects.data, v.projectId),
          )}
          failed={failed}
        />
      )}
    </div>
  );
}

/** Push branch(es), in the project's bar: the branches the review's repos merge into or land on
 * that are ahead of origin, as after a merge (the CEO, 2026-11-30). */
function PushBranches({ review }: { review: ReviewData }) {
  const project = useProject();
  const repos = useRepos(project.id);
  if (!repos.data) return null;
  return <PushTargets project={project} targets={toPush(review, repos.data)} />;
}

function Page({ children }: { children?: ReactNode }) {
  return <div className="flex min-h-full flex-col gap-6 px-6 pt-5">{children}</div>;
}

const lineLook: Record<DiffLine["kind"], string> = {
  hunk: "bg-hover text-tx4",
  add: "bg-ok/10 text-ok",
  del: "bg-err/10 text-err",
  ctx: "text-tx3",
  meta: "text-tx4",
};

/** A highlighted line keeps its background; its text takes the code's colours. */
const codeLook: Record<DiffLine["kind"], string> = {
  ...lineLook,
  add: "bg-ok/10 text-tx2",
  del: "bg-err/10 text-tx2",
  ctx: "text-tx2",
};

/** One file's diff: its lines numbered on each side, the comments under the
 * line they're on, and a + on a line to comment on it. Its header folds it.
 * Memoized, and drawn by the browser only near the view (content-visibility),
 * so a review of hundreds of files stays quick: a click redraws its own file. */
const FileBox = memo(function FileBox({
  repo,
  repoLabel,
  head,
  file: f,
  since,
  at,
  comments,
  writing,
  folded,
  onFold,
}: {
  repo: string;
  /** The repo's name, shown when the review spans several (the CEO, 2026-11-30). */
  repoLabel?: string;
  head: string;
  file: FileDiff;
  since: boolean;
  at: Map<string, ReviewComment[]>;
  comments: Comments;
  /** The new comment being written on this file, if one is. */
  writing?: NewComment;
  folded: boolean;
  onFold: (file: string, folded: boolean) => void;
}) {
  const id = fileId(repo, f.path);
  // Highlighted once opened, and kept while folded.
  const highlighted = useHighlighted(f.path, folded ? undefined : f.lines);
  const why = folded ? foldedAtFirst(f) : undefined;
  const box = useRef<HTMLElement>(null);
  const header = useRef<HTMLButtonElement>(null);
  const toggle = () => {
    // Folding a file whose header is stuck at the top (its start scrolled
    // past) brings the file's start back, instead of leaving the next files
    // wherever the fold drops them.
    const stuck =
      !folded &&
      (box.current?.getBoundingClientRect().top ?? 0) <
        (header.current?.getBoundingClientRect().top ?? 0);
    onFold(id, !folded);
    if (stuck) requestAnimationFrame(() => box.current?.scrollIntoView({ block: "start" }));
  };
  return (
    // overflow-clip rounds the corners without breaking the sticky header;
    // stuck, the header is square, with nothing showing past its corners.
    <section
      ref={box}
      id={id}
      className="shrink-0 overflow-clip rounded-[10px] border border-line2"
    >
      <button
        ref={header}
        type="button"
        aria-expanded={!folded}
        onClick={toggle}
        className={`sticky top-0 z-10 flex w-full items-center gap-2 bg-panel px-3.5 py-2.5 text-left font-mono text-[12.5px] hover:brightness-110 ${folded ? "" : "border-b border-line2"}`}
      >
        <span className="text-tx3">
          <Chevron open={!folded} />
        </span>
        <FileChangeIcon change={f.change} />
        {repoLabel && <span className="shrink-0 font-sans text-tx4">{repoLabel}</span>}
        <FilePath from={f.from} path={f.path} />
        {why && <span className="shrink-0 font-sans text-[12px] text-tx4">{why}</span>}
        <span className="flex-1" />
        <span className="shrink-0 text-[11.5px] text-ok">+{f.added}</span>
        <span className="shrink-0 text-[11.5px] text-err">−{f.removed}</span>
      </button>
      {/* Folded, its lines aren't built at all; open, the browser draws them
          only near the view, holding their height (20px a line) meanwhile. */}
      {!folded && (
        <div
          className="bg-term py-1 font-mono text-[12.5px] leading-[1.6]"
          style={{
            contentVisibility: "auto",
            containIntrinsicSize: `auto ${f.lines.length * 20 + 8}px`,
          }}
        >
          {/* A pure rename, an empty new file, a mode change: nothing to number. */}
          {f.lines.length === 0 && (
            <p className="px-3.5 py-1 font-sans text-tx4">
              {f.change === "renamed" ? "Moved, its content unchanged." : "No lines changed."}
            </p>
          )}
          {f.lines.map((line, i) => {
            const pieces = highlighted?.[i];
            const key = diffKey(repo, f.path, line);
            const start = comments.open ? commentAt(repo, f.path, line, head, since) : undefined;
            const here =
              writing !== undefined &&
              lineKey(writing.repo, writing.path, writing.side as "new" | "old", writing.line) ===
                key;
            return (
              // biome-ignore lint/suspicious/noArrayIndexKey: a diff line's place is its identity
              <div key={i}>
                <div
                  className={`group grid grid-cols-[40px_40px_minmax(0,1fr)] ${(pieces?.length ? codeLook : lineLook)[line.kind]}`}
                >
                  <span className="relative pr-1.5 text-right text-tx4 select-none">
                    {start && (
                      <button
                        type="button"
                        aria-label={`Comment on line ${start.line}`}
                        onClick={() => comments.compose(start)}
                        className="absolute top-px left-0.5 hidden size-[18px] place-items-center rounded bg-acc pb-[3px] leading-none font-semibold text-accInk group-hover:grid"
                      >
                        +
                      </button>
                    )}
                    {line.old}
                  </span>
                  <span className="pr-1.5 text-right text-tx4 select-none">{line.new}</span>
                  <span className="px-2 whitespace-pre-wrap select-text">
                    {pieces?.length ? <HighlightedLine pieces={pieces} /> : line.text || " "}
                  </span>
                </div>
                {key && (at.get(key)?.length || here) && (
                  <div className="flex flex-col gap-2 border-y border-line bg-panel px-3 py-2.5 font-sans text-[14px]">
                    {at.get(key)?.map((c) => (
                      <CommentItem key={c.id} comment={c} comments={comments} />
                    ))}
                    {here && writing && (
                      <Composer
                        placeholder="What should change here?"
                        busy={comments.adding}
                        onSave={(body) => comments.add({ ...writing, body })}
                        onCancel={() => comments.compose(undefined)}
                      />
                    )}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
});

/** A file's path in its diff's header (the CEO, 2026-11-30): when it doesn't fit, its folders
 * are cut with "…" and its name stays whole; the whole of it (a rename's old path too) in the
 * tooltip. */
export function FilePath({ from, path }: { from?: string; path: string }) {
  const cut = path.lastIndexOf("/") + 1;
  return (
    <span className="flex min-w-0 font-medium text-tx" title={from ? `${from} → ${path}` : path}>
      {from && (
        <span className="min-w-0 shrink-[2] truncate font-normal text-tx3">{from} →&nbsp;</span>
      )}
      {cut > 0 && <span className="min-w-0 truncate">{path.slice(0, cut - 1)}</span>}
      <span className="shrink-0 whitespace-pre">
        {cut > 0 ? "/" : ""}
        {path.slice(cut)}
      </span>
    </span>
  );
}

/** One quiet notice above the diff: the submodules the branch adds or points
 * elsewhere, whose URLs the CEO's own git fetches once merged. None when there are
 * none. An agent's text (path, URLs, reason) is plain Mono, never a link. */
function SubmoduleNotice({ project, diffs }: { project: string; diffs: RepoDiff[] }) {
  const repoName = useRepoName(project);
  const blocks = submoduleBlocks(diffs, repoName.name);
  if (blocks.length === 0) return null;
  // An agent's text in Mono; a URL wraps anywhere, the rest at spaces.
  const code = "font-mono text-[12.5px] text-tx";
  return (
    <section
      aria-labelledby="submodules-title"
      className="flex flex-col gap-3 rounded-lg border border-line2 bg-panel px-4 py-3 text-[13px] break-words text-tx2"
    >
      <h2 id="submodules-title" className="m-0 text-[13px] font-semibold text-tx">
        Submodules this merge adds or changes
      </h2>
      {blocks.map((b, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: the blocks never reorder
        <div key={i} className="flex flex-col gap-0.5">
          <p className="m-0">
            {b.repo} · {b.lead} {b.path !== undefined && <code className={code}>{b.path}</code>}
            {b.why !== undefined && (
              <>
                <code className={code}>{b.why}</code>.
              </>
            )}
          </p>
          {b.urls.map((u, k) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: a URL may repeat; the rows never reorder
            <p key={k} className="m-0 flex gap-2 pl-4">
              {(u.label || u.indent) && <span className="w-8 shrink-0 text-tx3">{u.label}</span>}
              <code className={`${code} min-w-0 break-all`}>{u.url}</code>
            </p>
          ))}
          {b.notes.map((n) => (
            <p key={n} className="m-0 pl-4 text-tx3">
              {n}
            </p>
          ))}
        </div>
      ))}
    </section>
  );
}

/** The general comments with a box to write one, then the comments listed
 * apart from the diff. */
function Conversation({
  general,
  apart,
  comments,
}: {
  general: ReviewComment[];
  apart: { label: string; list: ReviewComment[] }[];
  comments: Comments;
}) {
  return (
    <section className="flex flex-col gap-3 pb-6">
      <SectionTitle>General comments</SectionTitle>
      {general.map((c) => (
        <CommentItem key={c.id} comment={c} comments={comments} />
      ))}
      {comments.open && (
        <Composer
          // A new box once the comment is kept; on a failure the text stays.
          key={general.length}
          placeholder="A comment on the whole change…"
          busy={comments.adding}
          onSave={(body) =>
            comments.add({ repo: "", path: "", side: "", line: 0, commit: "", snippet: "", body })
          }
        />
      )}
      {apart
        .filter((a) => a.list.length > 0)
        .map((a) => (
          <div key={a.label} className="flex flex-col gap-2">
            <SectionLabel>{a.label}</SectionLabel>
            {a.list.map((c) => (
              <div key={c.id} className="flex flex-col gap-1">
                <span className="font-mono text-[12px] text-tx4">
                  {c.repo} {c.path}:{c.line} <span className="text-tx3">{c.snippet}</span>
                </span>
                <CommentItem comment={c} comments={comments} />
              </div>
            ))}
          </div>
        ))}
    </section>
  );
}

/** One comment: a draft can still be edited or deleted; a sent one is the
 * lead's to answer. */
function CommentItem({ comment: c, comments }: { comment: ReviewComment; comments: Comments }) {
  const [editing, setEditing] = useState(false);
  const draft = c.state === "draft";
  if (editing)
    return (
      <Composer
        initial={c.body}
        placeholder="The comment"
        onSave={(body) => {
          comments.edit(c, body);
          setEditing(false);
        }}
        onCancel={() => setEditing(false)}
      />
    );
  return (
    <div className="flex flex-col gap-1 rounded-lg border border-line bg-panel px-3 py-2">
      <span className="flex items-center gap-2 text-[12px] text-tx4">
        {draft ? (
          <span className="rounded-[4px] border border-attn px-1.5 text-attnTx">draft</span>
        ) : (
          `sent ${when(c.sentAt)}`
        )}
        <span className="flex-1" />
        {draft && comments.open && (
          <>
            <Button variant="tiny" onClick={() => setEditing(true)}>
              Edit
            </Button>
            <Button variant="tiny" onClick={() => comments.remove(c)}>
              Delete
            </Button>
          </>
        )}
      </span>
      <p className="whitespace-pre-wrap text-tx">{c.body}</p>
    </div>
  );
}

/** A box to write a comment in; it is kept as a draft. */
function Composer({
  initial = "",
  placeholder,
  busy = false,
  onSave,
  onCancel,
}: {
  initial?: string;
  placeholder: string;
  /** Its comment is being kept: Save waits, so it is never sent twice. */
  busy?: boolean;
  onSave: (body: string) => void;
  onCancel?: () => void;
}) {
  const [body, setBody] = useState(initial);
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (body.trim() && !busy) onSave(body.trim());
      }}
    >
      <textarea
        rows={3}
        value={body}
        onChange={(e) => setBody(e.target.value)}
        placeholder={placeholder}
        aria-label={placeholder}
        // biome-ignore lint/a11y/noAutofocus: opened by the CEO's click, to write in
        autoFocus={onCancel !== undefined}
        className="resize-y rounded-lg border border-line2 bg-term px-3 py-2 font-sans text-[14px] text-tx placeholder:text-tx4"
      />
      <span className="flex justify-end gap-2">
        {onCancel && <Button onClick={onCancel}>Cancel</Button>}
        <Button type="submit" variant="primary" disabled={!body.trim()} busy={busy}>
          {initial ? "Save" : "Add to the draft"}
        </Button>
      </span>
    </form>
  );
}

/** The decision, at the page's foot: the repos to merge (all ticked at
 * first) at the heads the diffs show, Request changes with the draft, or
 * Dismiss: the work isn't wanted, and the CEO picks what becomes of its team
 * and branches (dismissAs, the first the default). */
function DecisionBar({
  review: v,
  lead,
  diffs,
  dismissAs,
  failed,
}: {
  review: ReviewData;
  lead: string;
  diffs: RepoDiff[] | undefined;
  dismissAs: DismissChoice[];
  failed: (e: Error) => void;
}) {
  const navigate = useNavigate();
  const repoName = useRepoName(v.projectId);
  // Merged or dismissed, the Inbox's next one is the next thing to do.
  const back = () => navigate({ to: "/projects/$project/inbox", params: { project: v.projectId } });
  const toast = useToast();
  const queries = useQueryClient();
  const [unticked, setUnticked] = useState<Set<string>>(new Set());
  const [form, setForm] = useState<"" | "changes" | "dismiss">("");
  const [text, setText] = useState("");
  const [chosen, choose] = useState<DismissChoice["value"]>("keep");
  // The team may stop meanwhile, taking its choices along: back to the default.
  const dismissing = dismissAs.find((c) => c.value === chosen) ?? dismissAs[0];
  const done = () => {
    setForm("");
    setText("");
    choose("keep");
  };
  // landing: the CEO's name for where it lands, "" for the lead's (or the target).
  const merge = useReviewChange(
    (c, m: { heads: Record<string, string>; landing: string }) =>
      c.reviews.merge(v.id, m.heads, m.landing || undefined),
    failed,
  );
  const changes = useReviewChange(
    (c, note: string) => c.reviews.requestChanges(v.id, note),
    failed,
  );
  const dismiss = useReviewChange(
    (c, choice: DismissChoice) => c.reviews.dismiss(v.id, dismissRequest(choice, text)),
    failed,
  );
  // The CEO naming a new branch for the review to land on.
  const [naming, setNaming] = useState(false);
  const busy = merge.isPending || changes.isPending || dismiss.isPending;
  const repos = openRepos(v);
  const ticked = repos.filter((r) => !unticked.has(r.repo));
  const heads = mergeHeads(
    diffs,
    ticked.map((r) => r.repo),
  );
  const draft = drafts(v.comments);
  const tick = (repo: string, on: boolean) => {
    const next = new Set(unticked);
    if (on) next.delete(repo);
    else next.add(repo);
    setUnticked(next);
  };
  // The landing a Merge waits with while the CEO confirms losing the drafts; undefined: none.
  const [confirming, setConfirming] = useState<string>();
  const mergeNow = (landing = "") =>
    heads &&
    merge.mutate(
      { heads, landing },
      {
        onSuccess: () => {
          toast({
            title: "Merged",
            body: ticked.map((r) => `${repoName.name(r.repo)} → ${landsOn(r, landing)}`).join(", "),
            color: "var(--ok)",
            // To watch the lead pick it up.
            onOpen: () => navigate(sessionOf(v.lead)),
          });
          setNaming(false);
          back();
        },
      },
    );
  const mergeAs = (landing = "") => (draft > 0 ? setConfirming(landing) : mergeNow(landing));
  // Over the lead's landing, its target itself: only when the ticked repos share one.
  const targets = [...new Set(ticked.map((r) => r.target))];
  const onTarget = ticked.some((r) => r.landing) && targets.length === 1 ? targets[0] : "";
  const variant = draft > 0 ? "secondary" : "primary";
  const off = busy || ticked.length === 0 || !heads;
  // Merge where it lands, or (its menu) on the target or under a new name (the CEO, 2026-11-11).
  const mergeButton = (
    <span className="inline-flex">
      <Button variant={variant} disabled={off} onClick={() => mergeAs()} className="rounded-r-none">
        {ticked.length > 0 ? mergeLabel(ticked) : "Merge"}
      </Button>
      <Menu.Root>
        <Menu.Trigger asChild disabled={off}>
          <Button
            variant={variant}
            aria-label="Other ways to merge"
            className="rounded-l-none border-l border-l-line2 px-2"
          >
            <Chevron open />
          </Button>
        </Menu.Trigger>
        <Menu.Portal>
          <Menu.Content
            side="top"
            align="end"
            sideOffset={6}
            className="z-50 flex min-w-56 flex-col rounded-lg border border-line2 bg-panel p-1 shadow-overlay"
          >
            {onTarget && (
              <Menu.Item className={menuItem} onSelect={() => mergeAs(onTarget)}>
                Merge to {onTarget}
              </Menu.Item>
            )}
            <Menu.Item className={menuItem} onSelect={() => setNaming(true)}>
              Merge to a new branch…
            </Menu.Item>
          </Menu.Content>
        </Menu.Portal>
      </Menu.Root>
    </span>
  );
  const open = v.mergeRequests.filter((m) => m.state === "open");
  // One repo's merge: its line (where it lands), and its checkbox when there are several to
  // pick from.
  const repoRow = (m: (typeof open)[number], several: boolean) => {
    const line = (
      <span
        className={`min-w-0 truncate font-mono text-[12.5px] ${m.conflicting ? "text-err" : "text-tx2"}`}
        title={linkLine(m, repoName.title(m.repo))}
      >
        {linkLine(m, repoName.name(m.repo))}
      </span>
    );
    return (
      <span key={m.repo} className="flex min-w-0 items-center gap-2">
        {several ? (
          <label className="flex min-w-0 items-center gap-2">
            <input
              type="checkbox"
              checked={!unticked.has(m.repo)}
              onChange={(e) => tick(m.repo, e.target.checked)}
            />
            {line}
          </label>
        ) : (
          line
        )}
      </span>
    );
  };
  return (
    <footer className="flex shrink-0 flex-col gap-3 border-t border-line bg-side px-6 py-3">
      {v.status === "changes-requested" && (
        <p className="text-[13.5px] text-tx3">
          Changes requested: waiting on {lead} to fix them and ask again.
        </p>
      )}
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
        {/* The repos take what room the buttons leave, never theirs (the CEO, 2026-11-05):
            one is its line, cut; several are their names in one line, opening the
            picker in a popover. */}
        <span className="flex min-w-0 flex-1 basis-60">
          {open.length <= 1 ? (
            open[0] && repoRow(open[0], false)
          ) : (
            <Popover.Root>
              <Popover.Trigger
                aria-label="The repos to merge"
                className="flex min-w-0 items-center gap-2 rounded-[7px] border border-line2 bg-panel px-2.5 py-1 font-mono text-[12.5px] hover:border-line3 data-[state=open]:border-acc"
              >
                <span className="text-tx4">
                  <Chevron open />
                </span>
                <span className="min-w-0 truncate">
                  {open.map((m, i) => (
                    <span key={m.repo}>
                      {i > 0 && <span className="text-tx4"> · </span>}
                      <span
                        className={
                          m.conflicting
                            ? "text-err"
                            : unticked.has(m.repo)
                              ? "text-tx4"
                              : "text-tx2"
                        }
                      >
                        <TickBox ticked={!unticked.has(m.repo)} /> {repoName.name(m.repo)}
                      </span>
                    </span>
                  ))}
                </span>
                <span className="shrink-0 text-tx4">
                  {ticked.length}/{open.length}
                </span>
              </Popover.Trigger>
              <Popover.Portal>
                <Popover.Content
                  side="top"
                  align="start"
                  sideOffset={6}
                  collisionPadding={16}
                  className="z-50 flex max-h-[min(420px,60vh)] w-[min(760px,calc(100vw-32px))] flex-col gap-2 overflow-auto rounded-lg border border-line2 bg-panel p-3 shadow-overlay"
                >
                  {open.map((m) => repoRow(m, true))}
                </Popover.Content>
              </Popover.Portal>
            </Popover.Root>
          )}
        </span>
        <Button
          variant="danger"
          disabled={busy}
          onClick={() => setForm(form === "dismiss" ? "" : "dismiss")}
        >
          Dismiss
        </Button>
        {/* With drafts, sending them is the next step: Request changes leads, last. */}
        {draft > 0 && mergeButton}
        <Button
          variant={draft > 0 ? "primary" : "secondary"}
          disabled={busy}
          onClick={() => setForm(form === "changes" ? "" : "changes")}
        >
          Request changes{draft > 0 && ` (${draft})`}
        </Button>
        {draft === 0 && mergeButton}
      </div>
      <Confirm
        open={confirming !== undefined}
        title="Merge without sending the drafts?"
        body={lostDrafts(draft)}
        action="Merge anyway"
        onConfirm={() => mergeNow(confirming)}
        onClose={() => setConfirming(undefined)}
      />
      {form && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (form === "changes")
              changes.mutate(text.trim(), {
                onSuccess: () => {
                  done();
                  // To watch the lead pick the changes up (the CEO, 2026-11-03).
                  navigate(sessionOf(v.lead));
                },
              });
            else
              dismiss.mutate(dismissing, {
                onSuccess: (dismissed) => {
                  done();
                  if (dismissing.stopTeam) {
                    queries.invalidateQueries({ queryKey: keys.instances });
                    queries.invalidateQueries({ queryKey: keys.deployments });
                  }
                  if (dismissing.dropBranches) queries.invalidateQueries({ queryKey: keys.repos });
                  if (dismissed.kept.length > 0)
                    toast({
                      title: "Dismissed, but some branches stay",
                      body: keptLines(dismissed, repoName.name),
                      color: "var(--err)",
                    });
                  back();
                },
              });
          }}
        >
          {form === "dismiss" && (
            <fieldset className="flex flex-col gap-1 text-[13.5px] text-tx2">
              <legend className="mb-1 text-[12.5px] font-medium text-tx4">
                What becomes of it
              </legend>
              {dismissAs.map((c) => (
                <label key={c.value} className="flex items-center gap-2">
                  <input
                    type="radio"
                    name="dismiss"
                    checked={dismissing.value === c.value}
                    onChange={() => choose(c.value)}
                  />
                  {c.label}
                </label>
              ))}
            </fieldset>
          )}
          {/* A note typed stays in view when the choice won't send it, with why. */}
          {(form === "changes" || dismissing.tells || text.trim() !== "") && (
            <textarea
              rows={3}
              value={text}
              onChange={(e) => setText(e.target.value)}
              placeholder={
                form === "changes"
                  ? `A note for ${lead}, with the ${draft} draft comment${draft === 1 ? "" : "s"} (optional)`
                  : `A note for ${lead} (optional): ${lead} is told to stop work on it either way`
              }
              aria-label={form === "changes" ? `Note to ${lead}` : `Note for ${lead}`}
              className="resize-y rounded-lg border border-line2 bg-term px-3 py-2 text-tx placeholder:text-tx4"
            />
          )}
          {form === "dismiss" && lostNote(dismissing, text, lead) && (
            <p role="alert" className="text-[13px] text-err">
              {lostNote(dismissing, text, lead)}
            </p>
          )}
          <span className="flex justify-end gap-2">
            <Button onClick={done}>Cancel</Button>
            <Button
              type="submit"
              variant={form === "dismiss" ? "danger" : "primary"}
              disabled={busy || (form === "changes" && draft === 0 && !text.trim())}
            >
              {form === "changes" ? `Send to ${lead}` : dismissLabel(dismissing, text)}
            </Button>
          </span>
        </form>
      )}
      {/* Mounted while open: each opening starts with no name. */}
      {naming && (
        <MergeToDialog
          project={v.projectId}
          repos={ticked}
          busy={merge.isPending}
          onClose={() => setNaming(false)}
          onMerge={mergeAs}
        />
      )}
    </footer>
  );
}

/** An item of the Merge button's menu. */
const menuItem =
  "flex cursor-pointer items-center rounded px-2 py-1 text-[13px] text-tx2 outline-none data-[highlighted]:bg-hover data-[highlighted]:text-tx";

/** Merge to a new branch (the CEO, 2026-11-11): the repos ticked land on a branch of the CEO's
 * naming, made on Merge from each one's target (or one already at its head), the lead's
 * proposal filled in. The target, which the diff is against, stays. Nothing is pushed. */
function MergeToDialog({
  project,
  repos,
  busy,
  onClose,
  onMerge,
}: {
  project: string;
  /** The repos ticked, each with its target and the lead's landing. */
  repos: { repo: string; target: string; landing: string }[];
  busy: boolean;
  onClose: () => void;
  onMerge: (landing: string) => void;
}) {
  const proposed = new Set(repos.map((r) => r.landing));
  const [name, setName] = useState(proposed.size === 1 ? [...proposed][0] : "");
  const branch = name.trim();
  const theirs = agentBranch(branch);
  return (
    <Modal open onClose={onClose} title="Merge to a new branch">
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (branch && !theirs) onMerge(branch);
        }}
      >
        <input
          value={name}
          onChange={(e) => setName(e.target.value)}
          aria-label="Name of the branch it lands on"
          placeholder="f/my-feature"
          spellCheck={false}
          // biome-ignore lint/a11y/noAutofocus: opened to type the name
          autoFocus
          className="rounded-lg border border-line2 bg-term px-2.5 py-1 font-mono text-[13px] text-tx"
        />
        <p className="m-0 text-[13px] text-tx3">
          {theirs ? (
            <span className="text-err">An agent's branch: name one of yours.</span>
          ) : (
            <>
              Made from{" "}
              {repos.map((r, i) => (
                <span key={r.repo}>
                  {i > 0 && ", "}
                  <span className="font-mono text-tx2">{r.target}</span> in{" "}
                  <RepoName project={project} id={r.repo} />
                </span>
              ))}
              , as reviewed, or one of that name already there. Here only: nothing is pushed.
            </>
          )}
        </p>
        <div className="flex justify-end gap-2">
          <Button type="button" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" variant="primary" disabled={!branch || theirs} busy={busy}>
            {branch && !theirs ? `Merge to ${branch}` : "Merge"}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

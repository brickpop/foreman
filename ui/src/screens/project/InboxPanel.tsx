import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { type KeyboardEvent, type MouseEvent, useEffect, useRef, useState } from "react";
import type { Request, Review, Team } from "../../api/client";
import { entryId, type InboxEntry } from "../../app/inbox";
import { agentOf } from "../../app/model";
import { reviewOf } from "../../app/project";
import { useRepoName, useReviews, useTeams } from "../../app/queries";
import { statusLabel } from "../../app/reviews";
import { isNewTabClick } from "../../app/sidePanel";
import { firstLine } from "../../app/text";
import { BackIcon } from "../../components/icons";
import { DividerTitle, Loading, RowDot, ShowMore } from "../../components/ui";
import { FilesPane, useReviewTree } from "./ReviewTree";
import { useInboxPreview } from "./useInboxPreview";
import { useProject } from "./useProject";

// The Inbox's side panel (wiki/product/features/reviews.md#the-inbox): its entries by
// section; on a review, that review's changed files instead.

export function InboxPanel({ onPicked }: { onPicked: () => void }) {
  const review = useParams({ strict: false }).review;
  return review ? <ReviewFiles /> : <InboxList onPicked={onPicked} />;
}

/** A review's files, under a way back to the list. */
function ReviewFiles() {
  const project = useProject();
  const tree = useReviewTree();
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {/* Its border and padding match RepoRow's, so its arrow lines up with the repo rows below. */}
      <Link
        draggable={false}
        to="/projects/$project/inbox"
        params={{ project: project.id }}
        // Not "current": the review is.
        activeOptions={{ exact: true }}
        className="flex h-[28px] shrink-0 items-center gap-[6px] rounded-md border border-transparent px-2 text-[13px] !text-tx3 outline-none hover:bg-accHover hover:!text-tx focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-focus"
      >
        <BackIcon />
        Inbox
      </Link>
      {tree.review.error ? (
        <p className="m-0 px-1.5 text-[12.5px] text-err">{tree.review.error.message}</p>
      ) : tree.diff.error ? (
        <p className="m-0 px-1.5 text-[12.5px] text-err">{tree.diff.error.message}</p>
      ) : tree.diff.data ? (
        <FilesPane />
      ) : (
        <Loading rows={4} />
      )}
    </div>
  );
}

/** Done's entries shown before Show more (the CEO, 2026-11-30). */
const doneFirst = 10;

/** The entries: Needs you, Waiting on the lead and Done, each only when it holds some (Done
 * open, its first 10, then Show more). A review opens its page, a question opens in the body;
 * while nothing is picked, one is previewed there. One Tab stop: ↑/↓ move between the
 * entries, the preview following, and Enter picks. */
function InboxList({ onPicked }: { onPicked: () => void }) {
  const reviews = useReviews(useProject().id);
  const teams = useTeams().data ?? [];
  const search: { request?: string } = useSearch({ strict: false });
  const { needs, groups, previewed, hold } = useInboxPreview();
  const shown = previewed && entryId(previewed);
  const [allDone, setAllDone] = useState(false);
  const list = useRef<HTMLDivElement>(null);
  // Back from a review, it comes into sight.
  useEffect(() => {
    list.current?.querySelector("[aria-current]")?.scrollIntoView({ block: "nearest" });
  }, []);
  if (reviews.error)
    return <p className="m-0 px-1.5 text-[12.5px] text-err">{reviews.error.message}</p>;
  if (reviews.isPending) return <Loading rows={4} />;
  const done = allDone ? groups.done : groups.done.slice(0, doneFirst);
  const more = groups.done.length - done.length;
  // The Tab stop: the entry picked or previewed, else the first.
  const all = [
    ...needs,
    ...groups.waiting.map((review) => ({ review })),
    ...done.map((review) => ({ review })),
  ];
  const stop = search.request ?? shown ?? (all[0] && entryId(all[0]));
  const entry = (e: InboxEntry, needsYou: boolean) => {
    const id = entryId(e);
    return (
      <Entry
        key={id}
        entry={e}
        teams={teams}
        needsYou={needsYou}
        current={
          search.request
            ? id === search.request
              ? "page"
              : undefined
            : id === shown
              ? "true"
              : undefined
        }
        stop={id === stop}
        onPicked={onPicked}
      />
    );
  };
  // ↑/↓ between the entries, skipping the titles, round neither end; the preview follows
  // (only the arrows and picking move it: Show more's focus doesn't, Dessy 2026-11-30).
  const move = (e: KeyboardEvent) => {
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const items = [...(list.current?.querySelectorAll<HTMLElement>("[data-entry]") ?? [])];
    const at = items.indexOf(document.activeElement as HTMLElement);
    const next = items[at + (e.key === "ArrowDown" ? 1 : -1)];
    if (!next) return;
    e.preventDefault();
    next.focus();
    const id = next.dataset.entry ?? "";
    if (!search.request) hold({ id, index: needs.findIndex((n) => entryId(n) === id) });
  };
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: the arrow keys of the entries inside
    <div ref={list} className="flex flex-col" onKeyDown={move}>
      {/* A section shows only when it holds some (the CEO, 2026-12-09): an empty Inbox lists
          nothing, the page saying so. */}
      {needs.length > 0 && (
        <>
          <DividerTitle count={needs.length}>Needs you</DividerTitle>
          {needs.map((e) => entry(e, true))}
        </>
      )}
      {groups.waiting.length > 0 && (
        <>
          <DividerTitle count={groups.waiting.length}>Waiting on the lead</DividerTitle>
          {groups.waiting.map((review) => entry({ review }, false))}
        </>
      )}
      {groups.done.length > 0 && (
        <>
          <DividerTitle count={groups.done.length}>Done</DividerTitle>
          {done.map((review) => entry({ review }, false))}
          {more > 0 && (
            <ShowMore
              onClick={() => {
                setAllDone(true);
                // The first entry it brought takes the focus.
                requestAnimationFrame(() =>
                  list.current?.querySelectorAll<HTMLElement>("[data-entry]")[all.length]?.focus(),
                );
              }}
            >
              Show {more} more
            </ShowMore>
          )}
        </>
      )}
    </div>
  );
}

/** An entry: its title, and under it what it is, who and where. */
function Entry({
  entry: e,
  teams,
  needsYou,
  current,
  stop,
  onPicked,
}: {
  entry: InboxEntry;
  teams: Team[];
  /** In Needs you: its second line says what it asks (Merge request), not its status. */
  needsYou: boolean;
  /** Shown in the body: picked ("page", in the URL) or previewed ("true"). */
  current?: "page" | "true";
  /** The list's one Tab stop. */
  stop: boolean;
  onPicked: () => void;
}) {
  const selected = current !== undefined;
  const project = useProject();
  const repoName = useRepoName(project.id);
  const navigate = useNavigate();
  const look = `flex min-w-0 gap-2 rounded-md px-2 py-1.5 outline-none focus-visible:outline-2 focus-visible:outline-focus ${
    selected ? "bg-accSoft" : "hover:bg-accHover"
  }`;
  // A link, never dragged away (the CEO, 2026-12-10), as the rail's.
  const at = (title: string) => ({
    draggable: false,
    "aria-current": current,
    "data-entry": entryId(e),
    tabIndex: stop ? 0 : -1,
    title,
    onClick: (m: MouseEvent) => isNewTabClick(m) || onPicked(),
    className: look,
  });
  // As a topic's row (the CEO, 2026-12-09): the dot, filled in Needs you, which waits on the CEO,
  // else a ring; then the title and the line under it.
  const lines = (title: string, about: string) => (
    <>
      <RowDot filled={needsYou} className="text-[13px]" />
      <span className="flex min-w-0 flex-1 flex-col">
        <span
          // --tx and 600 on every row, as a topic's title, up to two lines; the line under it muted
          // and one line (the CEO, 2026-12-09: accent titles distracted).
          className="line-clamp-2 text-[13px] font-semibold text-tx [overflow-wrap:anywhere]"
        >
          {title}
        </span>
        {needsYou && <span className="sr-only">, needs you</span>}
        <span className={`truncate text-[11.5px] ${selected ? "text-tx2" : "text-accDim"}`}>
          {about}
        </span>
      </span>
    </>
  );
  if (e.request?.kind === "review" && !e.review) {
    // A review's request the reviews list hasn't caught up with yet.
    const title = firstLine(e.request.summary);
    return (
      <Link {...reviewOf(project.id, e.request.reviewId)} {...at(title)}>
        {lines(title, "Merge request")}
      </Link>
    );
  }
  if (e.review) {
    const v: Review = e.review;
    const lead = agentOf(teams, v.deploymentId, v.lead)?.soul.name ?? v.lead;
    const repos = v.mergeRequests.map((m) => repoName.name(m.repo)).join(", ");
    const title = v.title || v.branch;
    const what = needsYou ? "Merge request" : statusLabel(v.status);
    return (
      <Link {...reviewOf(v.projectId, v.id)} {...at(title)}>
        {lines(title, `${what} · ${lead} · ${repos}`)}
      </Link>
    );
  }
  const r: Request = e.request;
  const who = agentOf(teams, r.deploymentId, r.instanceId)?.soul.name;
  const title = firstLine(r.summary);
  return (
    <Link
      to="/projects/$project/inbox"
      params={{ project: project.id }}
      search={{ request: r.id }}
      {...at(title)}
      // Enter picks it and goes on to answering it: the navigation says so, and the page's
      // request panel takes the focus as it shows (a click carries nothing).
      onKeyDown={(k) => {
        if (k.key !== "Enter") return;
        k.preventDefault();
        onPicked();
        navigate({
          to: "/projects/$project/inbox",
          params: { project: project.id },
          search: { request: r.id },
          state: { answer: true },
        });
      }}
    >
      {lines(title, who ? `Question · ${who}` : "Question")}
    </Link>
  );
}

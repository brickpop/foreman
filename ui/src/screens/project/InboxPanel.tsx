import { Link, useParams, useSearch } from "@tanstack/react-router";
import { type ReactNode, useEffect, useRef, useState } from "react";
import type { Request, Review, Team } from "../../api/client";
import { entryId, type InboxEntry, needsYou } from "../../app/inbox";
import { agentOf } from "../../app/model";
import { reviewOf } from "../../app/project";
import { useRepoName, useRequests, useReviews, useTeams } from "../../app/queries";
import { reviewGroups, statusLabel } from "../../app/reviews";
import { firstLine } from "../../components/AgentText";
import { BackIcon, CheckIcon, Chevron } from "../../components/icons";
import { Loading } from "../../components/ui";
import { FilesPane, useReviewTree } from "./ReviewTree";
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
        to="/projects/$project/inbox"
        params={{ project: project.id }}
        // Not "current": the review is.
        activeOptions={{ exact: true }}
        className="flex h-[28px] shrink-0 items-center gap-[6px] rounded-md border border-transparent px-2 text-[13px] !text-tx3 outline-none hover:bg-hover hover:!text-tx focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-acc"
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

/** The entries: Needs you (always), Waiting on the lead and Done (when they hold some; Done
 * folded at first). A review opens its page, a question opens in the body. */
function InboxList({ onPicked }: { onPicked: () => void }) {
  const project = useProject();
  const reviews = useReviews(project.id);
  const teams = useTeams().data ?? [];
  const requests = useRequests().data ?? [];
  const search: { request?: string } = useSearch({ strict: false });
  const { lastReview } = useReviewTree();
  const selected = search.request ?? lastReview;
  const [doneOpen, setDoneOpen] = useState(false);
  const list = useRef<HTMLDivElement>(null);
  // Back from a review, it comes into sight.
  useEffect(() => {
    list.current?.querySelector("[aria-current]")?.scrollIntoView({ block: "nearest" });
  }, []);
  if (reviews.error)
    return <p className="m-0 px-1.5 text-[12.5px] text-err">{reviews.error.message}</p>;
  if (reviews.isPending) return <Loading rows={4} />;
  const groups = reviewGroups(reviews.data);
  const needs = needsYou(requests, reviews.data, project.id);
  const entry = (e: InboxEntry, strong: boolean) => (
    <Entry
      key={entryId(e)}
      entry={e}
      teams={teams}
      strong={strong}
      selected={entryId(e) === selected}
      onPicked={onPicked}
    />
  );
  return (
    <div ref={list} className="flex flex-col">
      <Heading count={needs.length}>Needs you</Heading>
      {needs.length === 0 ? (
        <p className="m-0 flex items-center gap-1.5 px-2 text-[12.5px] text-tx3">
          <span className="text-ok">
            <CheckIcon />
          </span>
          All clear
        </p>
      ) : (
        needs.map((e) => entry(e, true))
      )}
      {groups.waiting.length > 0 && (
        <>
          <Heading count={groups.waiting.length}>Waiting on the lead</Heading>
          {groups.waiting.map((review) => entry({ review }, false))}
        </>
      )}
      {groups.done.length > 0 && (
        <>
          <Heading
            count={groups.done.length}
            open={doneOpen}
            onToggle={() => setDoneOpen(!doneOpen)}
          >
            Done
          </Heading>
          {doneOpen && groups.done.map((review) => entry({ review }, false))}
        </>
      )}
    </div>
  );
}

/** A section's title and count; a button folding it when it folds. */
function Heading({
  count,
  open,
  onToggle,
  children,
}: {
  count: number;
  open?: boolean;
  onToggle?: () => void;
  children: ReactNode;
}) {
  const look =
    "flex items-center gap-1.5 px-2 pt-3 pb-1 text-[11px] font-semibold uppercase tracking-wide text-accTx";
  const inside = (
    <>
      {children} <span className="text-tx3">{count}</span>
    </>
  );
  if (!onToggle) return <h2 className={`m-0 ${look}`}>{inside}</h2>;
  return (
    <h2 className="m-0">
      <button
        type="button"
        aria-expanded={open}
        onClick={onToggle}
        className={`${look} w-full rounded-md text-left hover:bg-hover`}
      >
        <Chevron open={open ?? false} />
        {inside}
      </button>
    </h2>
  );
}

/** An entry: its title, and under it what it is, who and where. */
function Entry({
  entry: e,
  teams,
  strong,
  selected,
  onPicked,
}: {
  entry: InboxEntry;
  teams: Team[];
  /** In Needs you: its title stands out. */
  strong: boolean;
  selected: boolean;
  onPicked: () => void;
}) {
  const project = useProject();
  const repoName = useRepoName(project.id);
  const look = `flex min-w-0 flex-col rounded-md px-2 py-1.5 outline-none focus-visible:outline-2 focus-visible:outline-acc ${
    selected ? "bg-raised" : "hover:bg-hover"
  }`;
  const lines = (title: string, about: string) => (
    <>
      <span
        // In the accent colour, the line under it neutral (the CEO, 2026-11-28); picked, --tx,
        // as the accents don't reach 4.5:1 on --raised.
        className={`truncate text-[13px] ${selected ? "text-tx" : "text-accTx"} ${strong ? "font-medium" : ""}`}
      >
        {title}
      </span>
      <span className="truncate text-[11.5px] text-tx4">{about}</span>
    </>
  );
  if (e.request?.kind === "review" && !e.review) {
    // A review's request the reviews list hasn't caught up with yet.
    const title = firstLine(e.request.summary);
    return (
      <Link
        {...reviewOf(project.id, e.request.reviewId)}
        aria-current={selected ? "page" : undefined}
        title={title}
        onClick={onPicked}
        className={look}
      >
        {lines(title, "Merge request")}
      </Link>
    );
  }
  if (e.review) {
    const v: Review = e.review;
    const lead = agentOf(teams, v.deploymentId, v.lead)?.soul.name ?? v.lead;
    const repos = v.mergeRequests.map((m) => repoName.name(m.repo)).join(", ");
    const title = v.title || v.branch;
    const what = strong ? "Merge request" : statusLabel(v.status);
    return (
      <Link
        {...reviewOf(v.projectId, v.id)}
        aria-current={selected ? "page" : undefined}
        title={title}
        onClick={onPicked}
        className={look}
      >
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
      aria-current={selected ? "page" : undefined}
      title={title}
      onClick={onPicked}
      className={look}
    >
      {lines(title, who ? `Question · ${who}` : "Question")}
    </Link>
  );
}

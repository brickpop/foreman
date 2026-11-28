import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import type { Review, Team } from "../../api/client";
import { entryId, needsYou as needing, nextEntry, pickLine } from "../../app/inbox";
import { agentOf, when } from "../../app/model";
import { reviewOf } from "../../app/project";
import { useRepoName, useRequests, useReviews, useTeams } from "../../app/queries";
import { reviewGroups, statusLabel } from "../../app/reviews";
import { useSidePanel } from "../../app/sidePanel";
import { Empty, Loading, Panel, SectionTitle } from "../../components/ui";
import { ProjectRequest } from "./Pipeline";
import { useProject } from "./useProject";

// A project's Inbox (wiki/product/features/reviews.md#the-inbox): what waits
// on the CEO there (the reviews to decide, then the other requests), what
// waits on the lead, and the last reviews done. A review opens inside it.
// With the side panel, the panel lists them and the page shows the question picked.
export function Inbox() {
  return useSidePanel("inbox").shown ? <Picked /> : <InboxList />;
}

/** Beside the panel's list: the question picked, centered, or a line saying what waits. */
function Picked() {
  const project = useProject();
  const navigate = useNavigate({ from: "/projects/$project/inbox" });
  const { request: id } = useSearch({ from: "/projects/$project/inbox" });
  const reviews = useReviews(project.id);
  const teams = useTeams();
  const requests = useRequests();
  const entries = needing(requests.data ?? [], reviews.data ?? [], project.id);
  // The question shown, with its place among the entries: once it is answered or dismissed
  // (it leaves the list), the one taking its place opens.
  const [held, setHeld] = useState<{ id: string; index: number }>();
  const at = entries.findIndex((e) => entryId(e) === id);
  if (id && at >= 0 && (held?.id !== id || held.index !== at)) setHeld({ id, index: at });
  // A question (a review opens its own page).
  const request = entries.find(
    (e) => !e.review && e.request.kind !== "review" && e.request.id === id,
  )?.request;
  const done = id !== undefined && !request && held?.id === id;
  const next = done ? nextEntry(entries, held.index) : undefined;
  useEffect(() => {
    if (!done) return;
    if (!next) navigate({ search: {}, replace: true });
    else if (next.review || next.request.kind === "review")
      navigate({ ...reviewOf(project.id, entryId(next)), replace: true });
    else navigate({ search: { request: next.request.id }, replace: true });
  }, [done, next, navigate, project.id]);
  const center = "flex min-h-full flex-col items-center justify-center px-6 py-8";
  if (reviews.isPending || requests.isPending) return <Loading rows={4} className="m-6" />;
  if (done) return null;
  return (
    <div className={center}>
      {request ? (
        <div className="w-full max-w-[640px]">
          <ProjectRequest request={request} project={project} teams={teams.data ?? []} />
        </div>
      ) : (
        <p className="m-0 text-[14px] text-tx3">
          {id ? "This item is gone: it was answered or removed." : pickLine(entries.length)}
        </p>
      )}
    </div>
  );
}

/** Every entry on the page, for when the side panel is closed. */
function InboxList() {
  const project = useProject();
  const reviews = useReviews(project.id);
  const teams = useTeams();
  const groups = reviewGroups(reviews.data ?? []);
  // Needs you: the project's open requests, as the rail's badge counts them (app/inbox.ts).
  const entries = needing(useRequests().data ?? [], reviews.data ?? [], project.id);
  const toDecide = entries.flatMap((e) => (e.review ? [e.review] : []));
  const requests = entries.flatMap((e) =>
    !e.review && e.request.kind !== "review" ? [e.request] : [],
  );
  const rows = (shown: Review[]) =>
    shown.length > 0 && (
      <Panel>
        {shown.map((v) => (
          <ReviewRow key={v.id} review={v} teams={teams.data ?? []} />
        ))}
      </Panel>
    );
  const list = (title: string, shown: Review[]) =>
    shown.length > 0 && (
      <section className="flex flex-col gap-3">
        <SectionTitle count={shown.length}>{title}</SectionTitle>
        {rows(shown)}
      </section>
    );
  const needsYou = entries.length;
  return (
    <div className="flex max-w-[920px] flex-col gap-8 px-6 pt-6 pb-12">
      {/* Always shown: what the CEO opens the Inbox for, even when nothing is there. */}
      <section className="flex flex-col gap-3">
        <SectionTitle count={reviews.isPending ? undefined : needsYou}>Needs you</SectionTitle>
        {reviews.error ? (
          <p className="m-0 text-err">{reviews.error.message}</p>
        ) : reviews.isPending ? (
          <Loading rows={3} />
        ) : needsYou === 0 ? (
          <Empty>Nothing needs you yet.</Empty>
        ) : (
          <>
            {rows(toDecide)}
            {requests.map((r) => (
              <ProjectRequest key={r.id} request={r} project={project} teams={teams.data ?? []} />
            ))}
          </>
        )}
      </section>
      {list("Waiting on the lead", groups.waiting)}
      {list("Done", groups.done)}
    </div>
  );
}

function ReviewRow({ review: v, teams }: { review: Review; teams: Team[] }) {
  const lead = agentOf(teams, v.deploymentId, v.lead);
  const repoName = useRepoName(v.projectId);
  const repos = v.mergeRequests.map((m) => repoName.name(m.repo)).join(", ");
  return (
    <Link
      {...reviewOf(v.projectId, v.id)}
      className="grid grid-cols-[1fr_auto] items-center gap-3 border-b border-line px-4 py-3 text-tx last:border-b-0 hover:bg-hover"
    >
      <span className="flex min-w-0 flex-col">
        <span className="truncate font-medium">{v.title || v.branch}</span>
        <span className="truncate text-[12.5px] text-tx3">
          {lead?.soul.name ?? v.lead} · {repos} · <span className="font-mono">{v.branch}</span>
        </span>
      </span>
      <span className="flex flex-col items-end gap-0.5">
        <span className="text-[13px] text-tx2">{statusLabel(v.status)}</span>
        <span className="text-xs text-tx4">{when(v.updatedAt)}</span>
      </span>
    </Link>
  );
}

import { useNavigate, useSearch } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { entryId, needsYou as needing, nextEntry, pickState } from "../../app/inbox";
import { reviewOf } from "../../app/project";
import { useRequests, useReviews, useTeams } from "../../app/queries";
import { reviewGroups } from "../../app/reviews";
import { CheckIcon, InboxIcon } from "../../components/icons";
import { Empty, Loading } from "../../components/ui";
import { ProjectRequest } from "./Pipeline";
import { useProject } from "./useProject";

// A project's Inbox (wiki/product/features/reviews.md#the-inbox): its side panel lists what
// waits on the CEO there, what waits on the lead and the last reviews done (the panel is
// always there while nothing is picked). The page shows the question picked; a review opens
// its own page.

/** Beside the panel's list: the question picked, centered, or a line asking to pick one. */
export function Inbox() {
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
  // What the panel lists: Needs you, then those waiting on the lead and done.
  const groups = reviewGroups(reviews.data ?? []);
  const listed = entries.length + groups.waiting.length + groups.done.length;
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
        <div className="w-full max-w-[440px]">
          {id ? (
            <Empty>This item is gone: it was answered or removed.</Empty>
          ) : (
            <Picking {...pickState(entries.length, listed)} />
          )}
        </div>
      )}
    </div>
  );
}

/** Nothing picked: all clear, or how many things wait, as an empty state. */
function Picking({ clear, title, line }: ReturnType<typeof pickState>) {
  return (
    <Empty icon={clear ? <CheckIcon size="size-5" /> : <InboxIcon />} title={title}>
      {line}
    </Empty>
  );
}

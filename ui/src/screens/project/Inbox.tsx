import { useNavigate, useRouterState, useSearch } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import {
  allClearLine,
  entryId,
  type InboxEntry,
  needsYou as needing,
  nextEntry,
} from "../../app/inbox";
import { reviewOf } from "../../app/project";
import { useRequests, useReviews, useTeams } from "../../app/queries";
import { firstLine } from "../../components/AgentText";
import { CheckIcon } from "../../components/icons";
import { Empty, Loading } from "../../components/ui";
import { ProjectRequest } from "./Pipeline";
import { Review } from "./Review";
import { useReviewTree } from "./ReviewTree";
import { useInboxPreview } from "./useInboxPreview";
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
  // Picked by the keyboard: its answer box takes the focus (the list's Enter says so).
  const answerNow = useRouterState({ select: (s) => s.location.state.answer === true });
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
  const preview = useInboxPreview();
  const listed = entries.length + preview.groups.waiting.length + preview.groups.done.length;
  const center = "flex min-h-full flex-col items-center justify-center px-6 py-8";
  if (reviews.isPending || requests.isPending) return <Loading rows={4} className="m-6" />;
  if (done) return null;
  if (request)
    return (
      <div className={center}>
        <div className="w-full max-w-[640px]">
          <ProjectRequest
            // One per question: its typed answer and focus never carry over to the next.
            key={request.id}
            request={request}
            project={project}
            teams={teams.data ?? []}
            autoFocus={answerNow}
          />
        </div>
      </div>
    );
  if (id)
    return (
      <div className={center}>
        <div className="w-full max-w-[440px]">
          <Empty>This item is gone: it was answered or removed.</Empty>
        </div>
      </div>
    );
  const shown = preview.previewed;
  if (shown && !shown.review && shown.request.kind !== "review")
    // A question, as when picked: answering it here previews the next.
    return (
      <section aria-label={firstLine(shown.request.summary)} className={center}>
        <div className="w-full max-w-[640px]">
          <ProjectRequest
            key={shown.request.id}
            request={shown.request}
            project={project}
            teams={teams.data ?? []}
          />
        </div>
      </section>
    );
  if (shown) return <ReviewPreview entry={shown} />;
  return (
    <div className={center}>
      <div className="w-full max-w-[440px]">
        <Empty icon={<CheckIcon size="size-5" />} title="All clear">
          {allClearLine(listed)}
        </Empty>
      </div>
    </div>
  );
}

/** A review previewed beside the list (the CEO, 2026-11-30): its own page, while the list
 * stays in the panel and the URL /inbox; picking it opens it for real, with its file tree. */
function ReviewPreview({ entry }: { entry: InboxEntry }) {
  const id = entryId(entry);
  const tree = useReviewTree();
  const { preview } = tree;
  useEffect(() => {
    preview(id);
    return () => preview(undefined);
  }, [id, preview]);
  if (tree.id !== id) return <Loading rows={6} className="m-6" />;
  return (
    <section
      aria-label={entry.review?.title || firstLine(entry.request?.summary ?? "")}
      className="h-full"
    >
      <Review />
    </section>
  );
}

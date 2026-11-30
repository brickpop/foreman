import { useEffect } from "react";
import { entryId, type InboxEntry, needsYou, previewed } from "../../app/inbox";
import { useRequests, useReviews } from "../../app/queries";
import { reviewGroups } from "../../app/reviews";
import { useReviewTree } from "./ReviewTree";
import { useProject } from "./useProject";

/** The Inbox's entries and the one previewed while nothing is picked, the same for the panel's
 * list and the page: Needs you first, sticking as app/inbox.ts previewed says. `hold` makes
 * another entry the previewed one (the list's focus moving). */
export function useInboxPreview() {
  const project = useProject();
  const reviews = useReviews(project.id);
  const requests = useRequests();
  const { held, hold } = useReviewTree();
  const needs = needsYou(requests.data ?? [], reviews.data ?? [], project.id);
  const groups = reviewGroups(reviews.data ?? []);
  const others: InboxEntry[] = [...groups.waiting, ...groups.done].map((review) => ({ review }));
  const ready = reviews.isSuccess && requests.isSuccess;
  const now = ready ? previewed(held, needs.map(entryId), others.map(entryId)) : held;
  // Kept, so it sticks as the entries change.
  useEffect(() => {
    if (ready && (now?.id !== held?.id || now?.index !== held?.index)) hold(now);
  });
  const entry = now && [...needs, ...others].find((e) => entryId(e) === now.id);
  return { needs, groups, previewed: entry, hold, ready };
}

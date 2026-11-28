import type { Request, Review } from "../api/client";
import { ordered } from "./model";

// The Inbox's entries (wiki/product/features/reviews.md#the-inbox). What needs the CEO in a
// project is its open requests, one list for all that counts or shows it: the rail's
// Inbox badge, the Inbox's Needs you and its count. A review waiting on the CEO has its
// review request, shown as that review; the reviews come first, then the other requests.

/** An entry: a review (to decide, or waiting on the lead, or done), or a request to answer.
 * A review's request comes with its review when the reviews list has it. */
export type InboxEntry =
  | { review: Review; request?: Request }
  | { request: Request; review?: never };

/** The project's open requests, its reviews' first, one per review should two of its requests
 * be open. */
export function openRequests(requests: Request[], project: string): Request[] {
  const open = requests.filter((r) => r.status === "open" && r.projectId === project);
  const reviews = ordered(open.filter((r) => r.kind === "review")).filter(
    (r, i, all) => all.findIndex((o) => o.reviewId === r.reviewId) === i,
  );
  return [...reviews, ...ordered(open.filter((r) => r.kind !== "review"))];
}

/** What needs the CEO in the project, as entries: each open request, a review's as its review
 * when the list has it. */
export function needsYou(requests: Request[], reviews: Review[], project: string): InboxEntry[] {
  return openRequests(requests, project).map((request) => {
    const review = request.kind === "review" && reviews.find((v) => v.id === request.reviewId);
    return review ? { review, request } : { request };
  });
}

/** An entry's id: its review's (a review request's too), else its request's. */
export function entryId(e: InboxEntry): string {
  if (e.review) return e.review.id;
  return e.request.kind === "review" ? e.request.reviewId : e.request.id;
}

/** What opens once the entry at `index` is done (answered, dismissed): the one that took its
 * place, else the first; none when nothing is left. */
export function nextEntry(left: InboxEntry[], index: number): InboxEntry | undefined {
  return left[index] ?? left[0];
}

/** The body's line while nothing is picked. */
export function pickLine(count: number): string {
  if (count === 0) return "Nothing needs you.";
  return count === 1
    ? "1 thing needs you. Pick it on the left."
    : `${count} things need you. Pick one on the left.`;
}

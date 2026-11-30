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

/** The entry the body previews while nothing is picked, as the panel and the page hold it: its
 * id and, while it is in Needs you, its place there (-1 in Waiting or Done; none yet when
 * only its id is known, as when back from its review's page). */
export type Held = { id: string; index?: number };

/** What the Inbox previews (wiki/product/features/reviews.md#the-inbox), given what it held and
 * the entries' ids now: Needs you's, and Waiting on the lead's and Done's (`others`). It sticks
 * to the entry held while that is listed, wherever it moved, except one held in Needs you that
 * left it (answered, decided): then the one that took its place, else Needs you's first. With
 * nothing held, Needs you's first; none with Needs you empty (all clear). */
export function previewed(
  held: Held | undefined,
  needs: string[],
  others: string[],
): Held | undefined {
  const first = (at = 0): Held | undefined => {
    const id = needs[at] ?? needs[0];
    return id === undefined ? undefined : { id, index: needs.indexOf(id) };
  };
  if (!held) return first();
  const at = needs.indexOf(held.id);
  if (at >= 0) return { id: held.id, index: at };
  if (held.index !== undefined && held.index >= 0) return first(held.index);
  return others.includes(held.id) ? { id: held.id, index: -1 } : first();
}

/** The body's line with nothing needing the CEO, pointing to earlier entries when the panel
 * lists some. */
export function allClearLine(listed: number): string {
  return listed > 0
    ? "Nothing waits on you. Earlier ones are on the left."
    : "Nothing waits on you.";
}

/** Whether an entry is picked on the Inbox: a review's page, or a question (?request). */
export function inboxPicked(at: { review?: string; request?: string }): boolean {
  return at.review !== undefined || at.request !== undefined;
}

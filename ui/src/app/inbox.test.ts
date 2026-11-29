import { describe, expect, it } from "vitest";
import type { Request, Review } from "../api/client";
import { entryId, inboxPicked, needsYou, nextEntry, openRequests, pickState } from "./inbox";

const Z = "2026-11-28T10:00:00Z";
const request = (id: string, more: Partial<Request> = {}) =>
  ({
    id,
    kind: "question",
    projectId: "p",
    status: "open",
    createdAt: Z,
    reviewId: "",
    ...more,
  }) as Request;
const review = (id: string) => ({ id }) as Review;

describe("what needs the CEO in a project", () => {
  const requests = [
    request("q1"),
    request("rq1", { kind: "review", reviewId: "r1" }),
    request("q2", { status: "resolved" }),
    request("q3", { projectId: "other" }),
    request("rq2", { kind: "review", reviewId: "r2" }),
  ];

  it("is the project's open requests, its reviews' first: the rail's badge counts the same", () => {
    expect(openRequests(requests, "p").map((r) => r.id)).toEqual(["rq1", "rq2", "q1"]);
  });

  it("shows a review's request as its review, or as itself while the list hasn't it", () => {
    const got = needsYou(requests, [review("r1")], "p");
    expect(got.map(entryId)).toEqual(["r1", "r2", "q1"]);
    expect(got[0].review?.id).toBe("r1");
    expect(got[1].review).toBeUndefined();
  });

  it("gives a review one entry, even with two of its requests open, and the badge counts one", () => {
    const twice = [...requests, request("rq3", { kind: "review", reviewId: "r1" })];
    expect(needsYou(twice, [], "p").map(entryId)).toEqual(["r1", "r2", "q1"]);
    expect(openRequests(twice, "p")).toHaveLength(3);
  });

  it("opens the one that took a done entry's place, else the first, else none", () => {
    const left = needsYou(requests, [], "p");
    expect(nextEntry(left, 1)).toBe(left[1]);
    expect(nextEntry(left, 3)).toBe(left[0]);
    expect(nextEntry([], 0)).toBeUndefined();
  });

  it("says how many wait while nothing is picked", () => {
    expect(pickState(0, 0)).toEqual({
      clear: true,
      title: "All clear",
      line: "Nothing waits on you.",
    });
    expect(pickState(0, 2).line).toBe("Nothing waits on you. Earlier ones are on the left.");
    expect(pickState(1, 1)).toEqual({
      clear: false,
      title: "1 thing needs you",
      line: "Pick it on the left.",
    });
    expect(pickState(3, 5)).toEqual({
      clear: false,
      title: "3 things need you",
      line: "Pick one on the left.",
    });
  });
});

describe("inboxPicked", () => {
  it("is a review's page or a question, not the Inbox alone", () => {
    expect(inboxPicked({})).toBe(false);
    expect(inboxPicked({ review: "v1" })).toBe(true);
    expect(inboxPicked({ request: "q1" })).toBe(true);
  });
});

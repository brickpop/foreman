import { useSearch } from "@tanstack/react-router";
import { useEffect, useSyncExternalStore } from "react";
import type { Topic } from "../../api/client";
import { useBoards, useTopics } from "../../app/queries";
import { topicSections, topicTitle } from "../../app/topics";
import { useTopicTeam } from "./useTopicTeam";

// What Topics' side panel and its page share: the list, how each topic reads, which one is open
// (picked, in the URL) and which one is previewed while none is.

/** The topic previewed while none is picked, per project: it stays previewed once shown, though
 * reading it clears its unread state (as the Inbox's preview sticks). */
let held: Record<string, number> = {};
const listeners = new Set<() => void>();

export function holdPreview(project: string, id: number) {
  held = { ...held, [project]: id };
  for (const l of listeners) l();
}

export function useTopicsList() {
  const people = useTopicTeam();
  const { project, teams, team } = people;
  const search: { topic?: string; deployment?: string } = useSearch({ strict: false });
  const earlier = search.deployment;
  const list = useTopics(project.id, earlier);
  const cards = (useBoards(project.id).data ?? []).flatMap((b) => b.cards);
  const kept = useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => held[project.id],
  );
  const topics = list.data ?? [];
  const sections = topicSections(topics, new Date());
  const ordered = [...sections.topics, ...sections.direct, ...sections.earlier];
  const pickedId = search.topic === undefined ? undefined : Number(search.topic);
  const picked = pickedId === undefined ? undefined : topics.find((t) => t.id === pickedId);
  // Nothing picked: the one held, else the first with unread posts.
  const previewed =
    pickedId !== undefined
      ? undefined
      : (topics.find((t) => t.id === kept) ?? ordered.find((t) => t.unread));
  // Kept, so it stays previewed as its unread state changes.
  const keep = previewed && previewed.id !== kept ? previewed.id : undefined;
  useEffect(() => {
    if (keep !== undefined) holdPreview(project.id, keep);
  }, [keep, project.id]);
  const title = (t: Topic) => topicTitle(t, cards, teams, t.deploymentId ?? team);
  return {
    ...people,
    list,
    topics,
    cards,
    /** A stopped deployment whose DMs the list shows (read-only), from the URL. */
    earlier,
    /** The topic in the URL, if the list has it (undefined while it loads, or when it's gone). */
    pickedId,
    picked,
    previewed,
    title,
  };
}

import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { Post, Topic } from "../../api/client";
import { useMarkRead, useTopicPosts } from "../../app/queries";
import { scrollWithin } from "../../app/scroll";
import { sentence } from "../../app/text";
import {
  agentStatus,
  authorName,
  cardId,
  continues,
  defaultTags,
  firstUnread,
  newDay,
  newestToRead,
  showTopic,
} from "../../app/topics";
import { DeployDialog } from "../../components/DeployDialog";
import { Agent } from "../../components/topics/Actor";
import { Composer } from "../../components/topics/Composer";
import { PostView } from "../../components/topics/PostView";
import { Button, buttonClass, Empty, Loading } from "../../components/ui";
import { BarActions } from "../Project";
import { NewTopicDialog } from "./NewTopicDialog";
import { usePostContext } from "./usePostContext";
import { useTopicsList } from "./useTopicsList";

// A project's Topics (wiki/product/features/topics.md): its side panel lists them (TopicsPanel);
// the page shows the one picked, else previews the first with unread posts.

export function Topics() {
  const view = useTopicsList();
  const center = "flex min-h-full flex-col items-center justify-center px-6 py-8";
  if (view.list.error)
    return (
      <div className={center}>
        <div role="alert" className="flex max-w-[440px] flex-col items-center gap-3 text-center">
          <p className="m-0 text-[13.5px] text-err">
            {sentence(`Couldn't load topics: ${view.list.error.message}`)}
          </p>
          <Button variant="small" onClick={() => view.list.refetch()}>
            Try again
          </Button>
        </div>
      </div>
    );
  if (view.loading) return <Loading rows={5} className="m-6" />;
  if (view.pickedId !== undefined && !view.picked)
    return (
      <div className={center}>
        <div className="w-full max-w-[440px]">
          <Empty>This topic is gone.</Empty>
        </div>
      </div>
    );
  const topic = view.picked ?? view.previewed;
  if (!topic)
    return (
      <div className={center}>
        <div className="w-full max-w-[440px]">
          <NothingShown />
        </div>
      </div>
    );
  // One per topic: its scroll, its pages and its composer never carry over to the next.
  return <TopicView key={topic.id} topic={topic} />;
}

/** The page with no topic to show (none unread, or none yet): what to do instead, New topic, or
 * Deploy a team while no team is on the project. */
function NothingShown() {
  const view = useTopicsList();
  const [opening, setOpening] = useState<"topic" | "team">();
  const none = view.topics.length === 0;
  return (
    <Empty
      title={none ? "No topics yet" : "All read"}
      action={
        view.noTeam ? (
          view.noTeam.deploy && (
            <Button variant="small" onClick={() => setOpening("team")}>
              Deploy a team
            </Button>
          )
        ) : (
          <Button variant="primary" onClick={() => setOpening("topic")}>
            New topic
          </Button>
        )
      }
    >
      {view.noTeam
        ? view.noTeam.line
        : none
          ? "Start a topic for any subject. A card gets its own topic with its first comment."
          : "Pick a topic on the left, or start a new one."}
      {opening === "topic" && <NewTopicDialog onClose={() => setOpening(undefined)} />}
      {opening === "team" && (
        <DeployDialog open project={view.project.id} onClose={() => setOpening(undefined)} />
      )}
    </Empty>
  );
}

/** Who is in a topic: a DM's two agents; else the agents who wrote or were tagged in the posts
 * loaded, each once (the server lists members for DMs only). */
function inIt(topic: Topic, posts: Post[]): string[] {
  if (topic.kind === "dm") return topic.members;
  const agents = posts.flatMap((p) => [p.author, ...p.tags.map((t) => t.instance)]);
  return [...new Set(agents.filter((a) => a !== "ceo" && a !== "foreman"))];
}

/** A topic: who is in it, its posts (oldest at the top), and the composer. */
function TopicView({ topic }: { topic: Topic }) {
  const view = useTopicsList();
  const posts = useTopicPosts(view.project.id, topic);
  // Just made by New topic (compose in the URL): the keyboard goes to the composer, once; the
  // URL drops it, so Back or a reload doesn't do it again.
  const search = useSearch({ strict: false });
  const [composeHere] = useState(search.compose === true);
  const navigate = useNavigate();
  // biome-ignore lint/correctness/useExhaustiveDependencies: once, as the topic opens
  useEffect(() => {
    if (search.compose)
      navigate({
        to: "/projects/$project/topics",
        params: { project: view.project.id },
        search: { ...search, compose: undefined },
        replace: true,
      });
  }, []);
  const markRead = useMarkRead(view.project.id);
  const ctx = usePostContext();
  const all = posts.data?.pages.flatMap((p) => p.posts) ?? [];
  // Where the New divider goes: fixed when the topic opens, so reading it doesn't move it.
  const readAtOpen = useRef(topic.readId);
  const unread = firstUnread(all, readAtOpen.current);
  const newest = all.at(-1);
  const toRead = newestToRead(all);
  const card =
    topic.kind === "card" ? view.cards.find((c) => c.path === topic.cardPath) : undefined;
  const team = topic.deploymentId ?? view.team;
  // An earlier team's DMs are its record; without a team on the project, nobody can be tagged.
  const readOnly = view.earlier !== undefined && topic.kind === "dm";
  const noTeam = readOnly
    ? {
        line: `${view.teams.find((t) => t.id === view.earlier?.split("@")[0])?.config.name ?? view.earlier} has stopped: this is its record.`,
      }
    : view.noTeam;

  // On the page, picked or previewed: a reply here is seen, so it raises no toast.
  useEffect(() => {
    return showTopic(view.project.id, topic.id);
  }, [view.project.id, topic.id]);

  const scroller = useRef<HTMLDivElement>(null);
  const top = useRef<HTMLDivElement>(null);
  const end = useRef<HTMLDivElement>(null);
  const divider = useRef<HTMLDivElement>(null);
  const placed = useRef(false);
  const atBottom = useRef(true);
  const heightBefore = useRef<number | undefined>(undefined);

  // Opening: at the post asked for (a reply's toast) when it is loaded, else at the New divider
  // when some posts are unread, else at the bottom.
  const at = useSearch({ strict: false }).post;
  useLayoutEffect(() => {
    const el = scroller.current;
    if (placed.current || !el || all.length === 0) return;
    placed.current = true;
    const asked = at && el.querySelector(`[data-post="${at}"]`);
    // The list alone scrolls, never the section or the page (app/scroll).
    if (asked) scrollWithin(el, asked, "center");
    else if (divider.current) scrollWithin(el, divider.current, "start");
    else el.scrollTop = el.scrollHeight;
    // Placed above the bottom, the newest post coming in this same render mustn't pull it down.
    atBottom.current = el.scrollHeight - el.scrollTop - el.clientHeight < 24;
  });
  // An older page drawn above: the posts in view stay where they are.
  useLayoutEffect(() => {
    const el = scroller.current;
    if (!el || heightBefore.current === undefined || posts.isFetchingPreviousPage) return;
    el.scrollTop += el.scrollHeight - heightBefore.current;
    heightBefore.current = undefined;
  });
  // A new post while at the bottom: still at the bottom.
  // biome-ignore lint/correctness/useExhaustiveDependencies: on each newest post
  useLayoutEffect(() => {
    const el = scroller.current;
    if (el && placed.current && atBottom.current) el.scrollTop = el.scrollHeight;
  }, [newest?.id]);

  // Scrolling up loads older posts; down, newer ones (when it opened at the first unread). With
  // the newest post in view, while the CEO is looking (the window shown), the topic is read up to
  // the newest post by someone else: posts that come while the tab is hidden stay unread.
  const seen = useRef({ top: false, end: false });
  const latest = useRef({ posts, toRead, readId: topic.readId, markRead });
  latest.current = { posts, toRead, readId: topic.readId, markRead };
  const pump = useRef(() => {});
  pump.current = () => {
    const l = latest.current;
    if (seen.current.top && l.posts.hasPreviousPage && !l.posts.isFetchingPreviousPage) {
      heightBefore.current = scroller.current?.scrollHeight;
      l.posts.fetchPreviousPage();
    }
    if (!seen.current.end) return;
    if (l.posts.hasNextPage) {
      if (!l.posts.isFetchingNextPage) l.posts.fetchNextPage();
    } else if (document.visibilityState === "visible" && l.toRead && l.toRead.id > l.readId)
      l.markRead.mutate({ topic: topic.id, upTo: l.toRead.id });
  };
  // One observer per topic: it notes which ends are in view.
  // biome-ignore lint/correctness/useExhaustiveDependencies: once per topic; it reads the rest from refs
  useEffect(() => {
    const observer = new IntersectionObserver((entries) => {
      for (const e of entries) {
        if (e.target === top.current) seen.current.top = e.isIntersecting;
        if (e.target === end.current) seen.current.end = e.isIntersecting;
      }
      pump.current();
    });
    if (top.current) observer.observe(top.current);
    if (end.current) observer.observe(end.current);
    const shown = () => pump.current();
    document.addEventListener("visibilitychange", shown);
    return () => {
      observer.disconnect();
      document.removeEventListener("visibilitychange", shown);
    };
  }, [topic.id]);
  // A post or a page arriving while an end is still in view: load on, or read it.
  // biome-ignore lint/correctness/useExhaustiveDependencies: on each change of what pump reads
  useEffect(() => {
    pump.current();
  }, [toRead?.id, posts.hasNextPage, posts.hasPreviousPage, posts.isFetching]);

  return (
    <div className="flex h-full min-h-0 flex-col">
      {card && (
        <BarActions>
          <Link
            to="/projects/$project/board"
            params={{ project: view.project.id }}
            search={{ card: card.path }}
            className={`${buttonClass("small")} !text-tx2`}
          >
            Open card
          </Link>
        </BarActions>
      )}
      <div className="flex flex-wrap items-center gap-1.5 border-b border-line px-6 py-2">
        {inIt(topic, all).map((m, i) => (
          <span key={m} className="inline-flex items-baseline">
            {i > 0 && <span className="pr-1.5 text-[13px] text-tx4">·</span>}
            <Agent
              instance={m}
              hue={view.hue(team, m)}
              linked={team === view.team}
              status={agentStatus(ctx.instances, m, team)}
            >
              {authorName(view.teams, team, m)}
            </Agent>
          </span>
        ))}
        {topic.kind === "card" && topic.cardPath && (
          <span className="ml-1 font-mono text-[12px] text-tx3">{cardId(topic.cardPath)}</span>
        )}
        {card?.column && (
          <span className="rounded-full border border-line2 px-2 text-[11.5px] leading-[20px] text-tx2">
            {card.column}
          </span>
        )}
      </div>
      <div
        ref={scroller}
        onScroll={(e) => {
          const el = e.currentTarget;
          atBottom.current = el.scrollHeight - el.scrollTop - el.clientHeight < 24;
        }}
        className="relative min-h-0 flex-1 overflow-auto px-6 py-4"
      >
        <div className="mx-auto flex max-w-[760px] flex-col gap-1">
          <div ref={top} />
          {posts.isFetchingPreviousPage && <Loading rows={1} />}
          {posts.error ? (
            <div role="alert" className="flex flex-col items-start gap-2">
              <p className="m-0 text-[13px] text-err">
                {sentence(`Couldn't load this topic: ${posts.error.message}`)}
              </p>
              <Button variant="small" onClick={() => posts.refetch()}>
                Try again
              </Button>
            </div>
          ) : posts.isPending ? (
            <Loading rows={4} />
          ) : all.length === 0 ? (
            // A topic just opened with New topic: its first post is written below.
            <p className="m-0 py-6 text-center text-[13px] text-tx3">
              No posts yet. Write the first one below.
            </p>
          ) : (
            all.map((p, i) => {
              const prev = all[i - 1];
              const day = newDay(prev, p);
              const isNew = p.id === unread?.id;
              return (
                <div key={p.id} data-post={p.id} className="flex flex-col">
                  {day && <Divider>{day}</Divider>}
                  {isNew && (
                    <div
                      ref={divider}
                      className="flex items-center gap-2 py-2 text-[11px] font-semibold text-accTx uppercase"
                    >
                      New
                      <span aria-hidden="true" className="h-px flex-1 bg-accLine" />
                    </div>
                  )}
                  <PostView post={p} ctx={ctx} continued={!day && !isNew && continues(prev, p)} />
                </div>
              );
            })
          )}
          {posts.isFetchingNextPage && <Loading rows={1} />}
          <div ref={end} />
        </div>
      </div>
      {/* Foreman's topic holds only its own notices: nobody writes in it. */}
      {topic.kind !== "foreman" && (
        <div className="border-t border-line px-6 py-3">
          <div className="mx-auto max-w-[760px]">
            <Composer
              project={view.project.id}
              target={{ topic }}
              teammates={view.teammates}
              initialTags={defaultTags(topic, view.lead)}
              noTeam={noTeam}
              focus={composeHere}
            />
          </div>
        </div>
      )}
    </div>
  );
}

/** A day's start among the posts: its name, centred on a line. */
function Divider({ children }: { children: string }) {
  return (
    <div className="flex items-center gap-3 py-3 text-[11.5px] font-semibold text-tx3">
      <span aria-hidden="true" className="h-px flex-1 bg-line" />
      {children}
      <span aria-hidden="true" className="h-px flex-1 bg-line" />
    </div>
  );
}

import { Link } from "@tanstack/react-router";
import { useCallback, useEffect, useRef } from "react";
import type { Instance, Post, PostTag, Request, Team } from "../../api/client";
import { agentOf, instanceStatusLabel, waitingReason, when } from "../../app/model";
import { reviewOf } from "../../app/project";
import { type SendingPost, useStopWaiting } from "../../app/queries";
import { sentence } from "../../app/text";
import type { Accent } from "../../app/theme";
import { authorName } from "../../app/topics";
import { ArrowIcon } from "../icons";
import { Button, buttonClass, Dot, LeadTag } from "../ui";
import { ActorName, AgentName, Avatar } from "./Actor";
import { PostText } from "./PostText";

// A post in a topic (wiki/product/features/topics.md#a-post): an avatar, then a header (who wrote
// it, when, whom it asks), the text, its links and how its tags stand. Who wrote it is the
// server's (author, authorKind), never its text's; Foreman's own lines are centred. Its in-app
// links come from its checked fields only.

export type PostContext = {
  project: string;
  teams: Team[];
  /** The active deployment: posts from another team name it. */
  team: string;
  instances: Instance[];
  maxSessions: number;
  requests: Request[];
  /** Who wrote or is tagged, in their colour (app/topics actorHue): undefined for the CEO. */
  hue: (deployment: string, author: string) => Accent | undefined;
  /** The project's repos holding a branch, by id and name. */
  branchRepos: (branch: string) => { id: string; name: string }[];
  /** The wiki entry on screen, when the posts show on its page: a link to it is left out. */
  here?: string;
};

export function PostView({
  post,
  ctx,
  continued = false,
}: {
  post: Post | SendingPost;
  ctx: PostContext;
  /** It follows a post by the same author a moment before (app/topics continues): its avatar
   * and header are left out of sight, though screen readers still hear who wrote it. */
  continued?: boolean;
}) {
  if (post.authorKind === "foreman")
    return (
      <div className="flex flex-col items-center gap-1.5 py-1 text-center text-[12px] text-tx3">
        <span>
          {post.text} · {when(post.at)}
        </span>
        <Links post={post} ctx={ctx} />
      </div>
    );
  const sending = "sending" in post;
  const team = post.deploymentId || ctx.team;
  const asks = post.tags.filter((t) => t.waits);
  const mine = post.authorKind === "ceo";
  const hue = (who: string) => ctx.hue(team, who);
  // The CEO's own posts: a bar in the accent on the left, the text on the page as any other's.
  const edge = mine
    ? "border-l-[3px] border-acc pl-[9px]"
    : "border-l-[3px] border-transparent pl-[9px]";
  return (
    <article
      className={`group/post flex gap-3 rounded-r-lg pr-3 ${edge} ${continued ? "py-0.5" : "pt-2.5 pb-1.5"}`}
    >
      <div className="w-7 shrink-0">
        {continued ? (
          // Its header is out of sight: its time shows here on hover and focus.
          <span
            aria-hidden="true"
            className="invisible block text-center text-[10.5px] leading-[23px] text-tx3 group-focus-within/post:visible group-hover/post:visible"
          >
            {sending ? "…" : clock(post.at)}
          </span>
        ) : (
          <Avatar hue={hue(post.author)} name={authorName(ctx.teams, team, post.author)} />
        )}
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <header
          className={continued ? "sr-only" : "flex flex-wrap items-baseline gap-x-2 gap-y-0.5"}
        >
          <Author post={post} ctx={ctx} linked={!continued} />
          {/* At the row's right end, so the times line up down the topic (the CEO, 2026-12-08);
              read where it stands, after the name. */}
          <time dateTime={post.at} className="order-last ml-auto text-[12px] text-tx3">
            {sending ? "Sending…" : when(post.at)}
          </time>
          {asks.length > 0 && (
            // An arrow says who it goes to, read as "to" (the CEO, 2026-12-09).
            <span className="inline-flex items-baseline gap-2 text-[12px] text-tx3">
              <span className="self-center">
                <ArrowIcon />
              </span>
              <span className="sr-only">to</span>
              <span>
                {asks.map((t, i) => (
                  <span key={t.instance}>
                    {i > 0 && ", "}
                    <AgentName
                      instance={t.instance}
                      hue={hue(t.instance)}
                      linked={!continued && team === ctx.team}
                      className="font-medium"
                    >
                      @{authorName(ctx.teams, team, t.instance)}
                    </AgentName>
                  </span>
                ))}
              </span>
            </span>
          )}
        </header>
        <PostText
          text={post.text}
          project={ctx.project}
          whose={mine ? "your" : `${authorName(ctx.teams, team, post.author)}'s`}
        />
        <Links post={post} ctx={ctx} />
        {post.tags.map((t) => (
          <TagLine key={t.instance} tag={t} post={post} ctx={ctx} />
        ))}
      </div>
    </article>
  );
}

/** A time as its hours and minutes, for a grouped post (its day is the divider's). */
function clock(iso: string): string {
  const t = new Date(iso);
  return `${String(t.getHours()).padStart(2, "0")}:${String(t.getMinutes()).padStart(2, "0")}`;
}

/** The author's name, the strongest line of the header: You for the CEO; an agent's name
 * (opening its Session, while its team is the active one), the lead tag for the lead, and its
 * team when it isn't the active one. */
function Author({ post, ctx, linked }: { post: Post; ctx: PostContext; linked: boolean }) {
  const team = post.deploymentId || ctx.team;
  const hue = ctx.hue(team, post.author);
  const label = "text-[14px] font-semibold";
  if (post.authorKind === "ceo")
    return (
      <ActorName hue={hue} className={label}>
        You
      </ActorName>
    );
  const name = authorName(ctx.teams, team, post.author);
  // An earlier team's agent has no session now (its id may be the current team's agent): a label,
  // with its team's name after it.
  const earlier = team !== ctx.team;
  const teamId = team.split("@")[0];
  const other = earlier && (ctx.teams.find((t) => t.id === teamId)?.config.name || teamId);
  // Its status now, not when it posted (the CEO, 2026-12-07): stopped with no instance, as on
  // Team, so an earlier team's agent too.
  const status =
    ctx.instances.find((i) => i.id === post.author && i.deploymentId === team)?.status ?? "stopped";
  // A grouped post's header is out of sight: its name is text, never a Tab stop nobody sees.
  return (
    <span className="inline-flex items-baseline gap-1.5">
      <AgentName instance={post.author} hue={hue} linked={linked && !earlier} className={label}>
        {name}
      </AgentName>
      <span className="self-center">
        <Dot status={status} title={instanceStatusLabel(status)} breathe={status === "running"} />
      </span>
      <span className="sr-only">, {instanceStatusLabel(status)}</span>
      {post.authorKind === "lead" && <LeadTag name={name} />}
      {other && <span className="text-[12px] text-tx3">· {other}</span>}
    </span>
  );
}

/** Under its text, as links that look like buttons (a Ctrl/Cmd or middle click opens a new tab):
 * the pages the server checked (a branch, a wiki entry, a request). */
function Links({ post, ctx }: { post: Post; ctx: PostContext }) {
  const request = post.requestId ? ctx.requests.find((r) => r.id === post.requestId) : undefined;
  if (!post.branch && !post.wikiPath && !post.requestId) return null;
  // A branch opens in the repo holding it, or offers each one; gone from all (merged and
  // pruned), it is only its name.
  const holding = post.branch ? ctx.branchRepos(post.branch) : [];
  const branch = post.branch;
  const look = `${buttonClass("tiny")} !text-tx3`;
  return (
    <div className="flex flex-wrap items-center gap-2">
      {branch && holding.length === 0 && (
        <span className="font-mono text-[12px] text-tx3">{branch}</span>
      )}
      {branch &&
        holding.map((r) => (
          <Link
            key={r.id}
            to="/projects/$project/repos/$repo"
            params={{ project: ctx.project, repo: r.id }}
            search={{ branch }}
            className={look}
          >
            {holding.length === 1 ? "Open branch" : `Open branch in ${r.name}`}
          </Link>
        ))}
      {post.wikiPath && post.wikiPath !== ctx.here && (
        <Link
          to="/projects/$project/wiki"
          params={{ project: ctx.project }}
          search={{ entry: post.wikiPath }}
          className={look}
        >
          Open in wiki
        </Link>
      )}
      {post.requestId &&
        (request?.kind === "review" && request.reviewId ? (
          <Link {...reviewOf(ctx.project, request.reviewId)} className={look}>
            Review it
          </Link>
        ) : (
          <Link
            to="/projects/$project/inbox"
            params={{ project: ctx.project }}
            search={{ request: post.requestId }}
            className={look}
          >
            Review it
          </Link>
        ))}
    </div>
  );
}

/** How a tag stands, under the post: waiting on its agent, and why, or a delivery that failed
 * (on the CEO's own post, either with Stop waiting); or one that expired. Nothing once answered or stopped, or for
 * a tag that only delivers. */
function TagLine({ tag, post, ctx }: { tag: PostTag; post: Post; ctx: PostContext }) {
  const stop = useStopWaiting(ctx.project);
  const moveOn = useRef<() => void>(undefined);
  // The button's ref, the same on every render: its cleanup runs only as the button leaves, and
  // hands the focus on once, for the click that made it leave.
  const leaving = useCallback(
    () => () => {
      const run = moveOn.current;
      moveOn.current = undefined;
      run?.();
    },
    [],
  );
  // Refused, and the reload after it (useStopWaiting awaits it) left the button in place: it
  // keeps the focus, and its later removal (an answer) moves nothing.
  const refused = stop.isError;
  useEffect(() => {
    if (refused) moveOn.current = undefined;
  }, [refused]);
  const team = post.deploymentId || ctx.team;
  const name = agentOf(ctx.teams, team, tag.instance)?.soul.name ?? tag.instance.split("@")[0];
  // The name in the line, opening the agent as the author's does, in the line's colour.
  const who = (
    <AgentName instance={tag.instance} linked={team === ctx.team} inText className="font-medium">
      {name}
    </AgentName>
  );
  // A refusal stays in view even when the reload shows the tag answered meanwhile.
  const refusal = stop.error && (
    <div role="alert">
      <Status tone="err">{sentence(stop.error.message)}</Status>
    </div>
  );
  if (!tag.waits || tag.answeredBy || tag.state === "stopped") return refusal || null;
  // Only the CEO's own posts, once stored (a post still sending has no id yet). Not disabled
  // while it runs (a second click is harmless), so the keyboard stays on it; gone with its line,
  // it hands the focus on.
  const stopButton = post.authorKind === "ceo" && !("sending" in post) && (
    <Button
      variant="tiny"
      aria-label={`Stop waiting on ${name}`}
      data-stop-waiting=""
      ref={leaving}
      onClick={(e) => {
        moveOn.current = focusAfter(e.currentTarget);
        stop.mutate({ post, instance: tag.instance });
      }}
      className="ml-2"
    >
      Stop waiting
    </Button>
  );
  if (tag.state === "expired")
    return <Status tone="err">The team stopped before {who} answered.</Status>;
  const why =
    tag.state === "queued"
      ? waitingReason(
          ctx.instances.find((i) => i.id === tag.instance && i.deploymentId === team),
          name,
          ctx.instances,
          ctx.maxSessions,
          false,
        )
      : undefined;
  return (
    <>
      {tag.state === "failed" ? (
        // A tag that failed to deliver still waits: it can be stopped too.
        <Status tone="err">
          Couldn't deliver to {who}
          {sentence(tag.reason ? `: ${tag.reason}` : "")}
          {stopButton}
        </Status>
      ) : (
        <Status tone="attn">
          Waiting on {who}
          {why ? `: ${why}` : ""}
          {stopButton}
        </Status>
      )}
      {refusal}
    </>
  );
}

/** Where the keyboard goes once a Stop waiting's button is gone with its line, should it have had
 * the focus: the post's next Stop waiting, else the composer's text box (the nearest one, a
 * topic's or a card's comments'). Found as it is clicked, while the button is still in the page;
 * checked once the page has changed, so nothing moves when the focus is elsewhere or the post
 * itself went (another topic opened). */
function focusAfter(button: HTMLElement): () => void {
  const article = button.closest("article");
  const all = [...(article?.querySelectorAll<HTMLElement>("[data-stop-waiting]") ?? [])];
  const next = all[all.indexOf(button) + 1];
  let around = article?.parentElement;
  while (around && !around.querySelector("textarea")) around = around.parentElement;
  const composer = around?.querySelector("textarea");
  return () =>
    queueMicrotask(() => {
      const lost = !document.activeElement || document.activeElement === document.body;
      if (lost && article?.isConnected) (next?.isConnected ? next : composer)?.focus();
    });
}

/** A tag's state under a post: a dot and a short line, in attention or error colours. */
function Status({ tone, children }: { tone: "attn" | "err"; children: React.ReactNode }) {
  return (
    <p
      className={`m-0 flex items-baseline gap-1.5 text-[12.5px] ${tone === "err" ? "text-err" : "text-attnTx"}`}
    >
      <span
        aria-hidden="true"
        className={`size-1.5 shrink-0 translate-y-[-1px] rounded-full ${tone === "err" ? "bg-err" : "bg-attn"}`}
      />
      <span>{children}</span>
    </p>
  );
}

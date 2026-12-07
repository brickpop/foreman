import { Link, useNavigate } from "@tanstack/react-router";
import type { Instance, Post, PostTag, Request, Team } from "../../api/client";
import { agentOf, waitingReason, when } from "../../app/model";
import { reviewOf, sessionOf } from "../../app/project";
import type { SendingPost } from "../../app/queries";
import { sentence } from "../../app/text";
import type { Accent } from "../../app/theme";
import { authorName } from "../../app/topics";
import { Button, LeadTag } from "../ui";
import { ActorName, Avatar } from "./Actor";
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
          <time dateTime={post.at} className="text-[12px] text-tx3">
            {sending ? "Sending…" : when(post.at)}
          </time>
          {asks.length > 0 && (
            <span className="text-[12px] text-tx3">
              to{" "}
              {asks.map((t, i) => (
                <span key={t.instance}>
                  {i > 0 && ", "}
                  <ActorName hue={hue(t.instance)} className="font-medium">
                    @{authorName(ctx.teams, team, t.instance)}
                  </ActorName>
                </span>
              ))}
            </span>
          )}
        </header>
        <PostText text={post.text} />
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
  // A grouped post's header is out of sight: its name is text, never a Tab stop nobody sees.
  return (
    <span className="inline-flex items-baseline gap-1.5">
      {earlier || !linked ? (
        <ActorName hue={hue} className={label}>
          {name}
        </ActorName>
      ) : (
        <Link
          {...sessionOf(post.author)}
          data-accent={hue}
          className={`${label} !text-hueBoxTx hover:underline focus-visible:outline-focus`}
        >
          {name}
        </Link>
      )}
      {post.authorKind === "lead" && <LeadTag name={name} />}
      {other && <span className="text-[12px] text-tx3">· {other}</span>}
    </span>
  );
}

/** Under its text, as buttons: the links the server checked (a branch, a wiki entry, a request). */
function Links({ post, ctx }: { post: Post; ctx: PostContext }) {
  const navigate = useNavigate();
  const request = post.requestId ? ctx.requests.find((r) => r.id === post.requestId) : undefined;
  if (!post.branch && !post.wikiPath && !post.requestId) return null;
  // A branch opens in the repo holding it, or offers each one; gone from all (merged and
  // pruned), it is only its name.
  const holding = post.branch ? ctx.branchRepos(post.branch) : [];
  const branch = post.branch;
  return (
    <div className="flex flex-wrap items-center gap-2">
      {branch && holding.length === 0 && (
        <span className="font-mono text-[12px] text-tx3">{branch}</span>
      )}
      {branch &&
        holding.map((r) => (
          <Button
            key={r.id}
            variant="tiny"
            onClick={() =>
              navigate({
                to: "/projects/$project/repos/$repo",
                params: { project: ctx.project, repo: r.id },
                search: { branch },
              })
            }
          >
            {holding.length === 1 ? "Open branch" : `Open branch in ${r.name}`}
          </Button>
        ))}
      {post.wikiPath && (
        <Button
          variant="tiny"
          onClick={() =>
            navigate({
              to: "/projects/$project/wiki",
              params: { project: ctx.project },
              search: { entry: post.wikiPath },
            })
          }
        >
          Open in wiki
        </Button>
      )}
      {post.requestId && (
        <Button
          variant="tiny"
          onClick={() =>
            request?.kind === "review" && request.reviewId
              ? navigate(reviewOf(ctx.project, request.reviewId))
              : navigate({
                  to: "/projects/$project/inbox",
                  params: { project: ctx.project },
                  search: { request: post.requestId },
                })
          }
        >
          Review it
        </Button>
      )}
    </div>
  );
}

/** How a tag stands, under the post: waiting on its agent, and why; or a delivery that failed or
 * expired. Nothing once answered, or for a tag that only delivers. */
function TagLine({ tag, post, ctx }: { tag: PostTag; post: Post; ctx: PostContext }) {
  if (!tag.waits || tag.answeredBy) return null;
  const team = post.deploymentId || ctx.team;
  const name = agentOf(ctx.teams, team, tag.instance)?.soul.name ?? tag.instance.split("@")[0];
  if (tag.state === "failed")
    return (
      <Status tone="err">
        {sentence(`Couldn't deliver to ${name}${tag.reason ? `: ${tag.reason}` : ""}`)}
      </Status>
    );
  if (tag.state === "expired")
    return <Status tone="err">The team stopped before {name} answered.</Status>;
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
    <Status tone="attn">
      Waiting on {name}
      {why ? `: ${why}` : ""}
    </Status>
  );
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

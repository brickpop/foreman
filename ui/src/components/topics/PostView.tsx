import { Link, useNavigate } from "@tanstack/react-router";
import type { Instance, Post, PostTag, Request, Team } from "../../api/client";
import { agentOf, waitingReason, when } from "../../app/model";
import { reviewOf, sessionOf } from "../../app/project";
import type { SendingPost } from "../../app/queries";
import { sentence } from "../../app/text";
import { authorName } from "../../app/topics";
import { Button, LeadTag } from "../ui";
import { PostText } from "./PostText";

// A post in a topic (wiki/product/features/topics.md#a-post). Who wrote it is the server's
// (author, authorKind) and shows in its header, never in its text; Foreman's own lines are
// centred. Its in-app links come from its checked fields only.

export type PostContext = {
  project: string;
  teams: Team[];
  /** The active deployment: posts from another team name it. */
  team: string;
  instances: Instance[];
  maxSessions: number;
  requests: Request[];
  /** The project's repos holding a branch, by id and name. */
  branchRepos: (branch: string) => { id: string; name: string }[];
};

export function PostView({ post, ctx }: { post: Post | SendingPost; ctx: PostContext }) {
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
  return (
    <article className="flex flex-col gap-1.5 rounded-xl border border-line bg-panel px-3.5 py-2.5">
      <header className="flex flex-wrap items-center gap-1.5 text-[12px]">
        <Author post={post} ctx={ctx} />
        <span className="text-tx3">{sending ? "Sending…" : when(post.at)}</span>
        {post.tags
          .filter((t) => t.waits)
          .map((t) => (
            <span key={t.instance} className="font-semibold text-tx2">
              @{authorName(ctx.teams, post.deploymentId || ctx.team, t.instance)}
            </span>
          ))}
      </header>
      <PostText text={post.text} />
      <Links post={post} ctx={ctx} />
      {post.tags.map((t) => (
        <TagLine key={t.instance} tag={t} post={post} ctx={ctx} />
      ))}
    </article>
  );
}

/** The author's label: You for the CEO; an agent's name (opening its Session, while its team is
 * the active one), the lead tag for the lead, and its team when it isn't the active one. */
function Author({ post, ctx }: { post: Post; ctx: PostContext }) {
  const label = "inline-flex items-center rounded-[5px] border px-1.5 leading-[18px] font-semibold";
  if (post.authorKind === "ceo")
    return <span className={`${label} border-line3 bg-raised text-tx`}>You</span>;
  const team = post.deploymentId || ctx.team;
  const name = authorName(ctx.teams, team, post.author);
  // An earlier team's agent has no session now (its id may be the current team's agent): a label,
  // with its team's name after it.
  const earlier = team !== ctx.team;
  const teamId = team.split("@")[0];
  const other = earlier && (ctx.teams.find((t) => t.id === teamId)?.config.name || teamId);
  return (
    <>
      {earlier ? (
        <span className={`${label} border-accLine bg-accSoft text-tx`}>{name}</span>
      ) : (
        <Link
          {...sessionOf(post.author)}
          className={`${label} border-accLine bg-accSoft !text-tx hover:border-acc`}
        >
          {name}
        </Link>
      )}
      {post.authorKind === "lead" && <LeadTag name={name} />}
      {other && <span className="text-tx3">· {other}</span>}
    </>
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
      <p className="m-0 text-[12.5px] text-err">
        {sentence(`Couldn't deliver to ${name}${tag.reason ? `: ${tag.reason}` : ""}`)}
      </p>
    );
  if (tag.state === "expired")
    return <p className="m-0 text-[12.5px] text-err">The team stopped before {name} answered.</p>;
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
    <p className="m-0 text-[12.5px] text-attnTx">
      Waiting on {name}
      {why ? `: ${why}` : ""}
    </p>
  );
}

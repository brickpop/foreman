import { Link } from "@tanstack/react-router";
import { useRef, useState } from "react";
import { plural } from "../../app/model";
import { useNewestPosts, useTopics } from "../../app/queries";
import { sentence } from "../../app/text";
import { cardId, defaultTags } from "../../app/topics";
import { Composer } from "../../components/topics/Composer";
import { PostView } from "../../components/topics/PostView";
import { Loading } from "../../components/ui";
import { CardSheet, sheetId } from "./CardSheet";
import { usePostContext } from "./usePostContext";
import { useTopicTeam } from "./useTopicTeam";

// A card's comments (wiki/product/features/topics.md#comments-on-a-card): its topic under its
// entry in the board's side sheet, and in the Wiki reader's sheet, so the card itself stays short.
// The 5 newest posts, a way to all of them in Topics, and the composer; a card with no topic yet
// makes one with its first comment.

/** The newest posts shown. */
const shown = 5;

export function CardComments({
  path,
  onPage = false,
  focus = false,
}: {
  path: string;
  /** On the entry's own wiki page (the Wiki's sheet): no heading, the sheet's title says it,
   * and no post links to the page. */
  onPage?: boolean;
  /** The keyboard in the composer (Add one). */
  focus?: boolean;
}) {
  const people = useTopicTeam();
  const { project } = people;
  const topics = useTopics(project.id);
  const topic = topics.data?.find((t) => t.kind === "card" && t.cardPath === path);
  const posts = useNewestPosts(project.id, topic?.id);
  const ctx = { ...usePostContext(), here: onPage ? path : undefined };
  const last = (posts.data?.posts ?? []).slice(-shown);
  return (
    <section aria-label="Comments" className="flex flex-col gap-2.5">
      {!onPage && (
        <h2 className="m-0 text-[13px] font-semibold text-tx">
          Comments{topic ? ` · ${topic.posts}` : ""}
        </h2>
      )}
      {topics.isPending || (topic && posts.isPending) ? (
        <Loading rows={2} />
      ) : topics.error || posts.error ? (
        <p className="m-0 text-[12.5px] text-err">
          {sentence(`Couldn't load the comments: ${(topics.error ?? posts.error)?.message}`)}
        </p>
      ) : topic ? (
        <>
          {last.map((p) => (
            <PostView key={p.id} post={p} ctx={ctx} />
          ))}
          <Link
            to="/projects/$project/topics"
            params={{ project: project.id }}
            search={{ topic: topic.id }}
            className="self-start text-[12.5px]"
          >
            {topic.posts > shown ? `Show all ${topic.posts} in Topics` : "Open in Topics"}
          </Link>
        </>
      ) : (
        <p className="m-0 text-[12.5px] text-tx3">No comments yet.</p>
      )}
      <Composer
        project={project.id}
        target={topic ? { topic } : { card: cardId(path) }}
        teammates={people.teammates}
        initialTags={defaultTags(topic, people.lead)}
        noTeam={people.noTeam}
        focus={focus}
      />
    </section>
  );
}

/** The comments line's place, the same while it loads. */
const line =
  "shrink-0 whitespace-nowrap text-[12.5px] text-tx3 max-[760px]:basis-full @min-[1060px]:absolute @min-[1060px]:top-0 @min-[1060px]:left-[calc(100%+24px)]";

/** A card's comments, folded into one line (the CEO, 2026-12-10): how many, and Show, which opens
 * them in the card sheet. Beside the entry, at the top right, where the page is wide enough for it
 * outside the entry's 820px; in the path row narrower, on its own line under 760px. Keyed by the
 * entry: another one closes the sheet. */
export function CommentsLine({ project, path }: { project: string; path: string }) {
  const topics = useTopics(project);
  const [sheet, setSheet] = useState<"show" | "add">();
  const button = useRef<HTMLButtonElement>(null);
  // Loading, it holds its row empty: under 760px the entry doesn't move down when it shows.
  if (topics.isPending) return <span className={`${line} invisible`}>{"\u00a0"}</span>;
  const topic = topics.data?.find((t) => t.kind === "card" && t.cardPath === path);
  const count = topic?.posts ?? 0;
  const toggle = (open: "show" | "add") => setSheet(sheet ? undefined : open);
  return (
    <span className={line}>
      {topics.error ? (
        <span className="text-err">Couldn't load the comments</span>
      ) : (
        <>
          {count > 0 ? plural(count, "comment") : "No comments yet"} ·{" "}
          <button
            ref={button}
            type="button"
            data-comments-toggle=""
            aria-expanded={sheet !== undefined}
            aria-controls={sheetId}
            aria-label={
              count === 0
                ? "Add one: the first comment"
                : count === 1
                  ? "Show the comment"
                  : `Show the ${count} comments`
            }
            onClick={() => toggle(count > 0 ? "show" : "add")}
            className="cursor-pointer font-medium text-accTx hover:text-tx focus-visible:outline-2 focus-visible:outline-focus"
          >
            {count > 0 ? "Show" : "Add one"}
          </button>
          <CardSheet
            open={sheet !== undefined}
            onClose={() => setSheet(undefined)}
            keepOpenOn="[data-comments-toggle]"
            returnFocus={button}
            title={count > 0 ? `Comments · ${count}` : "Comments"}
          >
            <div className="px-[22px] pt-5 pb-8">
              <CardComments path={path} onPage focus={sheet === "add"} />
            </div>
          </CardSheet>
        </>
      )}
    </span>
  );
}

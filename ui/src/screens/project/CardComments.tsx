import { Link } from "@tanstack/react-router";
import { useNewestPosts, useTopics } from "../../app/queries";
import { sentence } from "../../app/text";
import { cardId, defaultTags } from "../../app/topics";
import { Composer } from "../../components/topics/Composer";
import { PostView } from "../../components/topics/PostView";
import { Loading } from "../../components/ui";
import { usePostContext } from "./usePostContext";
import { useTopicTeam } from "./useTopicTeam";

// A card's comments (wiki/product/features/topics.md#comments-on-a-card): its topic under its
// entry, in the board's side sheet and the Wiki reader, so the card itself stays short. The 5
// newest posts, a way to all of them in Topics, and the composer; a card with no topic yet makes
// one with its first comment.

/** The newest posts shown. */
const shown = 5;

export function CardComments({ path }: { path: string }) {
  const people = useTopicTeam();
  const { project } = people;
  const topics = useTopics(project.id);
  const topic = topics.data?.find((t) => t.kind === "card" && t.cardPath === path);
  const posts = useNewestPosts(project.id, topic?.id);
  const ctx = usePostContext();
  const last = (posts.data?.posts ?? []).slice(-shown);
  return (
    <section aria-label="Comments" className="flex flex-col gap-2.5">
      <h2 className="m-0 text-[13px] font-semibold text-tx">
        Comments{topic ? ` · ${topic.posts}` : ""}
      </h2>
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
            search={{ topic: String(topic.id) }}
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
      />
    </section>
  );
}

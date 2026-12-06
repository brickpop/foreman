import { useId, useRef, useState } from "react";
import { ApiError, type Topic } from "../../api/client";
import { useCreateTopic, usePostToTopic } from "../../app/queries";
import { lengthNote } from "../../app/topics";
import { DeployDialog } from "../DeployDialog";
import { useMentions } from "../Mentions";
import { Button, ServerError } from "../ui";
import { ToChips } from "./ToChips";

// The composer (wiki/product/features/topics.md#the-composer): at the bottom of a topic and under
// a card's comments. The To chips name whom the post tags (one at least), the text grows to 8
// lines, Enter sends and Shift+Enter starts a line, up to 1,000 characters.

/** An agent the CEO can tag: its instance id and its name. */
export type Teammate = { instance: string; name: string };

/** The drafts, per topic (or card without one yet), kept while the app runs. */
const drafts = new Map<string, { text: string; tags: string[] }>();

export function Composer({
  project,
  target,
  teammates,
  initialTags,
  noTeam,
}: {
  project: string;
  /** The topic it writes in, or a card whose first comment makes its topic (its slug). */
  target: { topic: Topic } | { card: string };
  /** The active team's agents; none without a team. */
  teammates: Teammate[];
  /** The To chips it starts with (app/topics defaultTags). */
  initialTags: string[];
  /** Why it can't write here, said in its place: no team on the project, or an earlier team's
   * record. Deploy a team shows with the first. */
  noTeam?: { line: string; deploy?: boolean };
}) {
  const key = "topic" in target ? `topic:${target.topic.id}` : `card:${target.card}`;
  const kept = drafts.get(key);
  const [text, setTextState] = useState(kept?.text ?? "");
  // The default chips follow the team as it loads, until the CEO changes them.
  const [chosen, setChosen] = useState(kept?.tags);
  const tags = chosen ?? initialTags;
  const [deploying, setDeploying] = useState(false);
  const input = useRef<HTMLTextAreaElement>(null);
  const ids = useId();
  const post = usePostToTopic(project, "topic" in target ? target.topic.id : 0);
  const create = useCreateTopic(project);
  const send = "topic" in target ? post : create;
  const keep = (next: { text: string; tags: string[] }) => drafts.set(key, next);
  const setText = (t: string) => {
    setTextState(t);
    keep({ text: t, tags });
    if (send.isError) send.reset();
  };
  const setTags = (t: string[]) => {
    setChosen(t);
    keep({ text, tags: t });
    if (send.isError) send.reset();
  };
  const names = teammates.map((t) => t.name);
  const mentions = useMentions({
    names,
    text,
    setText,
    input,
    // @ adds the agent to To, as a chip.
    onPick: (name) => {
      const mate = teammates.find((t) => t.name === name);
      if (mate && !tags.includes(mate.instance)) setTags([...tags, mate.instance]);
    },
  });
  if (noTeam)
    return (
      <div className="flex items-center gap-3 rounded-lg border border-line bg-panel px-3.5 py-3 text-[13px] text-tx2">
        <span className="flex-1">{noTeam.line}</span>
        {noTeam.deploy && (
          <>
            <Button variant="small" onClick={() => setDeploying(true)}>
              Deploy a team
            </Button>
            {deploying && (
              <DeployDialog open project={project} onClose={() => setDeploying(false)} />
            )}
          </>
        )}
      </div>
    );
  const note = lengthNote(text);
  const refused = send.error instanceof ApiError ? send.error : undefined;
  const refusedTags = refused?.field === "tags" ? refused.message : undefined;
  const refusedText = refused?.field === "text" ? refused.message : undefined;
  const other = send.error && !refusedTags && !refusedText ? send.error : null;
  const noTags = tags.length === 0;
  const ready = text.trim() !== "" && !noTags && !note.tooLong && !send.isPending;
  const submit = () => {
    if (!ready) return;
    const sent = { text: text.trim(), tags };
    // It shows at once, with Sending…; a refusal puts the text back, saying why.
    setTextState("");
    drafts.delete(key);
    const restore = () => {
      setTextState(sent.text);
      keep(sent);
      input.current?.focus();
    };
    if ("topic" in target) post.mutate(sent, { onError: restore });
    else create.mutate({ card: target.card, ...sent }, { onError: restore });
  };
  // Under the text: why it can't go (too long, or the server's refusal of it), else the count.
  const status = note.tooLong
    ? { text: "Too long: keep it to the outcome, and put the detail in the wiki.", err: true }
    : refusedText
      ? { text: refusedText, err: true }
      : undefined;
  return (
    <form
      className="flex flex-col gap-1.5"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <ToChips tags={tags} teammates={teammates} onChange={setTags} describedBy={`${ids}-to`} />
      {/* Always there, so a refusal that appears is read out. */}
      <span
        id={`${ids}-to`}
        aria-live="polite"
        className={`px-1 text-[12.5px] empty:hidden ${refusedTags ? "text-err" : "text-tx3"}`}
      >
        {refusedTags ?? (noTags ? "Tag at least one agent: type @ and a name." : "")}
      </span>
      <div className="relative">
        {mentions.list}
        <textarea
          ref={input}
          value={text}
          rows={Math.min(Math.max(text.split("\n").length, 2), 8)}
          onChange={(e) => {
            setText(e.target.value);
            mentions.changed(e.target.value, e.target.selectionStart);
          }}
          onKeyDown={(e) => {
            if (mentions.key(e)) return;
            if (e.key !== "Enter" || e.shiftKey || e.nativeEvent.isComposing) return;
            e.preventDefault();
            submit();
          }}
          placeholder="Write a post"
          aria-label="Post"
          aria-invalid={status?.err ? true : undefined}
          aria-describedby={`${ids}-status`}
          aria-autocomplete="list"
          className="w-full resize-none rounded-lg border border-line2 bg-panel px-3 py-2 text-[13.5px] leading-[1.5] text-tx placeholder:text-tx4 focus-visible:border-line3 focus-visible:outline-none"
        />
      </div>
      <ServerError error={other} />
      <div className="flex items-center gap-3">
        <span
          id={`${ids}-status`}
          aria-live="polite"
          className={`min-w-0 flex-1 px-1 text-[12px] ${status?.err ? "text-err" : "text-tx3"}`}
        >
          {status?.text ?? (note.left !== undefined ? `${note.left} left` : "")}
        </span>
        <Button type="submit" variant="primary" disabled={!ready}>
          Send
        </Button>
      </div>
    </form>
  );
}

import { useEffect, useId, useRef, useState } from "react";
import { ApiError, type Topic } from "../../api/client";
import { useFirstComment, usePostToTopic } from "../../app/queries";
import type { Accent } from "../../app/theme";
import { lengthNote, tooLongText } from "../../app/topics";
import { typeInto, useImageDrop } from "../../app/useImageDrop";
import { DeployDialog } from "../DeployDialog";
import { useMentions } from "../Mentions";
import { Button, ServerError } from "../ui";
import { ToChips } from "./ToChips";

// The composer (wiki/product/features/topics.md#the-composer): at the bottom of a topic and under
// a card's comments. The To chips name whom the post tags (one at least), the text grows to 8
// lines, Enter sends and Shift+Enter starts a line, up to 4,000 characters.

/** An agent the CEO can tag: its instance id, its name and its colour (app/topics actorHue). */
export type Teammate = { instance: string; name: string; hue?: Accent };

/** The drafts, per topic (or card without one yet), kept while the app runs. */
const drafts = new Map<string, { text: string; tags: string[] }>();

/** What the empty text says: whom it goes to. */
function placeholder(tags: string[], teammates: Teammate[]): string {
  const names = tags.map((t) => teammates.find((m) => m.instance === t)?.name ?? t.split("@")[0]);
  return names.length ? `Write to ${names.join(", ")}` : "Write a post";
}

export function Composer({
  project,
  target,
  teammates,
  initialTags,
  noTeam,
  focus = false,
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
  /** Puts the keyboard in its text when it shows (a card's Add one). */
  focus?: boolean;
}) {
  const key = "topic" in target ? `topic:${target.topic.id}` : `card:${target.card}`;
  const kept = drafts.get(key);
  const [text, setTextState] = useState(kept?.text ?? "");
  // The default chips follow the team as it loads, until the CEO changes them.
  const [chosen, setChosen] = useState(kept?.tags);
  const tags = chosen ?? initialTags;
  const [deploying, setDeploying] = useState(false);
  const input = useRef<HTMLTextAreaElement>(null);
  // When its text shows: after the team has loaded, as a sheet opens with it still loading.
  const writable = noTeam === undefined;
  useEffect(() => {
    if (focus && writable) input.current?.focus();
  }, [focus, writable]);
  const ids = useId();
  const post = usePostToTopic(project, "topic" in target ? target.topic.id : 0);
  const create = useFirstComment(project);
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
  // An image dropped or pasted: its path typed at the cursor.
  const image = useImageDrop(project, {
    insert: (t) => input.current && typeInto(input.current, setText, t),
    focus: () => input.current?.focus(),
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
  // Not while an image is being added: the post would leave without its path.
  const ready = text.trim() !== "" && !noTags && !note.tooLong && !send.isPending && !image.adding;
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
  // What's wrong with the text: too long, or the server's refusal of it.
  const textError = note.tooLong ? tooLongText : refusedText;
  // Why it can't go, under the box, on the page (--err isn't AA on the box's --raised): an image
  // refused, else the text's error, which stays until it is fixed.
  const error = image.error ?? textError;
  // In the box: the image dragged over or being added, else the count, else how to send.
  const hint = image.over
    ? "Drop to add the image"
    : image.adding
      ? "Adding the image…"
      : note.left !== undefined
        ? `${note.left} left`
        : "Enter to send · Shift+Enter for a new line · @ to tag";
  return (
    // Two groups, 12px apart (the CEO, 2026-12-10): To with its note, then the box with its error.
    <form
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <div className="flex flex-col gap-1.5">
        <ToChips tags={tags} teammates={teammates} onChange={setTags} describedBy={`${ids}-to`} />
        {/* Always there, so a refusal that appears is read out. */}
        <span
          id={`${ids}-to`}
          aria-live="polite"
          className={`text-[12.5px] empty:hidden ${refusedTags ? "text-err" : "text-tx3"}`}
        >
          {refusedTags ?? (noTags ? "Tag at least one agent: click a name, or type @." : "")}
        </span>
      </div>
      <div className="flex flex-col gap-1.5">
        <div className="relative">
          {mentions.list}
          {/* One box, raised: the chat box, lighter than the page and the sheet around it, its
            fill its edge (the CEO, 2026-12-10). The text, then the hint, and Send. */}
          <div
            {...image.zone}
            className={`flex flex-col rounded-xl border bg-raised has-[textarea:focus-visible]:outline-2 has-[textarea:focus-visible]:outline-offset-2 has-[textarea:focus-visible]:outline-focus ${image.over ? "border-dashed border-accTx" : error ? "border-err" : "border-transparent"}`}
          >
            <textarea
              ref={input}
              value={text}
              rows={Math.min(Math.max(text.split("\n").length, 2), 8)}
              onChange={(e) => {
                setText(e.target.value);
                mentions.changed(e.target.value, e.target.selectionStart);
                image.clear();
              }}
              onPaste={image.onPaste}
              onKeyDown={(e) => {
                if (mentions.key(e)) return;
                if (e.key !== "Enter" || e.shiftKey || e.nativeEvent.isComposing) return;
                e.preventDefault();
                submit();
              }}
              placeholder={placeholder(tags, teammates)}
              aria-label="Post"
              aria-invalid={textError ? true : undefined}
              aria-describedby={`${ids}-status ${ids}-error`}
              aria-autocomplete="list"
              className="w-full resize-none rounded-t-xl bg-transparent px-3.5 pt-2.5 pb-1 text-[14.5px] leading-[1.55] text-tx placeholder:text-tx2 focus-visible:outline-none"
            />
            <div className="flex items-center gap-3 px-2 pb-2 pl-3.5">
              <span
                id={`${ids}-status`}
                aria-live="polite"
                className="min-w-0 flex-1 text-[12px] text-hintTx"
              >
                {hint}
                {image.added && <span className="sr-only"> Image added</span>}
              </span>
              <Button type="submit" variant="primary" disabled={!ready}>
                Send
              </Button>
            </div>
          </div>
        </div>
        {/* Always there, so an error that appears is read out. */}
        <span
          id={`${ids}-error`}
          aria-live="polite"
          className="text-[12.5px] text-err empty:hidden"
        >
          {error}
        </span>
        <ServerError error={other} />
      </div>
    </form>
  );
}

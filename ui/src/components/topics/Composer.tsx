import { useEffect, useId, useRef, useState } from "react";
import { ApiError, type Topic } from "../../api/client";
import { useCreateTopic, usePostToTopic } from "../../app/queries";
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
  // Under the text: why it can't go (too long, or the server's refusal of it), else the count.
  const status = note.tooLong
    ? { text: tooLongText, err: true }
    : refusedText
      ? { text: refusedText, err: true }
      : undefined;
  // The image's state comes first: dragged over, being added, or why it wasn't.
  const shown = image.over
    ? { text: "Drop to add the image", err: false }
    : image.adding
      ? { text: "Adding the image…", err: false }
      : image.error
        ? { text: image.error, err: true }
        : status;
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
        {refusedTags ?? (noTags ? "Tag at least one agent: click a name, or type @." : "")}
      </span>
      <div className="relative">
        {mentions.list}
        {/* One box: the text, then the hint or why it can't go, and Send. */}
        <div
          {...image.zone}
          className={`flex flex-col rounded-xl border bg-panel has-[textarea:focus-visible]:outline-2 has-[textarea:focus-visible]:outline-offset-2 has-[textarea:focus-visible]:outline-focus ${image.over ? "border-dashed border-accTx" : shown?.err ? "border-err" : "border-line2"}`}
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
            aria-invalid={status?.err ? true : undefined}
            aria-describedby={`${ids}-status`}
            aria-autocomplete="list"
            className="w-full resize-none rounded-t-xl bg-transparent px-3.5 pt-2.5 pb-1 text-[14.5px] leading-[1.55] text-tx placeholder:text-tx4 focus-visible:outline-none"
          />
          <div className="flex items-center gap-3 px-2 pb-2 pl-3.5">
            <span
              id={`${ids}-status`}
              aria-live="polite"
              className={`min-w-0 flex-1 text-[12px] ${shown?.err ? "text-err" : "text-tx4"}`}
            >
              {shown?.text ??
                (note.left !== undefined
                  ? `${note.left} left`
                  : "Enter to send · Shift+Enter for a new line · @ to tag")}
              {image.added && <span className="sr-only"> Image added</span>}
            </span>
            <Button type="submit" variant="primary" disabled={!ready}>
              Send
            </Button>
          </div>
        </div>
      </div>
      <ServerError error={other} />
    </form>
  );
}

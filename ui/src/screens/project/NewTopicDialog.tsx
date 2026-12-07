import { useNavigate } from "@tanstack/react-router";
import { useRef, useState } from "react";
import { ApiError } from "../../api/client";
import { useCreateTopic } from "../../app/queries";
import { defaultTags, freeTopicName, lengthNote } from "../../app/topics";
import { useMentions } from "../../components/Mentions";
import { Modal } from "../../components/Overlays";
import { ToChips } from "../../components/topics/ToChips";
import { Button, Field, ServerError } from "../../components/ui";
import { useTopicsList } from "./useTopicsList";

// New topic (wiki/product/features/topics.md#new-topic): a free topic the CEO opens, with its
// first post. The server names it `ceo:` and the title's slug; a card's topic is never made here.

export function NewTopicDialog({ onClose }: { onClose: () => void }) {
  const view = useTopicsList();
  const navigate = useNavigate();
  const create = useCreateTopic(view.project.id);
  const [title, setTitle] = useState("");
  const [text, setText] = useState("");
  // The lead by default, as the team loads, until the CEO changes the chips.
  const [chosen, setTags] = useState<string[]>();
  const tags = chosen ?? defaultTags(undefined, view.lead);
  const titleInput = useRef<HTMLInputElement>(null);
  const textInput = useRef<HTMLTextAreaElement>(null);
  // @ in the first post adds the agent to To, as in the composer.
  const mentions = useMentions({
    names: view.teammates.map((t) => t.name),
    text,
    setText,
    input: textInput,
    onPick: (picked) => {
      const mate = view.teammates.find((t) => t.name === picked);
      if (mate && !tags.includes(mate.instance)) setTags([...tags, mate.instance]);
    },
  });
  const changed = () => create.isError && create.reset();
  const refused = create.error instanceof ApiError ? create.error : undefined;
  const titleRefusal = refused?.field === "title" ? refused.message : undefined;
  const tagsRefusal = refused?.field === "tags" ? refused.message : undefined;
  const other = create.error && !titleRefusal && !tagsRefusal ? create.error : null;
  const name = freeTopicName(title);
  // The composer's count: from 800 characters, then too long over 1,000.
  const note = lengthNote(text);
  const tooLong = note.tooLong;
  const ready = !!name && text.trim() !== "" && tags.length > 0 && !tooLong && !titleRefusal;
  return (
    <Modal open onClose={onClose} title="New topic">
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!ready || create.isPending) return;
          create.mutate(
            { title: title.trim(), text: text.trim(), tags },
            {
              onSuccess: (t) => {
                onClose();
                navigate({
                  to: "/projects/$project/topics",
                  params: { project: view.project.id },
                  search: { topic: String(t.id) },
                });
              },
              // A title refused turns Create off until it changes: the field keeps the focus.
              onError: () => titleInput.current?.focus(),
            },
          );
        }}
      >
        <Field label="Title" hint={name ? `Its name: ${name}` : undefined} refusal={titleRefusal}>
          {(input) => (
            <input
              {...input}
              ref={titleInput}
              value={title}
              onChange={(e) => {
                setTitle(e.target.value);
                changed();
              }}
              placeholder="What it is about"
              maxLength={80}
              // biome-ignore lint/a11y/noAutofocus: New topic is asking to type its title
              autoFocus
              className="rounded-lg border border-line2 bg-term px-3 py-2 text-[13.5px] text-tx"
            />
          )}
        </Field>
        <Field
          label="First post"
          hint={note.left !== undefined && !tooLong ? `${note.left} left` : undefined}
          refusal={
            tooLong
              ? "Too long: keep it to the outcome, and put the detail in the wiki."
              : undefined
          }
        >
          {(input) => (
            <div className="relative flex flex-col">
              {mentions.list}
              <textarea
                {...input}
                ref={textInput}
                value={text}
                rows={4}
                onChange={(e) => {
                  setText(e.target.value);
                  mentions.changed(e.target.value, e.target.selectionStart);
                  changed();
                }}
                onKeyDown={(e) => {
                  mentions.key(e);
                }}
                aria-autocomplete="list"
                className="resize-none rounded-lg border border-line2 bg-term px-3 py-2 text-[13.5px] leading-[1.5] text-tx"
              />
            </div>
          )}
        </Field>
        <div className="flex flex-col gap-1">
          <ToChips
            tags={tags}
            teammates={view.teammates}
            onChange={(t) => {
              setTags(t);
              changed();
            }}
          />
          <span
            aria-live="polite"
            className={`text-[12.5px] empty:hidden ${tagsRefusal ? "text-err" : "text-tx3"}`}
          >
            {tagsRefusal ??
              (tags.length === 0 ? "Tag at least one agent: click a name, or type @." : "")}
          </span>
        </div>
        <ServerError error={other} />
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary" disabled={!ready || create.isPending}>
            Create
          </Button>
        </div>
      </form>
    </Modal>
  );
}

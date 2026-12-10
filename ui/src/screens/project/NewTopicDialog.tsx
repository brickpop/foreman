import { useNavigate } from "@tanstack/react-router";
import { useRef, useState } from "react";
import { ApiError } from "../../api/client";
import { useCreateTopic } from "../../app/queries";
import { freeTopicName } from "../../app/topics";
import { Modal } from "../../components/Overlays";
import { Button, Field, ServerError } from "../../components/ui";
import { useTopicsList } from "./useTopicsList";

// New topic (wiki/product/features/topics.md#new-topic): a free topic the CEO opens with a title
// alone (the CEO, 2026-12-10). The server names it `ceo:` and the title's slug; the topic opens
// with the keyboard in its composer, where the first post and whom it goes to are written. A
// card's topic is never made here.

/** The longest title, in characters (code points, trimmed, as the server counts), and where its count
 * starts showing. Over it the title is refused here, Create off; the server's check is the one
 * that holds. */
const maxTitle = 80;
const countFrom = 70;

export function NewTopicDialog({ onClose }: { onClose: () => void }) {
  const view = useTopicsList();
  const navigate = useNavigate();
  const create = useCreateTopic(view.project.id);
  const [title, setTitle] = useState("");
  const input = useRef<HTMLTextAreaElement>(null);
  const refused = create.error instanceof ApiError ? create.error : undefined;
  const titleRefusal = refused?.field === "title" ? refused.message : undefined;
  // A title taken: the topic that has it, to open instead.
  const taken = titleRefusal ? refused?.topic : undefined;
  const other = create.error && !titleRefusal ? create.error : null;
  const name = freeTopicName(title);
  const length = [...title.trim()].length;
  const tooLong = length > maxTitle;
  const left = length >= countFrom && !tooLong ? maxTitle - length : undefined;
  const ready = !!name && !titleRefusal && !tooLong && !create.isPending;
  // compose: a topic just made opens with the keyboard in its composer.
  const open = (topic: number, compose?: true) => {
    onClose();
    navigate({
      to: "/projects/$project/topics",
      params: { project: view.project.id },
      search: { topic, compose },
    });
  };
  const submit = () => {
    if (!ready) return;
    create.mutate(
      { title: title.trim() },
      {
        onSuccess: (t) => open(t.id, true),
        // A title refused turns Create off until it changes: the field keeps the focus.
        onError: () => input.current?.focus(),
      },
    );
  };
  return (
    <Modal open onClose={onClose} title="New topic">
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <Field
          label="Title"
          hint={
            name ? `Its name: ${name}${left !== undefined ? ` · ${left} left` : ""}` : undefined
          }
          refusal={
            titleRefusal ?? (tooLong ? `Too long: at most ${maxTitle} characters.` : undefined)
          }
        >
          {(field) => (
            <textarea
              {...field}
              ref={input}
              value={title}
              rows={2}
              // One line, two tall so a long title reads whole: a pasted line break is a space.
              onChange={(e) => {
                setTitle(e.target.value.replace(/\r?\n/g, " "));
                if (create.isError) create.reset();
              }}
              onKeyDown={(e) => {
                if (e.key !== "Enter" || e.nativeEvent.isComposing) return;
                e.preventDefault();
                submit();
              }}
              placeholder="What it is about"
              // biome-ignore lint/a11y/noAutofocus: New topic is asking to type its title
              autoFocus
              className="resize-none rounded-lg border border-line2 bg-term px-3 py-2 text-[13.5px] leading-[1.5] text-tx"
            />
          )}
        </Field>
        <ServerError error={other} />
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>Cancel</Button>
          {taken !== undefined && <Button onClick={() => open(taken)}>Open it</Button>}
          <Button type="submit" variant="primary" disabled={!ready}>
            Create
          </Button>
        </div>
      </form>
    </Modal>
  );
}

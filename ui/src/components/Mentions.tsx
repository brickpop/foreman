import { type KeyboardEvent, type RefObject, useState } from "react";
import { applyMention, mentionAt, mentionMatches } from "../app/sessions";

// `@` in a text field offers the teammates' names (wiki/product/features/sessions.md#line-input):
// the arrows choose, Enter or Tab takes one, Escape closes the list. A session's line input and a
// topic's composer use it.

type Open = { start: number; query: string; index: number };

export type Mentions = {
  /** Call with the field's new value: it opens, narrows or closes the list. */
  changed: (text: string, caret: number) => void;
  /** Call first in the field's onKeyDown: true when the list took the key. */
  key: (e: KeyboardEvent) => boolean;
  /** The list, over the field, while names match. */
  list: React.ReactNode;
};

/** The names offered for an `@` in `text`. Picking one puts the name in place of `@…` (no `@`:
 * a harness may read it as its own file mention) and calls `onPick` with it. */
export function useMentions({
  names,
  text,
  setText,
  input,
  onPick,
}: {
  names: string[];
  text: string;
  setText: (text: string) => void;
  input: RefObject<HTMLTextAreaElement | null>;
  onPick?: (name: string) => void;
}): Mentions {
  const [open, setOpen] = useState<Open | null>(null);
  const options = open ? mentionMatches(names, open.query) : [];
  const pick = (name: string) => {
    const el = input.current;
    if (!open || !el) return;
    const next = applyMention(text, el.selectionStart, open.start, name);
    setText(next.text);
    setOpen(null);
    onPick?.(name);
    requestAnimationFrame(() => el.setSelectionRange(next.caret, next.caret));
  };
  const changed = (value: string, caret: number) => {
    const at = mentionAt(value, caret);
    setOpen(at && { ...at, index: 0 });
  };
  const key = (e: KeyboardEvent) => {
    if (!open || options.length === 0) return false;
    const step = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0;
    if (step) {
      e.preventDefault();
      setOpen({ ...open, index: (open.index + step + options.length) % options.length });
      return true;
    }
    if (e.key === "Enter" || e.key === "Tab") {
      e.preventDefault();
      pick(options[open.index]);
      return true;
    }
    if (e.key === "Escape") {
      e.preventDefault();
      setOpen(null);
      return true;
    }
    return false;
  };
  const list = open && options.length > 0 && (
    <div
      role="listbox"
      aria-label="Teammates"
      className="absolute bottom-full left-6 z-10 mb-1 flex min-w-40 flex-col rounded-lg border border-line3 bg-panel p-1 shadow-overlay"
    >
      {options.map((o, i) => (
        <button
          key={o}
          type="button"
          role="option"
          aria-selected={i === open.index}
          // mousedown, not click: the field keeps the keyboard.
          onMouseDown={(e) => {
            e.preventDefault();
            pick(o);
          }}
          className={`rounded-md px-2.5 py-1.5 text-left text-[13px] font-semibold ${
            i === open.index ? "bg-accSoft text-tx" : "text-tx2 hover:bg-hover"
          }`}
        >
          {o}
        </button>
      ))}
    </div>
  );
  return { changed, key, list };
}

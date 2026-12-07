import { useAccent } from "../../app/queries";
import { actorHue } from "../../app/topics";
import { actorChip } from "./Actor";
import type { Teammate } from "./Composer";

// The To row over a post's text (wiki/product/features/topics.md#the-composer): every agent of the
// team as a chip, one click tagging or untagging it, in its own colour while tagged; `@` in the
// text tags one too. A tag of an agent no longer in the team shows on its own, to remove.

export function ToChips({
  tags,
  teammates,
  onChange,
  describedBy,
}: {
  /** Instance ids. */
  tags: string[];
  teammates: Teammate[];
  onChange: (tags: string[]) => void;
  /** The line under the row (no chip, or the server's refusal of the tags). */
  describedBy?: string;
}) {
  const toggle = (instance: string) =>
    onChange(tags.includes(instance) ? tags.filter((t) => t !== instance) : [...tags, instance]);
  const strangers = tags.filter((t) => !teammates.some((m) => m.instance === t));
  // Its id's hue among the agents', never the accent (app/topics actorHue).
  const accent = useAccent();
  const strangerHue = (t: string) => actorHue([], "", t, accent);
  return (
    // biome-ignore lint/a11y/useSemanticElements: a group of toggles with one label, not a fieldset of inputs
    <div
      role="group"
      aria-label="To"
      aria-describedby={describedBy}
      className="flex flex-wrap items-center gap-1.5"
    >
      <span className="pr-0.5 text-[12.5px] text-tx3">To</span>
      {teammates.map((m) => {
        const on = tags.includes(m.instance);
        return (
          <button
            key={m.instance}
            type="button"
            aria-pressed={on}
            aria-label={m.name}
            data-accent={m.hue}
            onClick={() => toggle(m.instance)}
            className={`${actorChip(on)} outline-none focus-visible:outline-2 focus-visible:outline-focus`}
          >
            <span aria-hidden="true" className="text-[11px] opacity-80">
              {on ? "✓" : "+"}
            </span>
            {m.name}
          </button>
        );
      })}
      {strangers.map((t) => (
        // Tagged, but not in the team any more: an action, not a toggle, that looks tagged.
        <button
          key={t}
          type="button"
          aria-label={`Remove ${t.split("@")[0]}`}
          data-accent={strangerHue(t)}
          onClick={() => toggle(t)}
          className={`${actorChip(true)} outline-none focus-visible:outline-2 focus-visible:outline-focus`}
        >
          {t.split("@")[0]}
          <span aria-hidden="true" className="text-[11px] opacity-80">
            ×
          </span>
        </button>
      ))}
    </div>
  );
}

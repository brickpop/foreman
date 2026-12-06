import type { Teammate } from "./Composer";

// The To row over a post's text (wiki/product/features/topics.md#the-composer): one chip per agent
// it tags, × removing one; `@` in the text adds one.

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
  const name = (instance: string) =>
    teammates.find((t) => t.instance === instance)?.name ?? instance.split("@")[0];
  return (
    // biome-ignore lint/a11y/useSemanticElements: a group of chips with one label, not a fieldset of inputs
    <div
      role="group"
      aria-label="To"
      aria-describedby={describedBy}
      className="flex flex-wrap items-center gap-1.5 text-[12.5px]"
    >
      <span className="text-tx3">To</span>
      {tags.map((t) => (
        <span
          key={t}
          className="inline-flex items-center gap-1 rounded-[5px] border border-accLine bg-accSoft py-px pr-1 pl-1.5 font-semibold text-tx"
        >
          {name(t)}
          <button
            type="button"
            aria-label={`Remove ${name(t)}`}
            onClick={() => onChange(tags.filter((x) => x !== t))}
            className="rounded-sm px-0.5 text-tx2 hover:text-tx focus-visible:outline-2 focus-visible:outline-acc"
          >
            ×
          </button>
        </span>
      ))}
    </div>
  );
}

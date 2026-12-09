import { badgeText, hueOf, type Mark, projectInitials, type RailProject } from "../app/rail";
import { Dot } from "./ui";

// A project as the rail and the project switcher show it: its box and its mark.

/** A project's box: its initials in its own hue, the same every time (styles.css scopes an
 * accent, and the box's tokens, to any element with data-accent). The rail item's size in the
 * rail (the CEO, 2026-12-09), lighter, its initials --tx, while its rail item (group/item) is
 * hovered; 20px when small, in lists. */
export function ProjectBox({
  project: p,
  small = false,
}: {
  project: RailProject;
  small?: boolean;
}) {
  return (
    <span
      aria-hidden="true"
      data-accent={hueOf(p.id)}
      className={`grid shrink-0 place-items-center rounded-md bg-hueBox group-hover/item:text-tx group-hover/item:lift font-sans font-semibold tracking-tight text-hueBoxTx ${
        small ? "size-5 text-[8.5px]" : "size-(--rail-item) text-[16px]"
      }`}
    >
      {projectInitials(p.name, p.id)}
    </span>
  );
}

/** A needs-you badge (amber, capped at 9+) or a busy dot; screen readers hear it in
 * the item's name, and the rail's tooltips say it in words. */
export function MarkView({ mark }: { mark: Mark }) {
  if (!mark) return null;
  if ("status" in mark) return <Dot status={mark.status} />;
  if ("unread" in mark) return <span className="size-2 rounded-full bg-acc" />;
  return (
    <span className="rounded-[9px] bg-attn px-[5px] font-mono text-[10px] leading-[15px] font-semibold text-attnInk">
      {badgeText(mark.count)}
    </span>
  );
}

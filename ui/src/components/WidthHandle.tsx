import { useRef } from "react";
import { keepWidth, type Widths, within } from "../app/widths";

/** The edge of a panel the CEO drags (or moves 16px with the arrow keys) to set its width, within
 * `widths` up to `max`, kept in this browser. `side` is the edge it sits on: the side panel's
 * right one, the Board sheet's left one, which widens as it goes left. */
export function WidthHandle({
  widths,
  width,
  max,
  side,
  label,
  controls,
  onWidth,
  onKept,
}: {
  widths: Widths;
  width: number;
  max: number;
  side: "left" | "right";
  label: string;
  /** The panel's id. */
  controls?: string;
  onWidth: (px: number) => void;
  /** A drag or a key move has ended, its width kept. */
  onKept?: (px: number) => void;
}) {
  // Where the drag started, and the width it reached (none until it moves).
  const drag = useRef<{ x: number; width: number; to?: number }>(undefined);
  // Moving toward the panel's outside widens it.
  const out = side === "right" ? 1 : -1;
  const keep = (px: number) => {
    keepWidth(widths, px);
    onKept?.(px);
  };
  return (
    // biome-ignore lint/a11y/useSemanticElements: a focusable separator is the ARIA splitter; an <hr> can't be one
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label={label}
      aria-controls={controls}
      aria-valuenow={width}
      aria-valuemin={widths.min}
      aria-valuemax={max}
      tabIndex={0}
      onPointerDown={(e) => {
        e.preventDefault(); // no text selected while dragging
        e.currentTarget.setPointerCapture(e.pointerId);
        drag.current = { x: e.clientX, width };
      }}
      onPointerMove={(e) => {
        const d = drag.current;
        if (!d) return;
        d.to = within(widths, d.width + out * (e.clientX - d.x), max);
        onWidth(d.to);
      }}
      onLostPointerCapture={() => {
        // A click alone keeps nothing.
        if (drag.current?.to !== undefined) keep(drag.current.to);
        drag.current = undefined;
      }}
      onKeyDown={(e) => {
        const by = { ArrowLeft: -16, ArrowRight: 16 }[e.key];
        if (by === undefined) return;
        e.preventDefault();
        const px = within(widths, width + out * by, max);
        onWidth(px);
        keep(px);
      }}
      className={`absolute inset-y-0 z-20 w-[6px] cursor-col-resize touch-none hover:bg-acc/40 focus-visible:bg-acc/60 focus-visible:outline-none max-[760px]:hidden ${side === "right" ? "-right-[3px]" : "-left-[3px]"}`}
    />
  );
}

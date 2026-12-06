import { useParams } from "@tanstack/react-router";
import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import type { Section } from "../../app/project";
import { isNarrow } from "../../app/screen";
import {
  keepWidth,
  panelWidth,
  panelWidths,
  sidePanelId,
  sidePanelToggleId,
  storedWidth,
  useSidePanel,
  widestPanel,
} from "../../app/sidePanel";
import { TreeIcon } from "../../components/icons";
import { Button } from "../../components/ui";
import { InboxPanel } from "./InboxPanel";
import { RepoFiles } from "./RepoFiles";
import { TopicsPanel } from "./TopicsPanel";
import { WikiFiles } from "./WikiFiles";

// The side panel (wiki/product/features/app-shell.md#the-side-panel): 260px between
// the rail and the page, on Wiki, Repos, Inbox and Topics only, holding their file trees and the
// Inbox's and Topics' lists. Under 760px it opens over the page and closes once something is picked.

/** The panel's name, the same on the panel and on the button opening it. */
const panelName = (section: Section) =>
  ({ wiki: "Wiki files", repos: "Repo files", topics: "Topics" })[section as string] ?? "Inbox";

export function SidePanel({ section }: { section: Section }) {
  const { shown, pinned, setOpen } = useSidePanel(section);
  // Over the page, Escape closes it, as it does the rail's overlay; not while pinned.
  useEffect(() => {
    if (!shown || pinned) return;
    const close = (e: KeyboardEvent) => e.key === "Escape" && isNarrow() && setOpen(false);
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [shown, pinned, setOpen]);
  if (!shown) return null;
  const picked = () => isNarrow() && setOpen(false);
  return (
    <>
      {!pinned && (
        <button
          type="button"
          aria-label={`Close the ${panelName(section).toLowerCase()}`}
          tabIndex={-1}
          onClick={() => setOpen(false)}
          className="fixed inset-0 z-[35] hidden bg-black/40 max-[760px]:block"
        />
      )}
      <PanelBody section={section} onPicked={picked} />
    </>
  );
}

/** Mounted while the panel shows. Over the page (under 760px), the keyboard goes to the
 * selected row (else the first) as it opens, and back to its toggle as it closes. */
function PanelBody({ section, onPicked }: { section: Section; onPicked: () => void }) {
  const panel = useRef<HTMLElement>(null);
  const [stored, setWidth] = useState(storedWidth);
  // A narrower window holds it narrower, the stored width kept for a wider one.
  const max = widestPanel(useWindowWidth());
  const width = Math.min(stored, max);
  // On a review, the Inbox's panel holds its changed files.
  const review = useParams({ strict: false }).review;
  useEffect(() => {
    if (!isNarrow()) return;
    // Each frame until a row is drawn (the tree may still be loading), a second at most.
    let frame = 0;
    let tries = 60;
    const focusRow = () => {
      const selected = panel.current?.querySelector<HTMLElement>("[aria-current]");
      const row = selected ?? panel.current?.querySelector<HTMLElement>("button");
      if (row) row.focus();
      else if (tries-- > 0) frame = requestAnimationFrame(focusRow);
    };
    frame = requestAnimationFrame(focusRow);
    return () => {
      cancelAnimationFrame(frame);
      if (isNarrow()) document.getElementById(sidePanelToggleId)?.focus();
    };
  }, []);
  return (
    // The width is the CEO's, dragged by the right border; over the page (under 760px), 260px.
    <div
      className="relative flex w-(--panel-w) shrink-0 max-[760px]:w-0"
      style={{ "--panel-w": `${width}px` } as React.CSSProperties}
    >
      <section
        ref={panel}
        id={sidePanelId}
        aria-label={review ? "Changed files" : panelName(section)}
        className="flex w-full flex-col overflow-auto border-r border-line bg-side px-2 py-3 max-[760px]:fixed max-[760px]:inset-y-0 max-[760px]:left-0 max-[760px]:z-40 max-[760px]:w-[260px] max-[760px]:shadow-overlay"
      >
        {section === "wiki" ? (
          <WikiFiles onPicked={onPicked} />
        ) : section === "repos" ? (
          <RepoFiles onPicked={onPicked} />
        ) : section === "topics" ? (
          <TopicsPanel onPicked={onPicked} />
        ) : (
          <InboxPanel onPicked={onPicked} />
        )}
      </section>
      <WidthHandle width={width} max={max} onWidth={setWidth} />
    </div>
  );
}

/** The panel's right border, dragged (or moved 16px by the arrow keys) to set its width within
 * panelWidths, up to `max`, kept in this browser. Not over the page (under 760px). */
function WidthHandle({
  width,
  max,
  onWidth,
}: {
  width: number;
  max: number;
  onWidth: (px: number) => void;
}) {
  // Where the drag started, and the width it reached (none until it moves).
  const drag = useRef<{ x: number; width: number; to?: number }>(undefined);
  const set = (px: number) => {
    onWidth(px);
    keepWidth(px);
  };
  return (
    // biome-ignore lint/a11y/useSemanticElements: a focusable separator is the ARIA splitter; an <hr> can't be one
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label="The side panel's width"
      aria-controls={sidePanelId}
      aria-valuenow={width}
      aria-valuemin={panelWidths.min}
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
        d.to = panelWidth(d.width + e.clientX - d.x, max);
        onWidth(d.to);
      }}
      onLostPointerCapture={() => {
        // A click alone keeps nothing.
        if (drag.current?.to !== undefined) keepWidth(drag.current.to);
        drag.current = undefined;
      }}
      onKeyDown={(e) => {
        const by = { ArrowLeft: -16, ArrowRight: 16 }[e.key];
        if (by === undefined) return;
        e.preventDefault();
        set(panelWidth(width + by, max));
      }}
      className="absolute inset-y-0 -right-[3px] z-20 w-[6px] cursor-col-resize touch-none hover:bg-acc/40 focus-visible:bg-acc/60 focus-visible:outline-none max-[760px]:hidden"
    />
  );
}

/** Under 760px, the button opening the panel over the page (the rail is behind its
 * menu there), at the right end of the project's bar; none while the panel is pinned. */
export function PanelToggle({ section }: { section: Section }) {
  const { shown, pinned, setOpen } = useSidePanel(section);
  // Pinned, it shows and can't be closed: nothing to toggle.
  if (pinned) return null;
  return (
    <span className="ml-auto hidden max-[760px]:block">
      <Button
        id={sidePanelToggleId}
        variant={shown ? "raised" : "small"}
        aria-expanded={shown}
        aria-controls={sidePanelId}
        onClick={() => setOpen(!shown)}
      >
        <span className="flex items-center gap-2">
          <TreeIcon />
          {panelName(section)}
        </span>
      </Button>
    </span>
  );
}

/** The window's width, followed as it changes. */
function useWindowWidth(): number {
  return useSyncExternalStore(
    (changed) => {
      window.addEventListener("resize", changed);
      return () => window.removeEventListener("resize", changed);
    },
    () => window.innerWidth,
  );
}

import { useEffect, useRef } from "react";
import type { Section } from "../../app/project";
import { isNarrow } from "../../app/screen";
import { sidePanelId, sidePanelToggleId, useSidePanel } from "../../app/sidePanel";
import { TreeIcon } from "../../components/icons";
import { Button } from "../../components/ui";
import { RepoFiles } from "./RepoFiles";
import { WikiFiles } from "./WikiFiles";

// The side panel (wiki/product/features/app-shell.md#the-side-panel): 260px between
// the rail and the page, on Wiki and Repos only, holding their file trees. Under
// 760px it opens over the page and closes once a file is picked.

/** The panel's name, the same on the panel and on the button opening it. */
const panelName = (section: Section) => (section === "wiki" ? "Wiki files" : "Repo files");

export function SidePanel({ section }: { section: Section }) {
  const { shown, setOpen } = useSidePanel(section);
  // Over the page, Escape closes it, as it does the rail's overlay.
  useEffect(() => {
    if (!shown) return;
    const close = (e: KeyboardEvent) => e.key === "Escape" && isNarrow() && setOpen(false);
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [shown, setOpen]);
  if (!shown) return null;
  const picked = () => isNarrow() && setOpen(false);
  return (
    <>
      <button
        type="button"
        aria-label={`Close the ${panelName(section).toLowerCase()}`}
        tabIndex={-1}
        onClick={() => setOpen(false)}
        className="fixed inset-0 z-[35] hidden bg-black/40 max-[760px]:block"
      />
      <PanelBody section={section} onPicked={picked} />
    </>
  );
}

/** Mounted while the panel shows. Over the page (under 760px), the keyboard goes to the
 * selected row (else the first) as it opens, and back to its toggle as it closes. */
function PanelBody({ section, onPicked }: { section: Section; onPicked: () => void }) {
  const panel = useRef<HTMLElement>(null);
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
    <section
      ref={panel}
      id={sidePanelId}
      aria-label={panelName(section)}
      className="flex w-[260px] shrink-0 flex-col overflow-auto border-r border-line bg-side px-2 py-3 max-[760px]:fixed max-[760px]:inset-y-0 max-[760px]:left-0 max-[760px]:z-40 max-[760px]:shadow-overlay"
    >
      {section === "wiki" ? <WikiFiles onPicked={onPicked} /> : <RepoFiles onPicked={onPicked} />}
    </section>
  );
}

/** Under 760px, the button opening the panel over the page (the rail is behind its
 * menu there), at the right end of the project's bar. */
export function PanelToggle({ section }: { section: Section }) {
  const { shown, setOpen } = useSidePanel(section);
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

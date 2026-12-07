import * as Dialog from "@radix-ui/react-dialog";
import { useNavigate } from "@tanstack/react-router";
import { useEffect, useId, useRef, useState } from "react";
import { markOf, markWords, type RailModel } from "../app/rail";
import { matches } from "../app/shortcuts";
import { firstPick, type SwitcherRow, switcherRows } from "../app/switcher";
import { MarkView, ProjectBox } from "./ProjectBox";

// The project switcher (wiki/product/features/app-shell.md#the-project-switcher): Ctrl+Shift+K
// (Cmd+Shift+K on a Mac), from anywhere, opens it; typing filters the projects, hidden ones
// included; Enter opens the one selected, Escape or the shortcut again closes it.

export function ProjectSwitcher({ model, open }: { model: RailModel; open?: string }) {
  const [shown, setShown] = useState(false);
  // Where the focus was, to go back to on close; none after a pick, which opens a new page.
  const back = useRef<HTMLElement | null>(null);
  const navigate = useNavigate();

  // The window's capture phase runs before the terminal, so the agent never gets the keys.
  const keys = useRef<(e: KeyboardEvent) => void>(undefined);
  keys.current = (e) => {
    if (!matches("findProject", e)) return;
    e.preventDefault();
    e.stopPropagation();
    if (!shown) back.current = document.activeElement as HTMLElement | null;
    setShown(!shown);
  };
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => keys.current?.(e);
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, []);

  const pick = (id: string) => {
    if (id !== open) {
      back.current = null;
      navigate({ to: "/projects/$project/session", params: { project: id } });
    }
    setShown(false);
  };

  return (
    <Dialog.Root open={shown} onOpenChange={setShown}>
      <Dialog.Portal>
        <Dialog.Overlay
          className="fixed inset-0 z-50 flex justify-center px-[16px] pt-[18vh] max-[760px]:pt-[16px]"
          style={{ background: "rgba(5,6,7,0.55)" }}
        >
          <Dialog.Content
            aria-describedby={undefined}
            onCloseAutoFocus={(e) => {
              e.preventDefault();
              back.current?.focus();
            }}
            className="flex w-[min(520px,100%)] flex-col self-start overflow-hidden rounded-[14px] border border-line bg-panel shadow-overlay focus:outline-none"
          >
            <Dialog.Title className="sr-only">Go to a project</Dialog.Title>
            <Switcher model={model} open={open} onPick={pick} />
          </Dialog.Content>
        </Dialog.Overlay>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

/** The input and its list, a combobox: the focus stays in the input, ↑/↓ move the selection,
 * round the ends, Enter opens it. Made anew each time the switcher opens. */
function Switcher({
  model,
  open,
  onPick,
}: {
  model: RailModel;
  open?: string;
  onPick: (id: string) => void;
}) {
  const [query, setQuery] = useState("");
  const rows = switcherRows(model, query);
  const [selected, setSelected] = useState(() => firstPick(rows, open, ""));
  // The projects can change while it is open.
  const at = Math.min(selected, rows.length - 1);
  const list = useId();
  const optionId = (i: number) => `${list}-${i}`;

  useEffect(() => {
    if (at >= 0) document.getElementById(optionId(at))?.scrollIntoView({ block: "nearest" });
  });

  const move = (step: number) =>
    rows.length > 0 && setSelected((at + step + rows.length) % rows.length);

  return (
    <>
      <input
        role="combobox"
        aria-expanded="true"
        aria-controls={list}
        aria-autocomplete="list"
        aria-activedescendant={at >= 0 ? optionId(at) : undefined}
        aria-label="Go to a project"
        placeholder="Go to a project…"
        autoComplete="off"
        spellCheck={false}
        value={query}
        onChange={(e) => {
          setQuery(e.target.value);
          setSelected(firstPick(switcherRows(model, e.target.value), open, e.target.value));
        }}
        onKeyDown={(e) => {
          if (e.key === "ArrowDown" || e.key === "ArrowUp") {
            e.preventDefault();
            move(e.key === "ArrowDown" ? 1 : -1);
          } else if (e.key === "Enter" && at >= 0) {
            e.preventDefault();
            onPick(rows[at].project.id);
          }
        }}
        className="h-11 shrink-0 border-0 border-b border-line bg-transparent px-4 text-[15px] text-tx outline-none placeholder:text-tx4"
      />
      <div
        id={list}
        role="listbox"
        aria-label="Projects"
        className="max-h-[min(252px,50vh)] overflow-y-auto empty:hidden"
      >
        {rows.map((r, i) => (
          <Row
            key={r.project.id}
            id={optionId(i)}
            row={r}
            current={r.project.id === open}
            selected={i === at}
            onHover={() => i !== at && setSelected(i)}
            onPick={() => onPick(r.project.id)}
          />
        ))}
      </div>
      {rows.length === 0 && (
        <p className="m-0 px-4 py-3 text-[13.5px] text-tx3">
          {query.trim() && model.projects.length + model.hidden.length > 0
            ? `No project matches “${query.trim()}”.`
            : "No projects yet."}
        </p>
      )}
    </>
  );
}

/** A project in the list: its box, its name with the matched part in bold, then its mark and
 * whether it is hidden or the one open. */
function Row({
  id,
  row: { project: p, hidden, match },
  current,
  selected,
  onHover,
  onPick,
}: {
  id: string;
  row: SwitcherRow;
  current: boolean;
  selected: boolean;
  onHover: () => void;
  onPick: () => void;
}) {
  const mark = markOf(p);
  const label = [p.name, hidden && "hidden", current && "current", mark && markWords(mark)].filter(
    Boolean,
  );
  // Text on --raised (the picked row) is --tx2 at least (design-system.md).
  const tag = `shrink-0 text-xs ${selected ? "text-tx2" : "text-tx3"}`;
  return (
    // The focus stays in the input: a row is picked by pointer or by Enter there.
    // biome-ignore lint/a11y/useKeyWithClickEvents: the combobox's input handles the keys
    <div
      id={id}
      role="option"
      tabIndex={-1}
      aria-selected={selected}
      aria-label={label.join(", ")}
      onPointerMove={onHover}
      onMouseDown={(e) => e.preventDefault()}
      onClick={onPick}
      className={`flex h-9 cursor-pointer items-center gap-2.5 px-3 text-[13.5px] text-tx max-[760px]:h-11 ${
        selected ? "bg-raised" : ""
      }`}
    >
      <ProjectBox project={p} small />
      <span className="min-w-0 flex-1 truncate">
        {match ? (
          <>
            {p.name.slice(0, match[0])}
            <span className="font-semibold">{p.name.slice(match[0], match[1])}</span>
            {p.name.slice(match[1])}
          </>
        ) : (
          p.name
        )}
      </span>
      <span aria-hidden="true" className="flex">
        <MarkView mark={mark} />
      </span>
      {hidden && <span className={tag}>Hidden</span>}
      {current && <span className={tag}>Current</span>}
    </div>
  );
}

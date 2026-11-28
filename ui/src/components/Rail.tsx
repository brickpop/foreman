import * as Menu from "@radix-ui/react-dropdown-menu";
import * as Tooltip from "@radix-ui/react-tooltip";
import { Link, useLocation, useNavigate, useParams } from "@tanstack/react-router";
import { type ReactElement, type ReactNode, useEffect, useRef, useState } from "react";
import { byName } from "../app/model";
import { type Section, sectionOf, sections } from "../app/project";
import { useInstances, useProjects, useRequests } from "../app/queries";
import {
  badgeText,
  cycle,
  cycleStep,
  elsewhere,
  groupMark,
  isPopoverShortcut,
  type Mark,
  markLabel,
  markOf,
  projectHue,
  projectInitials,
  type RailModel,
  type RailProject,
  railItemWidth,
  railModel,
  railTip,
  railWidth,
} from "../app/rail";
import { isNarrow } from "../app/screen";
import { hasPanel, railClick, sidePanelId, useSidePanel } from "../app/sidePanel";
import {
  BoardIcon,
  Chevron,
  GearIcon,
  HomeIcon,
  InboxIcon,
  PlusIcon,
  RepoIcon,
  SessionIcon,
  SlidersIcon,
  TeamIcon,
  WikiIcon,
} from "./icons";
import { Dot } from "./ui";

// The rail (wiki/product/features/app-shell.md#the-rail): one
// One column (railWidth), each icon one meaning, named in a tooltip at once. Home, fixed at the
// top, goes to the Dashboard; under it, scrolling, the open project's sections, then
// every other visible project as a box with its initials; fixed at the bottom, the
// hidden projects, New project and Foreman's settings. On a narrow screen it opens as a
// 260px overlay (the Shell's), where the names show instead.

const icons: Record<Section, { Icon: (p: { size?: string }) => ReactElement; name?: string }> = {
  session: { Icon: SessionIcon },
  inbox: { Icon: InboxIcon },
  board: { Icon: BoardIcon },
  repos: { Icon: RepoIcon },
  wiki: { Icon: WikiIcon },
  team: { Icon: TeamIcon },
  settings: { Icon: SlidersIcon, name: "Project settings" },
};

/** Every rail icon's size. */
const iconSize = "size-[18px]";

/** An 18px icon's padding, centering it in the 36px row; a 28px box's. */
const iconPad = "px-[9px]";
const boxPad = "px-1";

/** How far inside the rail's right edge its items end, centered in it: what puts a tooltip
 * or menu beside the rail rather than over it. */
const railInset = (railWidth - railItemWidth) / 2;

/** Shown only in the narrow screens' overlay. */
const narrowOnly = "hidden max-[760px]:inline";

// !: links take the accent colour by default (styles.css); the open section (Link's
// data-status) shows raised.
const railItem =
  "relative flex h-9 shrink-0 items-center gap-3 rounded-md !text-tx3 outline-none hover:bg-hover hover:!text-tx2 focus-visible:outline-2 focus-visible:outline-acc data-[status=active]:bg-raised data-[status=active]:!text-tx";

export function Rail({ onNewProject }: { onNewProject: () => void }) {
  const projects = useProjects();
  const instances = useInstances();
  const requests = useRequests();
  const model = railModel(byName(projects.data ?? []), instances.data ?? [], requests.data ?? []);
  const open = useParams({ strict: false }).project;
  const current = [...model.projects, ...model.hidden].find((p) => p.id === open);
  const others = model.projects.filter((p) => p.id !== open);
  return (
    // The tooltips show at once, and close as the pointer leaves the item.
    <Tooltip.Provider delayDuration={0} disableHoverableContent>
      <Tile model={model} open={open} onNewProject={onNewProject} />
      <Scroller open={current?.id}>
        {current && (
          <nav aria-label="Sections" className="flex flex-col gap-1">
            <Sections project={current} />
          </nav>
        )}
        {current && others.length > 0 && (
          <hr className="mx-2 my-1 h-px shrink-0 border-0 bg-line" />
        )}
        {others.length > 0 && (
          <nav aria-label="Projects" className="flex flex-col gap-1">
            {others.map((p) => (
              <ProjectItem key={p.id} project={p} />
            ))}
          </nav>
        )}
        {model.hidden.length > 0 && <HiddenList projects={model.hidden} />}
      </Scroller>
      <div className="flex shrink-0 flex-col gap-1 border-t border-line px-1 pt-1 pb-3">
        {model.hidden.length > 0 && <HiddenMenu projects={model.hidden} />}
        <Tip text="New project">
          <button
            type="button"
            onClick={onNewProject}
            aria-label="New project"
            className={`${railItem} ${iconPad}`}
          >
            <PlusIcon size={iconSize} />
            <span className={narrowOnly}>New project</span>
          </button>
        </Tip>
        <Tip text="Foreman settings">
          <Link to="/settings" aria-label="Foreman settings" className={`${railItem} ${iconPad}`}>
            <GearIcon size={iconSize} />
            <span className={narrowOnly}>Foreman settings</span>
          </Link>
        </Tip>
      </div>
    </Tooltip.Provider>
  );
}

/** A rail item, 36px wide and centered in the rail (the whole row in the narrow screens'
 * overlay), with its tooltip right of the rail (Dessy's spec, 2026-11-28): its name and
 * mark. No tooltip in the overlay, where the names show. The tooltip's trigger is this
 * wrapper, which never takes the focus: screen readers hear the item's own name once,
 * not again as the tooltip's description. */
function Tip({
  text,
  open,
  onOpenChange,
  children,
}: {
  text: string;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  children: ReactElement;
}) {
  return (
    <Tooltip.Root open={open} onOpenChange={onOpenChange}>
      <Tooltip.Trigger asChild>
        <span className="grid w-(--rail-item) self-center max-[760px]:w-auto max-[760px]:self-stretch">
          {children}
        </span>
      </Tooltip.Trigger>
      <Tooltip.Portal>
        <Tooltip.Content
          side="right"
          // 4px past the rail's edge.
          sideOffset={railInset + 4}
          className="z-50 rounded-md border border-line2 bg-panel px-2 py-1 text-[12px] text-tx shadow-overlay max-[760px]:hidden"
        >
          {text}
        </Tooltip.Content>
      </Tooltip.Portal>
    </Tooltip.Root>
  );
}

/** The rail's middle, the only part that scrolls, its scrollbar hidden: a 12px fade at
 * each edge with more beyond it. The open section comes into view as the page loads and
 * on a project switch. */
function Scroller({ open, children }: { open?: string; children: ReactNode }) {
  const box = useRef<HTMLDivElement>(null);
  const inner = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState({ above: false, below: false });
  const measure = () => {
    const el = box.current;
    if (!el) return;
    const above = el.scrollTop > 0;
    const below = el.scrollTop + el.clientHeight < el.scrollHeight - 1;
    setMore((m) => (m.above === above && m.below === below ? m : { above, below }));
  };
  // biome-ignore lint/correctness/useExhaustiveDependencies: measure reads refs only
  useEffect(() => {
    const sizes = new ResizeObserver(measure);
    if (box.current) sizes.observe(box.current);
    if (inner.current) sizes.observe(inner.current);
    return () => sizes.disconnect();
  }, []);
  useEffect(() => {
    if (open)
      box.current?.querySelector("[data-status=active]")?.scrollIntoView({ block: "nearest" });
  }, [open]);
  const edge = (fade: boolean) => (fade ? "transparent" : "#000");
  return (
    <div
      ref={box}
      onScroll={measure}
      style={{
        maskImage: `linear-gradient(${edge(more.above)}, #000 12px, #000 calc(100% - 12px), ${edge(more.below)})`,
      }}
      className="min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
    >
      <div ref={inner} className="flex flex-col gap-1 pb-1">
        {children}
      </div>
    </div>
  );
}

/** The open project's sections. Wiki and Repos also open or close the side panel. */
function Sections({ project }: { project: RailProject }) {
  const here = sectionOf(useLocation({ select: (l) => l.pathname }))?.path;
  const panel = useSidePanel(here);
  return sections.map((s) => {
    const { Icon, name = s.label } = icons[s.path];
    const mark: Mark =
      s.path === "inbox" && project.inbox > 0
        ? { count: project.inbox }
        : s.path === "session" && project.busy
          ? { status: project.busy }
          : undefined;
    return (
      <Tip key={s.path} text={railTip(name, mark)}>
        <Link
          to={`/projects/$project/${s.path}`}
          params={{ project: project.id }}
          aria-label={`${name}${markLabel(mark)}`}
          className={`${railItem} ${iconPad}`}
          {...(s.path === here &&
            hasPanel(here) && { "aria-expanded": panel.shown, "aria-controls": sidePanelId })}
          onClick={(e) => {
            const click = railClick(s.path, here, panel.shown);
            // Set only when it changes what is stored or what shows.
            const to = click.open;
            if (to !== undefined && (to !== panel.open || to !== panel.shown)) panel.setOpen(to);
            if (!click.navigate) e.preventDefault();
          }}
        >
          <Icon size={iconSize} />
          <span className={narrowOnly}>{name}</span>
          <MarkOn mark={mark} />
        </Link>
      </Tip>
    );
  });
}

/** A mark over an item's top right corner (a box's own corner, clear of its initials),
 * reaching 4px past it, as Home's does, well inside the rail; at the row's right end where
 * the names show (the narrow screens' overlay). */
function MarkOn({ mark, corner = "top-0.5" }: { mark: Mark; corner?: string }) {
  if (!mark) return null;
  return (
    <span
      aria-hidden="true"
      className={`absolute ${corner} -right-1 flex max-[760px]:static max-[760px]:ml-auto`}
    >
      <MarkView mark={mark} />
    </span>
  );
}

/** A needs-you badge (amber, capped at 9+) or a busy dot; screen readers hear it in
 * the item's name, and the rail's tooltips say it in words. */
function MarkView({ mark }: { mark: Mark }) {
  if (!mark) return null;
  if ("status" in mark) return <Dot status={mark.status} />;
  return (
    <span className="rounded-[9px] bg-attn px-[5px] font-mono text-[10px] leading-[15px] font-semibold text-attnInk">
      {badgeText(mark.count)}
    </span>
  );
}

/** Home, the Foreman tile: a click goes to the Dashboard. Ctrl+Alt+P, from anywhere, or ↓
 * on the tile opens the project popover beside it; Ctrl+Alt+↓ / ↑ moves to the next or
 * previous project. */
function Tile({
  model,
  open,
  onNewProject,
}: {
  model: RailModel;
  open?: string;
  onNewProject: () => void;
}) {
  const [listed, setListed] = useState(false);
  const [tip, setTip] = useState(false);
  // Set while the list closes: Escape puts the focus back on the tile, a pick leaves it
  // to the page it opens.
  const escaped = useRef(false);
  const closing = useRef(false);
  const navigate = useNavigate();
  const pathname = useLocation({ select: (l) => l.pathname });
  const content = useRef<HTMLDivElement>(null);
  // Radix focuses the popover as it opens: that first focus moves on into the list.
  const placing = useRef(false);
  const count = elsewhere(model, open);
  const mark = count > 0 ? { count } : undefined;
  const where = open ? " in other projects" : "";

  // Into the list, at the open project.
  const intoList = () => {
    const items = content.current?.querySelectorAll<HTMLElement>("[role=menuitem]");
    const at = content.current?.querySelector<HTMLElement>(`[data-project="${open}"]`);
    (at ?? items?.[0])?.focus();
  };
  const openList = () => {
    if (listed) return intoList();
    placing.current = true;
    setListed(true);
  };

  // The window's capture phase runs before the terminal, so the agent never gets the keys.
  const keys = useRef<(e: KeyboardEvent) => void>(undefined);
  keys.current = (e) => {
    const step = cycleStep(e);
    if (!isPopoverShortcut(e) && step === 0) return;
    e.preventDefault();
    e.stopPropagation();
    // On a narrow screen the tile is in the closed overlay: nothing to open beside.
    if (step === 0) return isNarrow() ? undefined : openList();
    const to = cycle(model, open, step);
    if (!to || to === open) return;
    const section = sectionOf(pathname)?.path;
    navigate(
      section
        ? { to: `/projects/$project/${section}`, params: { project: to } }
        : { to: "/projects/$project", params: { project: to } },
    );
  };
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => keys.current?.(e);
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, []);

  return (
    <Menu.Root open={listed} onOpenChange={setListed} modal={false}>
      <Tip
        text={railTip("Dashboard", mark, where)}
        open={tip}
        // The focus coming back as the list closes on Escape shows no tooltip.
        onOpenChange={(to) => setTip(to && !closing.current)}
      >
        <Menu.Trigger asChild>
          <Link
            to="/"
            aria-label={`Foreman, Dashboard${markLabel(mark, where)}`}
            activeOptions={{ exact: true }}
            // A click follows the link: it never toggles the menu, nor takes the focus.
            onPointerDown={(e) => e.pointerType === "mouse" && e.preventDefault()}
            onClick={() => setListed(false)}
            onKeyDown={(e) => {
              // Enter goes to the Dashboard, ↓ into the list; other keys are the menu's.
              if (e.key === "Enter") {
                e.preventDefault();
                setListed(false);
                navigate({ to: "/" });
              } else if (e.key === "ArrowDown") {
                e.preventDefault();
                openList();
              }
            }}
            // The Dashboard shows raised, as an open section does; the ring is the keyboard's.
            className="group relative mt-2 mb-2 flex h-11 items-center gap-[9px] rounded-md px-1 outline-none hover:bg-hover data-[status=active]:bg-raised"
          >
            <span className="grid size-7 shrink-0 place-items-center rounded-md bg-acc text-accInk ring-acc ring-offset-2 ring-offset-side group-focus-visible:ring-2">
              <HomeIcon size={iconSize} />
            </span>
            <span className={`${narrowOnly} text-[15px] font-semibold !text-tx`}>Foreman</span>
            {/* Over the tile's top right corner, at the row's end when names show. */}
            <span
              aria-hidden="true"
              className="absolute top-1 -right-1 flex max-[760px]:static max-[760px]:ml-auto"
            >
              <MarkView mark={mark} />
            </span>
          </Link>
        </Menu.Trigger>
      </Tip>
      <Menu.Portal>
        <Menu.Content
          ref={content}
          side="right"
          align="start"
          // Flush with the rail's edge.
          sideOffset={railInset}
          onEscapeKeyDown={() => {
            escaped.current = true;
          }}
          onCloseAutoFocus={(e) => {
            if (!escaped.current) return e.preventDefault();
            escaped.current = false;
            closing.current = true;
            setTimeout(() => {
              closing.current = false;
            });
          }}
          onFocus={(e) => {
            if (e.target !== e.currentTarget || !placing.current) return;
            placing.current = false;
            // Next frame: Radix moves the keyboard's focus to the first item after this.
            requestAnimationFrame(intoList);
          }}
          className="z-50 flex max-h-[80vh] min-w-60 flex-col overflow-auto rounded-lg border border-line2 bg-panel p-1 shadow-overlay"
        >
          <ProjectList model={model} open={open} onNewProject={onNewProject} />
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  );
}

const entry =
  "flex w-full cursor-pointer items-center gap-2 rounded px-2 py-1.5 text-left text-[13.5px] !text-tx2 outline-none hover:bg-hover data-[highlighted]:bg-hover data-[highlighted]:!text-tx";

/** The popover's items: Dashboard, the visible projects, the hidden ones folded in More,
 * and + New project. Menu items: arrow keys, typing a letter. */
function ProjectList({
  model,
  open,
  onNewProject,
}: {
  model: RailModel;
  open?: string;
  onNewProject: () => void;
}) {
  const [more, setMore] = useState(false);
  const shown = more || model.hidden.some((p) => p.id === open);
  const folded = groupMark(model.hidden);
  return (
    <>
      <Menu.Item asChild>
        <Link to="/" className={entry}>
          Dashboard
        </Link>
      </Menu.Item>
      {model.projects.map((p) => (
        <ProjectEntry key={p.id} project={p} open={p.id === open} />
      ))}
      {model.hidden.length > 0 && (
        <Menu.Item asChild onSelect={(e) => e.preventDefault()}>
          <button
            type="button"
            aria-expanded={shown}
            aria-label={`More${shown ? "" : markLabel(folded)}`}
            onClick={() => setMore(!shown)}
            className={`${entry} !text-tx4 data-[highlighted]:!text-tx3`}
          >
            <Chevron open={shown} />
            <span className="flex-1">More ({model.hidden.length})</span>
            {!shown && <MarkView mark={folded} />}
          </button>
        </Menu.Item>
      )}
      {shown &&
        model.hidden.map((p) => <ProjectEntry key={p.id} project={p} open={p.id === open} />)}
      <Menu.Separator className="my-1 h-px bg-line" />
      <Menu.Item asChild>
        <button
          type="button"
          onClick={onNewProject}
          className={`${entry} !text-tx4 data-[highlighted]:!text-tx3`}
        >
          + New project
        </button>
      </Menu.Item>
    </>
  );
}

/** A project in the popover: opens its Session. The open one has an accent bar and "(open)". */
function ProjectEntry({ project: p, open }: { project: RailProject; open: boolean }) {
  const mark = markOf(p);
  return (
    <Menu.Item asChild>
      <Link
        to="/projects/$project/session"
        params={{ project: p.id }}
        data-project={p.id}
        aria-label={`${p.name}${open ? " (open)" : ""}${markLabel(mark)}`}
        className={`${entry} relative`}
      >
        {open && (
          <span aria-hidden="true" className="absolute inset-y-1 left-0 w-[3px] rounded bg-acc" />
        )}
        <span className={`min-w-0 flex-1 truncate ${open ? "font-medium text-tx" : ""}`}>
          {p.name}
          {open && <span className="font-normal text-tx4"> (open)</span>}
        </span>
        <span aria-hidden="true" className="flex">
          <MarkView mark={mark} />
        </span>
      </Link>
    </Menu.Item>
  );
}

/** A project's box: its initials in its own hue, the same every time (styles.css scopes an
 * accent, and the box's tokens, to any element with data-accent). */
function ProjectBox({ project: p }: { project: RailProject }) {
  return (
    <span
      aria-hidden="true"
      data-accent={projectHue(p.id)}
      className="grid size-7 shrink-0 place-items-center rounded-md bg-hueBox font-sans text-[11px] font-semibold tracking-tight text-hueBoxTx"
    >
      {projectInitials(p.name, p.id)}
    </span>
  );
}

/** A project in the rail, as its box: opens its Session. */
function ProjectItem({ project: p }: { project: RailProject }) {
  const mark = markOf(p);
  return (
    <Tip text={railTip(p.name, mark)}>
      <Link
        to="/projects/$project/session"
        params={{ project: p.id }}
        aria-label={`${p.name}${markLabel(mark)}`}
        className={`${railItem} ${boxPad}`}
      >
        <ProjectBox project={p} />
        <span className={`${narrowOnly} min-w-0 truncate`}>{p.name}</span>
        <MarkOn mark={mark} corner="top-0" />
      </Link>
    </Tip>
  );
}

const menuItem =
  "flex cursor-pointer items-center gap-2 rounded px-2 py-1 text-[13px] !text-tx2 outline-none data-[highlighted]:bg-hover data-[highlighted]:!text-tx";

/** [v], the hidden projects, in the footer: a menu right of the rail, bottom-aligned. Not in
 * the narrow screens' overlay, which lists them in place (HiddenList). */
function HiddenMenu({ projects }: { projects: RailProject[] }) {
  const mark = groupMark(projects);
  const name = `Hidden projects (${projects.length})`;
  return (
    <Menu.Root modal={false}>
      <Tip text={railTip(name, mark)}>
        <Menu.Trigger
          aria-label={`${name}${markLabel(mark)}`}
          className={`${railItem} ${iconPad} max-[760px]:hidden`}
        >
          <Chevron open size={iconSize} />
          <MarkOn mark={mark} />
        </Menu.Trigger>
      </Tip>
      <Menu.Portal>
        <Menu.Content
          side="right"
          align="end"
          // 4px past the rail's edge, as the tooltips.
          sideOffset={railInset + 4}
          className="z-50 flex max-h-[80vh] min-w-52 flex-col overflow-auto rounded-lg border border-line2 bg-panel p-1.5 shadow-overlay"
        >
          {projects.map((p) => {
            const m = markOf(p);
            return (
              <Menu.Item key={p.id} asChild>
                <Link
                  to="/projects/$project/session"
                  params={{ project: p.id }}
                  aria-label={`${p.name}${markLabel(m)}`}
                  className={menuItem}
                >
                  <ProjectBox project={p} />
                  <span className="min-w-0 flex-1 truncate">{p.name}</span>
                  <span aria-hidden="true" className="flex">
                    <MarkView mark={m} />
                  </span>
                </Link>
              </Menu.Item>
            );
          })}
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  );
}

/** The hidden projects in the narrow screens' overlay: at the end of the scroll area, after a
 * divider, a list unfolding in place. */
function HiddenList({ projects }: { projects: RailProject[] }) {
  const [unfolded, setUnfolded] = useState(false);
  const mark = groupMark(projects);
  const name = `Hidden projects (${projects.length})`;
  return (
    <div className="hidden flex-col gap-1 max-[760px]:flex">
      <hr className="mx-2 my-1 h-px shrink-0 border-0 bg-line" />
      <button
        type="button"
        aria-expanded={unfolded}
        aria-label={`${name}${unfolded ? "" : markLabel(mark)}`}
        onClick={(e) => {
          e.stopPropagation(); // keeps the overlay open
          setUnfolded(!unfolded);
        }}
        className={`${railItem} ${iconPad}`}
      >
        <Chevron open={unfolded} size={iconSize} />
        <span>{name}</span>
        {!unfolded && <MarkOn mark={mark} />}
      </button>
      {unfolded && projects.map((p) => <ProjectItem key={p.id} project={p} />)}
    </div>
  );
}

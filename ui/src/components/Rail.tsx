import * as Menu from "@radix-ui/react-dropdown-menu";
import { Link, useLocation, useNavigate, useParams } from "@tanstack/react-router";
import { type ReactElement, type ReactNode, useEffect, useRef, useState } from "react";
import { byName } from "../app/model";
import { type Section, sectionOf, sections } from "../app/project";
import { useInstances, useProjects, useRequests, useTopics } from "../app/queries";
import {
  cycle,
  groupMark,
  landingOf,
  type Mark,
  markLabel,
  markOf,
  nextSection,
  overlayUp,
  type RailModel,
  type RailProject,
  railItemWidth,
  railModel,
  railTip,
  railWidth,
  sectionKeysFree,
} from "../app/rail";
import { step as keyStep } from "../app/shortcuts";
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
  TopicsIcon,
  WikiIcon,
} from "./icons";
import { MarkView, ProjectBox } from "./ProjectBox";
import { ProjectSwitcher } from "./ProjectSwitcher";
import { Tip } from "./ui";

// The rail (wiki/product/features/app-shell.md#the-rail): one column (railWidth), each icon one meaning, named in a tooltip at once. Home, fixed at the
// top, goes to the Dashboard; under it, scrolling, the open project's sections, then
// every other visible project as a box with its initials, and the hidden projects' menu;
// fixed at the bottom, New project and Foreman's settings. On a narrow screen it opens as a
// 260px overlay (the Shell's), where the names show instead.

const icons: Record<Section, { Icon: (p: { size?: string }) => ReactElement; name?: string }> = {
  session: { Icon: SessionIcon },
  inbox: { Icon: InboxIcon },
  topics: { Icon: TopicsIcon },
  board: { Icon: BoardIcon },
  repos: { Icon: RepoIcon },
  wiki: { Icon: WikiIcon },
  team: { Icon: TeamIcon },
  settings: { Icon: SlidersIcon, name: "Project settings" },
};

/** Every rail icon's size, Home's house apart (18px: 60% of its square, as the initials and
 * their padding are of a box; Dessy, 2026-11-28). In px, not rem steps, as the 14px root
 * shrinks those. */
const iconSize = "size-[20px]";
const homeIconSize = "size-[18px]";

/** An item's padding, centering its 30px square (an icon's, a box) in the 40px item. In the
 * narrow overlay, where items start from the left, it keeps icons and boxes in one column. */
const itemPad = "px-[5px]";

/** An icon's 30px square: the open section shows raised there, so an open section is as wide as
 * Home's tile and a box, in the overlay too (the CEO, 2026-12-08). */
const iconSquare =
  "grid size-[30px] shrink-0 place-items-center rounded-md group-data-[status=active]/item:bg-raised";

/** A box's mark: over the 30px square's top right corner, 4px past it. */
const boxCorner = "top-[1px] right-[1px]";

/** How far inside the rail's right edge its items end, centered in it: what puts a tooltip
 * or menu beside the rail rather than over it. */
const railInset = (railWidth - railItemWidth) / 2;

/** Shown only in the narrow screens' overlay. */
const narrowOnly = "hidden max-[760px]:inline";

// !: links take the accent colour by default (styles.css); the open section (Link's
// data-status) shows raised, on its icon's square (iconSquare).
// A square, as tall as it is wide, its icon or box centered in it; from the left where the
// names show (the narrow overlay).
// Hovered, no background (the CEO, 2026-11-29): an icon, and a name, turn --tx; a box lightens
// (group/item, ProjectBox).
const railItem =
  "group/item relative flex h-(--rail-item) shrink-0 items-center justify-center gap-3 rounded-md max-[760px]:justify-start !text-tx3 outline-none hover:!text-tx focus-visible:outline-2 focus-visible:outline-focus data-[status=active]:!text-tx";

export function Rail({ onNewProject }: { onNewProject: () => void }) {
  const projects = useProjects();
  const instances = useInstances();
  const requests = useRequests();
  const model = railModel(byName(projects.data ?? []), instances.data ?? [], requests.data ?? []);
  const open = useParams({ strict: false }).project;
  const current = [...model.projects, ...model.hidden].find((p) => p.id === open);
  const others = model.projects.filter((p) => p.id !== open);
  // An open hidden project sits under Home, so More projects leaves it out, as the boxes do.
  const hidden = model.hidden.filter((p) => p.id !== open);
  return (
    <>
      <Tile model={model} open={open} />
      <ProjectSwitcher model={model} open={open} />
      <Scroller open={current?.id}>
        {current && (
          <nav aria-label="Sections" className="flex flex-col gap-1">
            {/* The open project's box first, under Home (the CEO, 2026-11-28). */}
            <ProjectItem project={current} open />
            <Sections project={current} />
          </nav>
        )}
        {current && (others.length > 0 || hidden.length > 0) && (
          <hr className="mx-2 my-1 h-px shrink-0 border-0 bg-line" />
        )}
        {(others.length > 0 || hidden.length > 0) && (
          <nav aria-label="Projects" className="flex flex-col gap-1">
            {others.map((p) => (
              <ProjectItem key={p.id} project={p} />
            ))}
            {/* After the last box, scrolling with them (the CEO, 2026-11-28). */}
            {hidden.length > 0 && <HiddenMenu projects={hidden} />}
          </nav>
        )}
        {hidden.length > 0 && <HiddenList projects={hidden} />}
      </Scroller>
      <div className="flex shrink-0 flex-col gap-1 border-t border-line px-1 pt-1 pb-3">
        <RailTip text="New project">
          <button
            type="button"
            onClick={onNewProject}
            aria-label="New project"
            className={`${railItem} ${itemPad}`}
          >
            <span className={iconSquare}>
              <PlusIcon size={iconSize} />
            </span>
            <span className={narrowOnly}>New project</span>
          </button>
        </RailTip>
        <RailTip text="Foreman settings">
          <Link
            to="/settings"
            aria-label="Foreman settings"
            draggable={false}
            className={`${railItem} ${itemPad}`}
          >
            <span className={iconSquare}>
              <GearIcon size={iconSize} />
            </span>
            <span className={narrowOnly}>Foreman settings</span>
          </Link>
        </RailTip>
      </div>
    </>
  );
}

/** A rail item, 36px wide and centered in the rail (the whole row in the narrow screens'
 * overlay), with its tooltip right of the rail (Dessy's spec, 2026-11-28): its name and
 * mark. No tooltip in the overlay, where the names show. The tooltip's trigger is this
 * wrapper, which never takes the focus: screen readers hear the item's own name once,
 * not again as the tooltip's description. */
function RailTip({ text, children }: { text: string; children: ReactElement }) {
  return (
    <Tip
      text={text}
      side="right"
      // 4px past the rail's edge.
      sideOffset={railInset + 4}
      className="max-[760px]:hidden"
    >
      <span className="grid w-(--rail-item) self-center max-[760px]:w-auto max-[760px]:self-stretch">
        {children}
      </span>
    </Tip>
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

/** The open project's sections: each icon only goes to its section. */
function Sections({ project }: { project: RailProject }) {
  const unread = (useTopics(project.id).data ?? []).some((t) => t.unread);
  const navigate = useNavigate();
  const pathname = useLocation({ select: (l) => l.pathname });
  // Alt+↓ / ↑ (Option on a Mac) to the next or previous section, round the ends: only while a
  // project is open, as its sections are. The window's capture phase runs before the terminal.
  const keys = useRef<(e: KeyboardEvent) => void>(undefined);
  keys.current = (e) => {
    const step = keyStep("cycleSection", e);
    if (step === 0 || overlayUp() || !sectionKeysFree(e.target)) return;
    e.preventDefault();
    e.stopPropagation();
    const to = nextSection(sectionOf(pathname)?.path, step);
    // byKey: the new section takes the focus (Project), the old one's going with it.
    navigate({
      to: `/projects/$project/${to}`,
      params: { project: project.id },
      state: { byKey: true },
    });
  };
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => keys.current?.(e);
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, []);
  return sections.map((s) => {
    const { Icon, name = s.label } = icons[s.path];
    const mark: Mark =
      s.path === "inbox" && project.inbox > 0
        ? { count: project.inbox }
        : s.path === "repos" && project.unavailable > 0
          ? { count: project.unavailable, repos: true as const }
          : s.path === "session" && project.busy
            ? { status: project.busy }
            : s.path === "topics" && unread
              ? { unread: true as const }
              : undefined;
    return (
      <RailTip key={s.path} text={railTip(name, mark)}>
        <Link
          draggable={false}
          to={`/projects/$project/${s.path}`}
          params={{ project: project.id }}
          aria-label={`${name}${markLabel(mark)}`}
          className={`${railItem} ${itemPad}`}
        >
          <span className={iconSquare}>
            <Icon size={iconSize} />
          </span>
          <span className={narrowOnly}>{name}</span>
          <MarkOn mark={mark} />
        </Link>
      </RailTip>
    );
  });
}

/** A mark over an item's top right corner (a box's own corner, clear of its initials),
 * reaching 4px past it, well inside the rail; at the row's right end where
 * the names show (the narrow screens' overlay). */
function MarkOn({ mark, corner = "top-0.5 -right-1" }: { mark: Mark; corner?: string }) {
  if (!mark) return null;
  return (
    <span
      aria-hidden="true"
      className={`absolute ${corner} flex max-[760px]:static max-[760px]:ml-auto`}
    >
      <MarkView mark={mark} />
    </span>
  );
}

/** Home, the Foreman tile: a click goes to the Dashboard. Ctrl+Alt+↓ / ↑ (Cmd+Alt on a Mac)
 * moves to the next or previous project. */
function Tile({ model, open }: { model: RailModel; open?: string }) {
  const navigate = useNavigate();
  const pathname = useLocation({ select: (l) => l.pathname });

  // The window's capture phase runs before the terminal, so the agent never gets the keys.
  const keys = useRef<(e: KeyboardEvent) => void>(undefined);
  keys.current = (e) => {
    const step = keyStep("cycleProject", e);
    if (step === 0 || overlayUp()) return;
    e.preventDefault();
    e.stopPropagation();
    const to = cycle(model, open, step);
    if (!to || to === open) return;
    const section = sectionOf(pathname)?.path;
    navigate(
      section
        ? { to: `/projects/$project/${section}`, params: { project: to }, state: { byKey: true } }
        : { to: "/projects/$project", params: { project: to }, state: { byKey: true } },
    );
  };
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => keys.current?.(e);
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, []);

  return (
    <RailTip text="Dashboard">
      <Link
        draggable={false}
        to="/"
        aria-label="Foreman, Dashboard"
        activeOptions={{ exact: true }}
        className="group relative mt-2 mb-2 flex h-(--rail-item) items-center justify-center gap-[9px] rounded-md px-[5px] outline-none max-[760px]:justify-start"
      >
        {/* Its tile is filled with the accent already, so the open Dashboard frames it instead:
            a 2px --raised ring right around its 30px tile, as an open section raises a 30px square
            (Dessy, 2026-12-08). The keyboard's ring is --focus, 2px out, so the two differ; `!`
            keeps it --focus while the Dashboard is open too. */}
        <span className="grid size-[30px] shrink-0 place-items-center rounded-md bg-acc text-accInk group-hover:lift group-data-[status=active]:ring-2 group-data-[status=active]:ring-raised group-focus-visible:ring-2 group-focus-visible:ring-focus! group-focus-visible:ring-offset-2 group-focus-visible:ring-offset-side">
          <HomeIcon size={homeIconSize} />
        </span>
        <span className={`${narrowOnly} text-[15px] font-semibold !text-tx`}>Foreman</span>
      </Link>
    </RailTip>
  );
}

/** A project in the rail, as its box: opens its Session. The open one sits under Home. */
function ProjectItem({ project: p, open = false }: { project: RailProject; open?: boolean }) {
  // The open project's marks show on its Inbox and Session icons, right under it.
  const mark = open ? undefined : markOf(p);
  return (
    <RailTip text={railTip(p.name, mark)}>
      <Link
        draggable={false}
        // The open one, whose marks show on its icons, opens its Session.
        to={open ? "/projects/$project/session" : landingOf(p)}
        params={{ project: p.id }}
        aria-label={`${p.name}${open ? ", open" : ""}${markLabel(mark)}`}
        className={`${railItem} ${itemPad}`}
      >
        <ProjectBox project={p} />
        <span className={`${narrowOnly} min-w-0 truncate`}>{p.name}</span>
        <MarkOn mark={mark} corner={boxCorner} />
      </Link>
    </RailTip>
  );
}

const menuItem =
  "flex cursor-pointer items-center gap-2 rounded px-2 py-1 text-[13px] !text-tx2 outline-none data-[highlighted]:bg-hover data-[highlighted]:!text-tx";

/** [v], the hidden projects, after the last project box: a menu right of the rail, level with
 * it. Not in the narrow screens' overlay, which lists them in place (HiddenList). */
function HiddenMenu({ projects }: { projects: RailProject[] }) {
  const mark = groupMark(projects);
  const name = "More projects";
  return (
    <Menu.Root modal={false}>
      <RailTip text={railTip(name, mark)}>
        <Menu.Trigger
          aria-label={`${name}${markLabel(mark)}`}
          className={`${railItem} ${itemPad} max-[760px]:hidden`}
        >
          <span className={iconSquare}>
            <Chevron open size={iconSize} />
          </span>
          <MarkOn mark={mark} />
        </Menu.Trigger>
      </RailTip>
      <Menu.Portal>
        <Menu.Content
          side="right"
          align="start"
          // 4px past the rail's edge, as the tooltips.
          sideOffset={railInset + 4}
          className="z-50 flex max-h-[80vh] min-w-52 flex-col overflow-auto rounded-lg border border-line2 bg-panel p-1.5 shadow-overlay"
        >
          {projects.map((p) => {
            const m = markOf(p);
            return (
              <Menu.Item key={p.id} asChild>
                <Link
                  draggable={false}
                  to={landingOf(p)}
                  params={{ project: p.id }}
                  aria-label={`${p.name}${markLabel(m)}`}
                  className={menuItem}
                >
                  <ProjectBox project={p} small />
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
  const name = "More projects";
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
        className={`${railItem} ${itemPad}`}
      >
        <span className={iconSquare}>
          <Chevron open={unfolded} size={iconSize} />
        </span>
        <span>{name}</span>
        {!unfolded && <MarkOn mark={mark} />}
      </button>
      {unfolded && projects.map((p) => <ProjectItem key={p.id} project={p} />)}
    </div>
  );
}

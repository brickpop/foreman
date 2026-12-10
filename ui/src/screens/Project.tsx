import {
  Link,
  Navigate,
  Outlet,
  useLocation,
  useParams,
  useRouterState,
} from "@tanstack/react-router";
import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";
import { openRequests } from "../app/inbox";
import { projectName, repoName, repoTitle } from "../app/model";
import { projectHome, type Section, sectionOf, sections, windowTitle } from "../app/project";
import { useInstances, useProjects, useRequests, useReview, useTopics } from "../app/queries";
import { reviewShortId } from "../app/reviews";
import { hasPanel } from "../app/sidePanel";
import { Loading } from "../components/ui";
import { ReviewTreeProvider } from "./project/ReviewTree";
import { PanelToggle, SidePanel } from "./project/SidePanel";
import { useTopicsList } from "./project/useTopicsList";

// A project's page (wiki/product/features/project-page.md): a bar naming the
// project and the section, with the section's actions at its right end
// (BarActions), the rail showing its sections; each section is a route under it.

/** Where a section's actions go: the project's bar's right end. A bar takes it with
 * `claim` (a ref callback). */
const BarSlot = createContext<{
  slot: HTMLElement | null;
  claim: (el: HTMLElement | null) => (() => void) | undefined;
}>({ slot: null, claim: () => undefined });

/** A section's actions, shown at the right end of the project's bar. */
export function BarActions({ children }: { children: ReactNode }) {
  const { slot } = useContext(BarSlot);
  return slot && createPortal(children, slot);
}

export function Project() {
  const { project: id } = useParams({ from: "/projects/$project" });
  const projects = useProjects();
  const name = projectName(projects.data, id);
  const section = sectionOf(useLocation({ select: (l) => l.pathname }));
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  // After the section or project keys moved here: the focus, lost with the section it was in,
  // goes to the new one's area; not when it is still on something that stayed (a rail link).
  // Session gives it to the agent's terminal itself, so this leaves it alone.
  const area = useRef<HTMLElement>(null);
  const byKey = useRouterState({
    select: (s) => (s.location.state.byKey === true ? s.location.href : undefined),
  });
  const onSession = section?.path === "session";
  useEffect(() => {
    const at = document.activeElement;
    if (byKey && !onSession && (!at || at === document.body || !at.isConnected))
      area.current?.focus();
  }, [byKey, onSession]);
  // Two bars can be up at once while the router moves between sections (Session without a
  // team draws its own, and may leave after the project's bar came): one leaving gives the
  // slot up only if it is still its own, never the bar that stays.
  const claim = useCallback((el: HTMLElement | null) => {
    if (!el) return;
    setSlot(el);
    return () => setSlot((now) => (now === el ? null : now));
  }, []);
  // The window says which project it is, and how many things wait on the CEO there, live: the
  // requests (the rail's badge) and the topics with a reply to the CEO unread (the CEO,
  // 2026-12-07); any other page is just Foreman.
  const waiting =
    openRequests(useRequests().data ?? [], id).length +
    (useTopics(id).data ?? []).filter((t) => t.unreadForCeo > 0).length;
  useEffect(() => {
    document.title = windowTitle(name, waiting);
  }, [name, waiting]);
  useEffect(() => {
    return () => {
      document.title = windowTitle();
    };
  }, []);
  if (projects.isPending) return <Loading rows={5} className="m-6 max-[760px]:mt-14" />;
  if (!projects.data?.some((p) => p.id === id))
    return <p className="p-6 text-tx3 max-[760px]:pt-14">No project {id}.</p>;
  // Keyed by project: switching projects starts each section fresh (tree,
  // board, editors, terminal). The project's bar heads every section but
  // Session, which draws its own header, or this bar while no team is on it.
  // The side panel (Wiki, Repos and Inbox) sits left of both; a review's files show in both.
  return (
    <ReviewTreeProvider>
      <BarSlot.Provider value={{ slot, claim }}>
        <div key={id} className="flex h-full min-h-0">
          {section && <SidePanel section={section.path} />}
          <div className="flex min-w-0 flex-1 flex-col">
            {section && section.path !== "session" && <ProjectBar section={section.path} />}
            {/* The section's area: after a key moved here, it takes the focus, read out by its
                name, the next Tab starting in it. Session focuses it itself, finding it as the
                nearest <section> around it (closest("section")): keep it one, with none between. */}
            <section
              ref={area}
              tabIndex={-1}
              aria-label={section?.label ?? name}
              className="relative min-h-0 flex-1 overflow-auto outline-none"
            >
              <Outlet />
            </section>
          </div>
        </div>
      </BarSlot.Provider>
    </ReviewTreeProvider>
  );
}

/** The bar heading a project's section: "<project> · <section>", and on a repo's page
 * "· <repo>" after the section, a link back to the repos, on a review's "· <title>", a
 * link back to the Inbox, on Topics "· <topic>"; at its right end the section's actions
 * (BarActions) and, on Wiki, Repos, Inbox and Topics, under 760px, the button opening the
 * side panel. */
export function ProjectBar({ section }: { section: Section }) {
  const { project: id } = useParams({ from: "/projects/$project" });
  const { repo, review } = useParams({ strict: false });
  const projects = useProjects();
  const name = projectName(projects.data, id);
  const project = projects.data?.find((p) => p.id === id);
  const label = sections.find((s) => s.path === section)?.label;
  const { claim } = useContext(BarSlot);
  return (
    // Under 760px, room on the left for the menu button.
    <header className="flex h-(--barH) shrink-0 items-center gap-3 border-b border-line px-4 max-[760px]:pl-14">
      <h1 className="m-0 min-w-0 truncate text-[15px] font-semibold">
        {name}{" "}
        <span className="font-normal text-tx3">
          ·{" "}
          {section === "repos" && repo ? (
            <>
              <Link
                to="/projects/$project/repos"
                params={{ project: id }}
                activeOptions={{ exact: true }}
                className="!text-tx3 hover:!text-tx"
              >
                {label}
              </Link>{" "}
              · <span title={repoTitle(project, repo)}>{repoName(project, repo)}</span>
            </>
          ) : section === "inbox" && review ? (
            <>
              <Link
                to="/projects/$project/inbox"
                params={{ project: id }}
                activeOptions={{ exact: true }}
                className="!text-tx3 hover:!text-tx"
              >
                {label}
              </Link>{" "}
              · <ReviewCrumb review={review} />
            </>
          ) : section === "topics" ? (
            <>
              {label}
              <TopicCrumb />
            </>
          ) : (
            label
          )}
        </span>
      </h1>
      <span ref={claim} className="ml-auto flex shrink-0 items-center gap-2 empty:hidden" />
      {hasPanel(section) && <PanelToggle section={section} />}
    </header>
  );
}

/** The topic open (or previewed), after the section: "· <title>". */
function TopicCrumb() {
  const view = useTopicsList();
  const topic = view.picked ?? view.previewed;
  return topic ? <> · {view.title(topic)}</> : null;
}

/** The review's short id, its title in the tooltip (the page shows it under the bar). */
function ReviewCrumb({ review }: { review: string }) {
  const v = useReview(review).data;
  return <span title={v ? v.title || v.branch : undefined}>{reviewShortId(review)}</span>;
}

/** /projects/<id>: its Session while a team is on it, else its Wiki. */
export function ProjectHome() {
  const { project } = useParams({ from: "/projects/$project" });
  const instances = useInstances();
  if (!instances.data) return <Loading rows={5} className="m-6 max-[760px]:mt-14" />;
  return (
    <Navigate
      to={`/projects/$project/${projectHome(project, instances.data)}`}
      params={{ project }}
      replace
    />
  );
}

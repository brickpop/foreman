import { Link, Navigate, Outlet, useLocation, useParams } from "@tanstack/react-router";
import { useEffect } from "react";
import { projectName, repoName, repoTitle } from "../app/model";
import { projectHome, type Section, sectionOf, sections, windowTitle } from "../app/project";
import { useInstances, useProjects, useReview } from "../app/queries";
import { reviewShortId } from "../app/reviews";
import { hasPanel } from "../app/sidePanel";
import { Loading } from "../components/ui";
import { ReviewTreeProvider } from "./project/ReviewTree";
import { PanelToggle, SidePanel } from "./project/SidePanel";

// A project's page (wiki/product/features/project-page.md): a bar naming the
// project and the section, the rail showing its sections; each section is a
// route under it.

export function Project() {
  const { project: id } = useParams({ from: "/projects/$project" });
  const projects = useProjects();
  const name = projectName(projects.data, id);
  const section = sectionOf(useLocation({ select: (l) => l.pathname }));
  // The window says which project it is; any other page is just Foreman.
  useEffect(() => {
    document.title = windowTitle(name);
    return () => {
      document.title = windowTitle();
    };
  }, [name]);
  if (projects.isPending) return <Loading rows={5} className="m-6 max-[760px]:mt-14" />;
  if (!projects.data?.some((p) => p.id === id))
    return <p className="p-6 text-tx3 max-[760px]:pt-14">No project {id}.</p>;
  // Keyed by project: switching projects starts each section fresh (tree,
  // board, editors, terminal). The project's bar heads every section but
  // Session, which draws its own header, or this bar while no team is on it.
  // The side panel (Wiki, Repos and Inbox) sits left of both; a review's files show in both.
  return (
    <ReviewTreeProvider>
      <div key={id} className="flex h-full min-h-0">
        {section && <SidePanel section={section.path} />}
        <div className="flex min-w-0 flex-1 flex-col">
          {section && section.path !== "session" && <ProjectBar section={section.path} />}
          <div className="min-h-0 flex-1 overflow-auto">
            <Outlet />
          </div>
        </div>
      </div>
    </ReviewTreeProvider>
  );
}

/** The bar heading a project's section: "<project> · <section>", and on a repo's page
 * "· <repo>" after the section, a link back to the repos, on a review's "· <title>", a
 * link back to the Inbox; on Wiki, Repos and Inbox, under 760px, the button opening the
 * side panel at its right end. */
export function ProjectBar({ section }: { section: Section }) {
  const { project: id } = useParams({ from: "/projects/$project" });
  const { repo, review } = useParams({ strict: false });
  const projects = useProjects();
  const name = projectName(projects.data, id);
  const project = projects.data?.find((p) => p.id === id);
  const label = sections.find((s) => s.path === section)?.label;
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
          ) : (
            label
          )}
        </span>
      </h1>
      {hasPanel(section) && <PanelToggle section={section} />}
    </header>
  );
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

import { createRootRoute, createRoute, createRouter, redirect } from "@tanstack/react-router";
import { Agent } from "../screens/Agent";
import { ChiefOfStaff } from "../screens/ChiefOfStaff";
import { Dashboard } from "../screens/Dashboard";
import { Project, ProjectHome } from "../screens/Project";
import { Board } from "../screens/project/Board";
import { Inbox } from "../screens/project/Inbox";
import { ProjectSettings } from "../screens/project/ProjectSettings";
import { ProjectTeam } from "../screens/project/ProjectTeam";
import { Repo } from "../screens/project/Repo";
import { Repos } from "../screens/project/Repos";
import { Review } from "../screens/project/Review";
import { Session } from "../screens/project/Session";
import { Topics } from "../screens/project/Topics";
import { Wiki } from "../screens/project/Wiki";
import { Settings, SettingsFrame } from "../screens/Settings";
import { Team } from "../screens/Team";
import { cosSearch } from "./chiefOfStaff";
import { type TeamTab, teamTabs } from "./model";
import { type TeamView, teamViews } from "./project";
import { Shell } from "./Shell";
import { flag, numberId, text } from "./search";
import { settingsTab } from "./settings";

// One route per screen (wiki/product/features/app-shell.md), and one per
// section of a project (wiki/product/features/project-page.md), with typed
// path and search params.

const root = createRootRoute({ component: Shell });

const dashboard = createRoute({ getParentRoute: () => root, path: "/", component: Dashboard });

const projectRoute = createRoute({
  getParentRoute: () => root,
  path: "projects/$project",
  component: Project,
});

const section = <P extends string>(path: P) => ({
  getParentRoute: () => projectRoute,
  path,
});

const projectHome = createRoute({ ...section("/"), component: ProjectHome });

const session = createRoute({
  ...section("session"),
  // agent: the one shown, by id (a full instance id is read too); none, the
  // last one shown on the project, else its lead.
  validateSearch: (s: Record<string, unknown>): { agent?: string } => ({ agent: text(s.agent) }),
  component: Session,
});

const inbox = createRoute({
  ...section("inbox"),
  // request: the question open in the body, beside the side panel's list.
  validateSearch: (s: Record<string, unknown>): { request?: string } => ({
    request: text(s.request),
  }),
  component: Inbox,
});

const topics = createRoute({
  ...section("topics"),
  // topic: the one open, by id; post: one of its posts it opens at (a reply's toast), both plain
  // numbers; deployment: an earlier team whose DMs the list shows; compose: the topic was just
  // made by New topic, so its composer takes the keyboard (cleared once it has).
  validateSearch: (
    s: Record<string, unknown>,
  ): { topic?: number; post?: number; deployment?: string; compose?: true } => ({
    topic: numberId(s.topic),
    post: numberId(s.post),
    deployment: text(s.deployment),
    compose: s.compose === true ? true : undefined,
  }),
  component: Topics,
});

const review = createRoute({
  ...section("inbox/$review"),
  // since: the change since the CEO last requested changes, instead of against its target.
  validateSearch: (s: Record<string, unknown>): { since?: true } =>
    flag(s.since) ? { since: true } : {},
  component: Review,
});

const wiki = createRoute({
  ...section("wiki"),
  // entry: the wiki entry open.
  validateSearch: (s: Record<string, unknown>): { entry?: string } => ({ entry: text(s.entry) }),
  component: Wiki,
});

const board = createRoute({
  ...section("board"),
  // board: the one shown, by id (none: the first declared); card: the entry open in its sheet.
  validateSearch: (s: Record<string, unknown>): { board?: string; card?: string } => ({
    board: text(s.board),
    card: text(s.card),
  }),
  component: Board,
});

const reposRoute = createRoute({ ...section("repos"), component: Repos });

const repoRoute = createRoute({
  ...section("repos/$repo"),
  // branch: the one read; path: the file open, or a folder ending in "/" (its
  // page: a link to it); none: the README; history: the branch's history
  // instead of its files.
  validateSearch: (
    s: Record<string, unknown>,
  ): { branch?: string; path?: string; history?: true } => ({
    branch: text(s.branch),
    path: text(s.path),
    ...(flag(s.history) ? { history: true as const } : {}),
  }),
  component: Repo,
});

// The team on the project: its agents, its work in flight and merged (the CEO, 2026-11-03:
// Deployment was a section). Its Activity view became Topics: old links open Topics.
const teamView = (v: unknown) =>
  teamViews.some((t) => t.view === v) ? (v as TeamView) : undefined;
const teamSection = createRoute({
  ...section("team"),
  // No view in the URL: the page picks one from whether there are agents.
  validateSearch: (s: Record<string, unknown>): { view?: TeamView | "activity" } => ({
    view: s.view === "activity" ? "activity" : teamView(s.view),
  }),
  beforeLoad: ({ params, search }) => {
    if (search.view === "activity")
      throw redirect({ to: "/projects/$project/topics", params, replace: true });
  },
  component: ProjectTeam,
});
// The old sections' links open their view of it.
const oldDeployment = createRoute({
  ...section("deployment"),
  validateSearch: (s: Record<string, unknown>): { view?: TeamView } => ({ view: teamView(s.view) }),
  beforeLoad: ({ params, search }) => {
    throw redirect({ to: "/projects/$project/team", params, search, replace: true });
  },
});
const oldActivity = createRoute({
  ...section("activity"),
  beforeLoad: ({ params }) => {
    throw redirect({ to: "/projects/$project/topics", params, replace: true });
  },
});
const projectSettings = createRoute({ ...section("settings"), component: ProjectSettings });

// Settings: its tabs, then the teams' and their agents' pages, which live
// there (the CEO, 2026-11-02: the project list holds only the projects).
const settingsRoute = createRoute({
  getParentRoute: () => root,
  path: "settings",
  component: SettingsFrame,
});

// /settings opens Teams; an old /settings?tab=<tab> link opens that tab.
const settingsHome = createRoute({
  getParentRoute: () => settingsRoute,
  path: "/",
  validateSearch: (s: Record<string, unknown>): { tab?: unknown } => ({ tab: s.tab }),
  beforeLoad: ({ search }) => {
    throw redirect({
      to: "/settings/$tab",
      params: { tab: settingsTab(search.tab) },
      replace: true,
    });
  },
});

const settingsTabRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "$tab",
  beforeLoad: ({ params }) => {
    if (settingsTab(params.tab) !== params.tab)
      throw redirect({ to: "/settings/$tab", params: { tab: "teams" }, replace: true });
  },
  component: Settings,
});

// No tab in the URL: the page picks one from whether the team is deployed.
const teamSearch = (s: Record<string, unknown>): { tab?: TeamTab } => ({
  tab: teamTabs.includes(s.tab as TeamTab) ? (s.tab as TeamTab) : undefined,
});

const teamRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "teams/$team",
  validateSearch: teamSearch,
  component: Team,
});

const agentRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "teams/$team/agents/$agent",
  component: Agent,
});

const chiefOfStaff = createRoute({
  getParentRoute: () => root,
  path: "chief-of-staff",
  validateSearch: cosSearch,
  component: ChiefOfStaff,
});

// Where the team pages were before they moved into Settings.
const oldTeam = createRoute({
  getParentRoute: () => root,
  path: "teams/$team",
  validateSearch: teamSearch,
  beforeLoad: ({ params, search }) => {
    throw redirect({ to: "/settings/teams/$team", params, search, replace: true });
  },
});

const oldAgent = createRoute({
  getParentRoute: () => root,
  path: "teams/$team/agents/$agent",
  beforeLoad: ({ params }) => {
    throw redirect({ to: "/settings/teams/$team/agents/$agent", params, replace: true });
  },
});

export const router = createRouter({
  routeTree: root.addChildren([
    dashboard,
    projectRoute.addChildren([
      projectHome,
      session,
      inbox,
      topics,
      review,
      wiki,
      board,
      reposRoute,
      repoRoute,
      teamSection,
      oldDeployment,
      oldActivity,
      projectSettings,
    ]),
    chiefOfStaff,
    settingsRoute.addChildren([settingsHome, settingsTabRoute, teamRoute, agentRoute]),
    oldTeam,
    oldAgent,
  ]),
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
  /** What a navigation carries besides the URL. */
  interface HistoryState {
    /** A question picked by the keyboard in the Inbox: its answer box takes the focus. */
    answer?: boolean;
    /** Moved here by the section or project keys: the section takes the focus (Project). */
    byKey?: boolean;
    /** A topic was just deleted: the Topics list's Tab stop takes the focus. */
    focusList?: boolean;
  }
}

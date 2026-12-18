import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { useState } from "react";
import { type Cleaned, type Cleanup, type Instance, type Team, useClient } from "../../api/client";
import { agentSwitch, cantRunShort, overrideOf, whyNot } from "../../app/agentProfiles";
import { profileChoices } from "../../app/deploy";
import {
  agentOf,
  harnessLabel,
  instanceStatusLabel,
  projectName,
  reloadLine,
  reloadOf,
  roleLabel,
  when,
} from "../../app/model";
import { latestStopped, sessionOf, teamView, teamViews } from "../../app/project";
import {
  useCleanUp,
  useDeployments,
  useHarnesses,
  useInstances,
  useProfiles,
  useRepoName,
  useRepos,
  useStoppedDeployments,
  useTeams,
} from "../../app/queries";
import {
  cleanable,
  cleanUpToast,
  uncommittedWork,
  type Worktree,
  worktrees,
} from "../../app/repos";
import { rosterOrder } from "../../app/sessions";
import { DeployDialog } from "../../components/DeployDialog";
import { StopIcon } from "../../components/icons";
import { Confirm } from "../../components/Overlays";
import { useProfileSwitch } from "../../components/ProfileSwitch";
import { ReloadButton } from "../../components/ReloadButton";
import { RepoName } from "../../components/RepoName";
import { Select } from "../../components/Select";
import { StopDialog } from "../../components/StopDialog";
import { useToast } from "../../components/Toasts";
import {
  Button,
  Dot,
  Empty,
  LeadTag,
  Loading,
  Panel,
  SectionTitle,
  Segmented,
} from "../../components/ui";
import { InFlight, Merged } from "./Pipeline";
import { useProject } from "./useProject";

// A project's Team section (wiki/product/features/project-team.md):
// the team on it, its agents with what they do and the branch
// each has checked out, or the repos it has open on none (and the worktrees earlier teams left); then the work
// on its way to its targets, and what merged (its messages are in Topics). Deploy (replacing the team), Reload
// (its agents left on an older prompt) and Stop.
export function ProjectTeam() {
  const project = useProject();
  const repos = useRepos(project.id);
  const teams = useTeams();
  const instances = useInstances();
  const d = useDeployments().data?.find((x) => x.projectId === project.id);
  const stopped = useStoppedDeployments().data ?? [];
  const [deploy, setDeploy] = useState(false);
  const [stopping, setStopping] = useState(false);
  const team = teams.data?.find((t) => t.id === d?.teamId);
  const teamName = team?.config.name || d?.teamId || "";
  const roster = d ? rosterOrder(d.id, instances.data ?? [], teams.data ?? []) : [];
  const trees = worktrees(repos.data ?? []);
  // The worktrees no agent of the team holds: an earlier team's, kept by its Stop.
  const left = trees.filter((w) => !roster.some((i) => i.agentId === w.agent));
  // What Clean up may remove: those and the team's asleep or stopped agents' worktrees.
  const idle = cleanable(trees, roster);
  const [cleaned, setCleaned] = useState<CleanedUp>({ kept: [], discarded: [], failed: [] });
  // Named as the team that stopped last there has them: the one that left them, usually.
  const earlier = latestStopped(project.id, stopped);
  const search = useSearch({ from: "/projects/$project/team" });
  const navigate = useNavigate({ from: "/projects/$project/team" });
  const view = teamView(search.view, roster.length + left.length > 0);
  const reload = reloadOf(roster);
  return (
    <div className="mx-auto flex w-full max-w-[920px] flex-col gap-8 px-6 pt-6 pb-12">
      <section className="flex flex-col gap-2.5">
        <div className="flex items-start gap-4">
          {d ? (
            <span className="flex min-w-0 flex-1 flex-col gap-0.5">
              <Link
                to="/settings/teams/$team"
                params={{ team: d.teamId }}
                className="self-start text-base font-semibold hover:underline"
              >
                {teamName}
              </Link>
              <span className="text-[13.5px] text-tx4">deployed {when(d.createdAt)}</span>
            </span>
          ) : (
            <span className="flex-1" />
          )}
          {idle.length > 0 && (
            <CleanUp
              project={project.id}
              trees={idle}
              resting={idle.flatMap((w) =>
                d && roster.some((i) => i.agentId === w.agent)
                  ? [agentOf(teams.data ?? [], d.id, w.agent)?.soul.name ?? w.agent]
                  : [],
              )}
              onDone={setCleaned}
            />
          )}
          <Button onClick={() => setDeploy(true)}>
            {d ? "Deploy another team" : "Deploy a team"}
          </Button>
          {d && <ReloadButton instances={roster} />}
          {d && (
            <Button
              variant="danger"
              className="inline-flex items-center gap-1.5"
              onClick={() => setStopping(true)}
            >
              <StopIcon />
              Stop
            </Button>
          )}
        </div>
        {reload.behind.length > 0 && (
          <p className="m-0 text-[13px] text-tx3">{reloadLine(reload, teams.data ?? [])}</p>
        )}
      </section>
      <Segmented
        label="Show"
        value={view}
        onChange={(v) => navigate({ search: { view: v } })}
        options={teamViews.map((v) => ({ value: v.view, label: v.label }))}
      />
      {view === "agents" && (
        <>
          {repos.isError && <p className="m-0 text-[13px] text-err">{repos.error.message}</p>}
          {repos.isPending && <Loading />}
          {roster.length > 0 && (
            <Panel>
              {roster.map((i) => (
                <AgentRow
                  key={i.id}
                  agent={i.agentId}
                  instance={i}
                  worktree={trees.find((w) => w.agent === i.agentId)}
                  project={project.id}
                  teams={teams.data ?? []}
                  deployment={i.deploymentId}
                />
              ))}
            </Panel>
          )}
          {!d && repos.isSuccess && (
            <Empty>
              No team is on {projectName([project], project.id)}. Deploy one and each member gets
              its own sandbox, where it opens the project's repos as it needs them.
            </Empty>
          )}
          {left.length > 0 && (
            <EarlierTeams
              project={project.id}
              left={left}
              teams={teams.data ?? []}
              deployment={earlier?.id ?? ""}
            />
          )}
          <CleanUpResults project={project.id} done={cleaned} />
        </>
      )}
      {view === "inflight" && <InFlight project={project} />}
      {view === "merged" && (
        <div className="flex flex-col gap-3">
          <Merged project={project} />
        </div>
      )}
      {/* Mounted only while open: each opening starts fresh. */}
      {deploy && (
        <DeployDialog
          open
          onClose={() => setDeploy(false)}
          project={project.id}
          initialTeam={d ? undefined : earlier?.teamId}
        />
      )}
      {stopping && d && (
        <StopDialog deployment={d} teamName={teamName} onClose={() => setStopping(false)} />
      )}
    </div>
  );
}

/** An agent on the project: the team's (its instance), with what it is doing,
 * or an earlier team's, by the worktree it left. Its branches link to their
 * code in Repos; a team member's row opens its session (its name is the link, covering the row),
 * and its dropdown sets the profile it runs on here. */
export function AgentRow({
  agent: id,
  instance,
  worktree: w,
  project,
  teams,
  deployment,
}: {
  agent: string;
  instance?: Instance;
  worktree?: Worktree;
  project: string;
  teams: Team[];
  /** Whose team the agent is in (team@project). */
  deployment: string;
}) {
  const repoName = useRepoName(project);
  const agent = agentOf(teams, deployment, id);
  const name = agent?.soul.name ?? id;
  return (
    <div
      className={`relative grid grid-cols-[auto_minmax(140px,220px)_1fr_auto] items-start gap-3 border-b border-line px-4 py-3 last:border-b-0 ${instance ? "hover:bg-hover" : ""}`}
    >
      {/* An earlier team's worktree has no instance, so no status. */}
      <span className="mt-[6px] size-2">
        {instance && (
          <Dot status={instance.status} size={8} title={instanceStatusLabel(instance.status)} />
        )}
      </span>
      <span className="flex min-w-0 flex-col">
        <span className="flex items-center gap-1.5">
          {instance ? (
            <Link
              {...sessionOf(instance.id)}
              className="truncate font-medium !text-tx after:absolute after:inset-0 after:content-[''] focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:-outline-offset-2 focus-visible:after:outline-focus"
            >
              {name}
            </Link>
          ) : (
            <span className="truncate font-medium">{name}</span>
          )}
          {agent && agent.team.config.lead === agent.id && <LeadTag name={agent.soul.name} />}
        </span>
        <span className="truncate text-[12.5px] text-tx4">
          {agent ? `${agent.team.config.name} · ${roleLabel(agent.soul.role)}` : id}
        </span>
      </span>
      <span className="flex min-w-0 flex-col gap-1">
        {instance?.doing && (
          <span className="truncate font-mono text-[12px] text-tx3">
            {instance.doing.line} · {when(instance.doing.at)}
          </span>
        )}
        {w?.branches.map(({ repo, branch: b }) => (
          <Link
            key={repo}
            to="/projects/$project/repos/$repo"
            params={{ project, repo }}
            search={{ branch: b.name }}
            title={`Read ${b.name} in ${repoName.name(repo)}`}
            className="relative z-10 flex min-w-0 items-baseline gap-2 rounded-md text-[13px] hover:underline"
          >
            <span className="max-w-[40%] shrink-0 truncate text-[12px] text-tx4">
              {repoName.name(repo)}
            </span>
            <span className="truncate font-mono text-[12.5px] text-accTx">{b.name}</span>
            <span className="shrink-0 text-[12px] text-tx4">
              {b.ahead > 0 && `${b.ahead} ahead`}
              {b.uncommitted && (
                <span className="text-attnTx">{b.ahead > 0 ? " · " : ""}uncommitted changes</span>
              )}
            </span>
          </Link>
        ))}
        {w?.idle.map(({ repo, uncommitted }) => (
          <span key={repo} className="flex min-w-0 items-baseline gap-2 text-[13px]">
            <RepoName
              project={project}
              id={repo}
              className="max-w-[40%] shrink-0 truncate text-[12px] text-tx4"
            />
            <span className="truncate text-[12.5px] text-tx3">idle, on no branch</span>
            {uncommitted && (
              <span className="shrink-0 text-[12px] text-attnTx">uncommitted changes</span>
            )}
          </span>
        ))}
        {!w && (
          <span className="text-[12.5px] text-tx4">
            No repo open yet: it opens one when it needs it.
          </span>
        )}
      </span>
      {instance && agent ? (
        <AgentProfile agent={agent.id} team={agent.team} name={name} status={instance.status} />
      ) : (
        <span className="text-xs text-tx4">not on the team</span>
      )}
    </div>
  );
}

/** The worktrees earlier teams' agents left, kept by their Stop so a redeploy
 * resumes them. */
function EarlierTeams({
  project,
  left,
  teams,
  deployment,
}: {
  project: string;
  left: Worktree[];
  teams: Team[];
  deployment: string;
}) {
  return (
    <section className="flex flex-col gap-3">
      <span className="flex min-w-0 flex-col gap-0.5">
        <SectionTitle count={left.length}>Left by earlier teams</SectionTitle>
        <span className="text-[13px] text-tx3">
          Their worktrees stay after a Stop, so a redeploy picks them up.
        </span>
      </span>
      <Panel>
        {left.map((w) => (
          <AgentRow
            key={w.agent}
            agent={w.agent}
            worktree={w}
            project={project}
            teams={teams}
            deployment={deployment}
          />
        ))}
      </Panel>
    </section>
  );
}

/** What the last cleanup did, shown under the agents. */
type CleanedUp = { kept: Cleaned[]; discarded: Cleaned[]; failed: Cleanup["failed"] };

/** Clean up, shown while any worktree is an agent's not at work (cleanable): it asks first,
 * then removes only what is safe (a worktree with nothing uncommitted, a wt/<project>/ branch
 * a target holds), worktrees with uncommitted work too when asked, the box off at each
 * opening (the CEO, 2026-11-05). Agents at work are left alone (the CEO, 2026-11-28). */
function CleanUp({
  project,
  trees,
  resting,
  onDone,
}: {
  project: string;
  /** The worktrees it may remove: their uncommitted work is named in the box. */
  trees: Worktree[];
  /** This team's asleep or stopped agents among them, by name: named in the body. */
  resting: string[];
  onDone: (done: CleanedUp) => void;
}) {
  const clean = useCleanUp(project);
  const repoName = useRepoName(project);
  const toast = useToast();
  const [asking, setAsking] = useState(false);
  const [uncommitted, setUncommitted] = useState(false);
  const unsaved = uncommittedWork(trees, repoName.name);
  const run = () =>
    clean.mutate(uncommitted, {
      onSuccess: (done) => {
        onDone({
          kept: done.kept,
          discarded: done.removed.filter((c) => c.backup),
          failed: done.failed,
        });
        toast(cleanUpToast(done));
      },
      onError: (e) => toast({ title: "Not cleaned up", body: e.message, color: "var(--err)" }),
    });
  return (
    <>
      <Button
        disabled={clean.isPending}
        onClick={() => {
          setUncommitted(false);
          setAsking(true);
        }}
      >
        Clean up
      </Button>
      <Confirm
        open={asking}
        onClose={() => setAsking(false)}
        title="Clean up worktrees not in use?"
        body={`Removes the worktrees of earlier teams and of this team's agents that are asleep or stopped${resting.length > 0 ? ` (${resting.join(", ")})` : ""}, when they hold nothing uncommitted, and their wt/<project>/ branches whose work is all merged (kept aside a while, recoverable by hand). Agents at work are left alone. Everything else stays, and is listed with why.`}
        action="Clean up"
        onConfirm={run}
      >
        {unsaved.length > 0 && (
          <label className="flex items-start gap-2 text-[13.5px] text-tx2">
            <input
              type="checkbox"
              checked={uncommitted}
              onChange={(e) => setUncommitted(e.target.checked)}
              className="mt-1"
            />
            <span>
              Also remove worktrees with uncommitted work: {unsaved.join(", ")}. Their changes are
              kept aside a while, recoverable by hand.
            </span>
          </label>
        )}
      </Confirm>
    </>
  );
}

/** What the last cleanup removed with its uncommitted work, what it kept, with why, and the
 * repos it couldn't work in. */
function CleanUpResults({ project, done }: { project: string; done: CleanedUp }) {
  return (
    <>
      {done.discarded.length > 0 && (
        <div className="flex flex-col gap-1 text-[13px] text-tx3">
          <span>Removed with their uncommitted work by the last cleanup:</span>
          {done.discarded.map((c) => (
            <span key={`${c.agent} ${c.repo}`}>
              <span className="text-tx2">
                {c.agent}'s <RepoName project={project} id={c.repo} />:{" "}
                <span className="font-mono text-[12.5px]">{c.files?.join(", ")}</span>
              </span>
              . Kept a while under{" "}
              <span className="font-mono text-[12.5px] text-tx2 select-text">{c.backup}</span>.
            </span>
          ))}
        </div>
      )}
      {done.kept.length > 0 && (
        <div className="flex flex-col gap-1 text-[13px] text-tx3">
          <span>Kept by the last cleanup:</span>
          {done.kept.map((c) => (
            <span key={`${c.agent} ${c.repo} ${c.what} ${c.branch}`}>
              <span className="text-tx2">
                {c.what === "branch" ? (
                  <>
                    <RepoName project={project} id={c.repo} />{" "}
                    <span className="font-mono text-[12.5px]">{c.branch}</span>
                  </>
                ) : (
                  <>
                    {c.agent}'s <RepoName project={project} id={c.repo} /> worktree
                  </>
                )}
              </span>
              : {c.why}.
            </span>
          ))}
        </div>
      )}
      {done.failed.length > 0 && (
        <div className="flex flex-col gap-1 text-[13px] text-tx3 [overflow-wrap:anywhere]">
          <span>Failed in the last cleanup:</span>
          {done.failed.map((f) => (
            <span key={f.repo}>
              <RepoName project={project} id={f.repo} className="text-tx2" />: {f.why}. The rest of{" "}
              <RepoName project={project} id={f.repo} /> wasn't tried.
            </span>
          ))}
        </div>
      )}
    </>
  );
}

/** The profile an agent of the deployed team runs on here: Project default (the project's) or
 * one of this machine's, kept as the project's override for it. One that can't run is greyed;
 * an override whose profile is gone shows as missing and can't be picked again. */
function AgentProfile({
  agent,
  team,
  name,
  status,
}: {
  agent: string;
  team: Team;
  name: string;
  status: string;
}) {
  const project = useProject();
  const client = useClient();
  const loaded = useProfiles().data;
  const profiles = loaded ?? [];
  const harnessOf = (profile: string) => profiles.find((p) => p.name === profile)?.harness;
  const harnesses = useHarnesses().data?.map((h) => h.id);
  // Each profile with why it can't run here, if it can't: those that can first.
  const choices = profileChoices(profiles, harnessLabel).map((o) => {
    const why = cantRunShort(whyNot(o.value, profiles, harnesses));
    return why
      ? { ...o, detail: `${harnessLabel(harnessOf(o.value) ?? "")} · ${why}`, disabled: true }
      : o;
  });
  const { switchTo, dialog } = useProfileSwitch();
  const override = overrideOf(project, team.id, agent);
  const choose = (next: string) => {
    if (next === override) return;
    const to = next || project.profile;
    const from = override || project.profile;
    const text = agentSwitch({
      name,
      to,
      from,
      cleared: next === "",
      status,
      newHarness: harnessOf(to) !== harnessOf(from),
      lead: team.config.lead === agent,
    });
    switchTo(text, () => client.home.setAgentProfile(project.id, agent, next));
  };
  return (
    <span className="relative z-10">
      <Select
        label={`Profile for ${name}`}
        value={override}
        onChange={choose}
        className="w-52"
        options={[
          { value: "", label: `Project default (${project.profile})` },
          ...choices.filter((o) => !o.disabled),
          ...choices.filter((o) => o.disabled),
          ...(loaded && override && !profiles.some((p) => p.name === override)
            ? [
                {
                  value: override,
                  label: `${override} (missing)`,
                  detail: cantRunShort("missing"),
                  disabled: true,
                },
              ]
            : []),
        ]}
      />
      {dialog}
    </span>
  );
}

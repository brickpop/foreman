import type { Profile, Project } from "../api/client";

// What each agent of a deployed team runs on (wiki/product/features/project-team.md): the
// project's override for it, set on the project's Team page, else the project's profile. A change
// stops the agents it affects, so their next use starts them on the new profile; while one is up,
// the CEO confirms first.

/** Why a profile can't run, in words: "codex isn’t connected". "" when it can. */
export function cantRun(profile: string, why: string): string {
  if (why === "missing") return `${profile} isn’t on this machine`;
  if (why === "unsupported") return `${profile}’s harness isn’t supported`;
  if (why === "not-connected") return `${profile} isn’t connected`;
  return "";
}

/** The same, short, beside the profile's name in a list: "not connected". "" when it can. */
export function cantRunShort(why: string): string {
  if (why === "missing") return "not on this machine";
  if (why === "unsupported") return "harness not supported";
  if (why === "not-connected") return "not connected";
  return "";
}

/** Why a profile can't run here, as the server works it out ("missing", "unsupported",
 * "not-connected"), from this machine's profiles and the harnesses Foreman supports (none
 * judged until they are known); "" when it can. */
export function whyNot(name: string, profiles: Profile[], harnesses?: string[]): string {
  const p = profiles.find((x) => x.name === name);
  if (!p) return "missing";
  if (harnesses && !harnesses.includes(p.harness)) return "unsupported";
  return p.connected ? "" : "not-connected";
}

/** The override the project keeps for an agent of a team; "" for none (Project default). The
 * server matches team and agent ignoring case, as its key does. */
export function overrideOf(project: Project, team: string, agent: string): string {
  const all = project.agentProfiles ?? {};
  const lower = (s: string) => s.toLowerCase();
  const byTeam = Object.entries(all).find(([t]) => lower(t) === lower(team))?.[1] ?? {};
  return Object.entries(byTeam).find(([a]) => lower(a) === lower(agent))?.[1] ?? "";
}

const upStatuses = ["queued", "starting", "running", "idle", "awaiting"];

/** Whether an agent is up: a change to its profile stops it. */
export function isUp(status: string): boolean {
  return upStatuses.includes(status);
}

/** Whether an agent is at work: a stop cuts its turn, or closes what it waits on. */
function atWork(status: string): boolean {
  return status === "running" || status === "awaiting";
}

/** What a switch says: the dialog to confirm it first (only while an agent it affects is up),
 * and the toast once it's done. */
export type SwitchText = { confirm?: { title: string; body: string }; toast: string };

/** Switching one agent to another profile. */
export function agentSwitch({
  name,
  to,
  from,
  cleared,
  status,
  newHarness,
  lead,
}: {
  name: string;
  /** The profile it switches to, and the one it runs on now. */
  to: string;
  from: string;
  /** Its override is cleared: it follows the project's profile again. */
  cleared: boolean;
  status: string;
  /** The new profile is on another harness: it starts a fresh conversation. */
  newHarness: boolean;
  /** It is the team's lead: no one else is told. */
  lead: boolean;
}): SwitchText {
  // The profile it runs on stays: nothing stops, only what it follows changes.
  if (to === from)
    return {
      toast: cleared
        ? `${name} follows the project’s profile again.`
        : `${name} stays on ${to}, even if the project’s profile changes.`,
    };
  const next = `starts on ${to} the next time it’s needed.`;
  if (!isUp(status))
    return { toast: `${name} ${next}${newHarness ? " It starts a fresh conversation." : ""}` };
  const told = lead ? "" : ", and your lead is told";
  const cut =
    status === "running"
      ? ` Its current turn is cut${told}.`
      : status === "awaiting"
        ? ` The question it is waiting on in its terminal is closed${told}.`
        : "";
  return {
    confirm: {
      title: `Switch ${name} to ${to}?`,
      body: `${name} stops now and ${next}${newHarness ? " It starts a fresh conversation." : ""}${cut}`,
    },
    toast: `${name} stopped. It ${next}`,
  };
}

/** Switching the project's profile, with its deployed team's agents (none when no team is). */
export function projectSwitch({
  project,
  to,
  newHarness,
  agents,
}: {
  /** The project's name. */
  project: string;
  to: string;
  newHarness: boolean;
  /** The deployed team's agents: each one's status, whether it has an override, whether it
   * leads. */
  agents: { status: string; override: boolean; lead: boolean }[];
}): SwitchText {
  const onDefault = agents.filter((a) => !a.override);
  const up = onDefault.filter((a) => isUp(a.status));
  const working = up.filter((a) => atWork(a.status));
  const kept = agents.length - onDefault.length;
  const next = `the next time they’re needed.`;
  if (up.length === 0)
    return { toast: agents.length > 0 ? `${project}’s agents start on ${to} ${next}` : "" };
  const n = onDefault.length;
  const m = up.length;
  const w = working.length;
  const otherWorking = working.some((a) => !a.lead);
  // The lead is told when others are cut; cut too, it restarts to read that.
  const leadRestarts = working.some((a) => a.lead) && otherWorking;
  const body = [
    n === 1 ? `1 agent switches to ${to}.` : `${n} agents switch to ${to}.`,
    m === 1 ? " 1 is running now and stops." : ` ${m} are running now and stop.`,
    newHarness
      ? n === 1
        ? " It starts a fresh conversation."
        : " They start fresh conversations."
      : "",
    w === 0
      ? ""
      : `${w === 1 ? " 1 is at work: its current turn is cut" : ` ${w} are at work: their current turns are cut`}${otherWorking ? ", and your lead is told" : ""}.`,
    leadRestarts ? " Your lead restarts to read it." : "",
    kept === 0
      ? ""
      : kept === 1
        ? " 1 with its own profile keeps it."
        : ` ${kept} with their own profile keep it.`,
  ].join("");
  return {
    confirm: { title: `Switch ${project} to ${to}?`, body },
    toast:
      m === 1
        ? `1 agent stopped. It starts on ${to} the next time it’s needed.`
        : `${m} agents stopped. They start on ${to} ${next}`,
  };
}

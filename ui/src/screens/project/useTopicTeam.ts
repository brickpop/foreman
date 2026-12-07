import { useAccent, useDeployments, useTeams } from "../../app/queries";
import { actorHue } from "../../app/topics";
import type { Teammate } from "../../components/topics/Composer";
import { useProject } from "./useProject";

// Who the CEO writes to in a project's topics: its active team, its lead, and what a composer
// says in its place while no team is on the project.

export function useTopicTeam() {
  const project = useProject();
  const teams = useTeams().data ?? [];
  const active = (useDeployments().data ?? []).find((d) => d.projectId === project.id);
  const config = active && teams.find((t) => t.id === active.teamId)?.config;
  const accent = useAccent();
  // Who wrote or is tagged, in their colour (app/topics actorHue): undefined for the CEO.
  const hue = (deployment: string, author: string) => actorHue(teams, deployment, author, accent);
  const teammates: Teammate[] = Object.entries(config?.agents ?? {}).map(([id, soul]) => ({
    instance: `${id}@${project.id}`,
    name: soul.name,
    hue: hue(active?.id ?? "", `${id}@${project.id}`),
  }));
  return {
    project,
    teams,
    hue,
    /** The project's active deployment, "" without a team. */
    team: active?.id ?? "",
    /** The agents the CEO can tag: the active team's. */
    teammates,
    /** The active team's lead, as an instance id. */
    lead: config?.lead ? `${config.lead}@${project.id}` : undefined,
    /** In a composer's place while no team is on the project. */
    noTeam: active
      ? undefined
      : {
          line: `No team is on ${project.name || project.id}: deploy one to write here.`,
          deploy: true,
        },
  };
}

import { useInstances, useRepoName, useRepos, useRequests, useSettings } from "../../app/queries";
import type { PostContext } from "../../components/topics/PostView";
import { useTopicTeam } from "./useTopicTeam";

/** What a post needs around it to show (names, why a tag waits, where its links go): the same
 * in a topic and in a card's comments. */
export function usePostContext(): PostContext {
  const people = useTopicTeam();
  const project = people.project.id;
  const repos = useRepos(project).data ?? [];
  const repoName = useRepoName(project);
  return {
    project,
    teams: people.teams,
    team: people.team,
    hue: people.hue,
    instances: useInstances().data ?? [],
    maxSessions: useSettings().data?.settings.maxSessions ?? 0,
    requests: useRequests().data ?? [],
    branchRepos: (branch) =>
      repos
        .filter((r) => r.branches.some((b) => b.name === branch))
        .map((r) => ({ id: r.id, name: repoName.name(r.id) })),
  };
}

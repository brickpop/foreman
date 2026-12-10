import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type ComponentProps, useState } from "react";
import { ApiError, type Project, type Repo, useClient } from "../api/client";
import type { Upstream } from "../api/types/repos";
import { agentBranch, plural, repoName } from "../app/model";
import { keys } from "../app/queries";
import type { ToPush } from "../app/reviews";
import { useToast } from "./Toasts";
import { Button, CountChip, Tip } from "./ui";

// A repo in step with its origin (wiki/product/features/repos.md#syncing-with-origin):
// Fetch, Pull and Push on a repo's page, for the branch shown when it is the
// CEO's, and Fetch all on the Repos section. The counts are as last fetched.

/** How a branch stands with origin's, in words: "3 to pull · 1 to push"; "" when in step
 * or origin hasn't it. */
export function upstreamWords(up?: Upstream | null): string {
  if (!up) return "";
  return [up.behind > 0 && `${up.behind} to pull`, up.ahead > 0 && `${up.ahead} to push`]
    .filter(Boolean)
    .join(" · ");
}

type Verb = "fetch" | "pull" | "push";

const failed: Record<Verb, string> = {
  fetch: "Not fetched",
  pull: "Not pulled",
  push: "Not pushed",
};

/** The toast for a branch pushed. */
const pushed = (branch: string, name: string) => ({
  title: `${branch} pushed`,
  body: `${name}: origin has it now.`,
  color: "var(--ok)",
});

/** The toast for a fetch, pull or push that failed: amber while the team is at work (wait,
 * nothing is wrong), red otherwise. */
const notSynced = (verb: Verb, e: Error, name?: string) => ({
  title: failed[verb],
  body: name ? `${name}: ${e.message}` : e.message,
  color: e instanceof ApiError && e.code === "BUSY" ? "var(--attn)" : "var(--err)",
});

/** Fetch, Pull and Push for the branch shown on a repo's page (in the project's bar):
 * nothing without an origin; Pull and Push only on the CEO's own branches, each with its
 * count as last fetched. */
export function SyncBar({
  project,
  repo,
  branch,
}: {
  project: Project;
  repo: Repo;
  branch: string;
}) {
  const client = useClient();
  const queries = useQueryClient();
  const toast = useToast();
  const [doing, setDoing] = useState<Verb>();
  const name = repoName(project, repo.id);
  const sync = useMutation({
    mutationFn: async (verb: Verb) => {
      setDoing(verb);
      if (verb === "fetch") return client.repos.fetch(project.id, repo.id);
      return client.repos[verb](project.id, repo.id, branch);
    },
    onSuccess: (done, verb) =>
      toast(
        verb === "fetch"
          ? {
              title: `${name} fetched`,
              body: "Origin's branches as they are now.",
              color: "var(--ok)",
            }
          : verb === "push"
            ? pushed(branch, name)
            : done.pulled > 0
              ? {
                  title: `${plural(done.pulled, "commit")} pulled into ${branch}`,
                  body: name,
                  color: "var(--ok)",
                }
              : {
                  title: `${branch} is up to date`,
                  body: `${name}: origin has nothing new.`,
                  color: "var(--ok)",
                },
      ),
    onError: (e: Error, verb) => toast(notSynced(verb, e)),
    // A failed fetch may still have moved some of origin's branches.
    onSettled: () => {
      setDoing(undefined);
      queries.invalidateQueries({ queryKey: [...keys.repos, project.id] });
    },
  });
  if (!repo.origin) return null;
  const mine = !agentBranch(branch);
  const shown = repo.branches.find((b) => b.name === branch);
  const up = shown?.upstream;
  // A count as its direction and number (↓3, ↑1), said in the button's name.
  const counted = (count = 0, arrow: string) =>
    count > 0 ? { chip: `${arrow}${count}`, spoken: plural(count, "commit") } : {};
  const button = (verb: Verb, label: string, count: { chip?: string; spoken?: string } = {}) => (
    <CountButton
      label={label}
      {...count}
      busy={doing === verb}
      disabled={sync.isPending}
      onClick={() => sync.mutate(verb)}
    />
  );
  return (
    <div className="flex shrink-0 items-center gap-2">
      {button("fetch", "Fetch")}
      {mine && button("pull", "Pull", counted(up?.behind, "↓"))}
      {mine &&
        button(
          "push",
          "Push",
          // A branch origin hasn't yet: Push publishes it, ↑ alone, as a review's Push says it
          // (Dessy, 2026-12-10).
          shown && !up ? { chip: "↑", spoken: "new branch" } : counted(up?.ahead, "↑"),
        )}
    </div>
  );
}

/** A small button with what it moves as a pill (↓ in, ↑ out: `↑3`), heard in its name
 * (`Push: 3 commits`): the repo page's Pull and Push, a review's Push branch. */
function CountButton({
  label,
  chip,
  spoken,
  className = "",
  ...props
}: Omit<ComponentProps<typeof Button>, "children"> & {
  label: string;
  chip?: string;
  /** What the chip says, in words, after the label in the button's name. */
  spoken?: string;
}) {
  return (
    <Button
      variant="small"
      aria-label={spoken ? `${label}: ${spoken}` : undefined}
      className={`inline-flex items-center gap-1.5 ${className}`}
      {...props}
    >
      {label}
      {chip && (
        <CountChip accent aria-hidden="true">
          {chip}
        </CountChip>
      )}
    </Button>
  );
}

/** Fetches every repo of the project that has an origin, at once; one toast says how it went. */
export function FetchAll({ project, repos }: { project: Project; repos: Repo[] }) {
  const client = useClient();
  const queries = useQueryClient();
  const toast = useToast();
  const withOrigin = repos.filter((r) => r.origin);
  const fetchAll = useMutation({
    mutationFn: () =>
      Promise.allSettled(withOrigin.map((r) => client.repos.fetch(project.id, r.id))),
    onSuccess: (results) => {
      const names = withOrigin.map((r) => repoName(project, r.id));
      const lost = results.flatMap((r, i) =>
        r.status === "rejected" ? [`${names[i]}: ${(r.reason as Error).message}`] : [],
      );
      toast(
        lost.length === 0
          ? {
              title: `${plural(names.length, "repo")} fetched`,
              body: names.join(", "),
              color: "var(--ok)",
            }
          : {
              title: `${names.length - lost.length} of ${plural(names.length, "repo")} fetched`,
              body: `Not fetched: ${lost.join("\n")}`,
              color: "var(--attn)",
            },
      );
    },
    onSettled: () => queries.invalidateQueries({ queryKey: [...keys.repos, project.id] }),
  });
  if (withOrigin.length === 0) return null;
  return (
    <Button variant="small" busy={fetchAll.isPending} onClick={() => fetchAll.mutate()}>
      Fetch all
    </Button>
  );
}

/** [Push branch] or [Push branches] on a review's page (wiki/product/features/reviews.md):
 * pushes each branch its repos merge into or land on that is ahead of origin, or a landing
 * origin hasn't yet (toPush), one after the other, never forcing, each with Push's own toast;
 * its tooltip names them. Shown only while there is one: the repos read again after, so it
 * goes once they're in step. */
export function PushTargets({ project, targets }: { project: Project; targets: ToPush[] }) {
  const client = useClient();
  const queries = useQueryClient();
  const toast = useToast();
  const push = useMutation({
    mutationFn: async (all: ToPush[]) => {
      for (const t of all) {
        const name = repoName(project, t.repo);
        try {
          await client.repos.push(project.id, t.repo, t.branch);
          toast(pushed(t.branch, name));
        } catch (e) {
          toast(notSynced("push", e as Error, name));
        }
      }
    },
    onSettled: () => queries.invalidateQueries({ queryKey: [...keys.repos, project.id] }),
  });
  if (targets.length === 0) return null;
  const what = targets
    .map((t) => `${t.branch} in ${repoName(project, t.repo)}${t.fresh ? " (new on origin)" : ""}`)
    .join(", ");
  // As the repo page's Push (the CEO, 2026-12-10): the commits to push over all its branches. A
  // branch new on origin has no count: alone, the chip is just ↑, and the name says so.
  const commits = targets.reduce((n, t) => n + t.ahead, 0);
  const fresh = targets.filter((t) => t.fresh).length;
  return (
    <Tip text={`Push to origin: ${what}`}>
      <CountButton
        label={targets.length === 1 ? "Push branch" : "Push branches"}
        chip={`↑${commits > 0 ? commits : ""}`}
        spoken={[
          commits > 0 && plural(commits, "commit"),
          fresh > 0 && plural(fresh, "new branch", "new branches"),
        ]
          .filter(Boolean)
          .join(", ")}
        busy={push.isPending}
        onClick={() => push.mutate(targets)}
        className="shrink-0"
      />
    </Tip>
  );
}

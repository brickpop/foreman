import * as Menu from "@radix-ui/react-dropdown-menu";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { type ReactNode, useRef, useState } from "react";
import { type Project, type Repo, useClient } from "../../api/client";
import { renameHint } from "../../app/addProject";
import {
  agentBranch,
  byName,
  nameRefusal,
  plural,
  projectName,
  repoName,
  repoNameRefusal,
  repoTitle,
  slug,
} from "../../app/model";
import { keys, useDeployments, useRepos } from "../../app/queries";
import { unavailable } from "../../app/rail";
import { AddRepo } from "../../components/AddRepo";
import { BranchCleanup } from "../../components/BranchCleanup";
import { FolderBrowser, useFolderBrowser } from "../../components/FolderBrowser";
import { MoreIcon } from "../../components/icons";
import { Confirm, Modal } from "../../components/Overlays";
import { FetchAll, upstreamWords } from "../../components/RepoSync";
import { Select } from "../../components/Select";
import { useToast } from "../../components/Toasts";
import { AddCard, Button, Card, cover, Field, Loading, ServerError } from "../../components/ui";
import { BarActions } from "../Project";
import { useProject } from "./useProject";

// A project's Repos section (wiki/product/features/repos.md): a card per
// code repo, wherever it is on disk, each opening its own page (Repo), with
// what keeps agents from using it; then its HQ. Added, created, renamed,
// removed and given their default branch here, from each card's menu (three
// dots); renaming and removing wait until no team is deployed. A repo agents
// can't use (not on this machine yet, after Bring here) is cloned or located
// from its card, or all of them cloned at once. Each repo shows by its name
// (repoName); its id is made from that name.

type Changing = {
  what: "default" | "rename" | "locate" | "remove";
  repo: string; // its id
};

export function Repos() {
  const project = useProject();
  const client = useClient();
  const queries = useQueryClient();
  const toast = useToast();
  // The branches, and the HQ, from the repos read.
  const read = useRepos(project.id);
  const deployed = (useDeployments().data ?? []).some((d) => d.projectId === project.id);
  const [adding, setAdding] = useState(false);
  const [changing, setChanging] = useState<Changing>();
  const close = () => setChanging(undefined);
  const change = useMutation({
    mutationFn: (run: () => Promise<Project>) => run(),
    onSuccess: () => queries.invalidateQueries({ queryKey: keys.projects }),
    onError: (e: Error) =>
      toast({ title: "Repos not changed", body: e.message, color: "var(--err)" }),
  });
  const clone = useCloneMissing(project);
  // The repos agents can't use; cloning fixes those whose record keeps a remote.
  const missing = project.repos.filter((r) => r.problem);
  const cloneable = byName(missing).filter((r) => r.remote);
  const readOf = (id: string) => read.data?.find((r) => r.id === id);
  const hq = read.data?.find((r) => r.hq);
  const open = (what: Changing["what"], repo: string) => setChanging({ what, repo });
  const target = project.repos.find((r) => r.id === changing?.repo);
  const shown = changing ? repoName(project, changing.repo) : "";
  return (
    <div className="mx-auto flex w-full max-w-[920px] flex-col gap-4 px-6 pt-6 pb-12">
      {/* In the project's bar, at its right end (the CEO, 2026-11-29). */}
      <BarActions>
        {read.data && <FetchAll project={project} repos={read.data} />}
        {project.repos.length > 0 && <BranchCleanup project={project.id} />}
      </BarActions>
      {project.repos.length === 0 && (
        <p className="m-0 text-[13.5px] text-tx3">
          No code repo: agents work in the project's wiki only. Add one for them to write code.
        </p>
      )}
      {missing.length > 0 && (
        <div className="flex flex-wrap items-center gap-3">
          <span className="min-w-0 flex-1 text-[13.5px] text-tx2">
            {unavailable(missing.length)} here: clone or locate{" "}
            {missing.length === 1 ? "it" : "each"} for agents to use it.
          </span>
          {cloneable.length > 1 && (
            <Button
              variant="small"
              busy={clone.running}
              onClick={() => clone.run(cloneable.map((r) => r.id))}
            >
              Clone all {cloneable.length}
            </Button>
          )}
        </div>
      )}
      <div className="grid grid-cols-[repeat(auto-fill,minmax(260px,1fr))] gap-3">
        {byName(project.repos).map((r) => (
          <RepoCard
            key={r.id}
            project={project}
            repo={r}
            read={readOf(r.id)}
            deployed={deployed}
            cloning={clone.cloning === r.id}
            failure={clone.failed[r.id]}
            busy={clone.running}
            onClone={() => clone.run([r.id])}
            onChange={open}
          />
        ))}
        {read.isPending && <Loading rows={2} />}
        {hq && (
          <Frame
            project={project.id}
            id={hq.id}
            title={repoName(project, hq.id)}
            tooltip={repoTitle(project, hq.id)}
          >
            <span className={place}>{project.path}</span>
            {hq.origin && <span className={place}>{hq.origin}</span>}
            <span className="text-[12.5px] text-tx4">project.toml and the wiki</span>
            <span className="text-[12.5px] text-tx3">
              {count(hq)}
              {standing(hq)}
            </span>
          </Frame>
        )}
        {/* Adding is the grid's last card (the CEO, 2026-11-29). */}
        <AddCard onClick={() => setAdding(true)}>
          <span className="font-semibold text-tx2">+ Add a repo</span>
          <span>Clone one, or pick a folder.</span>
        </AddCard>
      </div>
      {read.isError && <p className="m-0 text-[13px] text-err">{read.error.message}</p>}
      <Modal
        open={adding}
        onClose={() => setAdding(false)}
        title={`Add a repo to ${projectName([project], project.id)}`}
      >
        {adding && <AddRepo project={project} onAdded={() => setAdding(false)} />}
      </Modal>
      <Modal
        open={changing?.what === "default"}
        onClose={close}
        title={`Default branch of ${shown}`}
      >
        {target && (
          <div className="flex flex-col gap-3">
            <p className="m-0 text-[13.5px] text-tx2">
              Its agents start from it, and its merges go to it unless the lead names another
              branch. Open merge requests keep the branch they go into.
            </p>
            <Select
              label={`Default branch of ${shown}`}
              value={target.defaultBranch}
              mono
              className="self-start"
              options={(readOf(target.id)?.branches ?? [])
                .filter((b) => !agentBranch(b.name))
                .map((b) => ({ value: b.name, label: b.name }))}
              onChange={(branch) =>
                branch !== target.defaultBranch &&
                change.mutate(() => client.home.setRepoDefault(project.id, target.id, branch), {
                  onSuccess: close,
                })
              }
            />
          </div>
        )}
      </Modal>
      <Modal open={changing?.what === "rename"} onClose={close} title={`Rename ${shown}`}>
        {changing?.what === "rename" && (
          <Rename project={project} repo={changing.repo} onClose={close} />
        )}
      </Modal>
      <Modal open={changing?.what === "locate"} onClose={close} title={`Locate ${shown}`}>
        <div className="flex flex-col gap-3">
          <p className="m-0 text-[13.5px] text-tx2">
            Pick its folder now. It must be the same repo: Foreman checks they share a commit.
          </p>
          {changing?.what === "locate" && (
            <Locate
              project={project}
              repo={changing.repo}
              pending={change.isPending}
              onPick={(path) =>
                change.mutate(() => client.home.locateRepo(project.id, changing.repo, path), {
                  onSuccess: close,
                })
              }
            />
          )}
        </div>
      </Modal>
      <Confirm
        open={changing?.what === "remove"}
        title={`Remove ${shown} from ${projectName([project], project.id)}?`}
        body="Its folder and its branches stay where they are; agents' worktrees of it go. Add it again any time."
        action="Remove"
        onConfirm={() =>
          changing && change.mutate(() => client.home.removeRepo(project.id, changing.repo))
        }
        onClose={close}
      />
    </div>
  );
}

/** Clones repos not on this machine from the remotes their records keep, one
 * after the other (the server takes one clone at a time anyway): a failure
 * stays on its card and the rest go on. One toast names those cloned. */
function useCloneMissing(project: Project) {
  const client = useClient();
  const queries = useQueryClient();
  const toast = useToast();
  const [cloning, setCloning] = useState<string>();
  const [failed, setFailed] = useState<Record<string, string>>({});
  const run = async (ids: string[]) => {
    setFailed((was) => Object.fromEntries(Object.entries(was).filter(([id]) => !ids.includes(id))));
    const cloned: string[] = [];
    for (const id of ids) {
      setCloning(id);
      try {
        await client.home.cloneMissingRepo(project.id, id);
        cloned.push(repoName(project, id));
      } catch (e) {
        setFailed((was) => ({ ...was, [id]: (e as Error).message }));
      }
    }
    setCloning(undefined);
    if (cloned.length === 0) return;
    queries.invalidateQueries({ queryKey: keys.projects });
    toast({
      title: `${plural(cloned.length, "repo")} cloned`,
      body: cloned.join(", "),
      color: "var(--ok)",
    });
  };
  return { run, cloning, running: cloning !== undefined, failed };
}

/** Locate's browser: its button takes the folder shown, once it is a git repo
 * and not another of the project's repos. */
function Locate({
  project,
  repo,
  pending,
  onPick,
}: {
  project: Project;
  repo: string;
  pending: boolean;
  onPick: (path: string) => void;
}) {
  const browser = useFolderBrowser(project.id);
  const f = browser.folder;
  const other = f?.added && f.added !== repo ? f.added : undefined;
  return (
    <div className="flex flex-col gap-3">
      <FolderBrowser browser={browser} />
      <div className="flex items-center justify-end gap-3">
        {f && !f.repo && <span className="text-[12.5px] text-tx4">Open the repo's folder.</span>}
        {other && (
          <span className="text-[12.5px] text-tx4">
            That's {repoName(project, other)}'s folder.
          </span>
        )}
        <Button
          variant="primary"
          disabled={!f?.repo || !!other || pending}
          onClick={() => f && onPick(f.path)}
        >
          Locate here
        </Button>
      </div>
    </div>
  );
}

const count = (r: Repo) =>
  `${r.branches.length} ${r.branches.length === 1 ? "branch" : "branches"}`;

/** How a repo's default branch stands with origin's, as last fetched: " · 3 to pull". */
const standing = (r: Repo) => {
  const words = upstreamWords(r.branches.find((b) => b.name === r.defaultBranch)?.upstream);
  return words && ` · ${words}`;
};

/** Where a repo is, on a card: its path, then its origin's URL under it. */
const place = "font-mono text-[12px] break-all text-tx4";

/** A code repo's card: its name, its folder, its origin's URL, its default
 * branch and branch count, or what keeps agents from using it, with the
 * ways out: Clone it (when its record keeps a remote) and Locate it. */
function RepoCard({
  project,
  repo: r,
  read,
  deployed,
  cloning,
  failure,
  busy,
  onClone,
  onChange,
}: {
  project: Project;
  repo: Project["repos"][number];
  read?: Repo;
  deployed: boolean;
  cloning: boolean; // this one is being cloned
  failure?: string; // why its last clone failed
  busy: boolean; // a clone runs, this one's or another's
  onClone: () => void;
  onChange: (what: Changing["what"], repo: string) => void;
}) {
  const has = (branch: string) => !read || read.branches.some((b) => b.name === branch);
  const shown = repoName(project, r.id);
  return (
    <Frame
      project={project.id}
      id={r.id}
      title={shown}
      tooltip={repoTitle(project, r.id)}
      opens={!r.problem}
      menu={
        <RepoMenu
          repo={r.id}
          shown={shown}
          problem={!!r.problem}
          deployed={deployed}
          onChange={onChange}
        />
      }
    >
      {/* A repo not on this machine yet has no path here: where it clones from instead. */}
      <span className={place}>{r.path || r.remote}</span>
      {read?.origin && <span className={place}>{read.origin}</span>}
      {r.problem ? (
        <>
          <span className="text-[13px] text-err">{r.problem}</span>
          <span className="flex flex-wrap gap-2 pt-1">
            {r.remote && (
              <Button variant="small" busy={cloning} disabled={busy} onClick={onClone}>
                Clone it
              </Button>
            )}
            <Button variant="small" disabled={busy} onClick={() => onChange("locate", r.id)}>
              Locate it
            </Button>
          </span>
          {failure && (
            <span role="alert" className="text-[13px] break-words text-err">
              {failure}
            </span>
          )}
        </>
      ) : (
        <span className="text-[12.5px] text-tx3">
          <span className="font-mono">{r.defaultBranch}</span> (default)
          {read && ` · ${count(read)}${standing(read)}`}
        </span>
      )}
      {!has(r.defaultBranch) && (
        <span className="text-[13px] text-err">
          No branch {r.defaultBranch}: pick its default branch, or agents can't start.
        </span>
      )}
    </Frame>
  );
}

/** A card, all of it opening the repo's page (unless it can't be read); its
 * menu sits above that link. */
function Frame({
  project,
  id,
  title,
  tooltip,
  opens = true,
  menu,
  children,
}: {
  project: string;
  id: string;
  title: string;
  tooltip: string;
  opens?: boolean;
  menu?: ReactNode;
  children: ReactNode;
}) {
  return (
    <Card
      opens={opens}
      head={
        <>
          {opens ? (
            <Link
              to="/projects/$project/repos/$repo"
              params={{ project, repo: id }}
              title={tooltip}
              className={`min-w-0 flex-1 truncate text-[15px] font-semibold text-tx ${cover}`}
            >
              {title}
            </Link>
          ) : (
            <span
              title={tooltip}
              className="min-w-0 flex-1 truncate text-[15px] font-semibold text-tx"
            >
              {title}
            </span>
          )}
          {menu && <span className="relative z-10">{menu}</span>}
        </>
      }
    >
      <div className="flex flex-col gap-1.5">{children}</div>
    </Card>
  );
}

/** The Rename form: one Name, prefilled with how the repo shows, the id it makes live under
 * it, and its refusals under it: those the form can tell as the words are typed
 * (repoNameRefusal), the server's after Rename, until the words change. Any other error shows
 * over the buttons, and Rename stays on to try again. An unchanged name just closes. */
function Rename({
  project,
  repo,
  onClose,
}: {
  project: Project;
  repo: string;
  onClose: () => void;
}) {
  const client = useClient();
  const queries = useQueryClient();
  const shown = repoName(project, repo);
  const [value, setValue] = useState(shown);
  const name = useRef<HTMLInputElement>(null);
  const rename = useMutation({
    mutationFn: (words: string) => client.home.renameRepo(project.id, repo, words),
    onSuccess: () => {
      queries.invalidateQueries({ queryKey: keys.projects });
      onClose();
    },
    // Rename turns off on a refusal of the name: the field keeps the focus, never the page.
    onError: () => name.current?.focus(),
  });
  // Unchanged words just close: no refusal, even for two older repos that read the same.
  const unchanged = value.trim() === shown;
  const refusal = unchanged
    ? undefined
    : (repoNameRefusal(project, value, repo) ?? nameRefusal(rename.error));
  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (unchanged) onClose();
        else if (slug(value) && !refusal && !rename.isPending) rename.mutate(value.trim());
      }}
    >
      <Field label="Name" hint={renameHint(repo, value, shown)} refusal={refusal}>
        {(input) => (
          <input
            {...input}
            ref={name}
            value={value}
            onChange={(e) => {
              setValue(e.target.value);
              if (rename.isError) rename.reset();
            }}
            maxLength={80}
            spellCheck={false}
            // biome-ignore lint/a11y/noAutofocus: opened by Rename, to type the name
            autoFocus
            className="rounded-lg border border-line2 bg-term px-3 py-2 text-[13.5px] text-tx"
          />
        )}
      </Field>
      {!refusal && <ServerError error={rename.error} />}
      <div className="flex justify-end gap-2">
        <Button onClick={onClose}>Cancel</Button>
        <Button
          type="submit"
          variant="primary"
          disabled={!slug(value) || !!refusal || rename.isPending}
        >
          Rename
        </Button>
      </div>
    </form>
  );
}

const item =
  "cursor-pointer rounded px-2 py-1 text-[13px] text-tx2 outline-none data-[highlighted]:bg-hover data-[disabled]:cursor-default data-[disabled]:text-tx4";

function RepoMenu({
  repo,
  shown,
  problem,
  deployed,
  onChange,
}: {
  repo: string;
  shown: string;
  problem: boolean;
  deployed: boolean;
  onChange: (what: Changing["what"], repo: string) => void;
}) {
  return (
    <Menu.Root>
      <Menu.Trigger
        aria-label={`Change ${shown}`}
        className="grid size-7 place-items-center rounded-md text-tx3 hover:bg-hover hover:text-tx data-[state=open]:bg-hover"
      >
        <MoreIcon />
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Content
          align="end"
          sideOffset={4}
          className="z-50 flex min-w-44 flex-col rounded-lg border border-line2 bg-panel p-1 shadow-overlay"
        >
          {!problem && (
            <Menu.Item className={item} onSelect={() => onChange("default", repo)}>
              Default branch…
            </Menu.Item>
          )}
          <Menu.Item className={item} disabled={deployed} onSelect={() => onChange("rename", repo)}>
            Rename…
          </Menu.Item>
          <Menu.Item className={item} disabled={deployed} onSelect={() => onChange("remove", repo)}>
            Remove…
          </Menu.Item>
          {deployed && (
            <Menu.Label className="max-w-56 px-2 py-1 text-[11.5px] text-tx4">
              Stop the team on this project first to rename or remove it.
            </Menu.Label>
          )}
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  );
}

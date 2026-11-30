import * as Menu from "@radix-ui/react-dropdown-menu";
import { Link } from "@tanstack/react-router";
import { useEffect } from "react";
import { ApiError, type Instance } from "../../api/client";
import { FilesInbox, FilesShared } from "../../api/types/home";
import { repoName } from "../../app/model";
import {
  shellCopied,
  useDesktop,
  useOpenFolder,
  useOpenTerminal,
  useRepos,
  useSettings,
  useShellCommand,
} from "../../app/queries";
import { branchesOf, worktreeRows } from "../../app/repos";
import { activelyWorking, containerRuns, hasSession, shellRefusal } from "../../app/sessions";
import { Chevron, CopyIcon } from "../../components/icons";
import { RepoName } from "../../components/RepoName";
import { useToast } from "../../components/Toasts";
import { CopyButton } from "../../components/ui";
import { useProject } from "./useProject";

// The Session header's agent parts (wiki/product/features/sessions.md#header): the
// shown agent's branch, which a click copies; Agent shell; its worktrees, each a menu item
// with a submenu to open it in a terminal or the file manager or show its branch; and the
// project's folders.

/** The shown agent's branch, as mono text with the copy icon on its right: a click
 * copies it. One per branch, should its repos ever be on different ones. */
export function AgentBranch({ shown }: { shown: Instance }) {
  const repos = useRepos(shown.id.split("@")[1]);
  const branches = branchesOf(repos.data ?? [], shown.agentId);
  // A worktree is made when its agent starts: one not seen yet is looked for
  // again as the agent's status moves (git actions refresh the rest).
  // biome-ignore lint/correctness/useExhaustiveDependencies: on a status change only
  useEffect(() => {
    if (branches.length === 0 && hasSession(shown.status) && repos.isSuccess) repos.refetch();
  }, [shown.status]);
  if (branches.length === 0) return null;
  return (
    <span className="flex min-w-0 items-center gap-1.5">
      <span className="text-tx4">·</span>
      {branches.map((b) => (
        <CopyButton
          key={b}
          text={() => b}
          label={`Copy the branch name ${b}`}
          // shrink!: a long branch truncates rather than pushing the menus out,
          // keeping its icon and a few letters.
          className="min-w-20 shrink! gap-1.5 px-1.5 py-0.5 font-mono text-[12px]"
        >
          <span className="truncate">{b}</span>
        </CopyButton>
      ))}
    </span>
  );
}

const trigger =
  "inline-flex shrink-0 items-center gap-1 rounded-md border border-line2 px-2 py-0.5 text-[12px] text-tx3 outline-none hover:bg-hover hover:text-tx focus-visible:outline-2 focus-visible:outline-acc data-[state=open]:bg-hover data-[state=open]:text-tx";
const panel = "z-50 rounded-lg border border-line2 bg-panel p-1.5 shadow-overlay";
const item =
  "flex cursor-pointer items-center rounded px-2 py-1 text-[13px] text-tx2 outline-none data-[highlighted]:bg-hover data-[highlighted]:text-tx";

/** The header's controls at its right end: the shown agent's, then Project folders ▾. */
export function HeaderActions({ shown, name }: { shown?: Instance; name: string }) {
  return (
    <span className="ml-auto flex shrink-0 items-center gap-1.5">
      {shown && <AgentActions key={shown.id} shown={shown} name={name} />}
      <FilesMenu />
    </span>
  );
}

/** The shown agent's controls: Agent shell and Worktrees ▾, as one element keyed by the
 * agent, so a switch starts both afresh. Siblings never share a key: React keeps a stale copy
 * of each at every switch. */
function AgentActions({ shown, name }: { shown: Instance; name: string }) {
  return (
    <>
      <AgentShell shown={shown} name={name} />
      <WorktreesMenu shown={shown} name={name} />
    </>
  );
}

/** Worktrees ▾: a menu item per repo where the shown agent has a branch checked out, its
 * branch being the header's (AgentBranch); each opens a submenu of what to do with it.
 * Radix's menu gives the keys: ↑/↓ between repos, → or Enter into one, ← back out. */
function WorktreesMenu({ shown, name }: { shown: Instance; name: string }) {
  const project = useProject();
  const repos = useRepos(project.id);
  const rows = worktreeRows(repos.data ?? [], shown.agentId);
  const { canOpen, canTerminal } = useDesktop();
  const folder = useOpenFolder();
  const terminal = useOpenTerminal();
  return (
    <Menu.Root modal={false}>
      <Menu.Trigger className={trigger}>
        Worktrees
        <Chevron open />
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Content
          align="end"
          sideOffset={4}
          aria-label={`${name}'s worktrees`}
          className={`${panel} flex min-w-44 max-w-[calc(100vw-32px)] flex-col`}
        >
          {rows.length === 0 ? (
            <p className="m-0 px-2 py-1 text-[13px] text-tx3">No branch checked out yet</p>
          ) : (
            rows.map((w) => {
              const repo = repoName(project, w.repo);
              return (
                <Menu.Sub key={w.repo}>
                  <Menu.SubTrigger className={`${item} gap-3 data-[state=open]:bg-hover`}>
                    <RepoName project={project.id} id={w.repo} className="flex-1 text-tx" />
                    <Chevron open={false} />
                  </Menu.SubTrigger>
                  <Menu.Portal>
                    <Menu.SubContent
                      sideOffset={6}
                      aria-label={repo}
                      className={`${panel} flex min-w-40 flex-col`}
                    >
                      {canTerminal && (
                        <Menu.Item
                          onSelect={() => terminal.mutate({ instance: shown.id, repo: w.repo })}
                          className={item}
                        >
                          Open in terminal
                        </Menu.Item>
                      )}
                      {canOpen && (
                        <Menu.Item
                          onSelect={() => folder.mutate({ instance: shown.id, repo: w.repo })}
                          className={item}
                        >
                          Open folder
                        </Menu.Item>
                      )}
                      <Menu.Item asChild className={`${item} !text-tx2`}>
                        <Link
                          to="/projects/$project/repos/$repo"
                          params={{ project: project.id, repo: w.repo }}
                          search={{ branch: w.branch }}
                          title={`${repo} on ${w.branch}`}
                        >
                          Show git branch
                        </Link>
                      </Menu.Item>
                    </Menu.SubContent>
                  </Menu.Portal>
                </Menu.Sub>
              );
            })
          )}
          {(canTerminal || canOpen) && rows.length > 0 && activelyWorking(shown.status) && (
            // Either action opens the agent's live worktree, where a shell can run what the
            // agent planted (the CEO, 2026-11-28): said, in short, not blocked (Dessy); only
            // while the agent works there. As wide as the items (w-0 min-w-full): it wraps,
            // never widens the menu.
            <p className="m-0 mt-1.5 w-0 min-w-full border-t border-line px-2 pt-1.5 text-[12px] text-tx3">
              Live worktrees: the agent is actively working on them.
            </p>
          )}
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  );
}

/** [Agent shell], left of Worktrees ▾ (the CEO, 2026-11-28; named so 2026-11-30): copies the command for a
 * shell inside the agent's container, in its sandbox, for the CEO to paste in their own
 * terminal. Only on Podman, while the container runs. */
function AgentShell({ shown, name }: { shown: Instance; name: string }) {
  const podman = useSettings().data?.settings.engine === "podman";
  if (!podman || !containerRuns(shown.status)) return null;
  return <CopyShell instance={shown.id} name={name} />;
}

/** The button itself: mounted only while the container runs, it reads the command
 * at once, so the click copies inside itself; a toast says how it went. */
function CopyShell({ instance, name }: { instance: string; name: string }) {
  const command = useShellCommand(instance);
  const toast = useToast();
  const copy = async () => {
    try {
      // Read already, the copy starts inside the click; else (not read yet, or refused
      // before) it reads it again, and a refusal now is the one the toast says.
      const text =
        (command.isError ? undefined : command.data) ??
        (await command.refetch({ throwOnError: true })).data ??
        "";
      await navigator.clipboard.writeText(text);
      toast({ ...shellCopied, color: "var(--ok)" });
    } catch (e) {
      const err = e as Error;
      toast({
        title: "No shell command copied",
        body: shellRefusal(err instanceof ApiError ? err.code : "", err.message, name),
        color: "var(--err)",
      });
    }
  };
  return (
    <button
      type="button"
      onClick={copy}
      aria-label={`Agent shell: copy the command for a shell in ${name}'s container`}
      className={trigger}
    >
      Agent shell
      <CopyIcon />
    </button>
  );
}

/** Project folders ▾: the project's file folders, the CEO's File inbox first, opened on the
 * desktop. Only where Foreman's machine can open folders. */
function FilesMenu() {
  const project = useProject();
  const { canOpen } = useDesktop();
  const open = useOpenFolder();
  if (!canOpen) return null;
  return (
    <Menu.Root modal={false}>
      <Menu.Trigger className={trigger}>
        Project folders
        <Chevron open />
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Content align="end" sideOffset={4} className={`${panel} flex min-w-44 flex-col`}>
          {(
            [
              [FilesInbox, "File inbox"],
              [FilesShared, "Shared files"],
            ] as const
          ).map(([folder, label]) => (
            <Menu.Item
              key={folder}
              onSelect={() => open.mutate({ project: project.id, folder })}
              title={`Open on the desktop: ${project.files}/${folder}`}
              className={item}
            >
              {label}
            </Menu.Item>
          ))}
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  );
}

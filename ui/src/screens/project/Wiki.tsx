import { useNavigate, useRouterState, useSearch } from "@tanstack/react-router";
import { useEffect, useRef } from "react";
import { useEntry, useMissing, useProjectHQ, useTick } from "../../app/queries";
import { isCardPath } from "../../app/topics";
import { useToast } from "../../components/Toasts";
import { Panel } from "../../components/ui";
import { WikiArticle } from "../../components/WikiArticle";
import { ScaffoldNotice, WikiSetup } from "../../components/WikiSetup";
import { CardComments } from "./CardComments";
import { useProject } from "./useProject";

// A project's Wiki section: a reader for its wiki (wiki/product/features/wiki-reader.md),
// the project's description at its head; its file tree is in the side panel (WikiFiles).

export function Wiki() {
  const { id: project, config } = useProject();
  const { entry } = useSearch({ from: "/projects/$project/wiki" });
  const repo = useProjectHQ(project);
  const navigate = useNavigate();
  const toast = useToast();
  const lacking = useMissing(project).data ?? [];
  const path = entry ?? "index.md";
  const current = useEntry(project, path);
  const tick = useTick(project, (e) =>
    toast({ title: path, body: e.message, color: "var(--err)" }),
  );
  // At its anchor, when a link names one: the URL's #, as a repo's file has it.
  const open = (p: string, anchor = "", replace = false) =>
    navigate({
      to: "/projects/$project/wiki",
      params: { project },
      search: { entry: p },
      hash: anchor || undefined,
      replace,
    });
  const hash = useRouterState({ select: (s) => s.location.hash });
  const loaded = current.data !== undefined;
  // Opening an entry, from anywhere, shows its top; the tree (the side panel) keeps
  // its place. Under 760px the page scrolls as one.
  const article = useRef<HTMLDivElement>(null);
  const top = useRef<HTMLDivElement>(null);
  // biome-ignore lint/correctness/useExhaustiveDependencies: on every entry shown
  useEffect(() => {
    article.current?.scrollTo({ top: 0 });
    // Whichever box scrolls the page (the project's, under 760px).
    top.current?.scrollIntoView({ block: "start" });
  }, [path]);
  // Then to the heading the link named (the CEO's card, wiki-links-polish), once it is drawn;
  // not again when the entry reloads (a tick), which would move what the CEO reads.
  // biome-ignore lint/correctness/useExhaustiveDependencies: on every entry shown, too
  useEffect(() => {
    if (hash && loaded) document.getElementById(hash)?.scrollIntoView();
  }, [path, hash, loaded]);
  // An unknown path falls back to index.md, replacing it so Back doesn't return to it.
  const missing = current.isError && path !== "index.md";
  // biome-ignore lint/correctness/useExhaustiveDependencies: only when the entry turns out missing
  useEffect(() => {
    if (missing) open("index.md", "", true);
  }, [missing]);
  // Without its files there is no wiki to read: the tree is irrelevant.
  if (lacking.some((m) => m.required))
    return (
      <div className="px-6 pt-6">
        <WikiSetup project={project} missing={lacking} />
      </div>
    );
  return (
    <div
      ref={top}
      className="flex h-full min-h-[420px] flex-col gap-4 px-6 pt-6 pb-6 max-[760px]:h-auto max-[760px]:pb-12"
    >
      {config.description && (
        <p className="m-0 max-w-[780px] text-[15px] text-tx3">{config.description}</p>
      )}
      {lacking.length > 0 && <ScaffoldNotice project={project} missing={lacking} />}
      {/* A comfortable measure for reading, whatever the window's width. */}
      {/* The scroller is a block: a flex column of its height would shrink
            the panel to fit, clipping the entry instead of scrolling it. */}
      <div
        ref={article}
        className="relative min-h-0 min-w-0 flex-1 overflow-auto max-[760px]:overflow-visible"
      >
        {/* A card's comments: beside the entry from 1280px (320px wide), under it narrower. */}
        <div className="flex flex-col gap-6 min-[1280px]:flex-row min-[1280px]:items-start">
          <div className="flex max-w-[820px] min-w-0 flex-1 flex-col gap-2.5 pb-6">
            {/* The entry's path, in view while it scrolls, as a repo's file's is. */}
            <div className="sticky top-0 z-10 bg-bg pb-1">
              {/* Where the wiki lives, in the tooltip: the path is what tells entries apart. */}
              <span
                className="block truncate font-mono text-[12.5px] text-tx2"
                title={`${repo}/${path}`}
              >
                {path}
              </span>
            </div>
            {current.data && (
              <Panel className="px-6 py-5">
                <WikiArticle
                  project={project}
                  entry={current.data}
                  onOpen={open}
                  onTick={(line, done) =>
                    tick.mutate({ path, line, done, version: current.data.version })
                  }
                />
              </Panel>
            )}
          </div>
          {isCardPath(path) && (
            <div className="max-w-[820px] pb-6 min-[1280px]:w-[320px] min-[1280px]:shrink-0">
              <CardComments key={path} path={path} />
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

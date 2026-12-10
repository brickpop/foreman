import { Link, useRouterState } from "@tanstack/react-router";
import { Fragment, type KeyboardEvent, useEffect, useRef, useState } from "react";
import type { Topic } from "../../api/client";
import { ago } from "../../app/model";
import { useStoppedDeployments } from "../../app/queries";
import { isNewTabClick } from "../../app/sidePanel";
import { sentence } from "../../app/text";
import {
  authorName,
  cardGone,
  foldSection,
  isCardGone,
  lastPreview,
  openAtFirst,
  sectionFirst,
  topicMatches,
  topicSections,
  waitingOn,
} from "../../app/topics";
import { BackIcon, Chevron, PlusIcon } from "../../components/icons";
import { DividerTitle, Loading, RowDot, ShowMore, Tip } from "../../components/ui";
import { NewTopicDialog } from "./NewTopicDialog";
import { holdPreview, useTopicsList } from "./useTopicsList";

// Topics' side panel (wiki/product/features/topics.md#the-list): the project's topics by section,
// filtered by a few words, with + for a new topic; or an earlier team's DMs, read-only.

export function TopicsPanel({ onPicked }: { onPicked: () => void }) {
  const [words, setWords] = useState("");
  const [creating, setCreating] = useState(false);
  const view = useTopicsList();
  return (
    <div className="flex min-h-0 flex-col">
      {/* No title row: the rail names the section, as the Inbox's panel starts. */}
      <div className="flex items-center gap-2 px-2">
        <input
          type="search"
          value={words}
          onChange={(e) => setWords(e.target.value)}
          placeholder="Filter topics"
          aria-label="Filter topics"
          className="h-7 min-w-0 flex-1 rounded-md border border-line2 bg-panel px-2.5 text-[13px] text-tx placeholder:text-tx4"
        />
        <NewTopicButton noTeam={view.noTeam?.line} onClick={() => setCreating(true)} />
      </div>
      {view.earlier ? (
        <EarlierTeam onPicked={onPicked} words={words} />
      ) : (
        <TopicList onPicked={onPicked} words={words} />
      )}
      {creating && <NewTopicDialog onClose={() => setCreating(false)} />}
    </div>
  );
}

/** + : a new topic. Without a team it stays focusable, off, its reason in its tooltip
 * (aria-disabled rather than disabled, so the pointer and the keyboard still reach the reason). */
function NewTopicButton({ noTeam, onClick }: { noTeam?: string; onClick: () => void }) {
  return (
    <Tip text={noTeam ?? "New topic"}>
      <button
        type="button"
        aria-label="New topic"
        aria-disabled={noTeam ? true : undefined}
        onClick={() => noTeam || onClick()}
        className={`grid size-7 shrink-0 place-items-center rounded-md border border-line2 text-tx3 outline-none focus-visible:outline-2 focus-visible:outline-focus ${noTeam ? "cursor-default opacity-45" : "cursor-pointer hover:text-tx"}`}
      >
        <PlusIcon size="size-4" />
      </button>
    </Tip>
  );
}

/** The list's sections, in order, with their titles. Each collapses under its heading (the CEO,
 * 2026-12-10). */
const sections = [
  ["topics", "Active topics"],
  ["direct", "Direct"],
  ["earlier", "Earlier"],
  ["archived", "Archived topics"],
] as const;

function TopicList({ onPicked, words }: { onPicked: () => void; words: string }) {
  const view = useTopicsList();
  // A topic just deleted (Topics.tsx): the Tab stop takes the keyboard, once the list has drawn
  // without it.
  const focusList = useRouterState({
    select: (s) => (s.location.state.focusList === true ? s.location.href : undefined),
  });
  // Once per deletion: tried again as the list draws anew, until the stop's row is there; never
  // after, so a post coming in later doesn't take the keyboard from where the CEO went.
  const focused = useRef<string>(undefined);
  // biome-ignore lint/correctness/useExhaustiveDependencies: again as the list draws anew
  useEffect(() => {
    if (!focusList || focused.current === focusList) return;
    const stop = list.current?.querySelector<HTMLElement>('[data-topic][tabindex="0"]');
    if (!stop) return;
    stop.focus();
    focused.current = focusList;
  }, [focusList, view.loading, view.topics]);
  // The sections Show more unfolded, until the list is left.
  const [unfolded, setUnfolded] = useState<ReadonlySet<string>>(new Set());
  // The sections open: as at first each time the list opens; the filter never changes it.
  const [opened, setOpened] = useState(openAtFirst);
  const toggle = (key: string) => {
    const next = new Set(opened);
    if (!next.delete(key)) next.add(key);
    setOpened(next);
  };
  const list = useRef<HTMLDivElement>(null);
  // The open topic keeps its place while new posts come in it: its newest post when it opened.
  const held = useRef<{ id: number; at: string }>(undefined);
  if (view.picked && held.current?.id !== view.picked.id)
    held.current = { id: view.picked.id, at: view.picked.activeAt };
  if (view.list.error)
    return (
      <p className="m-0 px-2 pt-3 text-[12.5px] text-err">
        {sentence(`Couldn't load topics: ${view.list.error.message}`)}{" "}
        <button type="button" className="underline" onClick={() => view.list.refetch()}>
          Try again
        </button>
      </p>
    );
  if (view.loading) return <Loading rows={4} />;
  const found = view.topics.filter((t) => topicMatches(t, view.title(t), words));
  const s = topicSections(found, view.cards, new Date(), view.picked ? held.current : undefined);
  const filtering = words.trim() !== "";
  const shown = view.pickedId ?? view.previewed?.id;
  // Collapsed, a section shows no rows, the topic open in the page included: its heading says when
  // one inside is unread. Open, a section that starts collapsed shows all its rows; one open at
  // first is folded to its first topics and those that must show (unread, waiting on an answer,
  // the one open), until Show more. While the filter holds words, every section is open and every
  // match shows: it finds them all.
  const keep = (t: Topic) => t.unread || t.waiting.length > 0 || t.id === shown;
  const parts = sections.map(([key, title]) => {
    const open = filtering || opened.has(key);
    return {
      key,
      title,
      open,
      topics: s[key],
      shown: !open
        ? []
        : openAtFirst.has(key) && !filtering && !unfolded.has(key)
          ? foldSection(s[key], sectionFirst, keep)
          : s[key],
    };
  });
  const all = parts.flatMap((p) => p.shown);
  // The one Tab stop: the topic shown, when its row is; else the first row.
  const stop = all.some((t) => t.id === shown) ? shown : all[0]?.id;
  const row = (t: Topic) => (
    <Row
      key={t.id}
      view={view}
      topic={t}
      current={view.pickedId === t.id ? "page" : view.previewed?.id === t.id ? "true" : undefined}
      stop={t.id === stop}
      onPicked={onPicked}
    />
  );
  // ↑/↓ across every section, round neither end; while none is picked the preview follows.
  const move = (e: KeyboardEvent) => {
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const items = [...(list.current?.querySelectorAll<HTMLElement>("[data-topic]") ?? [])];
    const next =
      items[
        items.indexOf(document.activeElement as HTMLElement) + (e.key === "ArrowDown" ? 1 : -1)
      ];
    if (!next) return;
    e.preventDefault();
    next.focus();
    if (view.pickedId === undefined) holdPreview(view.project.id, Number(next.dataset.topic));
  };
  // No topic yet: the page says so, once; the panel holds the filter row, and Earlier teams.
  if (view.topics.length === 0) return <EarlierTeams view={view} />;
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: the arrow keys of the rows inside
    <div ref={list} className="flex flex-col" onKeyDown={move}>
      {found.length === 0 && filtering && (
        <p className="m-0 px-2 pt-3 text-[12.5px] text-tx3">No topic matches "{words.trim()}".</p>
      )}
      {parts.map(
        (p) =>
          p.topics.length > 0 && (
            <Fragment key={p.key}>
              <SectionHeading
                count={p.topics.length}
                open={p.open}
                // While the filter holds words every section is open: nothing to toggle.
                onToggle={filtering ? undefined : () => toggle(p.key)}
                unread={!p.open && p.topics.some((t) => t.unread)}
              >
                {p.title}
              </SectionHeading>
              {p.key === "earlier" && p.open && (
                // The automatic delete, said where it matters
                // (wiki/product/features/topics.md#deleting-a-topic).
                <p className="m-0 px-2 pb-1 text-[12px] text-tx4">
                  A topic with no posts for 30 days is deleted on its own.
                </p>
              )}
              {p.shown.map(row)}
              {/* Shown while some topics of an open section are hidden. It unfolds the section until the list is left (the CEO, 2026-12-09). */}
              {p.open && p.shown.length < p.topics.length && (
                <ShowMore
                  onClick={() => {
                    setUnfolded(new Set(unfolded).add(p.key));
                    // The first topic it brought takes the focus, as the button goes.
                    const brought = p.topics.find((t) => !p.shown.includes(t));
                    requestAnimationFrame(() =>
                      list.current
                        ?.querySelector<HTMLElement>(`[data-topic="${brought?.id}"]`)
                        ?.focus(),
                    );
                  }}
                >
                  Show more
                </ShowMore>
              )}
            </Fragment>
          ),
      )}
      <EarlierTeams view={view} />
    </div>
  );
}

/** A topic's row: the unread dot on its left, its title and how long since its last post, then
 * that post or whom it waits on, muted. A card's id isn't repeated here (the filter
 * still finds it; the topic's bar shows it). It takes the list's view from its list rather than
 * reading it again: a row of its own would mount the list's queries once per row (the boards
 * refetched by each, when they failed). */
function Row({
  view,
  topic: t,
  current,
  stop,
  onPicked,
}: {
  view: ReturnType<typeof useTopicsList>;
  topic: Topic;
  /** Shown in the page: picked ("page", in the URL) or previewed ("true"). */
  current?: "page" | "true";
  stop: boolean;
  onPicked: () => void;
}) {
  const selected = current !== undefined;
  const team = t.deploymentId ?? view.team;
  const waiting = waitingOn(t, view.teams, team);
  // A picked row is --accSoft (the CEO, 2026-12-09): its text is --tx or --tx2 only (design-system.md).
  const muted = selected ? "text-tx2" : "text-tx4";
  // The second line: --accDim, one tone with no hue or amber in it (the CEO and Dessy,
  // 2026-12-09).
  const second = selected ? "text-tx2" : "text-accDim";
  return (
    <Link
      draggable={false}
      to="/projects/$project/topics"
      params={{ project: view.project.id }}
      search={{ topic: t.id, deployment: view.earlier }}
      aria-current={current}
      data-topic={t.id}
      // The whole title, as the Inbox's entries have it: cut past two lines.
      title={isCardGone(t) ? `${t.name} (${cardGone})` : view.title(t)}
      tabIndex={stop ? 0 : -1}
      onClick={(e) => isNewTabClick(e) || onPicked()}
      className={`group flex min-w-0 gap-2 rounded-md px-2 py-2 outline-none focus-visible:outline-2 focus-visible:outline-focus ${
        selected ? "bg-accSoft" : "hover:bg-accHover"
      }`}
    >
      <RowDot filled={t.unread} className="text-[13.5px]" />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex min-w-0 items-baseline gap-2">
          {/* --tx on every row, up to two lines (the CEO, 2026-12-09: accent titles distracted). */}
          <span className="line-clamp-2 min-w-0 flex-1 text-[13.5px] font-semibold text-tx [overflow-wrap:anywhere]">
            <TopicName topic={t} title={view.title(t)} selected={selected} />
          </span>
          {t.unread && <span className="sr-only">, unread</span>}
          <span
            // Unread: the time in --tx and bold.
            className={`shrink-0 text-[11.5px] ${t.unread ? "font-semibold text-tx" : muted}`}
          >
            {ago(t.activeAt)}
          </span>
        </span>
        <span className="flex min-w-0 items-center gap-2">
          {waiting.length > 0 ? (
            <span className={`min-w-0 flex-1 truncate text-[12px] ${second}`}>
              Waiting on {waiting.join(", ")}
            </span>
          ) : !t.last ? (
            <span className={`min-w-0 flex-1 truncate text-[12px] ${second}`}>No posts yet</span>
          ) : (
            <span className={`min-w-0 flex-1 truncate text-[12px] ${second}`}>
              <span className={selected ? "font-medium text-tx" : "font-medium"}>
                {authorName(view.teams, team, t.last.author)}
              </span>
              : {lastPreview(t.last)}
            </span>
          )}
        </span>
      </span>
    </Link>
  );
}

/** A section's heading, a divider with its count, which collapses and opens it (the CEO,
 * 2026-12-10). Collapsed with an unread topic inside, it shows the filled unread dot, said to
 * screen readers: a topic has no state of waiting on the CEO, so unread is the signal. No toggle
 * while the filter holds words, every section open then: its chevron stays, open and hidden from
 * screen readers, so the titles don't move (Dessy). */
function SectionHeading({
  count,
  open,
  onToggle,
  unread,
  children,
}: {
  count: number;
  open: boolean;
  onToggle?: () => void;
  unread: boolean;
  children: string;
}) {
  return (
    <DividerTitle count={count}>
      {onToggle ? (
        <button
          type="button"
          aria-expanded={open}
          onClick={onToggle}
          className="flex items-center gap-1 rounded-sm uppercase outline-none hover:text-tx focus-visible:outline-2 focus-visible:outline-focus"
        >
          <Chevron open={open} />
          {children}
          {unread && (
            <>
              <RowDot filled className="ml-1 text-[11px]" />
              <span className="sr-only">, unread</span>
            </>
          )}
        </button>
      ) : (
        <span className="flex items-center gap-1">
          <Chevron open />
          {children}
        </span>
      )}
    </DividerTitle>
  );
}

/** The stopped teams of the project, collapsed at first: each opens its DMs, read-only. */
function EarlierTeams({ view }: { view: ReturnType<typeof useTopicsList> }) {
  const [open, setOpen] = useState(openAtFirst.has("earlierTeams"));
  const stopped = (useStoppedDeployments().data ?? []).filter(
    (d) => d.projectId === view.project.id,
  );
  if (stopped.length === 0) return null;
  return (
    <>
      <SectionHeading
        count={stopped.length}
        open={open}
        onToggle={() => setOpen(!open)}
        unread={false}
      >
        Earlier teams
      </SectionHeading>
      {open &&
        stopped.map((d) => {
          const name = view.teams.find((t) => t.id === d.teamId)?.config.name ?? d.teamId;
          // Foreman's reason, when it stopped the team on its own; the CEO's Stop has none.
          const why = d.stopReason ? ` · by Foreman: ${d.stopReason}` : "";
          return (
            <Link
              draggable={false}
              key={d.id}
              to="/projects/$project/topics"
              params={{ project: view.project.id }}
              search={{ deployment: d.id }}
              title={`${name} · stopped ${ago(d.stoppedAt)}${why}`}
              className="flex min-w-0 flex-col rounded-md px-2 py-1.5 hover:bg-accHover"
            >
              <span className="truncate text-[13px] !text-tx2">{name}</span>
              <span className="truncate text-[11.5px] text-tx4">
                stopped {ago(d.stoppedAt)}
                {why && <span className="text-err">{why}</span>}
              </span>
            </Link>
          );
        })}
    </>
  );
}

/** An earlier team's DMs, under a way back to the project's topics. */
function EarlierTeam({ onPicked, words }: { onPicked: () => void; words: string }) {
  const view = useTopicsList();
  const stopped = (useStoppedDeployments().data ?? []).find((d) => d.id === view.earlier);
  const name = view.teams.find((t) => t.id === stopped?.teamId)?.config.name ?? view.earlier;
  const dms = view.topics.filter((t) => t.kind === "dm" && topicMatches(t, view.title(t), words));
  return (
    <div className="flex flex-col pt-2">
      <Link
        draggable={false}
        to="/projects/$project/topics"
        params={{ project: view.project.id }}
        className="flex h-7 items-center gap-1.5 rounded-md px-2 text-[13px] !text-tx3 outline-none hover:bg-accHover hover:!text-tx focus-visible:outline-2 focus-visible:outline-focus"
      >
        <BackIcon />
        Topics
      </Link>
      <DividerTitle count={dms.length}>{name}</DividerTitle>
      {view.list.isPending ? (
        <Loading rows={3} />
      ) : (
        dms.map((t, i) => (
          <Row
            key={t.id}
            view={view}
            topic={t}
            current={view.pickedId === t.id ? "page" : undefined}
            stop={view.pickedId === undefined ? i === 0 : view.pickedId === t.id}
            onPicked={onPicked}
          />
        ))
      )}
    </div>
  );
}

/** A row's title. A gone card's topic shows its slug, then " (card removed)", muted: --tx3, and
 * --tx2 on a picked or hovered row (Dessy, 2026-12-08); screen readers hear the same words. */
function TopicName({ topic, title, selected }: { topic: Topic; title: string; selected: boolean }) {
  if (!isCardGone(topic)) return title;
  return (
    <>
      {topic.name}
      <span className={`font-normal ${selected ? "text-tx2" : "text-tx3 group-hover:text-tx2"}`}>
        {" "}
        ({cardGone})
      </span>
    </>
  );
}

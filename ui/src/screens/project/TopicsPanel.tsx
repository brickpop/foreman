import { Link } from "@tanstack/react-router";
import { Fragment, type KeyboardEvent, useRef, useState } from "react";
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
  sectionFirst,
  topicMatches,
  topicSections,
  waitingOn,
} from "../../app/topics";
import { BackIcon } from "../../components/icons";
import { Button, DividerTitle, Loading, Tip } from "../../components/ui";
import { NewTopicDialog } from "./NewTopicDialog";
import { holdPreview, useTopicsList } from "./useTopicsList";

// Topics' side panel (wiki/product/features/topics.md#the-list): the project's topics by section,
// filtered by a few words, with New topic; or an earlier team's DMs, read-only.

export function TopicsPanel({ onPicked }: { onPicked: () => void }) {
  const view = useTopicsList();
  const [words, setWords] = useState("");
  const [creating, setCreating] = useState(false);
  return (
    <div className="flex min-h-0 flex-col">
      <div className="flex items-center gap-2 px-2 pb-2">
        <h2 className="m-0 flex-1 text-[13px] font-semibold">Topics</h2>
        {view.noTeam ? (
          // Off without a team, saying why: aria-disabled rather than disabled, so the pointer and
          // the keyboard still reach it, and its reason.
          <Tip text={view.noTeam.line}>
            <Button variant="small" aria-disabled="true" className="cursor-default opacity-45">
              New topic
            </Button>
          </Tip>
        ) : (
          <Button variant="small" onClick={() => setCreating(true)}>
            New topic
          </Button>
        )}
      </div>
      <input
        type="search"
        value={words}
        onChange={(e) => setWords(e.target.value)}
        placeholder="Find a topic"
        aria-label="Find a topic"
        className="mx-2 rounded-md border border-line2 bg-panel px-2.5 py-1 text-[13px] text-tx placeholder:text-tx4"
      />
      {view.earlier ? (
        <EarlierTeam onPicked={onPicked} words={words} />
      ) : (
        <TopicList onPicked={onPicked} words={words} />
      )}
      {creating && <NewTopicDialog onClose={() => setCreating(false)} />}
    </div>
  );
}

/** The list's sections, in order, with their titles. */
const sections = [
  ["topics", "Topics"],
  ["direct", "Direct"],
  ["earlier", "Earlier"],
] as const;

function TopicList({ onPicked, words }: { onPicked: () => void; words: string }) {
  const view = useTopicsList();
  // The sections Show more unfolded, until the list is left.
  const [unfolded, setUnfolded] = useState<ReadonlySet<string>>(new Set());
  const list = useRef<HTMLDivElement>(null);
  // The open topic keeps its place while new posts come in it: its newest post when it opened.
  const opened = useRef<{ id: number; at: string }>(undefined);
  if (view.picked && opened.current?.id !== view.picked.id)
    opened.current = { id: view.picked.id, at: view.picked.last.at };
  if (view.list.error)
    return (
      <p className="m-0 px-2 pt-3 text-[12.5px] text-err">
        {sentence(`Couldn't load topics: ${view.list.error.message}`)}{" "}
        <button type="button" className="underline" onClick={() => view.list.refetch()}>
          Try again
        </button>
      </p>
    );
  if (view.list.isPending) return <Loading rows={4} />;
  const found = view.topics.filter((t) => topicMatches(t, view.title(t), words));
  const s = topicSections(found, new Date(), view.picked ? opened.current : undefined);
  const shown = view.pickedId ?? view.previewed?.id;
  // Folded, a section shows its first topics and those that must show: unread, waiting on an
  // answer, the one open. While the filter holds words, every match shows: it finds them all.
  const keep = (t: Topic) => t.unread || t.waiting.length > 0 || t.id === shown;
  const parts = sections.map(([key, title]) => ({
    key,
    title,
    topics: s[key],
    shown:
      unfolded.has(key) || words.trim() ? s[key] : foldSection(s[key], sectionFirst[key], keep),
  }));
  const all = parts.flatMap((p) => p.shown);
  const stop = shown ?? all[0]?.id;
  const row = (t: Topic) => (
    <Row
      key={t.id}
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
  if (view.topics.length === 0)
    return (
      <div className="flex flex-col gap-1 px-2 pt-4">
        <p className="m-0 text-[13px] font-semibold text-tx">No topics yet</p>
        <p className="m-0 text-[12.5px] text-tx3">
          Your team's messages show here, one topic per card or subject.
        </p>
        <EarlierTeams />
      </div>
    );
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: the arrow keys of the rows inside
    <div ref={list} className="flex flex-col" onKeyDown={move}>
      {found.length === 0 && (
        <p className="m-0 px-2 pt-3 text-[12.5px] text-tx3">No topic matches "{words.trim()}".</p>
      )}
      {parts.map(
        (p) =>
          p.topics.length > 0 && (
            <Fragment key={p.key}>
              <DividerTitle count={p.topics.length}>{p.title}</DividerTitle>
              {p.shown.map(row)}
              {/* Shown while some topics are hidden. It unfolds the section until the list is left (the CEO, 2026-12-09). */}
              {p.shown.length < p.topics.length && (
                <button
                  type="button"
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
                  className="flex h-7 items-center rounded-md px-2 text-left text-[12.5px] text-tx3 outline-none hover:text-tx focus-visible:outline-2 focus-visible:outline-focus"
                >
                  Show more
                </button>
              )}
            </Fragment>
          ),
      )}
      <EarlierTeams />
    </div>
  );
}

/** A topic's row: the unread dot on its left, its title and how long since its last post, then
 * that post or whom it waits on, muted. A card's id isn't repeated here (the filter
 * still finds it; the topic's bar shows it). */
function Row({
  topic: t,
  current,
  stop,
  onPicked,
}: {
  topic: Topic;
  /** Shown in the page: picked ("page", in the URL) or previewed ("true"). */
  current?: "page" | "true";
  stop: boolean;
  onPicked: () => void;
}) {
  const view = useTopicsList();
  const selected = current !== undefined;
  const team = t.deploymentId ?? view.team;
  const waiting = waitingOn(t, view.teams, team);
  // A picked row is --accSoft (the CEO, 2026-12-09): its text is --tx or --tx2 only (design-system.md).
  const muted = selected ? "text-tx2" : "text-tx4";
  // The second line: muted, with no hue or amber in it, so only the dot is colour (Dessy,
  // 2026-12-09).
  const second = selected ? "text-tx2" : "text-tx3";
  return (
    <Link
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
      {/* By the title's first line: unread, a filled accent dot; read, the same dot as a ring (the
          CEO, 2026-12-09), so every row has its mark and every title starts at the same place. */}
      <span aria-hidden="true" className="flex h-[1lh] w-2 shrink-0 items-center text-[13.5px]">
        <span
          className={`size-2 rounded-full border-[1.5px] border-accTx ${t.unread ? "bg-accTx" : ""}`}
        />
      </span>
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
            {ago(t.last.at)}
          </span>
        </span>
        <span className="flex min-w-0 items-center gap-2">
          {waiting.length > 0 ? (
            <span className={`min-w-0 flex-1 truncate text-[12px] ${second}`}>
              Waiting on {waiting.join(", ")}
            </span>
          ) : (
            <span className={`min-w-0 flex-1 truncate text-[12px] ${second}`}>
              <span className={`font-medium ${selected ? "text-tx" : "text-tx2"}`}>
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

/** The stopped teams of the project, collapsed: each opens its DMs, read-only. */
function EarlierTeams() {
  const view = useTopicsList();
  const [open, setOpen] = useState(false);
  const stopped = (useStoppedDeployments().data ?? []).filter(
    (d) => d.projectId === view.project.id,
  );
  if (stopped.length === 0) return null;
  return (
    <>
      <DividerTitle count={stopped.length}>
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="rounded-sm uppercase outline-none hover:text-tx focus-visible:outline-2 focus-visible:outline-focus"
        >
          Earlier teams
        </button>
      </DividerTitle>
      {open &&
        stopped.map((d) => {
          const name = view.teams.find((t) => t.id === d.teamId)?.config.name ?? d.teamId;
          // Foreman's reason, when it stopped the team on its own; the CEO's Stop has none.
          const why = d.stopReason ? ` · by Foreman: ${d.stopReason}` : "";
          return (
            <Link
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

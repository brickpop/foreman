import type { AnyRouter } from "@tanstack/react-router";
import { sections } from "./project";
import { visible } from "./text";

// A Foreman address in an agent's text (a post's): an in-app link to that page, saying where it
// goes (wiki/product/features/topics.md#what-a-post-can-show). Audy's conditions (msg-619): parsed
// with new URL(); only http(s), Foreman's own origin exactly, no credentials, and a known page;
// the router gets the parsed path, the search the page reads and the hash, never the text as
// written. The note is the page in the app's own words, from what the router matched.

/** Pages a link in agent text may not open: they act as they open (the Chief of Staff's starts
 * its container). */
const refused = new Set(["/chief-of-staff"]);

/** The search values that name what a page opens, in the note in this order; the others (how it
 * looks: a view, a flag) open it as they say, unnamed. */
const opens = ["entry", "card", "topic", "request", "branch", "path", "agent"];

/** The longest note; a longer one keeps its page whole and cuts its values in the middle. */
const noteMax = 60;

export type AppLink = {
  /** Where the router goes: the path, the search the page reads (its validateSearch's) and the
   * hash, as parsed. */
  to: string;
  /** Where it goes, as read after the link: `Wiki › research/x.md`, the project first when it
   * isn't the one in view. */
  note: string;
  /** The wiki entry it opens, a wiki page's (`?entry=`) or a board card's (`?card=`), with its
   * project: what must still exist for the link to stand. */
  wiki?: { project: string; path: string };
};

/** Where a post is read: Foreman's origin, the project in view, and how a project is named. */
export type Here = {
  origin: string;
  project?: string;
  projectName: (id: string) => string;
};

/** The in-app link an address makes, or undefined when it isn't one: another origin or scheme, a
 * relative path, credentials, or not a page a post may open (no route matches it in full, an id
 * in it holds a slash, or a refused one). */
export function appLink(
  href: string,
  here: Here,
  router: Pick<AnyRouter, "getMatchedRoutes" | "options">,
): AppLink | undefined {
  let url: URL;
  try {
    url = new URL(href);
  } catch {
    return undefined;
  }
  if (!/^https?:$/.test(url.protocol) || url.origin !== here.origin) return undefined;
  if (url.username || url.password) return undefined;
  const [, params, found] = router.getMatchedRoutes(url.pathname);
  // A path past a route's end ("/projects/p/nope") matches its parent, the rest left as "**".
  if (!found || "**" in params || refused.has(found.id)) return undefined;
  // An id (a project's, a repo's, a team's) never holds a slash: an encoded one names nothing.
  if (Object.values(params).some((v) => v.includes("/"))) return undefined;
  // The search as the page will read it: parsed by the router, then kept by the route.
  const validate = found.options.validateSearch;
  const read: Record<string, unknown> =
    typeof validate === "function" ? validate(router.options.parseSearch(url.search)) : {};
  const kept = url.search
    .slice(1)
    .split("&")
    .filter((pair) => pair && read[decoded(pair.split("=")[0])] !== undefined);
  const entry =
    found.id === "/projects/$project/wiki"
      ? read.entry
      : found.id === "/projects/$project/board"
        ? read.card
        : undefined;
  return {
    to: url.pathname + (kept.length > 0 ? `?${kept.join("&")}` : "") + url.hash,
    note: noteOf(found.id, params, read, here),
    wiki: typeof entry === "string" ? { project: params.project, path: entry } : undefined,
  };
}

/** Where a link goes, in the app's words: the page (its project when it isn't the one in view, or
 * it is the project's own page; its section's label; its other ids; "/" is Home), then what it
 * opens. Hidden characters show as codes. */
function noteOf(
  route: string,
  params: Record<string, string>,
  read: Record<string, unknown>,
  here: Here,
): string {
  const segments = route.split("/").filter(Boolean);
  const page: string[] = [];
  if (segments[0] === "projects") {
    if (params.project !== here.project || segments.length === 2)
      page.push(here.projectName(params.project));
    segments.splice(0, 2);
  }
  for (const s of segments)
    page.push(
      s.startsWith("$")
        ? params[s.slice(1)]
        : (sections.find((x) => x.path === s)?.label ?? s[0].toUpperCase() + s.slice(1)),
    );
  // A string, or a number the page reads as one (a topic's id).
  const values = opens.flatMap((key) => {
    const v = read[key];
    return typeof v === "string" || typeof v === "number" ? [String(v)] : [];
  });
  return shortened((page.length > 0 ? page : ["Home"]).map(visible), values.map(visible));
}

/** A note no longer than noteMax, its page always whole (Audy: a long value can't hide which
 * project or page it opens): past it, the values are cut, each in its middle, in order (a repo's
 * branch, then its path), only as much as needed. A page too long alone keeps its start. */
function shortened(page: string[], values: string[]): string {
  const note = (vs: string[]) => [...page, ...vs].join(" › ");
  const vs = [...values];
  for (let i = 0; i < vs.length; i++) {
    const over = note(vs).length - noteMax;
    if (over <= 0) break;
    vs[i] = middle(vs[i], vs[i].length - over);
  }
  const full = note(vs);
  return full.length <= noteMax ? full : `${full.slice(0, noteMax - 1)}…`;
}

/** A value cut in its middle to at most `max` characters (one at least, the ellipsis): a path
 * keeps its first folder and its name (`research/…/topics-ui-design.md`), else its name; else
 * both ends of it. */
function middle(value: string, max: number): string {
  const path = value.split("/");
  const name = path.at(-1) ?? "";
  if (path.length > 1)
    for (const cut of [`${path[0]}/…/${name}`, `…/${name}`]) if (cut.length <= max) return cut;
  const head = Math.ceil((Math.max(max, 1) - 1) / 2);
  const tail = Math.max(max, 1) - 1 - head;
  return `${value.slice(0, head)}…${tail > 0 ? value.slice(-tail) : ""}`;
}

function decoded(text: string): string {
  try {
    return decodeURIComponent(text);
  } catch {
    return text;
  }
}

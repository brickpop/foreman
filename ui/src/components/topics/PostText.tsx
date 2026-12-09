import { useRouter } from "@tanstack/react-router";
import { type ReactNode, useId, useMemo, useRef, useState } from "react";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import { appLink } from "../../app/appLinks";
import { remarkCut } from "../../app/cut";
import { projectName } from "../../app/model";
import { useProjects, useWikiHas } from "../../app/queries";
import { scrollingParent, scrollWithin } from "../../app/scroll";
import { isNewTabClick } from "../../app/sidePanel";
import { asciiHost } from "../../app/text";
import { foldAt } from "../../app/topics";
import { blocks } from "../Markdown";

// A post's text (wiki/product/features/topics.md#what-a-post-can-show): an agent's Markdown,
// shown so it can only be text. Raw HTML stays text, an image is never loaded (a link to it
// instead), a web link leaves Foreman in a new tab saying where it goes, and a full address of a
// Foreman page opens it in place, saying which (app/appLinks). Any other link stays plain text.
// One over 1,500 characters shows folded to its first 1,500, with Show more (the CEO, 2026-12-07).

/** A web or mail address: the only links a post's text may hold. */
const outside = /^(https?:|mailto:)/i;

/** The host a link goes to (as punycode when it isn't plain ASCII), shown after it unless its text
 * is a plain-ASCII address with exactly that host: a text that only mentions a site
 * ("https://github.com/x/evil.example"), or names a look-alike ("gіthub.com", a Cyrillic і), can't
 * hide where the link really goes (Audy). */
function hostNote(href: string, text: string): string | undefined {
  try {
    const host = new URL(asciiHost(href)).host;
    const t = text.trim();
    const plain = asciiHost(t) === t && asciiHost(`https://${t}`) === `https://${t}`;
    return host && !(plain && host === textHost(t)) ? host : undefined;
  } catch {
    return undefined;
  }
}

/** The host a link's text names when it is an address itself, bare or with its scheme. */
function textHost(text: string): string | undefined {
  for (const guess of [text, `https://${text}`]) {
    try {
      const url = new URL(guess);
      if (/^https?:$/.test(url.protocol) && !/\s/.test(text)) return url.host;
    } catch {}
  }
  return undefined;
}

/** Whether a link goes to Foreman's own origin: an in-app link, if it is a page (AppLink). */
function ownOrigin(href: string): boolean {
  try {
    return typeof window !== "undefined" && new URL(href).origin === window.location.origin;
  } catch {
    return false;
  }
}

/** A Foreman address: a link to its page, a plain click opening it in place and a Ctrl/Cmd or
 * middle click in a new tab, with where it goes after it; a bare address (its text the address
 * itself) shows only where it goes. Plain text when it isn't a page a post may link to. */
function AppLink({
  href,
  project,
  children,
}: {
  href: string;
  project?: string;
  children: ReactNode;
}) {
  const router = useRouter();
  const projects = useProjects();
  const here = {
    origin: window.location.origin,
    project,
    projectName: (id: string) => projectName(projects.data, id),
  };
  const link = appLink(href, here, router);
  // A link to a wiki entry or a card stands only while it exists (the CEO, 2026-12-08): checked
  // against its project's wiki tree, live.
  const has = useWikiHas(link?.wiki?.project);
  if (!link) return <>{children}</>;
  const bare = plain(children).trim() === href.trim();
  if (link.wiki && has(link.wiki.path) === false)
    return bare ? (
      <span className="text-tx3">
        {link.note} ({removed})
      </span>
    ) : (
      <>
        {children}
        <span className="text-tx3">
          {" "}
          ({link.note}, {removed})
        </span>
      </>
    );
  return (
    <>
      <a
        href={link.to}
        onClick={(e) => {
          if (isNewTabClick(e)) return;
          e.preventDefault();
          router.navigate({ href: link.to });
        }}
      >
        {bare ? link.note : children}
      </a>
      {!bare && <span className="text-tx3"> ({link.note})</span>}
    </>
  );
}

/** What a link to a wiki entry or card that is gone says after where it went. */
const removed = "removed";

/** The plain text of a node's children, for comparing a link's text with its host. */
function plain(children: React.ReactNode): string {
  if (typeof children === "string" || typeof children === "number") return String(children);
  if (Array.isArray(children)) return children.map(plain).join("");
  return "";
}

/** The renderers for a post's text in a project (the one in view: a link into another names it). */
function componentsFor(project?: string): Components {
  return {
    ...blocks,
    a: ({ href, children }) => {
      if (!href || !outside.test(href)) return <>{children}</>;
      if (ownOrigin(href))
        return (
          <AppLink href={href} project={project}>
            {children}
          </AppLink>
        );
      const host = hostNote(href, plain(children));
      return (
        <>
          <a href={href} target="_blank" rel="noopener noreferrer">
            {children}
          </a>
          {host && <span className="text-tx3"> ({host})</span>}
        </>
      );
    },
    // Never loaded, and one of Foreman's own stays text: an image isn't a page.
    img: ({ src, alt }) => {
      const href = typeof src === "string" ? src : "";
      const label = `${alt || href} (image)`;
      if (!outside.test(href) || ownOrigin(href)) return <>{label}</>;
      const host = hostNote(href, alt || href);
      return (
        <>
          <a href={href} target="_blank" rel="noopener noreferrer">
            {label}
          </a>
          {host && <span className="text-tx3"> ({host})</span>}
        </>
      );
    },
  };
}

const plugins = [remarkGfm];
const foldedPlugins = [remarkGfm, remarkCut(foldAt)];

export function PostText({
  text,
  project,
  whose = "this",
}: {
  text: string;
  project?: string;
  /** Whose post it is, for the toggle's name ("Show more of Backy's post"): one long post's
   * toggle among others' can be told apart by ear. */
  whose?: string;
}) {
  const components = useMemo(() => componentsFor(project), [project]);
  const long = [...text].length > foldAt;
  const [open, setOpen] = useState(false);
  const id = useId();
  const toggle = useRef<HTMLButtonElement>(null);
  return (
    <>
      <div id={id} className="wiki post min-w-0 break-words">
        <ReactMarkdown
          remarkPlugins={long && !open ? foldedPlugins : plugins}
          components={components}
        >
          {text}
        </ReactMarkdown>
      </div>
      {long && (
        <button
          ref={toggle}
          type="button"
          aria-expanded={open}
          aria-controls={id}
          aria-label={`${open ? "Show less" : "Show more"} of ${whose} post`}
          onClick={() => {
            setOpen(!open);
            // Folding a long text back moves the button up: keep it in view, scrolling only the
            // list that holds it (app/scroll).
            if (open)
              requestAnimationFrame(() => {
                const button = toggle.current;
                const list = button && scrollingParent(button);
                if (button && list) scrollWithin(list, button, "nearest");
              });
          }}
          className="self-start text-[13px] text-tx3 hover:text-accTx"
        >
          {open ? "Show less" : "Show more"}
        </button>
      )}
    </>
  );
}

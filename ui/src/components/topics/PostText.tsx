import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import { asciiHost } from "../../app/text";
import { blocks } from "../Markdown";

// A post's text (wiki/product/features/topics.md#a-post): an agent's Markdown, shown so it can
// only be text. Raw HTML stays text, an image is never loaded (a link to it instead), a link
// leaves Foreman in a new tab saying where it goes, and a link that looks like a page of the app
// stays plain text, a full address of Foreman's own included: in-app links come only from a post's
// checked fields (PostView).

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

/** Whether a link goes to Foreman itself: an app page, which a post's text may not link to. */
function ownPage(href: string): boolean {
  try {
    return typeof window !== "undefined" && new URL(href).origin === window.location.origin;
  } catch {
    return false;
  }
}

/** The plain text of a node's children, for comparing a link's text with its host. */
function plain(children: React.ReactNode): string {
  if (typeof children === "string" || typeof children === "number") return String(children);
  if (Array.isArray(children)) return children.map(plain).join("");
  return "";
}

const components: Components = {
  ...blocks,
  a: ({ href, children }) => {
    if (!href || !outside.test(href) || ownPage(href)) return <>{children}</>;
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
  img: ({ src, alt }) => {
    const href = typeof src === "string" ? src : "";
    const label = `${alt || href} (image)`;
    if (!outside.test(href) || ownPage(href)) return <>{label}</>;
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

export function PostText({ text }: { text: string }) {
  return (
    <div className="wiki post min-w-0 break-words">
      <ReactMarkdown remarkPlugins={[remarkGfm]} components={components}>
        {text}
      </ReactMarkdown>
    </div>
  );
}

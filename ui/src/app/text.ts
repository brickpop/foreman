// Text an agent wrote, made safe to show (Audy, Revy, 2026-11-28): wherever Foreman shows a
// path, URL or reason an agent chose (a review's submodule notice, a terminal link's hint).

/** A control or invisible character: a bidi override, a zero-width space, a line
 * or paragraph separator. */
const hidden = /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/u;
const hiddenAll = new RegExp(hidden.source, "gu");

/** Text an agent wrote, made safe to read: each control or invisible formatting
 * character (bidi overrides, zero-width ones) shows as its code, `\u202E`, so it
 * can't reorder or hide what's around it (Audy, 2026-11-28). */
export function visible(text: string): string {
  return text.replace(
    hiddenAll,
    (c) => `\\u${(c.codePointAt(0) ?? 0).toString(16).toUpperCase().padStart(4, "0")}`,
  );
}

/** A URL with its host as punycode when the host isn't plain ASCII, so a
 * lookalike (`gіthub.com`, a Cyrillic і) can't pass for the real one (Revy,
 * 2026-11-28): `https://xn--gthub-n2e.com/…`. Both `scheme://[user@]host/…` and
 * git's `[user@]host:path` forms; the rest of the URL stays as written. */
export function asciiHost(url: string): string {
  const m =
    url.match(/^([a-z][a-z0-9+.-]*:\/\/(?:[^/?#@]*@)?)([^/?#:]+)/i) ??
    url.match(/^((?:[^/@:]+@)?)([^/:]+)(?=:)/);
  // Only a host with letters beyond ASCII. One with a control or invisible
  // character is left for visible() to show: the URL parser would drop it.
  if (!m || /^[ -~]*$/.test(m[2]) || hidden.test(m[2])) return url;
  try {
    const host = new URL(`http://${m[2]}`).hostname;
    return m[1] + host + url.slice(m[0].length);
  } catch {
    return url; // not a host a URL can hold: shown as written, made visible()
  }
}

/** A URL an agent wrote, as shown to the CEO: its host as punycode, its invisible
 * characters as codes. */
export function shownUrl(url: string): string {
  return visible(asciiHost(url));
}

/** A text as a sentence: its full stop added only when it doesn't end with one already (a server's
 * refusal is a sentence of its own). */
export function sentence(text: string): string {
  const t = text.trimEnd();
  return /[.!?…]$/.test(t) ? t : `${t}.`;
}

/** A text's first line as plain words, trimmed: its Markdown marks dropped (a heading's, a
 * list's or a quote's at its start, links, code and emphasis), while a `_` or `*` inside words
 * (snake_case, a branch name, 2 * 3) stays, and a code span's text stays as it is. A text cut
 * short (a row's preview, at 120 characters) loses the half of a pair left too. */
export function firstLine(text: string): string {
  const line = (text.split("\n").find((l) => l.trim()) ?? "")
    .replace(/^\s*(?:#+|>|[-*+]|\d+\.)\s+/, "")
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1");
  // Odd parts are code spans, kept as they are; an unclosed one runs to the end.
  return line
    .split(/`([^`]*)`/)
    .map((part, i) => {
      if (i % 2) return part;
      const open = part.indexOf("`");
      return open < 0 ? plain(part) : plain(part.slice(0, open)) + part.slice(open + 1);
    })
    .join("")
    .trim();
}

/** Prose without its emphasis marks: in pairs, then any **, __ or ~~ left without one. */
function plain(text: string): string {
  return text
    .replace(/(\*\*|__|~~)(?=\S)(.+?)(?<=\S)\1/g, "$2")
    .replace(/(^|[^\w*])([*_])(?=\S)(.+?)(?<=\S)\2(?!\w)/g, "$1$3")
    .replace(/\*\*|__|~~/g, "");
}

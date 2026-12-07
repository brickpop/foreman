import { isMac } from "../app/shortcuts";
import { shownUrl } from "../app/text";

// Links in the session terminal, plain URLs and OSC 8 hyperlinks alike, open only with
// Cmd + click (Ctrl + click off a Mac), as in VS Code and iTerm (the CEO, 2026-11-28): agents
// write the terminal's output, so a stray click never takes the CEO to a page an agent
// chose, and a plain click stays free for selecting text.

type Click = { metaKey: boolean; ctrlKey: boolean };

/** Whether a click on a link opens it: Cmd held on a Mac, Ctrl elsewhere. */
export function opensLink(e: Click, mac = isMac): boolean {
  return mac ? e.metaKey : e.ctrlKey;
}

/** What hovering a link says, as its tooltip: where it goes, as the review page shows a URL
 * (a lookalike host as punycode, a bidi override as its code: Audy, Revy, 2026-11-28), then
 * how to open it. */
export function linkHint(uri: string, mac = isMac): string {
  return `${shownUrl(uri)}\n${mac ? "Cmd" : "Ctrl"} + click to open`;
}

/** Whether a link goes to a web page: http or https only, never javascript:, file: or another
 * program's scheme. */
export function isWebLink(uri: string): boolean {
  try {
    const { protocol } = new URL(uri);
    return protocol === "http:" || protocol === "https:";
  } catch {
    return false; // not a URL at all
  }
}

/** Opens a web link clicked with the modifier in a new tab, out of this page's reach. */
export function openLink(e: Click, uri: string, mac = isMac): void {
  if (opensLink(e, mac) && isWebLink(uri)) window.open(uri, "_blank", "noopener,noreferrer");
}

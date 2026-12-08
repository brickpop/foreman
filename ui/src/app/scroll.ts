// Scrolling one list to show something in it, and nothing else: `scrollIntoView` also scrolls
// every scrollable ancestor (the section, the page), which leaves the layout scrolled under its
// bars (the CEO, 2026-12-08: a second scrollbar after a toast opened a topic).

export type Place = "start" | "center" | "nearest";

/** Scrolls `list` alone so `el`, inside it, shows at `place`: its top at the list's top, in its
 * middle, or just in view (no move when it already is). */
export function scrollWithin(list: Element, el: Element, place: Place): void {
  const box = list.getBoundingClientRect();
  const it = el.getBoundingClientRect();
  // Where it sits in the list's content, and how much of the list shows.
  const top = it.top - box.top + list.scrollTop;
  const shown = list.clientHeight;
  if (place === "start") list.scrollTop = top;
  else if (place === "center") list.scrollTop = top - (shown - it.height) / 2;
  else if (it.top < box.top) list.scrollTop = top;
  else if (it.bottom > box.bottom) list.scrollTop = top + it.height - shown;
}

/** The nearest ancestor that scrolls its content: what holds `el` in view. */
export function scrollingParent(el: Element): Element | undefined {
  for (let at = el.parentElement; at; at = at.parentElement) {
    const { overflowY } = getComputedStyle(at);
    if (overflowY === "auto" || overflowY === "scroll") return at;
  }
  return undefined;
}

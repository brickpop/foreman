// The one breakpoint (wiki/product/features/app-shell.md#layout): under 760px the
// rail and the side panel open over the content.

export const narrowQuery = "(width < 760px)";

/** Whether the window is narrow now. */
export function isNarrow(): boolean {
  return window.matchMedia(narrowQuery).matches;
}

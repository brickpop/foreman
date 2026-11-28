import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { FileChangeIcon } from "./icons";

// A review's changed file shows how it changed as an icon (wiki/product/features/reviews.md):
// screen readers and the tooltip still name it.
describe("a file's change icon", () => {
  it.each([
    ["new", "Added", "text-ok"],
    ["deleted", "Deleted", "text-err"],
    ["renamed", "Renamed", "text-tx3"],
    ["", "Edited", "text-attnTx"],
  ] as const)("names a %s file %s, in its color", (change, label, color) => {
    const html = renderToStaticMarkup(<FileChangeIcon change={change} />);
    expect(html).toContain(`aria-label="${label}"`);
    expect(html).toContain(`<title>${label}</title>`);
    expect(html).toContain(color);
  });
});

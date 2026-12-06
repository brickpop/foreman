// @vitest-environment happy-dom
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { PostText } from "./PostText";

// A post's text is an agent's, shown to the CEO: it can only be text and outside links
// (research/topics-ui-design.md, revision 2: what a post can show).
const html = (text: string) => renderToStaticMarkup(<PostText text={text} />);

describe("a post's text", () => {
  it("never loads an image: it is a link to it, named", () => {
    const got = html(
      "![the chart](https://evil.example/pixel.png) and ![](https://x.example/a.png)",
    );
    expect(got).not.toContain("<img");
    expect(got).toContain(
      '<a href="https://evil.example/pixel.png" target="_blank" rel="noopener noreferrer">the chart (image)</a>',
    );
    expect(got).toContain(">https://x.example/a.png (image)</a>");
  });

  it("opens an outside link in a new tab, its host after it when the text doesn't say it", () => {
    const got = html("[the docs](https://docs.example/a) and https://plain.example/b");
    expect(got).toContain(
      '<a href="https://docs.example/a" target="_blank" rel="noopener noreferrer">the docs</a><span class="text-tx3"> (docs.example)</span>',
    );
    // A bare address says its host already.
    expect(got).not.toContain("(plain.example)");
    // A text that only mentions the host doesn't.
    expect(html("[see docs.example](https://docs.example/a)")).toContain("(docs.example)");
  });

  it("keeps a link that looks like a page of the app as plain text", () => {
    for (const href of [
      "/projects/ledger/settings",
      "../settings",
      "#top",
      "javascript:alert(1)",
    ]) {
      const got = html(`[Open settings](${href})`);
      expect(got, href).not.toContain("<a");
      expect(got, href).toContain("Open settings");
    }
  });

  it("keeps a full address of Foreman's own page as plain text too", () => {
    const got = html(`[Settings](${window.location.origin}/projects/ledger/settings)`);
    expect(got).not.toContain("<a");
  });

  it("shows raw HTML as text", () => {
    const got = html('<img src=x onerror="alert(1)"> <b>bold</b>');
    expect(got).not.toContain("<img");
    expect(got).not.toContain("<b>");
  });

  it("shows code as code", () => {
    expect(html("Run `just test`")).toContain("<code>just test</code>");
  });
});

// @vitest-environment happy-dom

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterContextProvider } from "@tanstack/react-router";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { ClientContext, type ForemanClient } from "../../api/client";
import { router } from "../../app/router";
import { button, click, render } from "../../test/dom";
import { PostText } from "./PostText";

// A post's text is an agent's, shown to the CEO: it can only be text and outside links
// (research/topics-ui-design.md, revision 2: what a post can show).
const html = (text: string) =>
  renderToStaticMarkup(
    <RouterContextProvider router={router}>
      <PostText text={text} />
    </RouterContextProvider>,
  );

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

  it("shows raw HTML as text", () => {
    const got = html('<img src=x onerror="alert(1)"> <b>bold</b>');
    expect(got).not.toContain("<img");
    expect(got).not.toContain("<b>");
  });

  it("shows code as code", () => {
    expect(html("Run `just test`")).toContain("<code>just test</code>");
  });
});

describe("a long post's text", () => {
  async function show(text: string) {
    await render(
      <RouterContextProvider router={router}>
        <PostText text={text} whose="Backy's" />
      </RouterContextProvider>,
    );
  }
  const shown = () => document.querySelector(".wiki.post")?.textContent ?? "";
  const toggle = () => document.querySelector<HTMLButtonElement>("button[aria-expanded]");

  it("shows whole up to 1,500 characters, counted as the server counts", async () => {
    await show("x".repeat(1500));
    expect(shown()).toBe("x".repeat(1500));
    expect(toggle()).toBeNull();
    // An emoji is one character.
    document.body.replaceChildren();
    await show("🙂".repeat(1500));
    expect(toggle()).toBeNull();
  });

  it("folds past 1,500 to its first 1,500, and opens and closes in place", async () => {
    const text = `${"a".repeat(1490)} ${"b".repeat(20)}`;
    await show(text);
    expect(shown()).toBe(`${"a".repeat(1490)} ${"b".repeat(9)}…`);
    const more = button("Show more");
    // Its name says whose post it opens, so two long posts' toggles differ by ear.
    expect(more.getAttribute("aria-label")).toBe("Show more of Backy's post");
    expect(more.getAttribute("aria-expanded")).toBe("false");
    // It names the text it opens.
    expect(document.getElementById(more.getAttribute("aria-controls") ?? "")?.textContent).toBe(
      shown(),
    );
    await click(more);
    expect(shown()).toBe(text);
    expect(button("Show less").getAttribute("aria-expanded")).toBe("true");
    expect(button("Show less").getAttribute("aria-label")).toBe("Show less of Backy's post");
    await click(button("Show less"));
    expect(shown()).toHaveLength(1501);
  });

  it("cuts its Markdown, never its source: a link stays whole, code stays code", () => {
    const rest = `\n\n${"z".repeat(20)}`;
    const code = html(`${"x".repeat(1400)}\n\n\`\`\`\n${"y\n".repeat(100)}\`\`\``);
    expect(code).toMatch(/<pre><code>y\ny\n[^<]*…\n?<\/code><\/pre>/);
    const link = html(
      `${"x".repeat(1495)} [the plan](https://docs.example/${"p".repeat(40)})${rest}`,
    );
    // A link the cut falls in stays whole: its address and host as written, its text cut.
    expect(link).toContain(
      `<a href="https://docs.example/${"p".repeat(40)}" target="_blank" rel="noopener noreferrer">the…</a><span class="text-tx3"> (docs.example)</span>`,
    );
    expect(link).not.toContain("](");
    // Cut between two paragraphs, the first shown still ends with "…".
    const between = html(`${"x".repeat(1498)}\n\n${"y".repeat(20)}${rest}`);
    expect(between).toContain(`<p>${"x".repeat(1498)}…</p>`);
    expect(between).not.toContain("yy");
    expect(link + between).not.toContain("zz");
    // A reference link before the cut keeps its definition past it.
    const reference = html(`[the plan][1] ${"x".repeat(1500)}\n\n[1]: https://docs.example/a`);
    expect(reference).toContain('<a href="https://docs.example/a"');
    // Cut before a list item's or a link's text: no empty bullet, no link with only its host.
    expect(html(`${"x".repeat(1497)}\n\n- ${"y".repeat(20)}${rest}`)).not.toMatch(/<ul|<li/);
    expect(html(`${"x".repeat(1499)}[the plan](https://docs.example/a)${rest}`)).not.toContain(
      "<a",
    );
  });

  it("folds where the server counts: an emoji is one character", async () => {
    await show("🙂".repeat(1501));
    expect(shown()).toBe(`${"🙂".repeat(1500)}…`);
  });
});

describe("a Foreman address in a post's text", () => {
  const own = window.location.origin;
  /** The post shown in the app's router, in the project ledger; its links, by text. */
  async function show(text: string) {
    const client = {
      home: {
        projects: async () => [
          { id: "ledger", name: "Ledger", here: true },
          { id: "payroll", name: "Payroll app", here: true },
        ],
      },
    } as unknown as ForemanClient;
    await render(
      <ClientContext.Provider value={client}>
        <QueryClientProvider client={new QueryClient()}>
          <RouterContextProvider router={router}>
            <PostText text={text} project="ledger" />
          </RouterContextProvider>
        </QueryClientProvider>
      </ClientContext.Provider>,
    );
    return (name: string) =>
      [...document.querySelectorAll("a")].find((a) => a.textContent === name) as HTMLAnchorElement;
  }
  /** Clicks a link as the browser would: false when the page took the click over. */
  const clicked = (a: HTMLElement, keys: MouseEventInit = {}) =>
    a.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, ...keys }));

  it("opens its page in place, saying which, from the parsed address only", async () => {
    const go = vi.spyOn(router, "navigate").mockResolvedValue();
    const link = await show(
      `See [the plan](${own}/projects/ledger/wiki?entry=research%2Fx.md#dates).`,
    );
    const a = link("the plan");
    expect(a.getAttribute("href")).toBe("/projects/ledger/wiki?entry=research%2Fx.md#dates");
    expect(a.getAttribute("target")).toBeNull();
    expect(a.nextElementSibling?.textContent).toBe(" (Wiki › research/x.md)");
    expect(clicked(a)).toBe(false);
    expect(go).toHaveBeenCalledWith({ href: "/projects/ledger/wiki?entry=research%2Fx.md#dates" });
    go.mockRestore();
  });

  it("shows a bare address as where it goes, in the app's words", async () => {
    const link = await show(
      `See ${own}/projects/payroll/wiki?entry=research%2Ftopics-ui-design.md and <${own}/projects/ledger/board?card=backlog%2Fx.md>.`,
    );
    const wiki = link("Payroll app › Wiki › research/topics-ui-design.md");
    expect(wiki.getAttribute("href")).toBe(
      "/projects/payroll/wiki?entry=research%2Ftopics-ui-design.md",
    );
    // Its note is its text: nothing after it.
    expect(wiki.nextSibling?.textContent).toBe(" and ");
    expect(link("Board › backlog/x.md")).toBeDefined();
    expect(document.body.textContent).not.toContain(own);
  });

  it("leaves a Ctrl/Cmd, Shift or middle click to the browser: a new tab, this page as it is", async () => {
    const go = vi.spyOn(router, "navigate").mockResolvedValue();
    const a = (await show(`[Board](${own}/projects/ledger/board)`))("Board");
    for (const keys of [{ ctrlKey: true }, { metaKey: true }, { shiftKey: true }, { button: 1 }])
      expect(clicked(a, keys), JSON.stringify(keys)).toBe(true);
    expect(go).not.toHaveBeenCalled();
    go.mockRestore();
  });

  it("keeps an address of another origin a web link, with its host", async () => {
    const a = (await show("[Board](http://evil.example/projects/ledger/board)"))("Board");
    expect(a.getAttribute("target")).toBe("_blank");
    expect(a.nextElementSibling?.textContent).toBe(" (evil.example)");
  });

  it("keeps as text what isn't a page a post may open (Audy's conditions)", async () => {
    const url = new URL(own);
    for (const href of [
      `${own}/api/projects`,
      `${own}/ws/terminal`,
      `${own}/projects/ledger/nope`,
      `${own}/chief-of-staff?start=refine&team=x&agent=Delete%0D`,
      `${url.protocol}//x:y@${url.host}/projects/ledger/board`,
      `ftp://${url.host}/projects/ledger/board`,
      "javascript:alert(1)",
      "/projects/ledger/board",
    ]) {
      const link = await show(`[Open](${href})`);
      expect(link("Open"), href).toBeUndefined();
      expect(document.body.textContent, href).toContain("Open");
      document.body.replaceChildren();
    }
  });
});

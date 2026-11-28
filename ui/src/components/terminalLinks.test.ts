import { afterEach, describe, expect, it, vi } from "vitest";
import { isWebLink, linkHint, openLink, opensLink } from "./terminalLinks";

const click = (keys: { metaKey?: boolean; ctrlKey?: boolean } = {}) => ({
  metaKey: false,
  ctrlKey: false,
  ...keys,
});

// A terminal link opens only with Cmd + click, Ctrl + click off a Mac
// (wiki/product/features/sessions.md).
describe("a link in the terminal", () => {
  it("never opens on a plain click", () => {
    expect(opensLink(click(), true)).toBe(false);
    expect(opensLink(click(), false)).toBe(false);
  });

  it("opens with Cmd on a Mac, not with Ctrl", () => {
    expect(opensLink(click({ metaKey: true }), true)).toBe(true);
    expect(opensLink(click({ ctrlKey: true }), true)).toBe(false);
  });

  it("opens with Ctrl off a Mac, not with the Windows key", () => {
    expect(opensLink(click({ ctrlKey: true }), false)).toBe(true);
    expect(opensLink(click({ metaKey: true }), false)).toBe(false);
  });

  it("says where it goes, then how to open it", () => {
    expect(linkHint("https://example.com", true)).toBe("https://example.com\nCmd + click to open");
    expect(linkHint("https://example.com", false)).toBe(
      "https://example.com\nCtrl + click to open",
    );
  });

  it("shows a lookalike host as punycode", () => {
    expect(linkHint("https://g\u0456thub.com/x", false)).toBe(
      "https://xn--gthub-n2e.com/x\nCtrl + click to open",
    );
  });

  it("shows the characters that could hide part of where it goes", () => {
    expect(linkHint("https://good.example/\u202Egpj.exe", false)).toBe(
      "https://good.example/\\u202Egpj.exe\nCtrl + click to open",
    );
  });

  it("is a web link only with http or https", () => {
    expect(isWebLink("https://example.com/a")).toBe(true);
    expect(isWebLink("http://example.com")).toBe(true);
    expect(isWebLink("javascript:alert(1)")).toBe(false);
    expect(isWebLink("file:///etc/passwd")).toBe(false);
    expect(isWebLink("vscode://open")).toBe(false);
    expect(isWebLink("not a url")).toBe(false);
  });
});

describe("opening a link from the terminal", () => {
  afterEach(() => vi.unstubAllGlobals());
  const opened = () => {
    const open = vi.fn();
    vi.stubGlobal("window", { open });
    return open;
  };

  it("opens nothing on a plain click", () => {
    const open = opened();
    openLink(click(), "https://example.com", false);
    expect(open).not.toHaveBeenCalled();
  });

  it("opens a web link in a new tab, out of the page's reach, on a modifier click", () => {
    const open = opened();
    openLink(click({ ctrlKey: true }), "https://example.com", false);
    expect(open).toHaveBeenCalledOnce();
    expect(open).toHaveBeenCalledWith("https://example.com", "_blank", "noopener,noreferrer");
  });

  it("never opens another scheme, even on a modifier click", () => {
    const open = opened();
    openLink(click({ metaKey: true }), "javascript:alert(1)", true);
    openLink(click({ metaKey: true }), "file:///etc/passwd", true);
    expect(open).not.toHaveBeenCalled();
  });
});

import { describe, expect, it } from "vitest";
import { projectHues } from "./app/rail";
import { accents } from "./app/theme";
import css from "./styles.css?raw";

// The palettes in styles.css stay readable: each theme's text on its page,
// each accent's text on the page and its ink on its fill (WCAG AA, 4.5:1).
// Hand-tuned values, so a later tweak is checked here, not by eye.

/** A block's tokens as [light, dark] (a plain value is both). */
function tokens(selector: string): Record<string, [string, string]> {
  const at = css.indexOf(`${selector} {`);
  if (at < 0) throw new Error(`no ${selector} block`);
  const body = css.slice(at, css.indexOf("}", at));
  const out: Record<string, [string, string]> = {};
  for (const [, name, value] of body.matchAll(/--(\w+):\s*([^;]+);/g)) {
    const pair = value.match(/^light-dark\((#\w{6}),\s*(#\w{6})\)$/);
    if (pair) out[name] = [pair[1], pair[2]];
    else if (/^#\w{6}$/.test(value)) out[name] = [value, value];
  }
  return out;
}

function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = Number.parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** color-mix(in srgb, top share, under): `top` laid over `under` at `share`. */
function mix(top: string, under: string, share: number): string {
  const channel = (hex: string, i: number) => Number.parseInt(hex.slice(i, i + 2), 16);
  return `#${[1, 3, 5]
    .map((i) => Math.round(channel(top, i) * share + channel(under, i) * (1 - share)))
    .map((c) => c.toString(16).padStart(2, "0"))
    .join("")}`;
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

const root = tokens(":root");
/** --lift's white share, [light, dark]: what a hovered tile has laid over it. */
const lift = (
  css.match(
    /--lift: light-dark\(rgb\(255 255 255 \/ ([\d.]+)\), rgb\(255 255 255 \/ ([\d.]+)\)\)/,
  ) ?? []
)
  .slice(1)
  .map(Number);
const blue = tokens(':root,\n[data-accent="blue"]');
/** The text tokens: each one is read on the page, in the side panel and on panels. */
const text = ["tx", "tx2", "tx3", "tx4", "ok", "info", "team", "err", "attnTx"];
const themes = [
  ["light", 0],
  ["dark", 1],
] as const;

describe("the palettes", () => {
  it("defines a block for each accent the settings offer, and no other", () => {
    const defined = [...css.matchAll(/\[data-accent="(\w+)"\]/g)].map((m) => m[1]);
    expect(defined.sort()).toEqual([...accents].sort());
  });

  for (const [theme, i] of themes) {
    it(`keeps ${theme}'s text readable on its page, in the side panel and on panels`, () => {
      // The side panel and the rail are --side (Wiki, Repos, the Inbox's entries); cards,
      // dialogs and request panels are --panel.
      for (const name of text)
        for (const surface of ["bg", "side", "panel"])
          expect(
            contrast(root[name][i], root[surface][i]),
            `${name} on ${surface}`,
          ).toBeGreaterThanOrEqual(4.5);
      // Text on --raised (chips, a picked or active row) and on --head (a card's header band,
      // the same colour in dark) is --tx or --tx2 only (design-system.md): the others fall
      // short there.
      for (const name of ["tx", "tx2"])
        for (const surface of ["raised", "head"])
          expect(
            contrast(root[name][i], root[surface][i]),
            `${name} on ${surface}`,
          ).toBeGreaterThanOrEqual(4.5);
      // A status pill in a header band: its word in --tx on its colour at 16% (StatusPill, ui.tsx).
      for (const status of ["ok", "attn", "tx4"])
        expect(
          contrast(root.tx[i], mix(root[status][i], root.head[i], 0.16)),
          `status pill on ${status}`,
        ).toBeGreaterThanOrEqual(4.5);
      expect(contrast(root.attnInk[i], root.attn[i]), "attnInk").toBeGreaterThanOrEqual(4.5);
    });

    // The amber notice (DeployDialog, the wiki's unreadable-header notices) is
    // --attnTx text inside --attnSoft, a tint of itself, wherever it sits.
    it(`keeps ${theme}'s amber notice readable in its tint`, () => {
      const share = Number(
        css.match(/--attnSoft: color-mix\(in srgb, var\(--attnTx\) (\d+)%/)?.[1],
      );
      expect(share).toBeGreaterThan(0);
      for (const surface of ["bg", "side", "panel", "raised"]) {
        const tint = mix(root.attnTx[i], root[surface][i], share / 100);
        expect(
          contrast(root.attnTx[i], tint),
          `attnTx in its tint on ${surface}`,
        ).toBeGreaterThanOrEqual(4.5);
      }
    });

    // A project's box in the rail: --hueBoxTx on --hueBox, both mixed from its hue.
    it(`keeps every project box readable in ${theme}`, () => {
      const share = (name: string) =>
        Number(
          css.match(new RegExp(`--${name}: color-mix\\(in srgb, var\\(--accTx\\) (\\d+)%`))?.[1],
        ) / 100;
      expect(share("hueBox")).toBeGreaterThan(0);
      for (const hue of projectHues) {
        const own = hue === "blue" ? blue : { ...blue, ...tokens(`[data-accent="${hue}"]`) };
        const box = mix(own.accTx[i], root.side[i], share("hueBox"));
        const text = mix(own.accTx[i], root.tx[i], share("hueBoxTx"));
        expect(contrast(text, box), `${hue} box`).toBeGreaterThanOrEqual(4.5);
        expect(
          // Hovered, the box lightens and its initials turn --tx.
          contrast(root.tx[i], mix("#ffffff", box, lift[i])),
          `${hue} box hovered`,
        ).toBeGreaterThanOrEqual(4.5);
      }
    });

    // Highlighted code sits on --term, and in a diff on its added and removed lines' tints.
    it(`keeps ${theme}'s code colours readable`, () => {
      const syntax = Object.keys(root).filter((name) => name.startsWith("syn"));
      expect(syntax).toHaveLength(8);
      const surfaces = {
        term: root.term[i],
        added: mix(root.ok[i], root.term[i], 0.1),
        removed: mix(root.err[i], root.term[i], 0.1),
      };
      for (const name of syntax)
        for (const [surface, under] of Object.entries(surfaces))
          expect(contrast(root[name][i], under), `${name} on ${surface}`).toBeGreaterThanOrEqual(
            4.5,
          );
    });

    // Text on the accent's tint (--accSoft) is --tx, wherever the tint sits: an accent
    // CountChip and an agent's name tag (bg, side, panel), the current file in a file tree
    // (side), a picked Segmented option (bg, panel), a picked @-mention (panel), a template's
    // placeholder (term). The accent's own text falls short of 4.5:1 on its tint.
    it(`keeps ${theme}'s text on the accent's tint readable`, () => {
      const share = Number(css.match(/--accSoft: color-mix\(in srgb, var\(--accTx\) (\d+)%/)?.[1]);
      expect(share).toBeGreaterThan(0);
      for (const accent of accents) {
        const own = accent === "blue" ? blue : { ...blue, ...tokens(`[data-accent="${accent}"]`) };
        for (const surface of ["bg", "side", "panel", "term"]) {
          const tint = mix(own.accTx[i], root[surface][i], share / 100);
          expect(contrast(root.tx[i], tint), `${accent} tint on ${surface}`).toBeGreaterThanOrEqual(
            4.5,
          );
        }
      }
    });

    // The focus ring (--focus, the accent as text) stands out from every surface it sits on:
    // 3:1, WCAG's non-text contrast.
    it(`keeps ${theme}'s focus ring visible with every accent`, () => {
      expect(css).toContain("--focus: var(--accTx);");
      for (const accent of accents) {
        const own = accent === "blue" ? blue : { ...blue, ...tokens(`[data-accent="${accent}"]`) };
        for (const surface of ["bg", "side", "panel", "hover"])
          expect(
            contrast(own.accTx[i], root[surface][i]),
            `${accent} focus on ${surface}`,
          ).toBeGreaterThanOrEqual(3);
      }
    });

    it(`keeps every accent readable in ${theme}`, () => {
      for (const accent of accents) {
        const own = accent === "blue" ? blue : { ...blue, ...tokens(`[data-accent="${accent}"]`) };
        expect(contrast(own.accTx[i], root.bg[i]), `${accent} text`).toBeGreaterThanOrEqual(4.5);
        // The Inbox's and Topics' titles, in the side panel (a hovered or picked row turns --tx).
        expect(
          contrast(own.accTx[i], root.side[i]),
          `${accent} text on side`,
        ).toBeGreaterThanOrEqual(4.5);
        expect(contrast(own.accInk[i], own.acc[i]), `${accent} ink`).toBeGreaterThanOrEqual(4.5);
        // Home's tile, hovered: a large icon, so 3:1 (WCAG's non-text contrast).
        expect(
          contrast(own.accInk[i], mix("#ffffff", own.acc[i], lift[i])),
          `${accent} Home hovered`,
        ).toBeGreaterThanOrEqual(3);
      }
    });
  }
});

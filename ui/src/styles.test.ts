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
    it(`keeps ${theme}'s text readable on its page`, () => {
      for (const name of ["tx", "tx2", "tx3", "tx4", "ok", "info", "team", "err", "attnTx"]) {
        expect(contrast(root[name][i], root.bg[i]), name).toBeGreaterThanOrEqual(4.5);
      }
      expect(contrast(root.attnInk[i], root.attn[i]), "attnInk").toBeGreaterThanOrEqual(4.5);
      // A card's header band: its name and its status pill's word.
      for (const name of ["tx", "tx2"]) {
        expect(contrast(root[name][i], root.head[i]), `${name} on head`).toBeGreaterThanOrEqual(
          4.5,
        );
      }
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

    // A neutral CountChip (the Inbox's counts): --tx2 on --raised.
    it(`keeps ${theme}'s count chips readable`, () => {
      expect(contrast(root.tx2[i], root.raised[i])).toBeGreaterThanOrEqual(4.5);
    });

    it(`keeps every accent readable in ${theme}`, () => {
      for (const accent of accents) {
        const own = accent === "blue" ? blue : { ...blue, ...tokens(`[data-accent="${accent}"]`) };
        expect(contrast(own.accTx[i], root.bg[i]), `${accent} text`).toBeGreaterThanOrEqual(4.5);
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

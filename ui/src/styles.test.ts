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
      // Text on --raised (chips, a picked or active row, the composer) and on --head (a card's
      // header band, the same colour in dark) is --tx, --tx2 or the composer's --hintTx only
      // (design-system.md): the others fall short there.
      for (const name of ["tx", "tx2", "hintTx"])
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
      // Inline code: on its --raised chip in rendered Markdown, and highlighted in a Markdown
      // source.
      for (const [surface, under] of Object.entries({ raised: root.raised[i], ...surfaces }))
        expect(contrast(root.codeTx[i], under), `codeTx on ${surface}`).toBeGreaterThanOrEqual(4.5);
    });

    // Inline code in a link or a quote takes that text's colour. In a link (--accTx; an unwritten or outside one
    // --tx3) or a plain quote (--tx3) that colour falls short on the --raised chip, so the code
    // has none there and sits on the page.
    it(`keeps ${theme}'s inline code in links and quotes readable, with no chip`, () => {
      expect(css).toMatch(
        /\.wiki :is\(a, blockquote:not\(\.callout\)\) code \{[^}]*background: none;/,
      );
      const colours = {
        tx3: root.tx3[i],
        ...Object.fromEntries(
          accents.map((accent) => {
            const own =
              accent === "blue" ? blue : { ...blue, ...tokens(`[data-accent="${accent}"]`) };
            return [accent, own.accTx[i]];
          }),
        ),
      };
      for (const [name, colour] of Object.entries(colours))
        expect(contrast(colour, root.bg[i]), `${name} on bg`).toBeGreaterThanOrEqual(4.5);
    });

    // Text on the accent's tint (--accSoft) is --tx, wherever the tint sits: an accent
    // CountChip and an agent's name tag (bg, side, panel), the current file in a file tree
    // (side), a picked side panel row (side, with --tx2 too), a picked Segmented option (bg, panel), a picked @-mention (panel), a template's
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
          // A picked side panel row's second line (the Inbox, Topics).
          if (surface === "side")
            expect(contrast(root.tx2[i], tint), `${accent} tx2 on tint`).toBeGreaterThanOrEqual(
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

    // A side panel list row under the pointer (--accHover, over --side): its text stays
    // readable, and it stands out from the panel clearly less than a picked row (--accSoft, the
    // CEO, 2026-12-09). The accent itself falls short on its own tint, so no row's text is the
    // accent (the lists' titles are --tx: the CEO, 2026-12-09).
    it(`keeps ${theme}'s side panel rows readable under the pointer`, () => {
      const hoverShares = css
        .match(
          /--accHover: light-dark\(\s*color-mix\(in srgb, var\(--accTx\) (\d+)%, transparent\),\s*color-mix\(in srgb, var\(--accTx\) (\d+)%/,
        )
        ?.slice(1)
        .map(Number);
      const hoverShare = (hoverShares?.[i] ?? 0) / 100;
      const softShare =
        Number(css.match(/--accSoft: color-mix\(in srgb, var\(--accTx\) (\d+)%/)?.[1]) / 100;
      expect(hoverShare).toBeGreaterThan(0);
      const short: string[] = [];
      for (const accent of accents) {
        const own = accent === "blue" ? blue : { ...blue, ...tokens(`[data-accent="${accent}"]`) };
        const side = root.side[i];
        const hover = mix(own.accTx[i], side, hoverShare);
        // How far from the panel each stands: the hover at most three quarters of a picked row's.
        const away = (fill: string) => contrast(fill, side) - 1;
        const picked = mix(own.accTx[i], side, softShare);
        if (away(hover) > away(picked) * 0.75)
          short.push(
            `${accent} hover ${away(hover).toFixed(3)} vs picked ${away(picked).toFixed(3)}`,
          );
        for (const [name, color] of Object.entries({
          tx: root.tx[i],
          tx2: root.tx2[i],
          tx3: root.tx3[i],
          tx4: root.tx4[i],
          // A branch's "uncommitted changes" (Repo).
          attnTx: root.attnTx[i],
          // An earlier team's stop reason (Topics).
          err: root.err[i],
        }))
          if (contrast(color, hover) < 4.5)
            short.push(`${accent} ${name} ${contrast(color, hover).toFixed(2)}`);
      }
      expect(short).toEqual([]);
    });

    // Topics' unread dot (--accTx, left of the title) stands out at 3:1, WCAG's non-text
    // contrast, on its row as it is, hovered or picked (Dessy, 2026-12-09).
    it(`keeps ${theme}'s unread dot visible on a row, hovered or picked`, () => {
      const hover = Number(
        css.match(
          /--accHover: light-dark\(\s*color-mix\(in srgb, var\(--accTx\) (\d+)%, transparent\),\s*color-mix\(in srgb, var\(--accTx\) (\d+)%/,
        )?.[i + 1],
      );
      const soft = Number(css.match(/--accSoft: color-mix\(in srgb, var\(--accTx\) (\d+)%/)?.[1]);
      expect(hover * soft).toBeGreaterThan(0);
      const short: string[] = [];
      for (const accent of accents) {
        const own = accent === "blue" ? blue : { ...blue, ...tokens(`[data-accent="${accent}"]`) };
        const side = root.side[i];
        for (const [on, fill] of Object.entries({
          side,
          hovered: mix(own.accTx[i], side, hover / 100),
          picked: mix(own.accTx[i], side, soft / 100),
        }))
          if (contrast(own.accTx[i], fill) < 3)
            short.push(`${accent} ${on} ${contrast(own.accTx[i], fill).toFixed(2)}`);
      }
      expect(short).toEqual([]);
    });

    // A side list's second line (--accDim: --tx3 with some of the accent) reads at 4.5:1 on its
    // row as it is, hovered or picked, in every accent (Dessy, 2026-12-09).
    it(`keeps ${theme}'s side list second lines readable in every accent`, () => {
      const dim = Number(
        css.match(/--accDim: color-mix\(in srgb, var\(--accTx\) (\d+)%, var\(--tx3\)\)/)?.[1],
      );
      const hover = Number(
        css.match(
          /--accHover: light-dark\(\s*color-mix\(in srgb, var\(--accTx\) (\d+)%, transparent\),\s*color-mix\(in srgb, var\(--accTx\) (\d+)%/,
        )?.[i + 1],
      );
      const soft = Number(css.match(/--accSoft: color-mix\(in srgb, var\(--accTx\) (\d+)%/)?.[1]);
      expect(dim * hover * soft).toBeGreaterThan(0);
      const short: string[] = [];
      for (const accent of accents) {
        const own = accent === "blue" ? blue : { ...blue, ...tokens(`[data-accent="${accent}"]`) };
        const side = root.side[i];
        const text = mix(own.accTx[i], root.tx3[i], dim / 100);
        for (const [on, fill] of Object.entries({
          side,
          hovered: mix(own.accTx[i], side, hover / 100),
          picked: mix(own.accTx[i], side, soft / 100),
        }))
          if (contrast(text, fill) < 4.5)
            short.push(`${accent} ${on} ${contrast(text, fill).toFixed(2)}`);
      }
      expect(short).toEqual([]);
    });

    it(`keeps every accent readable in ${theme}`, () => {
      for (const accent of accents) {
        const own = accent === "blue" ? blue : { ...blue, ...tokens(`[data-accent="${accent}"]`) };
        expect(contrast(own.accTx[i], root.bg[i]), `${accent} text`).toBeGreaterThanOrEqual(4.5);
        // The accent as text on --side, the side panel's and the rail's background.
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

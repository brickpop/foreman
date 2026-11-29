---
type: spec
status: built
tags: [feature, ui]
---

# Syntax highlighting

Code in a [review's diffs](./reviews.md#a-reviews-page) (both sides) and in the [Repos file view](./repos.md) is highlighted when its language is one of the CEO's list (the CEO, 2026-11-28: only the most important languages, as minimal as possible). Every other file stays plain text.

- **Languages, by file name** (`ui/src/app/syntax.ts`; adding one is one line there, plus its grammar): `.js .jsx .tsx .mjs .cjs` as TSX; `.ts .mts .cts` as TypeScript (TSX would read a type assertion such as `<number>value` as a tag); `.go`; `.rs` as Rust; `.sol`; `.swift`; `.kt .kts`; `.java`; `.sh .bash .zsh` as Bash; `Makefile`, `GNUmakefile`, `*.mk`; `justfile` (any case), `.justfile`, `*.just`; `.yaml .yml`; `.toml`; `.json .jsonc` (the CEO, 2026-11-29: YAML, TOML and JSON too); `.md .markdown` (the CEO, 2026-11-29): a Markdown file's Source view and its diffs, headings, list markers, quotes and code in the same colours, bold and italic in their own weight and style.
- **Library** (the CEO, 2026-11-29): [refractor](https://github.com/wooorm/refractor) (Prism's grammars, with no global and no auto-run), plus a small Justfile grammar of our own (`ui/src/app/justGrammar.ts`). It returns a tree, turned into text runs that React shows as text: code never becomes HTML.
- **Loading** (the CEO, 2026-11-29): the highlighter and the grammars nearly every repo needs (TypeScript and TSX, Go, Solidity, Bash, Justfile, YAML, TOML, JSON, Markdown) are one chunk (about 16 KB gzip), loaded the first time a file needs it. Rust, Java, Kotlin, Swift and Makefile are each a chunk of their own (about 1 KB gzip), loaded the first time a file in that language opens (`onDemand` in `ui/src/app/highlight.ts`), and so is any language added later. Until its grammar loads, a file shows plain.
- **Diffs**: within each hunk, the old side (kept and removed lines) and the new side (kept and added lines) are each highlighted as one text, so a comment or string over several lines stays right. A hunk that starts inside a comment opened earlier in the file is read as code. A file is highlighted once, when it is first opened, and stays so while folded. The `+`, `-` and space markers stay plain.
- **Large files**: past 5,000 lines, a file or a diff stays plain text (highlighting it would take more than about 150 ms).
- **Colours**: the `--syn*` tokens of the [design system](../design/design-system.md#syntax-colours), mapped in `ui/src/styles.css` from Prism's token types, which become `syn-<type>` classes (Prism's own names, such as `table`, are also Tailwind utilities). A highlighted diff line keeps its added or removed tint, its text in `--tx2` where no token colours it.

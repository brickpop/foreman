---
type: spec
status: partial
tags: [feature, ui, wiki]
---

# Board

The project's **Board** section ([Project page](./project-page.md)): a kanban over wiki entries, compatible with WikiShell. Boards are declared in the project's `wiki/wiki.toml` as `[[board]]` tables, the wiki standard's; cards are entries (by default `type: task`), columns come from a status field, and optional lanes from another field. Moving a card rewrites one frontmatter line, so agents see the change through the file. Parsing and writes: [Wiki engine](../architecture/wiki-engine.md).

## Board declaration

```toml
[[board]]
id      = "sprint"
path    = "/backlog"          # folder the cards come from
name    = "Sprint 07"
where   = ["type=task"]       # filters, AND-ed (default ["type=task"])
status  = "status"            # column field (default "status")
columns = ["todo", "in-progress", "review", "done"]
lane    = "priority"          # optional lane field
lanes   = ["high", "medium", "low"]
```

Several boards can sit over one folder (e.g. "Sprint 07" by priority, and "Findings" with `where = ["type=task", "kind=finding"]`). A board shows exactly what its `where` selects: a sprint board filtering only `type=task` also shows findings, and the fix is a `kind` filter in `wiki.toml`, not special-casing in the UI.

**Columns and lanes**, as WikiShell lays them out (the CEO, 2026-10-17), built by the server: the values declared in `columns` (shown even while empty), then every other status the matching entries carry, each its own column, in a known order for common vocabularies (`todo` before `in-progress` before `review`… and `high` before `medium` before `low`), the rest alphabetically; then a **No status** column for entries without the field, only when there are some. Lanes alike from `lanes`, with a **No `<field>`** lane. So no entry is ever invisible, and an undeclared status is a real column a card can be dragged into. The cards come in path order. Validation of the declaration lives in one place ([Wiki engine](../architecture/wiki-engine.md)): an unknown key, a missing `id` or `path`, an `id` that isn't the standard's (lowercase letters, digits, `_` and `-`, starting with a letter or a digit), a taken `id`, a `where` that doesn't parse or a value of the wrong type is a **problem**, shown in red above the board. An entry under the board's `path` whose header couldn't be read has no fields, so no column can hold it: the board's `unread` lists each, and an amber notice above the columns says `Not on the board: <n entries> whose frontmatter couldn't be read.`, then each entry's title (a button opening it in the side sheet) and its reason. A board without an `id` (or with a taken one) is still listed, under `#<n>`, so its problems show; it can't be moved on.

**From `[[tool.wikiview.board]]`:** boards used to be declared under WikiShell's own key. Before Foreman reads a wiki, it renames those headers to `[[board]]` (and `[[tool.wikiview.graph]]` to `[[graph]]`), deletes an empty bare `[tool.wikiview]`, and commits `wiki.toml` ([Wiki engine](../architecture/wiki-engine.md)). Keys it can't move (a `[tool.wikiview]` table with keys in it, dotted keys) are a problem on every board: `wiki.toml: [tool.wikiview] is no longer read, and still holds: <keys>`; so is a rename that can't be saved (a read-only checkout): `wiki.toml: could not rename the [tool.wikiview] tables to [[board]] and [[graph]]: <error>`. With no board to show them on, they stand where the boards would be. An older WikiShell shows no boards in a renamed wiki: upgrade WikiShell and Foreman together. The rename is removed in Foreman's first release on or after 2027-01-01 ([Technical debt](../../technical-debt.md#the-wikiview-board-rename)).

## Layout

Body padding `24px 24px 48px`, like every project section. Boards are declared in `wiki.toml`: while the HQ lacks it, the section shows the [No wiki yet](./wiki-reader.md#no-wiki-yet) placeholder instead.

- **Toolbar**: the **board switcher** (segmented, one button per declared board; the one shown in the accent, as every segmented control), only when there are several. No view of `wiki.toml` here (the CEO, 2026-11-02): the file is in the wiki, like any other.
- **Grid**: each column 240–320px (the CEO, 2026-10-17), narrowing towards 240px as the screen does, then scrolling horizontally; never wider than 320px, so a wide screen leaves room on the right rather than stretching the cards.
  - **Columns first, lanes inside them** (the CEO, 2026-10-21: the board reads vertically, as WikiShell's does): each column is one box (`--side`, `--line` border, radius 10, padding 8), reaching down to the footer note, all as tall as the tallest (the CEO, 2026-10-21), headed `<Label> <count>` (label 500 `--tx3`, count `--tx4`). Labels come from the column values (`todo` → "To do", `in-progress` → "In progress", `review` → "Review", `done` → "Done", none → "No status"; others title-cased).
  - **Lanes**: with a `lane` field, a column lists its cards grouped by lane, in the board's lane order, each group labelled (12px `--tx4`) e.g. "High priority", or "No priority" for the cards without it, 12px apart. A column lists only the lanes holding its cards; while a card is dragged, every lane of every column shows, a dashed `--line2` outline where it can be dropped. Without a lane field, the column's cards, unlabelled.
  - **Cell** (a lane of a column, or the column without lanes): the drop target, cards 8px apart; its border turns `--acc` while a card is over it, its size unchanged (a cell that shrank under the pointer would slip out from under it).
  - **Card**: `--panel`, `--line` border, radius 8, padding `10px 12px`; hover border `--line3`. The **whole card** drags and opens (the CEO, 2026-10-21): a drag moves it, a click opens it, wherever on it; only the cursor differs, a grab on its top row, a pointer below. Its menu opens only the menu. Top row: the id (the file's basename, Mono 500 11.5px `--tx4`) and the priority (colored, [Design system](../design/design-system.md#chips-and-badges)); the title (14px, line-height 1.4); the assignee's name (12.5px `--tx3`) when the entry has an `assignee` that matches an agent.
- Footer note: `Drag a card to change its status (and its lane). Only those lines of the task's frontmatter are rewritten.`

## Interactions

- **Drag** a card to another cell: sets the board's status field to the column value and, on a board with lanes, its lane field to the lane value when that changes. Only those frontmatter lines change, both in one write (a drop into another lane rewrites two lines, unlike the PRD's "only that line"). The **No status** column and the **No `<field>`** lane take no drops: writing there would remove the field, which isn't a move. The write is guarded by the entry's version: on conflict the card snaps back and an error toast says the file changed. A header the library won't edit safely is refused the same way (a `422`), the toast showing the server's reason. A drop target cell is highlighted while dragging. Success shows a toast naming the fields written ([App shell](./app-shell.md#toasts)). The write is committed as described in [Sandboxes and git policy](../architecture/sandboxes-and-git.md#project-knowledge-base). API: `PUT /api/wiki/:project/card/:board/:path` ([API](../architecture/api.md)).
- **Status menu**: every card has a small menu (keyboard-reachable, and the way to move cards on touch screens) listing the columns (and lanes) by the board's field names, without the no-value ones; choosing one does exactly what a drag does. Drag and drop is native HTML5 ([Tech stack](../architecture/tech-stack.md)).
- **Click** a card: opens the **side sheet**. With the sheet open, clicking another card shows that one in it, from its top, instead of closing the sheet (the CEO, 2026-10-21); clicking anywhere else closes it. While it is open the board gets room on its right as wide as the sheet (its columns keep their width), and opening a card the sheet would cover scrolls the board until the card sits beside it, 16px clear. Desktop only: on a narrower window the sheet covers it all.
- **In the URL** (the CEO, 2026-11-05): `?board=<id>` (none: the first declared) and `?card=<path>` while the sheet shows it. Picking a board, opening a card, showing another in the sheet and closing it are each a step of the browser's history, so Back undoes them one by one, and a link opens the board and card it names.

## Side sheet

Fixed right, 460px to start ([App shell](./app-shell.md#overlays)). **Its width** (the CEO, 2026-12-07): its left edge drags it wider and back, or the arrow keys move it 16px once focused (a separator, `The card sheet's width`, as the [side panel's](./app-shell.md#the-side-panel) edge), from 460px up to what leaves the board 480px beside the rail; the width is kept in this browser, and a narrower window holds it narrower. The board's room on its right and the scroll that brings an opened card beside it follow the width, and when a drag or a key move ends, the opened card is scrolled out from under the sheet again. Under 760px it stays 460px (the whole screen when narrower), with no edge to drag. The edge is the sheet's last Tab stop: opening a card focuses the sheet's own controls.

- Header: the entry's path on disk, `<hq>/<path>` (Mono 12.5px `--tx3`; cut with an ellipsis when long, whole on hover), **`Open in wiki`** (small outline, never wrapped or squeezed; opens the entry in the [Wiki reader](./wiki-reader.md)) and `×`.
- Body (padding `20px 22px 32px`, gap 12): the [frontmatter](./wiki-reader.md#frontmatter), then the rendered entry at sheet sizes (H1 22px, H2 15px, paragraphs 14.5px). Checkboxes are tickable, exactly as in the reader. Under it, a card's [comments](./topics.md#comments-on-a-card).

---
type: spec
status: planned
tags: [feature, ui]
---

# App shell

The frame every screen lives in: a fixed left rail, a main area, and the overlays (drawers, side sheet, modals, toasts). Styles come from the [Design system](../design/design-system.md); the rail follows the design *Compact sidebar and session header*, accepted by the CEO on 2026-11-28.

## Layout

A two-column grid: the rail **56px** (the CEO, 2026-11-28; Dessy's width), main area `minmax(0, 1fr)`, full viewport height (`100dvh`: on a phone, the height left by the browser's toolbars, so the composer is never under them). The frame is the window and never scrolls itself (the CEO, 2026-12-08): positioned, so what is placed absolutely deep in a list (a screen reader's hidden label) stays inside it, and clipped, so no focus or scroll can move it; only its lists and areas scroll. The main area scrolls as a whole, except on a project's [Session](./sessions.md), which fills the height and scrolls inside its terminal. Every screen has the same slim sides, 24px ([Project page → Layout](./project-page.md#layout)).

**One breakpoint** (basic responsiveness): under 760px the rail hides behind a menu button (three lines) at the top left and opens as a 260px overlay. On a project's page the button sits at the left of its bar, which leaves it room; elsewhere the content starts below it; everything else keeps its layout and scrolls horizontally where it needs the width (e.g. the 880px [board](./board.md)). Touch is not a goal (the CEO, 2026-11-28).

Screens: [Dashboard](./dashboard.md); a [Project](./project-page.md), with its sections [Session](./sessions.md), [Inbox](./reviews.md#the-inbox) (a review's page inside it), [Board](./board.md), [Repos](./repos.md), [Wiki](./wiki-reader.md), [Topics](./topics.md), [Team](./project-team.md) and [Settings](./project-settings.md); [Team](./team-page.md), [Agent](./agent-page.md), [Chief of Staff](./chief-of-staff.md#the-page), [Settings](./settings.md). The app opens on the Dashboard (or the last screen, see [UI state](../models/ui-state.md)).

## The rail

One column, `--side` background, `--line` right border, each rail icon with one meaning in the rail (the CEO, 2026-11-28: one column only). Every item is a 40px square, centered in the column (8px each side), its icon or box centered in it, so the current place's background sits evenly around it (the CEO, 2026-11-28; sizes Dessy's, in px; in the narrow overlay, where names show, a 40px-high row from the left, icons and boxes in one column) (`--tx3`, the current place `--raised` `--tx`, an `--acc` outline for keyboard focus), with a [tooltip](#tooltips) and an `aria-label` of its name. **Hovered, no item shows a background** (the CEO, 2026-11-29): an icon (and its name, in the narrow overlay) turns `--tx`, and a coloured tile (Home, a project's box) lightens, `--lift` laid over its own colour (white at 20% in light, 12% in dark; the `lift` utility in `ui/src/styles.css`), a box's initials turning `--tx`, so it stays at 4.5:1 and Home's house at 3:1 (checked in `styles.test.ts`). The More projects menu's rows keep their highlight (a menu, not the rail). Top to bottom (the CEO, 2026-11-28; Dessy's specs):

1. **Home**, fixed at the top: a 36px accent square (`--acc`; the CEO, 2026-12-09) with a house (22px, `--accInk`: 60% of the square, as a box's initials are). A click always goes to the **Dashboard**, where its tile is framed by a 2px `--raised` ring right around its tile, as an open section raises its square (Dessy, 2026-12-08: the tile is filled with the accent already); keyboard focus shows a 2px `--focus` ring 2px out instead, so the two differ. It has no badge (the CEO, 2026-11-29: each project's box has its own). It is a plain link: the [project switcher](#the-project-switcher) opens by its shortcut only.
2. **The middle**, the only part that scrolls when the rail overflows (its scrollbar hidden, a 12px fade at each edge with more beyond it; the current section scrolls into view as the page loads and on a project switch):
   - **The open project's box** (the CEO, 2026-11-28), right under Home: its box as below, opening its Session, with no mark (its Inbox and Session icons, under it, show them), never raised, and no divider under it (Dessy: the box heads its sections). Opening another project puts that one here, and this one goes back among the other boxes.
   - **The open project's sections**, one icon each (20px, on a 36px square: the open one shows raised there, `--raised`, as wide as Home's tile and a box, in the narrow overlay too; the CEO, 2026-12-08): **Session** (a terminal window), **Inbox** (a tray), **Board** (columns), **Repos** (a fork), **Wiki** (a book), **Team** (two people), **Project settings** (sliders).
   - A divider (`--line`), then **every other visible project as a box**: 36px (the CEO, 2026-12-09), radius 6, 2 initials (14px 600) of how it shows, the first letters of its first two words (split on spaces, `-`, `_`, `.`), or the first two letters of its only word (the CEO, 2026-11-29; one only when the word has one), letters and digits only (none left: its id's first two). Its hue comes from its id, the same every time (FNV-1a onto six: blue, green, purple, teal, orange, pink; never amber), in its hue, on a soft tint of it (`--hueBox`, `--hueBoxTx`), readable at 4.5:1 or more. Its mark sits over the box's top right corner, clear of the initials. A click opens its **Inbox** while its badge counts something waiting on the CEO, else its **Session** (the CEO, 2026-11-30); the same for a row of More projects. The open project's box opens its Session. `projectInitials` and `hueOf` in `ui/src/app/rail.ts`.
   - Right after the last box, scrolling with them (the CEO, 2026-11-28), **More projects** (the CEO, 2026-11-28; a chevron pointing down), only while some project other than the open one is [hidden](../models/project-config.md#the-project-record): a menu right of the rail, level with the button, a row per hidden project with its box, name and mark, leaving out the open one, which sits under Home (the CEO, 2026-11-29); Escape closes it, back to the button.

   Off a project (the Dashboard, Settings, the Chief of Staff) there are no sections and no divider: every visible project shows as a box under Home, then More projects.
3. **The footer**, fixed (a `--line` border above), holds only these two:
   - **New project** (a plus): opens [Add a project](./add-project.md).
   - **Foreman settings**, a gear: opens [Settings](./settings.md), and shows active on every Settings page, the team and agent pages included. Sliders and gear never look alike.

The icons are drawn by hand in `ui/src/components/icons.tsx`, like the others: no icon library.

**Which project is open:** every project page starts with [the project's bar](./project-page.md#the-projects-bar), `<project> · <Section>`; the project switcher marks it `Current`, and the browser tab says `<project> · Foreman`. Its box heads the rail's middle, above its sections.

### Badges

One mark per item: a **needs-you badge** (`--attn`, `--attnInk`, Mono 600 10px, radius 9, capped at `9+`) with the count of open [requests](../models/request.md) (reviews included), else a **busy dot**: the status colour of the team's liveliest agent while it awaits the CEO, runs, starts or is queued (none at rest, idle, asleep or stopped).

| Where | Shows |
|---|---|
| Each project in the switcher, and each box | Its badge, else its busy dot, else nothing |
| **More projects** | One mark for the hidden projects: their badge total, else the first busy one's dot |
| Inbox icon | The open project's badge |
| Repos icon | The count of the open project's code repos agents can't use (a [problem](./repos.md#the-list): not on this machine yet, moved, another repo), same badge (the CEO, 2026-11-29): `Repos · 2 repos aren't available` |
| Session icon | The open project's busy dot |

Every mark sits at its item's top right corner (an icon's square or a box, 36px, centered in its 40px item): a count reaches 4px past the corner, so a `9+` stays well inside the rail; a dot (busy, unread) sits just inside the square's corner, 5px from the item's edge, so it reads as the icon's (the CEO, 2026-12-09). The item's tooltip says what it means, after its name. Screen readers hear the mark in the item's name: `Inbox. 2 requests need you`, `Session. running`.

### Tooltips

Every rail item shows its name in a tooltip (the CEO, 2026-11-28; Radix Tooltip): at once when the pointer rests on it (on hover only: its trigger is a wrapper that never takes the focus, so a screen reader hears the item's name once), switching to the next item with no delay, closing as the pointer leaves. It is the app's `Tip`. It sits 4px past the rail's edge, centered on the item (`--panel`, `--line2` border, the overlay shadow, radius 6, 12px `--tx`, no arrow). It reads the name, then the mark: `Wiki`, `Acme Web · 3 requests need you`, `Session · running`, `More projects`. None in the narrow overlay, where the names show. Screen readers hear only the item's name, once: the tooltip is for the eye.

### The project switcher

A HUD to jump to a project (the CEO, 2026-11-28; Dessy's spec). **`Ctrl+Shift+K`** (**`Cmd+Shift+K`** on a Mac; the CEO, 2026-11-28: some macOS browsers act on `Cmd+Alt+P` and `Cmd+Shift+P` in their own bar) opens it from anywhere; pressed again, it closes it. It is caught by the window before the terminal, as Line's `Ctrl+Shift+L` is. `Ctrl+K` alone is not used: shells use it.

- **The box**: centered, `min(520px, 100% − 32px)` wide, 18vh from the top (16px under 760px, leaving room for a phone's keyboard), on the dialogs' dim backdrop (a click on it closes); `--panel`, `--line` border, radius 14, the overlay shadow, no title row. It opens and closes with no motion.
- **The input**, 15px, its placeholder `Go to a project…`, a `--line` border under it. It holds the focus while the switcher is open.
- **The list**, scrolling past 8 rows: each project on this machine with its box (20px), its name (cut with an ellipsis), then its [mark](#badges), `Hidden` on a hidden project and `Current` on the open one (`--tx3`). With nothing typed: the visible projects by name, as the rail lists them, then the hidden ones; the first that isn't the open project starts selected. Typing filters them, case and accents aside, the best first: a name starting with the text, then a word of the name starting with it, then a name holding it, then an id holding it (ties keep the first order); the part of the name that matched is in bold; the first match starts selected. The Dashboard isn't in it: Home goes there.
- **Keys**: ↑/↓ move the selection (`--raised`), round the ends; **Enter** opens the selected project's Session (on the open project, it only closes); **Escape** closes. The pointer selects the row it rests on, and a click opens it.
- Nothing matching: `No project matches “<text>”.`, nothing selected, and Enter does nothing; with no projects at all, `No projects yet.`
- **Focus**: closed without a pick, the focus goes back where it was (the terminal, say); a pick leaves it to the page it opens.
- **Screen readers**: a combobox (the input) controlling a listbox, the selected option its active descendant; each option reads its name, then `hidden`, `current` and its mark: `Ledger, hidden, 2 requests need you`.

`ui/src/components/ProjectSwitcher.tsx`; the list's order and matching in `ui/src/app/switcher.ts`.

**`Ctrl+Alt+↓` / `Ctrl+Alt+↑`** (**`Cmd+Alt+↓` / `Cmd+Alt+↑`** on a Mac: the CEO, 2026-11-28), caught by the window before the terminal (as [Line's](./sessions.md) is) by key position, so any layout works, moves to the next or previous visible project by name, round the ends, keeping the section (a repo's or a review's page opens that section's top, the Repos list or the Inbox). Hidden projects are skipped; from one of them, or from no project, it goes to the first visible one. The switcher's shortcut is caught the same way.

**`Alt+↓` / `Alt+↑`** (**`Option+↓` / `Option+↑`** on a Mac: the CEO, 2026-12-07), one level below, moves to the next or previous section of the open project, in the rail's order (Session, Inbox, Topics, Board, Repos, Wiki, Team, Settings), round the ends; from the project's own page, to the first or the last. Caught the same way, by key position. In a text field holding text (a text box, or an input for text, search, an email, an address, a password or a number) the key stays with the field, where it moves the cursor; in an empty one, or on a checkbox, it switches. On what opens a list or moves in one (a combobox, a menu button, a list, a select) it stays with it: Alt+↓ opens a list, as the platform has it (Dessy). In a terminal, the Session's and the login's, Foreman takes it too, so it never reaches the agent (the CEO, 2026-12-07): inside a session, Claude Code's `/diff` file list scrolls with `Ctrl+↑/↓`, its other keys for it. On a Mac, Option+↑/↓ no longer scrolls the page inside a project; Page Up/Down and Space still do. Off a project page it does nothing. Like the project keys, no hint in the UI shows it.

**Both** wait while a modal dialog or a menu is open (the project switcher, New topic, a menu), so what is open there keeps its context. The board's card sheet isn't modal: with it open they work, as a rail click does (Dessy). After either moves, the new section's area (a region named after it) takes the focus, read out by its name, the next Tab starting in it; not when the focus is still on something that stayed, such as a rail link. Landing on **Session**, the shown agent's terminal takes it instead (its Line when open), ready to type (the CEO, 2026-12-10); with nothing to type into (no team, an agent asleep), the section's area, as elsewhere. Back or Forward to a page the keys opened does the same.

**One list of shortcuts** (the CEO, 2026-12-07; Dessy's design): `ui/src/app/shortcuts.ts` holds every shortcut as data (its keys, by position, `mod` being Cmd on a Mac and Ctrl elsewhere). The handlers (the switcher, the project and section keys, Line, the agent tabs) match keys only through its `matches` and `step`, and the [Keyboard](./settings.md#keyboard) tab and every tooltip show them only through `keyLabel` and its parts, so a changed key shows everywhere at once. A control's own keys (Enter to send, Esc, a list's arrows, Ctrl/Cmd-click) are listed there too, marked shown only, for the page; their handlers keep their plain checks, and `matches` and `step` don't take them (the types refuse it).

**No dragging** (the CEO, 2026-12-07): the rail's links (the Dashboard, projects, sections, More projects' list, Foreman settings) can't be dragged, so a press-and-move does nothing; a click, Ctrl/Cmd-click and middle-click work as anywhere.

**Narrow screens:** the 260px overlay keeps the rail's order, each item with its name beside its icon or box and its badge or dot at the row's right end. **`More projects`** moves to the end of the scroll area, after a divider, and unfolds its list in place; the footer keeps `New project` and `Foreman settings`. Picking anything else closes the overlay.

Data: projects from the [home](../models/home.md), instances from the runtime state ([Deployment](../models/deployment.md)), the badges from open [requests](../models/request.md). All of it updates live from server events ([API](../architecture/api.md)).

## The side panel

Between the rail and the page, 260px at first (`--side`, a `--line` right border), on the **Wiki**, **Repos**, **Inbox** and **Topics** sections only, holding their file trees and lists: the wiki's ([Wiki reader](./wiki-reader.md#file-tree)), the project's repos, each unfolding into its files ([Repos → A repo's page](./repos.md#a-repos-page)), the Inbox's entries, and on a review its changed files ([Reviews → The Inbox](./reviews.md#the-inbox); the CEO, 2026-11-28), or the topics ([Topics](./topics.md#the-list)). The pages have no tree column of their own: one tree only (the design the CEO accepted on 2026-11-28).

- **Always shown** on the four (the CEO, 2026-11-28: they are navigation, not a toggle), whatever is picked: nothing closes it (no toggle shows, and Escape and the backdrop don't). Each rail icon only goes to its section (the Inbox's to `/inbox`, nothing picked, from anywhere, a review included), never opening or closing the panel.
- **Under 760px**, where it covers the page and the menu button, it isn't pinned: on the Inbox and Topics it opens while nothing is picked, and on all four it closes when something is picked (not when a topic or an Inbox entry opens in a new tab with a Ctrl/Cmd, Shift or middle click: this page stays as it is), on Escape, on the backdrop, or from its toggle.
- **Its width is the CEO's** (the CEO, 2026-11-28): dragged by its right border (a `col-resize` cursor; the border also takes focus, and the arrow keys move it 16px) between 180px and 560px, and never so wide that the page beside it keeps less than 480px (Dessy, 2026-11-28: a narrower window holds it narrower, the width set coming back as the window widens), one width for every section's panel, remembered in this browser (`foreman.sidePanelWidth`). Over the page (under 760px) it stays 260px, with no handle.
- **Keyboard:** the trees keep their keys (Tab moves through the rows, Enter or Space opens a file or folds a folder). The panel is a labelled region: `Wiki files`, `Repo files`, `Inbox` (`Changed files` on a review), `Topics`.
- **Under 760px** it opens over the page (as the rail's overlay, a dimmed backdrop), from a toggle named after it (**`Wiki files`**, **`Repo files`**, **`Inbox`**, **`Topics`**; narrow screens are not a goal for the Inbox's) at the right end of the project's bar, and closes when a file is picked, on Escape, or a click beside it. Opening, the keyboard goes to the selected row (else the first); closing, back to the toggle. It never shows on its own as a page loads, and follows the window as it crosses 760px.

## Overlays

| Overlay | Geometry | Layer |
|---|---|---|
| Side sheet (board card) | Fixed right, 460px wide to start, its left edge dragged wider ([Board](./board.md#side-sheet)), never past `100vw`, full height, `--panel`, `--line2` left border | 44 |
| Modals ([Deploy](./deploy-team.md), [Add project](./add-project.md)) | Centered panel `min(520px, 100%)`, at most the window's height less the backdrop padding (it scrolls past that), padding 24, radius 14, on a `rgba(5,6,7,0.55)` backdrop with 20px padding; its title with a close `×` at the right (the CEO, 2026-11-04), as drawers have | 50 |
| Toasts | Fixed 10px below the [project's bar](./project-page.md#the-projects-bar) and the Session's header (both `--barH`, 42px), never over their buttons (the CEO, 2026-11-28); right 20px, 320px wide, gap 8 | 60 |

**A file dropped where nothing takes one** (anywhere but a [Session](./sessions.md)'s terminal or Line and a [topic's composer](./topics.md#the-composer)) does nothing: the browser would open it in the tab, leaving Foreman and its unsent drafts. The window cancels such a drag and drop only when it carries files, so a card dragged on the Board and text dragged into a field work as before.

**A confirm** (`Confirm`, before deleting or weakening safety) starts with the keyboard on **Cancel**. An action that answers later keeps it open meanwhile; failed, it says why under its text in `--err`, read out (`role="alert"`), and stays open.

Drawers and the side sheet overlay the content; they don't push it. Clicking outside a drawer or the side sheet closes it (except on another board card, which the side sheet then shows: [Board](./board.md#interactions)), and clicking a modal backdrop closes the modal. Escape closes the topmost overlay, and modals trap focus. The exception is a modal holding a terminal (the Connect dialog, [Settings](./settings.md#profiles)): it closes through its own buttons only, since Escape belongs to the terminal ([Design system](../design/design-system.md#accessibility-v1-scope)).

## Toasts

In-app mirrors of [notifications](./notifications.md), shown regardless of browser permission.

- Toast panel: `--panel`, 1px `--line3`, radius 10, padding `12px 14px`, `--shadow`, pointer cursor. An 8px colored dot (top margin 6px), a title (600 13.5px) and a body (13px `--tx2`, line-height 1.4), each at most 2 lines, cut with "…" (Dessy, 2026-12-08: a post's first line can be a whole paragraph).
- Dismissed automatically after **6.5 s** (a toast may set its own time: a [reply](./notifications.md#when-they-fire)'s is 3.5 s), never while the pointer or the focus is on it, its time counted again from the start once both have left (Dessy, 2026-12-08: WCAG 2.2.1), on click, or with its **×** (top right, `--tx4`), which only dismisses it. A click on a toast tied to an instance opens that agent in its project's [Session](./sessions.md), one about a review opens it in the project's Inbox; every other toast navigates to the screen it is about (a board move opens the entry in the [Wiki reader](./wiki-reader.md), "project added" opens the project), so every toast click goes somewhere; the × is the way to dismiss without leaving the screen.

| Event | Title | Body | Dot |
|---|---|---|---|
| Instance done | `<Name> is done on <project>` | the handoff summary, e.g. `Idempotency keys handed off to Mara.` | `--info` |
| New request | `<Name> needs you on <project>` | the request summary | `--attn` |
| Deployed | `<Team> deployed to <project>` | `<N> new sessions starting.` (opens the lead's session) | `--ok` |
| Stopped | `<Team> stopped on <project>` | `Worktrees are kept. Other deployments keep running.` (opens the project's Team) | `--tx4` |
| Project created | `<id> created` | `Made its HQ at <path>, with project.toml and a starter wiki.`, `Cloned its HQ into <path>.`, or `Took over the HQ left at <path>, as it was.` | `--ok` |
| Project removed | `<id> removed` | none | `--tx4` |
| Stopped by Foreman (its project is gone) | `Foreman stopped <Team> on <project>` | the reason, e.g. `ledger is gone: all its code repos are missing` (opens the Dashboard) | `--err` |
| Config review resolved | `project.toml` | `Config change merged to main.` (`--ok`) or `Config change rejected.` (`--tx4`) | |
| Board move | `<path>` (e.g. `backlog/LED-44.md`) | `status: <s>`, plus ` · priority: <lane>` when the lane changed | `--info` |
| Notifications enabled | `Notifications on` | `You’ll hear from agents when they finish or need you.` | `--ok` |

# Changelog

What changed in Foreman, newest first. Each section is a git tag.

## Unreleased

### Added
- **Choose an agent's profile on the project's Team page.** Each agent's row ends with a profile dropdown: "Project default", then your profiles. One that can't run is greyed out, with the reason. If the agent is up, you confirm first. It stops, and starts on the new profile the next time it's needed. If a switch cuts an agent's turn, the lead is told.
- **The Deploy dialog lists each agent whose own profile can't run**, and why. It doesn't block Deploy, so you can clear that profile on the Team page.
- **The HQ's folder in an agent's Worktrees menu,** under **HQ → Open folder**, while the HQ is on this machine.
- **Each repo's origin URL on its card** in Repos, under its folder. The HQ's card shows its folder and origin too.

### Changed
- **A whole agent row on the Team page opens its session.** The Session button is gone: click anywhere on the row. The row ends with the profile dropdown instead.
- **The project's Profile setting is now "Default profile (agents without an override)".** Changing it stops only the agents it affects, and they start on the new profile the next time they're needed. Before, they changed only at their next start.
- **The team settings page opens on Members**, now its first tab.
- **API:** `GET /api/projects/:id/repos` returns each repo's `origin` as its URL (`""` when none) instead of a boolean. `POST /api/desktop/open` also takes `{project, folder: "hq"}`. New: `PUT /api/projects/:id/agents/:agent/profile` and `GET /api/deployments/preview`.

### Fixed
- Stopping, restarting or switching an agent no longer cuts a commit or a merge it is running.
- Tabs and links on the team settings page showed in link blue instead of their own colours.

## 0.17.0 (2026-12-17)

### Added
- **Deploy a team when some of the project's repos aren't on this machine.** The deploy dialog names the repos left out, with a link to fix them in Repos. Agents get only the repos they can use, and a tool that needs a left-out one says why. Deploy is refused only when no repo can be used.

### Changed
- **Agents can post in any card's topic** without being tagged there first.
- **The README** starts with what Foreman gives you, with screenshots.

### Fixed
- `just test` on Linux systems whose `sleep` is a multicall binary (uutils, BusyBox).

## 0.16.0 (2026-12-10)

### Added
- **Archived topics.** A card's topic moves by itself to a collapsed "Archived topics" section, last in the list, once its card is done, retired or removed. It comes back if the card reopens. Archived topics still count as unread, and a filter searches them too.
- **Delete a topic** from the ⋯ menu at the right of its header, after a confirm. Its posts go for everyone, agents included.
- **Topics with no posts for 30 days are deleted on their own** (an empty topic counts from its creation). After Foreman has been off or the clock has jumped, nothing is deleted for as long as the gap lasted, up to 30 days.

### Changed
- **Option/Alt+↑/↓ (and Ctrl+Alt+↑/↓) landing on Session** puts the keyboard in the agent's terminal, ready to type. With nothing to type into, the Session section takes it.
- **Confirm dialogs** start with the keyboard on Cancel, and wait for their action: a failure shows its reason and keeps the dialog open.
- **Agent names on a topic page** all look the same: one size and weight, no `@`, each with its status dot. That covers a post's author, whom it asks, the people under the bar and the "Waiting on" lines.
- **Every Topics section can be collapsed.** Active topics and Direct start open; Earlier, Archived topics and Earlier teams start collapsed and show all their topics when opened. A collapsed section shows no rows; its heading shows the unread dot when a topic inside is unread.
- **The Topics panel** starts with a "Filter topics" field and a **+** button for a new topic, with no title row. Its sections are "Active topics", Direct, Earlier and "Archived topics".
- **New topic asks only for a title.** Create opens the topic with its composer ready; the first post and whom it goes to are written there. A title already taken offers **Open it**.
- **With no topic open,** the page offers a **New topic** button instead of a bare "All read.".
- **Inbox and Topics rows** open on click but can't be dragged away, like the rail's links.
- **The unread dot** on Inbox and Topics rows is bigger (10px), with a little more room before the title. A read row's ring is a thin 1.5px.
- **Push on a merge request page** shows the commits to push as a coloured `↑` count, like Push on a repo page. A branch that origin doesn't have yet shows `↑` alone on both pages.
- **API:** `POST /api/projects/:id/topics` creates the topic only (`{title}` or `{card}`); posts, the first included, go through `…/topics/:t/posts`. A taken name's 409 carries `details.topic`. Topics carry `activeAt`, `last` is absent while a topic is empty, and a new `topic.opened` event is sent. Agents don't list empty topics.

## 0.15.0 (2026-12-10)

### Changed
- **Lighter text.** The UI uses the system's own font (San Francisco on a Mac, Segoe UI on Windows) and draws it antialiased. The Geist font is no longer shipped. The terminals, code and diffs keep the system's default smoothing, so they stay as bright as before.
- **Inline code** is a muted sand on a grey chip in both themes. Inside a link or a quote, code keeps that text's colour and has no chip.
- **Session menus:** each item in Worktrees and Project folders has its own icon, and each repo's name is a header in the accent tint.
- **A card's comments in the wiki** fold into one line, "3 comments · Show", so the entry keeps its full width. Show opens the comments in the board's side panel, which the board and the wiki now share.
- **The composer** is a raised box that stands out from the page and from the side panel. Its errors show under the box. The hint ("Enter to send…") is dimmer than the placeholder, and the To chips have more room around them.

## 0.14.0 (2026-12-09)

### Added
- Drop or paste an image into a session or a topic post.
- Every agent name in a topic opens that agent.
- The Topics list shows the 10 most recent topics per group, then "Show more".

### Changed
- A working agent's status dot breathes. An arrow replaces "to" in a post's header.
- Side lists (Inbox, Topics) have a status dot, a subtler second line and counts on the right. Their titles are in the text colour, up to two lines, with a little accent.
- Inline code in rendered Markdown has its own colour.
- The Session bar leaves out the team's name. The rail's status dots sit closer to their icon.

### Fixed
- Topics showed a second scrollbar on the whole section.
- Foreman's own notices made a topic unread.
- Tagging the asker in an answer made the topic wait.
- A topic row's preview showed raw Markdown and a doubled "From Foreman:".

## 0.13.0 (2026-12-09)

### Added
- **Topics:** one messaging model for agents and the CEO. Each agent has its own colour, the same on its avatar, name and chips; the CEO's is the accent. The To chips are one-click toggles. Each post shows its agent's status, its time at the right of its header, and links for Foreman addresses in its text. Posts hold the whole answer, up to 4,000 characters.
- A post for the CEO shows a short toast and counts in the window title.
- A Settings page lists Foreman's keyboard shortcuts. Alt+↑/↓ moves to the previous or next section of a project.
- An open backlog card's side panel can be made wider.
- Ctrl/Cmd-click on a post's buttons opens them in a new tab.

### Changed
- An agent's answer lands in the topic that asked, not in a DM or a file. After posting, an agent's session says only where it replied, without retelling the topic.
- Rail boxes and the open section's square are 40px. Selected and hovered rows in the side lists use the accent tint, and list titles are bold in the accent colour.
- Repo names are checked with the server's rules.

### Fixed
- A tag that would never be answered kept "Waiting on" forever.
- A topic never read before wouldn't open.
- Topics linked to cards that were gone, and showed no title for them.
- Opening a topic from a reply toast scrolled the whole page too.
- The topic id was quoted in the URL.

### Security
- Foreman's own reads in agent folders follow no symlinks and don't block on FIFOs.

## 0.12.0 (2026-12-02)

### Added
- A Dashboard banner while agents run without isolation.
- The browser tab's title shows when the open project needs you.

### Changed
- The lead agent names a wiki entry to the CEO by its link in Foreman, not its file path, and keeps the project's wiki out of everything committed to a code repo.

### Fixed
- Claude Code agents couldn't continue after a restart (a stale session record).
- An ask never reached a teammate, who stayed asleep.
- Agents couldn't read the repos' git ("dubious ownership").
- Merges still opened an agent's submodule repo.
- One unreadable repo stopped "Clean up branches" for every repo.
- Side panel text failed contrast in the light theme.
- Seeding the dev environment repairs a partial sample project.

### Security
- Foreman's own file operations no longer follow symlinks in folders that agents write.
- Foreman no longer writes `.gitmodules` through a symlink an agent controls.

## 0.11.0 (2026-11-30)

### Added
- Push the target branch from a merge request's page.
- The session header has Agent shell, Worktrees (one flat menu, grouped by repo) and Project folders.

### Changed
- The Inbox opens on a landing that reads at a glance, with counts in its chips and group titles as dividers.
- The Review page has Push in its top bar and cleaner file headers.
- The body of a project's Team page is centered.

## 0.10.0 (2026-11-29)

The first tagged release.

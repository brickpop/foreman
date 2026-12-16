---
type: spec
status: partial
tags: [architecture, api, ui, security]
---

# API

The HTTP surface the SPA uses: JSON over HTTP, server-sent events for push, and one WebSocket per terminal. Served by the same binary as the UI ([Overview](./overview.md)). Agents don't use this API: they use the [Team tools](./team-tools.md) tools on the separate team-tools listener.

All endpoints are local-only: Foreman binds `127.0.0.1`. Every request passes the checks in [Security](./security.md#http-hardening) (Host allowlist, Origin check, access token).

## Endpoints

The PRD's surface (indicative; names may still change during implementation, this entry is then updated):

```
GET    /api/home                              {path, folder, projectsProblems, backups}: Foreman's home on this machine and Foreman's folder (real paths), what is wrong with projects.toml, and the HQs not backed up ([{project ("" for Foreman's HQ), path, problem, command (what sets up a missing origin: `cd` into it, then the git steps, one per line, `<its URL>` to fill in; "" otherwise)}]); each empty when nothing
POST   /api/home/restore                      {url} → Restore: Foreman's HQ, while still as its first start made it (its first commit only, nothing changed, no team, no project, no origin), replaced by a clone of url with the CEO's own git: another machine's; it must be on main and hold an HQ's files (204; 400 INVALID, with git's message for a failed clone; 409 EXISTS once the HQ isn't pristine)
GET    /api/desktop                           {canOpen, canTerminal}: whether this machine can open folders in its file manager (macOS; Linux with xdg-open and a display) and in a terminal (Terminal on macOS; on Linux with a display, the first known terminal on the PATH: Security → Opening folders); without, the UI shows no Folder or Terminal button
POST   /api/desktop/open                      {instance} (the agent's folder) | {instance, repo} (its worktree of that code repo, found and refused as for /api/desktop/terminal) | {project, folder: inbox|shared} (the project's files), the folders made if missing → opens it in the desktop's file manager; the server works out the path, never the browser (204; 400 INVALID, also for any other field; 404 NOT_FOUND; 409 NO_DESKTOP, NOT_A_FOLDER for anything but a real folder, and for a worktree NO_WORKTREE, NOT_A_WORKTREE: Security → Opening folders)
POST   /api/desktop/terminal                  {instance, repo} → opens a terminal at the agent's worktree of that code repo of its project, <sandbox>/<repo>; the server works out the path, never the browser (204; 400 INVALID without both, or with any other field or a second value; 404 NOT_FOUND for an unknown agent or repo; 409 NO_WORKTREE before the agent checked the repo out, NOT_A_FOLDER when the worktree is not that real folder inside the agent's sandbox, NOT_A_WORKTREE when a .git in it no longer points where Foreman made it point, NO_TERMINAL: Security → Opening folders)
GET    /api/projects | /api/projects/:id      the record (id, name, path: its HQ, here: whether that HQ is on this machine, remote: its HQ's origin as projects.toml keeps it, files, profile, hidden, code repos: [{id, name: its display name ("" shows the id readable), path, defaultBranch, remote, problem}]), config (parsed), version, problems (`project.toml`'s; a missing or changed repo has its own `problem`); deployments join with the Instance manager
POST   /api/projects                          {id, name?, clone?} → New: the record (id the slug; name its display name, stored as "" when it reads as the id made readable), its files folders and its HQ at <folder>/projects/<id>/hq, with project.toml and a starter wiki; with clone (a git URL or a local path), its HQ cloned with the CEO's own git; or an HQ a removed project left there taken over as it is, with the name given (201 made or cloned, 200 taken over; 400 INVALID, with git's message for a failed clone, or a name over 80 characters or of several lines; 409 EXISTS, also for a project shown as another)
POST   /api/projects/:id/bring                Bring here: a project not on this machine gets its HQ cloned from its remote, with the CEO's own git; its code repos are then located or cloned one by one (200 the project; 400 INVALID with no remote recorded, or git's message for a failed clone; 409 EXISTS when its HQ is here)
DELETE /api/projects/:id                      ?deleteHQ=true&deleteWorktrees=true → remove the project: its record, session logs, harness folders and history; its files stay, its HQ only with deleteHQ, its agents' worktrees (<folder>/worktrees/<id>/) only with deleteWorktrees; projects/<id>/ and worktrees/<id>/ go when left empty (204; 409 DEPLOYED)
POST   /api/projects/:id/repos                {name, path, defaultBranch?, new?} | {name, clone, defaultBranch?} → name is any words, and the repo's id is made from it ([Add a project → Names](../features/add-project.md#names)); with clone (a URL with a host), clone it into <folder>/repos/<the URL's path without .git>, or use the clone already there if its origin matches ([Cloning a repo](../features/add-project.md#cloning-a-repo)), and add it (default branch main, else the clone's); otherwise add an existing code repo at path, with its default branch (main when it has one, else the `defaultBranch` given, one of its branches), or with new, create an empty one on main at a path that doesn't exist yet (400 INVALID, also for the name `hq`, the HQ's, and for a folder in one of Foreman's own, through a symlink too; 409 EXISTS)
PUT    /api/projects/:id/repos/:repo          {path} → Locate: the repo's new path, which must hold its root commit; {clone: true} → clone it from the remote its record keeps into <folder>/repos/ (or use the clone there holding its root commit) (400 INVALID; 409 EXISTS for another repo at that place)
PUT    /api/projects/:id/repos/:repo/name     {name} → rename it, its id made from the name again: when the id changes, agents' worktrees move and open merge requests follow; otherwise only its display name changes. The id is made again even for the name it shows already, so a repo added before (Ledger_API sent "Ledger API") moves to ledger-api; the UI sends nothing for an unchanged name (400 INVALID, 404 NOT_FOUND, 409 EXISTS, 409 DEPLOYED for any rename while a team is deployed on the project)
PUT    /api/projects/:id/repos/:repo/default  {branch} → its default branch, one it has but an agent's: agents start from it, merges go to it unless the lead names another branch; it just sets it, open merge requests keep the branch they go into (400 INVALID)
DELETE /api/projects/:id/repos/:repo          remove it from the project; its folder and branches stay (409 DEPLOYED while a team is deployed on the project)
PUT    /api/projects/:id/profile              {profile} → the profile its agents run on; empty means default (400 INVALID)
PUT    /api/projects/:id/name                 {name} → its display name, any words, one line, at most 80 characters ("" shows its id readable, and a name equal to it is stored as ""); the id stays; allowed while a team is deployed (400 INVALID, 409 EXISTS when another project shows as that already)
PUT    /api/projects/:id/hidden               {hidden} → hides the project (out of the rail's projects, into its More projects menu, last in the project switcher, and off the Dashboard) or shows it again; nothing else changes
GET    /api/projects/:id/repos                the code repos, then the HQ (`hq: true`, named `hq`), each with its default branch, branches (ahead of the default, uncommitted changes, the agent with it checked out) and idle (the agents' worktrees of it on no branch) Each repo says whether it has an `origin`; each of the CEO's branches origin has, its `upstream` ({ahead, behind}, as last fetched).
POST   /api/projects/:id/repos/:repo/fetch    fetch the repo's remotes (the HQ is `hq`), with the CEO's git → {pulled: 0} (404 no such project or repo; 409 NOT_SYNCED with git's reason)
POST   /api/projects/:id/repos/:repo/pull     {branch} → {pulled}: a fast-forward from origin's, one of the CEO's branches only (400 INVALID for an agent's; 409 BUSY while an agent of the project is at work; 409 NOT_SYNCED diverged, a change in the way, or git's reason); moving the default branch tells the lead
POST   /api/projects/:id/repos/:repo/push     {branch} → {pulled: 0}: pushes it to origin's, never forcing (400 INVALID for an agent's; 409 NOT_SYNCED when origin has commits it hasn't)
GET    /api/projects/:id/repos/:repo/tree     ?ref=&path= a folder at a ref, folders first
GET    /api/projects/:id/repos/:repo/file     ?ref=&path= a file at a ref: {path, size, text, binary, tooLarge, markdown, frontmatter, body, links, headings} (over 1 MB: no text; a .md or .markdown file has its frontmatter apart, as the wiki reader's fields, body is its text without it, links its internal links resolved against the commit ({raw, to, anchor, exists, folder, image, outside}: relative from its folder, root-absolute from the nearest wiki.toml above it, else the repo root) and headings their ids)
GET    /api/projects/:id/repos/:repo/image    ?ref=&path= an image file at a ref (the wiki's image types, up to 10 MB; a symlink never), under the wiki images' headers; 404 for anything else
GET    /api/projects/:id/repos/:repo/log      ?ref=&skip=[&all=1] a page of history (with all, every branch's, the ref unread), newest first: {commits, next, total} (total: the commits it holds in all), 50 commits, each with its parents; 404 NOT_FOUND for an unknown project, repo, ref or path
GET    /api/projects/:id/scaffold             the scaffold files the project's HQ lacks ([{file, why, required}]: `index.md`, `wiki.toml`…); POST creates them, never overwriting, commits them as the CEO, and answers what is still missing
POST   /api/projects/:id/inbox                multipart: a field source (drop | paste), then one part file → one image the CEO drops or pastes, saved in the project's files/inbox, which every agent mounts read-only (201 {files: [{name, path}]}, path the same on the host and in the containers; 400 NOT_AN_IMAGE, the content isn't PNG, JPEG, GIF, WebP or SVG; 413 TOO_LARGE, over 5 MB, or the body over its cap; 400 TOO_MANY, a second file; 400 INVALID, not this form; 404 NOT_FOUND; 500 INTERNAL). Nothing is saved on a refusal; each refusal is one sentence the UI shows as it is. A drop keeps its name, cleaned; a paste is named pasted-<local time>; a taken name gets -2, -3 and on; the extension comes from the content; metadata is stripped (Security → Uploaded images)
GET    /api/folders                           ?path=&project= a folder for picking repos, inside $HOME (none: the folder Foreman was started in): {path, home, repo, added?, foreman?, entries: [{name, path, repo, foreman?}]}; foreman: what Foreman's own folder it is (Foreman's HQ, Foreman's projects, the agents' worktrees: never a code repo's); added: with a project, its repo this folder already is, by real path (400 INVALID outside $HOME, 404 for an unknown project)
GET    /api/folders/branches                  ?path= a repo folder's branches, to pick its default branch: {branches, current} (current: its checkout's, "" when detached; 400 INVALID outside $HOME or inside Foreman's home)

GET    /api/teams | /api/teams/:id            definitions, with version and problems; `order` lists the agents in the file's order (the `agents` map loses it)
PUT    /api/teams/:id/agents/:agent           {soul, version}: saves one soul in the team file (version-guarded) → the team

POST   /api/cos                              {opener}: starts the Chief of Staff's session, or types the opener into the running one → {terminal: "cos", proposal: the one on screen or null}; 400 INVALID for an opener holding a line break or any other control character, as it is typed as the CEO's one line (a link anyone can write fills it); 409 NOT_READY (Podman), 409 NOT_CONNECTED (the default profile)
DELETE /api/cos                              stops it (the CEO left the page); the proposal goes with it
POST   /api/cos/proposal                     {id}: writes proposal id, the one on screen; one commit → the team; 409 STALE (replaced, or none), 409 CONFLICT (the team changed since: the CoS is asked again), 400 INVALID

GET    /api/deployments[?status=stopped]      the active deployments, or the stopped ones (400 for another status)
GET    /api/deployments/continuing?team=&project=  {agents}: the team's agents whose first start there would continue an earlier conversation (Deploy's Start fresh); 400 INVALID for an unknown team or a project without a usable profile
POST   /api/deployments                       {team, project, fresh}; fresh (default false) starts every agent on a new conversation instead of continuing its last one there; replaces the team on the project, if another (stopped as by DELETE); 201 the deployment; 409 ALREADY_DEPLOYED (this pair is active), NOT_READY; 400 CANT_DEPLOY
DELETE /api/deployments/:id                   stop
GET    /api/instances                         the instances of the active deployments, with their status, activity line (doing) and sandbox (sandboxPath, worked out from Foreman's folder on each list, never stored)
GET    /api/instances/:id/prompt              {prompt}: the session prompt, exactly as composed for the harness
GET    /api/instances/:id/shell               {command}: the command for a shell in the agent's container, in its sandbox (the folder holding its repos), for the CEO to copy into their own terminal; Foreman never runs it (Security → Container shell). 404 NOT_FOUND (agent or its project); 409 NO_CONTAINER (engine = "direct"), NOT_RUNNING (no container while it isn't live), UNQUOTABLE (a quote, backslash or control character in its folder)
GET    /api/teams/:id/agents/:agent/prompt    {prompt}: the template before any deployment, {placeholders} for its parts
WS     /ws/pty/:instance                      bidirectional PTY bytes + resize
POST   /api/instances/:id/wake            starts an asleep instance, or a stopped one of an active deployment (Start again); both pick up their conversation (204; any other status is left as it is)
POST   /api/instances/:id/restart         stops a running instance (starting, running, idle, awaiting) and starts it again on its project's profile as it is now, continuing its conversation unless the harness changed (204; any other status is left as it is; 404; 409 NOT_READY)
POST   /api/instances/:id/line            {text}: types the CEO's line into the session and sends it (204; 409 NOT_RUNNING)
POST   /api/instances/:id/send-now        releases messages held on a draft as countdown expiry does; waits for idle (204)
PUT    /api/instances/:id/countdown       {paused}: pauses or resumes the countdown of messages waiting on the CEO's draft (204)

GET    /api/requests                          the open requests (today: review requests, one per review; Request → Phasing)
POST   /api/requests/:id/resolve              {answer}
POST   /api/requests/:id/dismiss              closes it unanswered, telling the lead of an escalation (200 the request; 409 NOT_OPEN; 400 INVALID for a review)
GET    /api/projects/:id/topics               [?deployment=<id>] the project's card, free and foreman topics, and the DMs of one deployment (the active one, or a stopped one given, read-only), most recently active first: [Topic] (posts: how many, last: its newest post, absent while it has none, activeAt: that post's time, else the topic's creation, the list's order, unread, readId, unreadForCeo: its posts for the CEO after readId, waiting: the tags that wait for an answer) (404 for an unknown project, or a deployment of another)
GET    /api/projects/:id/topics/:t/posts      [?after=<post> | ?before=<post>] a PostsPage: at most 50 posts, always oldest first (the newest, the first after a post, or those just before one; `after=0` is from the first post, for a topic never read), older and newer saying what is left (400 INVALID with both, an empty, non-numeric or negative id, or `before=0`)
POST   /api/projects/:id/topics               NewTopic {title | card} → the CEO opens a topic, with no post: a free one, named ceo:<slug of the title>, or a card's (its slug, a card in backlog/ or backlog/archive/); its posts, the first one included, go through POST …/topics/:t/posts (201 the Topic, posts 0; 400 INVALID with details.field title or card; 409 EXISTS with details.field and details.topic, the id of the topic that has the name, to open it instead)
POST   /api/projects/:id/topics/:t/posts      NewPost {text, tags, back?} → the CEO's post: tags are agents of the team on the project, each waiting for its answer (a DM: only its two); never in foreman (201 the Post; 400 INVALID with details.field text, tags or back)
POST   /api/projects/:id/topics/:t/posts/:post/stop-waiting  {instance} → the post, its tag of instance `stopped`, and the CEO's older tags of instance in the topic that still wait: the CEO stops waiting on its own tag, and the agent is neither woken nor told; again on a stopped one, the post as it is (200; 400 INVALID, details.field instance: not the CEO's post, no tag of that agent that waits there, or one answered or expired; 404 NOT_FOUND: no such project, topic or post, or the post isn't in that topic) ([Team message → The CEO stops waiting](../models/team-message.md))
POST   /api/projects/:id/topics/:t/read       {upTo} → the CEO's read position, forward only, never past the newest post (204; 400 INVALID, details.field upTo)
DELETE /api/projects/:id/topics/:t            the topic, whole: its posts, their tags (those still waiting or queued too) and its read position, in one transaction; any kind, DMs and foreman too (204; 404 NOT_FOUND: no such project, or not its topic) ([Team message → Deleting a topic](../models/team-message.md#deleting-a-topic))
GET    /api/pipeline?project=                 work items and merge requests (open, and merged in the last 7 days)
POST   /api/projects/:id/cleanup              {uncommitted} (body required) → removes what agents running nowhere left on the project, only what is safe, and with uncommitted their worktrees with uncommitted work too, each one's changes first kept under refs/foreman/cleaned/<time>/<agent>/<repo> (its entry in removed then carries files and backup) → {removed, kept, failed} (see the branch cleanup's POST for failed and the whys) ([Project team → Earlier teams](../features/project-team.md#earlier-teams))
GET    /api/projects/:id/branch-cleanup  what the branch cleanup offers in the project's code repos, read side by side, by repo then branch → [{repo, branch, agents, state (merged, superseded, unmerged), supersededBy?, legacy, stays?, stray?, free?}] (free: the agent of the project, not at work, whose worktree is detached first when the row is picked, set only when it can be freed: then stays is "", and the rows of the same free and branch in other repos are its siblings; stray: the folder of the stray worktree holding it, removed first when it is picked; then stays is only an open review's reason, "" when it can go: changes not committed there and a merge under way aren't checked until the POST, which keeps it with why) ([Repos → Branch cleanup](../features/repos.md#branch-cleanup))
POST   /api/projects/:id/branch-cleanup  {branches: [{repo, branch}]} → {removed, kept, failed}: deletes the pick, each in its repo, checked again; what stays, stays (one in a repo the project hasn't, or a missing one, is kept, with why). A free branch is freed in every sibling or none: all its siblings must be picked; removed then holds, next to each branch, {agent, repo, what: "detached", branch} for each worktree left idle; when it can't, every sibling is kept with one why. Both cleanups answer {removed, kept, failed}, each always a list (never null): failed is [{repo, why}], a repo Foreman couldn't read, where nothing more was tried (what it removed there before is in removed), and the run goes on with the next repo. A why in kept or failed is a short sentence for the user, never git's output, a path or a command (those go to the server log, with project, repo and branch); the one ref named is where a branch only partly freed keeps its head. A non-2xx means nothing changed: 404 no such project, 400 a bad body, 500 "Foreman couldn't read the project's repos" only when something fails before the first change. A picked repo the branch cleanup can't read is in failed with its picks untried (one no pick names isn't reported), and every sibling of a free group there is kept, "Foreman couldn't read <repo>"
GET    /api/reviews?project=<id>              a project's open reviews and its 20 decided last (by when), newest first, with their merge requests and status, without comments (Review); 400 without project
GET    /api/reviews/:id                       one review, with its comments where they are now ({now, outdated} each); 404
GET    /api/reviews/:id/diff                  [?since=1] [{repo, target, head, since, diff, gone, targetGone, submodules, submodulesUnread}] per repo open in it: against its target, or from the head at the last Request changes; targetGone (no head, no diff) when its target's branch was deleted outside Foreman; submodules: [{path, urls, was, twice}], each submodule the branch adds (was []) or points at other URLs since it parted from its target, and any path its .gitmodules names twice (twice: urls lists every URL named for it, since which one git fetches can't be told from the file), read from .gitmodules on both sides, whatever since says; a relative URL resolved against the repo's origin (git itself goes by the branch's remote and the CEO's insteadOf rules, so it may differ) ([] when none, and for a decided repo; a submodule with no URL isn't one); submodulesUnread: why they couldn't be read (a malformed .gitmodules, a broken repo), never shown as none ("" once read)
POST   /api/reviews/:id/comments              {repo, path, side, line, commit, snippet, body} (no repo: general): a draft comment; 200 the comment; 400 INVALID; 409 NOT_OPEN
PUT    /api/reviews/:id/comments/:comment     {body}: edits a draft; 204; 409 SENT
DELETE /api/reviews/:id/comments/:comment     deletes a draft; 204; 409 SENT
POST   /api/reviews/:id/changes               {note}: Request changes: the drafts and the note to the lead in one message; 204; 400 INVALID (neither)
POST   /api/reviews/:id/merge                 {heads: {<repo>: <commit>}, landing?}: merges each repo named, at the commit the CEO read, its full hash, against its target onto where it lands: landing (the CEO's name, any but an agent's; its target's own name lands on it), else the lead's, else the target (Pipeline and merges → Where a merge goes); 204; 400 INVALID, nothing merged (a bad landing name, or one that is a branch at another commit than a repo's target); 409 NOT_MERGED says, per repo, why one didn't (a conflict: the lead is told to merge its target in; the CEO's checkout in the way; the branch moved since that commit), the others merged; 409 NOT_OPEN
POST   /api/reviews/:id/dismiss               {note, dropBranches, stopTeam}: stops the team first when asked (an error dismisses nothing), ends it unmerged in every repo open, drops its branches (kept under refs/foreman/dismissed/) when asked, and tells a lead whose team keeps working to stop, with the note if any → {kept: [{repo, branch, why}]}, the branches it couldn't drop (a git error); 400 INVALID to drop the branches of a team left running; 409 NOT_OPEN

GET    /api/wiki/:project/tree | /entry/:path | /boards     the tree; one entry: its Markdown and lookup tables (Wiki engine → Rendering; reading it marks it seen); every board with its cards. An entry whose frontmatter can't be read carries frontmatterError (on its tree node and its entry), and each board lists those under its path in unread [{path, label, error}], never as cards
GET    /api/wiki/:project/image/:path         an image an entry links to, inside the wiki (Wiki engine → Rendering); 404 for anything else
PUT    /api/wiki/:project/checkbox/:path      {line, done, version}: 204; 409 CONFLICT when the entry changed, 400 INVALID when there's no checkbox on that line, 422 REFUSED when the page has become a link to a file elsewhere or to a dot path such as .git, 500 INTERNAL when the write fails
PUT    /api/wiki/:project/card/:board/:path   {value, lane, version}: status to value, and lane when not empty; 204; 409 CONFLICT, 400 INVALID (no status, a lane on a board without lanes, a card with no frontmatter such as an index.md), 404 when the card isn't on that board, 422 REFUSED when the wiki library refuses the write (a frontmatter it can't edit safely, or a page that has become a link to a file elsewhere or to a dot path such as .git), with its reason

GET    /api/settings | PUT /api/settings       this machine's settings (~/.foreman/settings.toml, the look included: theme, accent, terminalFont, terminalFontSize; foreman_folder never: not served, and kept as the file has it on a PUT), version, problems; PUT sends {settings, version}: 409 on a stale version, 400 with the problems when invalid; nothing is committed
GET    /api/instructions | PUT /api/instructions  the CEO's instructions to every agent, Foreman's HQ's instructions.md: {text, version} (version "" while the file doesn't exist); PUT sends {text, version}: 409 on a stale version; one commit each
GET    /api/harnesses                         the supported harnesses: their command, newline keystroke, and how a profile connects (login: a terminal; endpoint: a form)
GET    /api/profiles                          the CEO's profiles (each a harness and its credentials, shared by every project): name, harness, connected; default first
POST   /api/profiles                          {name, harness} → 201 the profile, with no login yet (400 INVALID: a bad name or an unsupported harness; 409 EXISTS)
DELETE /api/profiles/:name                    deletes it and its login, ending its login terminal (204; 400 INVALID for default; 404)
PUT    /api/profiles/:name/harness            {harness} → the profile on that harness: the old one's credentials removed (everything in its folder but profile.toml; nothing for the same harness), its login terminal ended (400 INVALID for an unknown harness; 404)
POST   /api/profiles/:name/connect            start its harness login in a terminal → {terminal}: open it with WS /ws/pty/:terminal (404; 400 INVALID for a harness set in a form, Pi)
DELETE /api/profiles/:name/connect            end its login, if one runs (the Connect dialog closed) → 204
GET    /api/profiles/:name/endpoint           a Pi profile's model server: {url, model, contextWindow, maxTokens, apiKeySet}, zero when unset; the key is never sent (400 INVALID for a login harness; 404)
PUT    /api/profiles/:name/endpoint           {url, apiKey, model, contextWindow, maxTokens} → 204; an empty apiKey keeps the one set (400 INVALID with the reason; 404)
POST   /api/profiles/:name/endpoint/models    {url, apiKey} → the ids the server lists (GET <url>/models, asked from Foreman; an empty apiKey uses the one set); 502 UNREACHABLE with the server's error (400 INVALID; 404)
GET    /api/maintenance                       {running, engine, podman, images}: the engine running now (podman or direct) and its state; why Podman can't be chosen ("" when installed); each image's name, ref, state, last build log
POST   /api/maintenance/rebuild               202: rebuild the images without cache; GET /api/maintenance follows it

GET    /api/setup                            the setup checklist: [{kind, subject, state, detail, log, machine?}] in order ([First run](../features/first-run.md))
POST   /api/setup/podman/start               202: start the stopped Podman machine (macOS); the checklist follows it
POST   /api/setup/podman/machine             {cpus, memory (GiB)}: 202, create and start the Podman machine (macOS) in the background; 409 CANT_CREATE when out of bounds or a machine exists
GET    /api/events                            SSE: requests, status, file changes
```


A project's [Topics](../features/topics.md) page reads its topics and posts with `/api/projects/:id/topics…`, and lists the stopped teams whose DMs it shows with `/api/deployments?status=stopped`. Every `:t` route checks the topic is the project's, else 404 NOT_FOUND. The model is [Team message](../models/team-message.md); the types are `internal/messaging/types.go`, generated into `ui/src/api/types/messaging.ts`. A refusal of one field of the body carries it as `details.field`. A refusal is one full sentence that says what to do, naming agents as the CEO knows them. A post's typed link is `branch` for a handoff, and for a post `wikiPath` when it ends in `.md`, else `branch`: a branch whose name ends in `.md` is never a link, so this is exact. A contribution's post names only its title (`Contribution: <title>`): its draft is a host file, never shown. `unread` counts only posts by others: the CEO's own post is never unread, and doesn't move its read position. A post's `forCeo` is true when it answers a tag the CEO wrote (the one way an agent replies to the CEO), fixed when it is written; a topic's `unreadForCeo` counts those after `readId`, and the list's refetch on `topic.post` and `topic.read` keeps it current.
Its Repos section reads its repos read-only with `/api/projects/:id/repos…` ([Repos](../features/repos.md)); its Team section lists the agents' worktrees from the same list, each branch naming the `agent` that has it checked out ([Project team](../features/project-team.md)).
The project routes answer with the project as it is now; a refusal is 400 INVALID, 409 EXISTS or 409 DEPLOYED with the reason. Removing a project deletes its history too ([Add a project → Removing a project](../features/add-project.md#removing-a-project)).
Resource ids: project = its name (unique in any case); team = team id; instance = `agent@project` (one team per project at a time; agent ids are unique within a team only, so the agent behind an instance is found through its deployment's team, see [Team definition](../models/team-definition.md#schema)); deployment = `team@project`.

## Error format

```json
{ "error": "Human readable message", "code": "MACHINE_CODE", "details": {} }
```

`details` is optional. Clients branch on `code`; messages never leak internals (paths outside the home, tokens, stack traces).

`details.field` is the request-body key a refusal is about, so a form shows it under that field and locks only that one. It is `name` (adding, creating, cloning or renaming a repo; renaming a project; a new project's display name) or `id` (a new project's id, also when the id made readable shows as another project's name), and on the topics endpoints the topic's `title` or `card`, or a post's `text`, `tags` or `back`. It comes only with `INVALID` and `EXISTS`, on the project, repo and topics endpoints, and is absent on every other refusal: `{"error": "Another repo shows as “Web” already: pick another name.", "code": "EXISTS", "details": {"field": "name"}}`. A topic's name taken also carries `details.topic`, the id of the topic that has it, so the UI can offer to open it (absent when that topic is gone): `{"error": "A topic named ceo:plan exists already: write in it, or pick another title.", "code": "EXISTS", "details": {"field": "title", "topic": 12}}`.

| Status | Meaning |
|---|---|
| 200 / 201 / 204 | Success / created / no content |
| 400 `INVALID` | A refusal of what the request asks, its sentence saying why (with `details.field` on the project and repo endpoints) |
| 400 `BAD_REQUEST` | A body that isn't the JSON the route expects |
| 401 / 403 | Missing access token, or a failed Host or Origin check: a plain-text answer from the access guard, not this format ([Security](./security.md)) |
| 404 `NOT_FOUND` | Unknown project, team, instance, entry…, or an endpoint the server doesn't have (never the web app's page) |
| 409 `CONFLICT` | Guarded write against a stale version |
| 409 `EXISTS` / `DEPLOYED` | A name already taken; a project or team a running team needs |
| 409 `ALREADY_DEPLOYED` | Deploying a team to a project it's already on |
| 400 `CANT_DEPLOY` | A deploy that can't go ahead: the team or the project has problems, or none of its code repos can be used here (one that can't is left out, not refused) |
| 409 `NOT_READY` | Deploying or waking an agent before Podman runs and the instances are restored ([First run](../features/first-run.md)) |
| 500 `INTERNAL` | Anything unexpected (logged with details server-side) |

Other codes belong to one route, and are listed with it above.

## Version-guarded writes

Every file-backed object the UI can change (wiki entry, team definition, settings, instructions) is served with a `version`: the `wiki` engine's `FileVersion` of the file, the first 16 bytes (128 bits) of its SHA-256, as 32 hex characters. Writes send the version they were based on:
- matching version → write, respond with the new version;
- different version → `409 CONFLICT`; the UI shows an error and reloads the object. Never last-writer-wins.

Wiki writes are carried out by the [wiki engine](./wiki-engine.md) (single-field frontmatter rewrite, single-character checkbox flip). A checkbox is identified by its source line, the way the engine keys checkboxes, and the version guard makes that safe: if the entry changed since the UI read it, the line may have moved, and the write is refused with `409`. (The PRD sent an `index`.)

## Events

`GET /api/events` is one SSE stream per browser tab. Each event is one `data:` line holding `{"type": …, "data": …}` (the Go `events.Event`), so the browser needs one handler for every type; the client refetches or patches its cache. A client that falls behind is cut off, and refetches on reconnect.

| Type | When | Payload |
|---|---|---|
| `request.created` / `request.resolved` | Workflow creates or resolves a request | the request |
| `review.withdrawn` | the lead, or Foreman, withdrew a review ([Reviews → Withdrawn](../features/reviews.md#withdrawn)) | review, deploymentId, lead, by (`lead` or `foreman`), lostDrafts |
| `instance.status` | an instance changes status or task | id, status, task |
| `instance.draft` | messages wait on the CEO's draft in an agent's terminal, each countdown step, when the draft goes out (they still wait, for the agent's next idle), and when they are delivered | id, waiting (0: the notice goes), onDraft (false once the draft went out), leftMs, counting, paused |
| `instance.doing` | an agent's harness reports a step of its work (a hook): its new activity line ([Harness adapters → Activity lines](./harness-adapters.md#activity-lines)) | id, doing (line, at) |
| `deployment.created` / `deployment.stopped` | | deployment |
| `topic.post` | a message is stored in a topic, the CEO's or an agent's (not the CEO's answer to an escalation, which has no topic), or the CEO stops waiting on one of its tags | projectId, topicId, post: as `GET …/posts` returns it |
| `topic.opened` | the CEO opened a topic with no post (one opened by a post sends `topic.post`) | projectId, topicId |
| `topic.read` | the CEO's read position in a topic moved | projectId, topicId, readId |
| `topic.deleted` | a topic was deleted, by the CEO or on its own after 30 days with no post | projectId, topicId |
| `team.action` | an agent called a git tool | the action |
| `pipeline.changed` | a work item changes stage or checks, or a merge request is created, changes checks, gets a PR or changes state | the work item or merge request |
| `wiki.changed` | a project wiki's content changed (an entry, `wiki.toml`, or an image its entries link to); only on a real change, by content | `project`, `paths` (entries added, edited or removed, and `wiki.toml`; empty when only a linked image came or went), `versions` (each path's new version, `""` once gone) |
| `config.changed` | `project.toml`, a team file, settings or the instructions changed (incl. parse errors) | `object` (`project`, `team`, `settings`, `instructions`), `id`, `version` (empty once the file is gone), `problems` |
| `projects.changed` | projects or their repos appeared, went or changed (a repo added, located, removed, gone missing), or `projects.toml`'s problems changed | `{}`: refetch the project list and `GET /api/home` |
| `setup.changed` | Podman appeared, started, stopped or failed; the instances were restored; the background image build started or ended | `{}`: refetch the checklist |
| `cos.proposal` | the Chief of Staff proposed a team (checked), or the one on screen is gone (created, stale, the session ended) | the proposal (`id`, `team`, `current`: the team as it is, null for a new one), or null |

The notifier also derives browser notifications and toasts from these events on the client ([Notifications](../features/notifications.md)). On reconnect, the client refetches what it shows (SSE `Last-Event-ID` replay is not required).

## PTY WebSocket

`WS /ws/pty/:instance`:
- On connect, the server sends a **snapshot** of the current terminal state (screen, scrollback, cursor, modes; [Terminal state](./terminal-state.md)), then live output. An instance without a session is a `404`, before the upgrade.
- **Binary frames** carry raw terminal bytes, both ways (keystrokes in, output out).
- **Text frames** carry JSON control messages: `{"type":"resize","cols":120,"rows":40}` from the client; `{"type":"exit","code":…}` from the server (a `status` message is planned with instance statuses). Unknown control messages are ignored on both sides.
- Several clients may attach to one instance (two browser tabs); all receive output, any may type. The PTY size follows the most recent resize.
- A viewer that falls more than 1024 output chunks behind is dropped, so a slow tab never stalls the agent. The server closes it with code `1013` (try again later); the client reconnects at once, clears its screen and receives a fresh snapshot. Other disconnects are retried with a backoff from 250 ms up to 5 s. After the `exit` message the server closes normally (`1000`) and the client doesn't reconnect.
- The upgrade request passes the same Origin and token checks as the HTTP API: browsers do not apply the same-origin policy to WebSockets.

`POST /api/instances/:id/line` is the line-input alternative (mobile or paste): the text plus Enter is written to the PTY as the same raw bytes typing would produce. Foreman attaches no side effects to either path ([Sessions](../features/sessions.md#talking-to-the-team)).

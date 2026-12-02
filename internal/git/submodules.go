package git

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// Submodules in the agents' worktrees
// (wiki/product/architecture/sandboxes-and-git.md#submodules). A worktree keeps
// its submodules' git data under its own git dir (<repo>/.git/worktrees/<name>/modules),
// read-only in the container like the rest of .git: Foreman checks them out,
// on the host, at the commits the branch pins, and agents move a pin with
// set_submodule. Nothing is written to the repo's own .git/config: the URLs
// are passed on each command.

var (
	// ErrGitmodulesChanged means the worktree's .gitmodules isn't the
	// committed one (changes not committed, a symlink, a FIFO), or the index
	// holds it unmerged or as a link: a submodule can't be added to it.
	ErrGitmodulesChanged = errors.New("git: .gitmodules has changes not committed")
	// ErrBadPath means a submodule path that isn't a plain path inside the worktree.
	ErrBadPath = errors.New("git: not a path inside the worktree")
	// ErrNotSubmodule means the path isn't a submodule of the repo.
	ErrNotSubmodule = errors.New("git: not a submodule")
	// ErrSubmoduleExists means the path is taken: a submodule or files already.
	ErrSubmoduleExists = errors.New("git: the path is taken")
	// ErrBadURL means a URL Foreman doesn't fetch from.
	ErrBadURL = errors.New("git: not an allowed URL")
	// ErrUnknownRef means the submodule's repo has no such branch, tag or commit.
	ErrUnknownRef = errors.New("git: no such branch, tag or commit")
	// ErrNeedsCredentials means a fetch was refused for lack of credentials,
	// which Foreman never lends: a private repo.
	ErrNeedsCredentials = errors.New("git: the repo needs credentials")
)

// ReplacedSubmodulesError lists the submodules whose folder holds something
// other than their checkout: files of the agent's own, in place of the
// submodule. A commit would keep the submodule and lose the files.
type ReplacedSubmodulesError struct{ Paths []string }

func (e *ReplacedSubmodulesError) Error() string {
	return "git: files in place of the submodules " + strings.Join(e.Paths, ", ")
}

// SubmoduleConflictError lists the submodules an unfinished merge left
// conflicted: no markers to resolve, a commit to pick.
type SubmoduleConflictError struct{ Paths []string }

func (e *SubmoduleConflictError) Error() string {
	return "git: submodule conflicts in " + strings.Join(e.Paths, ", ")
}

// NestedReposError lists the git repos inside a worktree that aren't its
// submodules: a commit would record each as a bare pointer to a commit no one
// else has.
type NestedReposError struct{ Paths []string }

func (e *NestedReposError) Error() string {
	return "git: repos inside the worktree that aren't submodules: " + strings.Join(e.Paths, ", ")
}

// SyncSubmodules checks the worktree's submodules out at the commits its
// branch pins, fetching what's missing, and removes the ones the branch no
// longer has (left behind by a switch or a merge, and otherwise committed
// back by the next commit), when nothing was changed in them. Nested
// submodules too when recursive.
func (g *CLI) SyncSubmodules(ctx context.Context, dir string, recursive bool) error {
	defer g.lock(ctx, dir)()
	if err := dropLeftovers(ctx, dir); err != nil {
		return err
	}
	return g.update(ctx, dir, recursive)
}

// update checks each submodule out at the commit the branch pins, with the
// URLs of the branch's .gitmodules, so nothing is written to the repo's
// .git/config, and always as a checkout: a .gitmodules can ask for a merge,
// a rebase or none. Foreman does what `git submodule update --init` would,
// itself (updateOne): git would go into each submodule through its .git,
// which an agent can write.
//
// One submodule at a time, so each finds its own way. First the CEO's own
// checkout of the repo, when it holds the pinned commit: local, so nothing
// is downloaded, and only what the CEO fetched, which agents can already read
// (the repo's .git is mounted in their containers), so no credential is lent
// (the CEO, 2026-10-30; first since 2026-11-04: every worktree keeps its own
// submodule data, so downloading was every agent's, every repo's). Else the
// network, the pinned commit only (shallow, the CEO, 2026-11-04): an SSH URL
// is tried over https, where a public repo answers without credentials.
func (g *CLI) update(ctx context.Context, dir string, recursive bool, paths ...string) error {
	urls, err := submoduleURLs(ctx, dir)
	if err != nil || len(urls) == 0 {
		return err
	}
	byPath, err := submoduleNames(ctx, dir)
	if err != nil {
		return err
	}
	links, err := run(ctx, dir, "ls-files", "--stage", "-z")
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range strings.Split(links, "\x00") {
		info, path, ok := strings.Cut(entry, "\t")
		if !ok || !strings.HasPrefix(info, "160000 ") || (len(paths) > 0 && !slices.Contains(paths, path)) {
			continue
		}
		name := byPath[path]
		copy := ceoCopy(ctx, dir, name)
		// Only a copy holding the commit is tried: one that fails halfway
		// would leave the submodule fetching from it, never the network.
		if copy != "" && hasCommit(ctx, copy, strings.Fields(info)[1]) {
			// Never recursive with file allowed: a nested .gitmodules could
			// name any repo on the machine. Its nested ones go the usual way.
			local := g.updateOne(ctx, dir, false, false, name, copy, path, strings.Fields(info)[1], "-c", "protocol.file.allow=always")
			if local == nil && recursive {
				local = g.update(ctx, filepath.Join(dir, path), true)
			}
			if local != nil {
				errs = append(errs, fmt.Errorf("%s: from the CEO's checkout: %w", path, local))
			}
			continue
		}
		err := g.updateOne(ctx, dir, recursive, true, name, httpsOf(urls[name]), path, strings.Fields(info)[1])
		switch {
		case err == nil:
			continue
		case copy == "":
			err = fmt.Errorf("%w; not in the CEO's checkout either (git submodule update --init %s there fills it)", err, path)
		default:
			err = fmt.Errorf("%w; nor in the CEO's checkout (a git fetch there may bring the commit)", err)
		}
		errs = append(errs, fmt.Errorf("%s: %w", path, err))
	}
	return errors.Join(errs...)
}

// updateOne checks the submodule name out at path on commit, fetched from
// url when missing; shallow fetches only that commit (extra: more git
// config, put after fetch's own so it wins). Its git folder is
// <dir's git folder>/modules/<name>, made on first use with origin url, and
// its core.worktree names path, which is how Foreman's git finds it (locate).
// Like git submodule update, a checkout that would overwrite changes fails.
func (g *CLI) updateOne(ctx context.Context, dir string, recursive, shallow bool, name, url, path, commit string, extra ...string) (err error) {
	if name == "" || !filepath.IsLocal(name) || !filepath.IsLocal(path) {
		return fmt.Errorf("%w: %s is no submodule .gitmodules names", ErrNotSubmodule, path)
	}
	gitDir, err := run(ctx, dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	module, sub := filepath.Join(strings.TrimSpace(gitDir), "modules", name), filepath.Join(dir, path)
	// Not checked out yet: its folder holds nothing to keep, as for a
	// fresh clone.
	_, err = os.Lstat(filepath.Join(sub, ".git"))
	fresh := err != nil
	_, err = os.Stat(filepath.Join(module, "HEAD"))
	made := err != nil
	if err := linkSubmodule(ctx, dir, module, sub, url); err != nil {
		return err
	}
	defer func() {
		if err != nil && fresh { // nothing half checked out
			_ = os.Remove(filepath.Join(sub, ".git"))
			if made {
				_ = os.RemoveAll(module)
			}
		}
	}()
	if !hasCommit(ctx, sub, commit) {
		args := append(slices.Clone(extra), "fetch", "--quiet")
		if shallow {
			args = append(args, "--depth", "1")
		}
		if _, err := g.fetch(ctx, sub, append(args, "--", url, commit)...); err != nil {
			return err
		}
	}
	switch head, err := run(ctx, sub, "rev-parse", "--verify", "--quiet", "HEAD"); {
	case fresh:
		_, err = run(ctx, sub, "checkout", "--quiet", "--force", "--detach", commit)
		if err != nil {
			return err
		}
	case err != nil || strings.TrimSpace(head) != commit:
		if _, err := run(ctx, sub, "checkout", "--quiet", "--detach", commit); err != nil {
			return err
		}
	}
	if recursive {
		return g.update(ctx, sub, true)
	}
	return nil
}

// linkSubmodule makes module the git folder of the submodule folder sub, if
// it isn't yet (with origin url), and links the two both ways: module's
// core.worktree names sub, and sub's .git names module. Foreman writes the
// .git and never reads it: agents and the CEO's shell find the submodule
// through it.
func linkSubmodule(ctx context.Context, dir, module, sub, url string) error {
	if err := os.MkdirAll(sub, 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(module, "HEAD")); err != nil {
		if _, err := run(ctx, dir, "init", "--quiet", "--bare", module); err != nil {
			return err
		}
		for _, kv := range [][2]string{{"core.bare", "false"}, {"remote.origin.url", url}, {"remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*"}} {
			if _, err := run(ctx, dir, "config", "--file", filepath.Join(module, "config"), kv[0], kv[1]); err != nil {
				return err
			}
		}
	}
	if info, err := os.Lstat(filepath.Join(sub, ".git")); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%w: %s holds a repo of its own", ErrSubmoduleExists, sub)
	}
	toSub, _ := filepath.Rel(module, sub)
	if _, err := run(ctx, dir, "config", "--file", filepath.Join(module, "config"), "core.worktree", toSub); err != nil {
		return err
	}
	toModule, _ := filepath.Rel(sub, module)
	return writeLink(sub, toModule)
}

// httpsOf is an SSH URL's https counterpart (git@host:path, ssh://user@host:port/path
// → https://host/path); any other URL as it is.
func httpsOf(url string) string {
	var host, path string
	if rest, ok := strings.CutPrefix(url, "ssh://"); ok {
		host, path, _ = strings.Cut(rest, "/")
		host, _, _ = strings.Cut(host[strings.Index(host, "@")+1:], ":")
	} else if h, p, ok := strings.Cut(url, ":"); ok && !strings.Contains(url, "://") && h != "" && !strings.Contains(h, "/") {
		host, path = h[strings.Index(h, "@")+1:], p
	} else {
		return url
	}
	return "https://" + host + "/" + strings.TrimPrefix(path, "/")
}

// ceoCopy is where the CEO's own checkout of the repo keeps the submodule's
// git data, "" when it has none.
func ceoCopy(ctx context.Context, dir, name string) string {
	common, err := run(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || !filepath.IsLocal(name) {
		return ""
	}
	copy := filepath.Join(strings.TrimSpace(common), "modules", name)
	if info, err := os.Stat(copy); err != nil || !info.IsDir() {
		return ""
	}
	return copy
}

// hasCommit says whether the repo at dir holds commit.
func hasCommit(ctx context.Context, dir, commit string) bool {
	_, err := run(ctx, dir, "cat-file", "-e", commit+"^{commit}")
	return err == nil
}

// submoduleNames are the submodules .gitmodules names, by path, as the index
// holds it (gitmodulesBlob).
func submoduleNames(ctx context.Context, dir string) (map[string]string, error) {
	out, err := run(ctx, dir, "config", "--blob", gitmodulesBlob, "-z", "--get-regexp", `^submodule\..*\.path$`)
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, nil // no path at all: git config exits 1
	}
	names := map[string]string{}
	for _, entry := range strings.Split(out, "\x00") {
		if key, path, ok := strings.Cut(entry, "\n"); ok {
			names[path] = strings.TrimSuffix(strings.TrimPrefix(key, "submodule."), ".path")
		}
	}
	return names, nil
}

// relinkSubmodules points each checked-out submodule of the worktree dir at
// its git data again, and the data back at it. Git writes both links as
// relative paths (the submodule's .git file, the data's core.worktree), so a
// move of the worktree breaks them and `worktree repair` leaves them: every
// git command in the worktree then fails (found 2026-10-30, after a project
// moved into its workspace, a layout since gone). Nested submodules too.
//
// It runs on the host, and .gitmodules is the agent's to edit: it only ever
// rewrites a submodule's existing .git file, inside the worktree and through
// no symlink, to point into the worktree's own git dir.
func relinkSubmodules(ctx context.Context, dir string) error {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	out, err := run(ctx, root, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	gitDir, err := filepath.EvalSymlinks(strings.TrimSpace(out))
	if err != nil {
		return err
	}
	names, err := submoduleNames(ctx, root)
	if err != nil {
		return err
	}
	for path, name := range names {
		if !filepath.IsLocal(name) || !filepath.IsLocal(path) {
			continue
		}
		data := filepath.Join(gitDir, "modules", name)
		sub := filepath.Join(root, path)
		if real, err := filepath.EvalSymlinks(sub); err != nil || real != sub {
			continue // not checked out, or reached through a symlink
		}
		if info, err := os.Lstat(filepath.Join(sub, ".git")); err != nil || !info.Mode().IsRegular() {
			continue // never checked out, or a repo of its own
		}
		if info, err := os.Stat(data); err != nil || !info.IsDir() {
			continue
		}
		toData, _ := filepath.Rel(sub, data)
		toSub, _ := filepath.Rel(data, sub)
		if err := writeLink(sub, toData); err != nil {
			return err
		}
		if _, err := run(ctx, root, "config", "--file", filepath.Join(data, "config"), "core.worktree", toSub); err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(data, "modules")); err == nil {
			if err := relinkSubmodules(ctx, sub); err != nil {
				return err
			}
		}
	}
	return nil
}

// SubmoduleURL is where git would fetch a submodule from, as a commit's
// .gitmodules says (SubmoduleURLs).
type SubmoduleURL struct {
	// URLs are every URL the file names for this path, by submodule name in
	// the order the file first names them, a relative one (../x.git)
	// resolved against the repo's origin: one, unless Twice.
	URLs []string
	// Twice: more than one submodule section names this path (or one names
	// two URLs). Which URL git then fetches depends on how it merges the
	// sections, so all of them show: the extra ones may be decoys.
	Twice bool
}

// SubmoduleURLs are where the .gitmodules of commit says each submodule
// comes from, by path; none only when the commit has no .gitmodules, or it
// names no submodule with both a path and a URL. Anything else that stops
// the read (a malformed file, a broken repo, the guard) is an error: a
// review must say it couldn't read them, never show none. Read from the
// commit, never a worktree: git only parses the file (config --blob),
// running nothing.
func (g *CLI) SubmoduleURLs(ctx context.Context, dir, commit string) (map[string]SubmoduleURL, error) {
	if !hash.MatchString(commit) {
		return nil, ErrNoRef
	}
	entry, err := run(ctx, dir, "ls-tree", commit, "--", ".gitmodules")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(entry) == "" {
		return nil, nil // no .gitmodules
	}
	// --list, not --get-regexp: it exits 0 for a file with no submodule,
	// and fails only on one it can't parse (--get-regexp exits 1 for both).
	// It lists every entry in the file's order, repeated sections included.
	out, err := run(ctx, dir, "config", "--blob", commit+":.gitmodules", "-z", "--list")
	if err != nil {
		return nil, err
	}
	var names []string // in the order the file first names them
	paths, urls, sections := map[string]string{}, map[string][]string{}, map[string]int{}
	last := "" // the section of the entry before, to count repeated sections
	for _, entry := range strings.Split(out, "\x00") {
		key, value, ok := strings.Cut(entry, "\n")
		if !ok {
			continue
		}
		key, ok = strings.CutPrefix(key, "submodule.")
		if !ok {
			last = ""
			continue
		}
		name, field, ok := cutLast(key, ".")
		if !ok {
			continue
		}
		if name != last {
			if sections[name] == 0 {
				names = append(names, name)
			}
			sections[name]++
			last = name
		}
		switch field {
		case "path":
			paths[name] = value
		case "url":
			urls[name] = append(urls[name], value)
		}
	}
	origin, _ := run(ctx, dir, "config", "--get", "remote.origin.url") // "" when it has none
	origin = strings.TrimSpace(origin)
	byPath := map[string]SubmoduleURL{}
	named := map[string]int{} // sections naming each path
	for _, name := range names {
		path := paths[name]
		if path == "" || len(urls[name]) == 0 {
			continue // no URL: nothing anyone's git would fetch for it
		}
		named[path] += sections[name]
		e := byPath[path]
		for _, u := range urls[name] {
			if u = resolveURL(origin, u); !slices.Contains(e.URLs, u) {
				e.URLs = append(e.URLs, u)
			}
		}
		e.Twice = named[path] > 1 || len(e.URLs) > 1
		byPath[path] = e
	}
	return byPath, nil
}

// cutLast cuts s around the last sep.
func cutLast(s, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

// resolveURL is a submodule URL as git reads it: one starting ./ or ../ is
// relative to the repo's origin, each ../ dropping its last part (an
// scp-style host:path keeps its colon). Any other, one with no origin to go
// by, or one climbing into the host (a port's colon is the host's), as
// written.
func resolveURL(origin, url string) string {
	if origin == "" || !strings.HasPrefix(url, "./") && !strings.HasPrefix(url, "../") {
		return url
	}
	base, sep, rest := strings.TrimSuffix(origin, "/"), "/", url
	// host is where a URL's path starts: past scheme://host[:port].
	host := 0
	if i := strings.Index(base, "://"); i >= 0 {
		host = len(base)
		if j := strings.Index(base[i+3:], "/"); j >= 0 {
			host = i + 3 + j
		}
	}
	for {
		if r, ok := strings.CutPrefix(rest, "./"); ok {
			rest = r
			continue
		}
		r, ok := strings.CutPrefix(rest, "../")
		if !ok {
			return base + sep + rest
		}
		i := strings.LastIndexAny(base, "/:")
		if i <= 0 || i < host {
			return url // into the host
		}
		base, sep, rest = base[:i], base[i:i+1], r
	}
}

// submoduleURLs are the URLs .gitmodules gives, by submodule name, as the
// index holds it (gitmodulesBlob).
func submoduleURLs(ctx context.Context, dir string) (map[string]string, error) {
	out, err := run(ctx, dir, "config", "--blob", gitmodulesBlob, "-z", "--get-regexp", `^submodule\..*\.url$`)
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, nil // no .gitmodules, or no url in it: git config fails
	}
	urls := map[string]string{}
	for _, entry := range strings.Split(out, "\x00") {
		key, url, ok := strings.Cut(entry, "\n")
		if !ok {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(key, "submodule."), ".url")
		// A name with "=" would split the -c that passes its URL.
		if strings.Contains(name, "=") {
			return nil, fmt.Errorf("git: submodule name %q has an \"=\"", name)
		}
		urls[name] = url
	}
	return urls, nil
}

// dropLeftovers removes the checkouts of submodules the branch no longer
// has: a repo inside the worktree whose git dir is one of the worktree's
// submodules, with nothing changed in it. Its git dir stays, so a switch back
// restores it without a fetch.
func dropLeftovers(ctx context.Context, dir string) error {
	nested, err := nestedRepos(ctx, dir)
	if err != nil || len(nested) == 0 {
		return err
	}
	gitDir, err := run(ctx, dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	modules, err := filepath.EvalSymlinks(filepath.Join(strings.TrimSpace(gitDir), "modules"))
	if err != nil {
		return nil // no submodule ever checked out here
	}
	for _, p := range nested {
		sub := filepath.Join(dir, p)
		target, ok := gitFile(sub)
		if !ok || !strings.HasPrefix(target, modules+string(filepath.Separator)) {
			continue
		}
		if out, err := run(ctx, sub, "status", "--porcelain"); err != nil || strings.TrimSpace(out) != "" {
			continue // changed in it: the agent decides
		}
		if err := os.RemoveAll(sub); err != nil {
			return err
		}
	}
	return nil
}

// gitFile is where sub's .git file points, as a real path, if it is a file.
func gitFile(sub string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(sub, ".git"))
	if err != nil {
		return "", false
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
	if !ok {
		return "", false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(sub, target)
	}
	real, err := filepath.EvalSymlinks(target)
	return real, err == nil
}

// nestedRepos are the git repos inside the worktree that it doesn't track:
// git lists each as one untracked entry ending in "/".
func nestedRepos(ctx context.Context, dir string) ([]string, error) {
	out, err := run(ctx, dir, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	var repos []string
	for _, p := range strings.Split(out, "\x00") {
		if strings.HasSuffix(p, "/") {
			repos = append(repos, strings.TrimSuffix(p, "/"))
		}
	}
	return repos, nil
}

// unmergedSubmodules are the submodules an unfinished merge left conflicted.
func unmergedSubmodules(ctx context.Context, dir string) ([]string, error) {
	out, err := run(ctx, dir, "ls-files", "--unmerged", "-z")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range strings.Split(out, "\x00") {
		info, path, ok := strings.Cut(entry, "\t")
		if ok && strings.HasPrefix(info, "160000 ") && !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// DirtySubmodules are the submodules with files changed or added in them:
// changes no commit can record (the repo stores only the commit a submodule
// is on), which a switch or a merge would carry along or trip on.
func (g *CLI) DirtySubmodules(ctx context.Context, dir string) ([]string, error) {
	states, err := submoduleStates(ctx, dir)
	var dirty []string
	for _, s := range states {
		if s.changed {
			dirty = append(dirty, s.path)
		}
	}
	return dirty, err
}

// removedSubmodules are dir's submodules whose folder is gone, to commit
// their removal; a folder holding something other than its checkout is
// refused (*ReplacedSubmodulesError). A folder still empty is a submodule not
// checked out yet.
func removedSubmodules(ctx context.Context, dir string) ([]string, error) {
	out, err := run(ctx, dir, "ls-files", "--stage", "-z")
	if err != nil {
		return nil, err
	}
	var gone, replaced []string
	for _, entry := range strings.Split(out, "\x00") {
		info, path, _ := strings.Cut(entry, "\t")
		if f := strings.Fields(info); len(f) != 3 || f[0] != "160000" || f[2] != "0" {
			continue
		}
		sub := filepath.Join(dir, path)
		switch st, err := os.Lstat(sub); {
		case errors.Is(err, os.ErrNotExist):
			gone = append(gone, path)
		case err != nil:
			return nil, err
		case !st.IsDir() || (!checkedOut(sub) && !emptyOrMissing(sub)):
			replaced = append(replaced, path)
		}
	}
	if len(replaced) > 0 {
		return nil, &ReplacedSubmodulesError{Paths: replaced}
	}
	return gone, nil
}

// addAll is `git add --all` but for the submodules, whose pins only
// SetSubmodule moves: git add would go into each through its .git, which an
// agent can write.
func addAll(ctx context.Context, dir string) ([]string, error) {
	args := []string{"add", "--all", "--", "."}
	out, err := run(ctx, dir, "ls-files", "--stage", "-z")
	if err != nil {
		return nil, err
	}
	for _, entry := range strings.Split(out, "\x00") {
		if info, path, ok := strings.Cut(entry, "\t"); ok && strings.HasPrefix(info, "160000 ") && !slices.Contains(args, ":(exclude,literal)"+path) {
			args = append(args, ":(exclude,literal)"+path)
		}
	}
	return args, nil
}

// subState says how a checked-out submodule differs from what its repo pins.
type subState struct {
	path string // in the repo
	// moved: not on the commit pinned; changed: files changed or added in
	// it, or in one of its own submodules.
	moved, changed bool
}

// submoduleStates are dir's checked-out submodules, and how each differs.
// Foreman goes into each one itself: git would find a submodule's git folder
// through its .git, which an agent can write (locate).
func submoduleStates(ctx context.Context, dir string) ([]subState, error) {
	out, err := run(ctx, dir, "ls-files", "--stage", "-z")
	if err != nil {
		return nil, err
	}
	var states []subState
	for _, entry := range strings.Split(out, "\x00") {
		info, path, _ := strings.Cut(entry, "\t")
		f := strings.Fields(info) // mode, commit, stage
		if len(f) != 3 || f[0] != "160000" || f[2] != "0" {
			continue
		}
		sub := filepath.Join(dir, path)
		if !checkedOut(sub) {
			continue
		}
		head, err := run(ctx, sub, "rev-parse", "HEAD")
		if err != nil {
			return nil, err
		}
		status, err := run(ctx, sub, "status", "--porcelain", "--ignore-submodules=all")
		if err != nil {
			return nil, err
		}
		nested, err := submoduleStates(ctx, sub)
		if err != nil {
			return nil, err
		}
		changed := strings.TrimSpace(status) != "" || slices.ContainsFunc(nested, func(n subState) bool { return n.moved || n.changed })
		states = append(states, subState{path, strings.TrimSpace(head) != f[1], changed})
	}
	return states, nil
}

// checkedOut says whether the submodule folder sub is checked out: it has a
// .git, and in a sandbox a submodule git folder Foreman made names it
// (locate).
func checkedOut(sub string) bool {
	if _, err := os.Lstat(filepath.Join(sub, ".git")); err != nil {
		return false
	}
	_, _, err := locate(sub)
	return err == nil
}

// SetSubmodule puts the submodule at path on ref (a branch, a tag or a
// commit of its repo), discarding what was changed in it: with url it adds
// the submodule first, the path being free. The change is committed by the
// author with message, except during a merge, where it is only staged (it
// settles a submodule conflict) and the merge's commit records it; commit is
// then "". Already on ref, it only discards (ErrNothingToCommit).
func (g *CLI) SetSubmodule(ctx context.Context, dir, path, ref, url, message string, by Author) (commit string, err error) {
	path = filepath.ToSlash(filepath.Clean(path))
	if !filepath.IsLocal(path) || slices.Contains(strings.Split(path, "/"), ".git") {
		return "", ErrBadPath
	}
	if ref == "" || strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, " \t\n") {
		return "", fmt.Errorf("%w: %q", ErrUnknownRef, ref)
	}
	defer g.lock(ctx, dir)()
	entries, err := run(ctx, dir, "ls-files", "--stage", "-z", "--", path)
	if err != nil {
		return "", err
	}
	sub := filepath.Join(dir, path)
	gitDir, err := run(ctx, dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	modules := filepath.Join(strings.TrimSpace(gitDir), "modules", path)
	files := []string{path}
	var gitmodules []byte // the committed .gitmodules, to add to
	if url != "" {
		if !g.allowed(url) {
			return "", fmt.Errorf("%w: %s (only %s)", ErrBadURL, url, strings.Join(g.protocols(), ", "))
		}
		if entries != "" || !emptyOrMissing(sub) {
			return "", ErrSubmoduleExists
		}
		if gitmodules, err = committedGitmodules(ctx, dir); err != nil {
			return "", err
		}
		// A git dir left by an earlier submodule of that path would refuse the clone.
		if err := os.RemoveAll(modules); err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Dir(modules), 0o755); err != nil {
			return "", err
		}
		if _, err := g.fetch(ctx, dir, "clone", "--quiet", "--no-checkout", "--separate-git-dir="+modules, "--", url, path); err != nil {
			return "", err
		}
		defer func() {
			if err != nil { // nothing half-added
				_ = os.RemoveAll(sub)
				_ = os.RemoveAll(modules)
			}
		}()
		if err := linkSubmodule(ctx, dir, modules, sub, url); err != nil {
			return "", err
		}
		files = append(files, ".gitmodules")
	} else {
		if !strings.HasPrefix(entries, "160000 ") {
			return "", ErrNotSubmodule
		}
		if !checkedOut(sub) {
			if err := g.update(ctx, dir, false, path); err != nil {
				return "", err
			}
		}
		if _, err := g.fetch(ctx, sub, "fetch", "--quiet", "--tags", "origin"); err != nil {
			return "", err
		}
	}
	target, err := g.resolve(ctx, sub, ref)
	if err != nil {
		return "", err
	}
	if _, err := run(ctx, sub, "checkout", "--quiet", "--force", "--detach", target); err != nil {
		return "", err
	}
	if url != "" {
		if err := addToGitmodules(ctx, dir, gitmodules, path, url); err != nil {
			return "", err
		}
	}
	// The pin itself, never git add: it would go into the submodule through
	// its .git, which an agent can write.
	if _, err := run(ctx, dir, "update-index", "--add", "--cacheinfo", "160000,"+target+","+path); err != nil {
		return "", err
	}
	if merging, err := g.Merging(ctx, dir); err != nil || merging {
		return "", err
	}
	// Already on that commit: only its changed files were discarded. Only
	// the pins count: the commit's content, not the submodule's files.
	if _, err := run(ctx, dir, append([]string{"diff", "--cached", "--quiet", "--ignore-submodules=none", "--"}, files...)...); err == nil {
		return "", ErrNothingToCommit
	}
	// The index holds nothing else (agents can't stage, Foreman commits what
	// it stages), so no pathspec: with one, git would re-read the submodule.
	args := append(by.config(), "commit", "--quiet", "--no-verify", "-m", message)
	if _, err := run(ctx, dir, args...); err != nil {
		return "", err
	}
	head, err := run(ctx, dir, "rev-parse", "HEAD")
	return strings.TrimSpace(head), err
}

// resolve finds ref in the submodule's repo: a branch of its remote, a tag, a
// commit; a commit no branch or tag reaches is fetched by its id.
func (g *CLI) resolve(ctx context.Context, sub, ref string) (string, error) {
	for _, r := range []string{"refs/remotes/origin/" + ref, "refs/tags/" + ref, ref} {
		if out, err := run(ctx, sub, "rev-parse", "--verify", "--quiet", r+"^{commit}"); err == nil {
			return strings.TrimSpace(out), nil
		}
	}
	if _, err := g.fetch(ctx, sub, "fetch", "--quiet", "origin", ref); err == nil {
		if out, err := run(ctx, sub, "rev-parse", "--verify", "--quiet", "FETCH_HEAD^{commit}"); err == nil {
			return strings.TrimSpace(out), nil
		}
	}
	return "", fmt.Errorf("%w: %s", ErrUnknownRef, ref)
}

func emptyOrMissing(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err != nil || len(entries) == 0
}

// protocols are what Foreman fetches over: https only, unless the CLI says
// otherwise (the tests' local repos).
func (g *CLI) protocols() []string {
	if len(g.FetchProtocols) == 0 {
		return []string{"https"}
	}
	return g.FetchProtocols
}

// allowed says whether Foreman fetches from url: a URL with one of its
// protocols (never scp-like ssh, a local path, or a URL relative to the
// repo's own remote).
func (g *CLI) allowed(url string) bool {
	scheme, _, ok := strings.Cut(url, "://")
	return ok && slices.Contains(g.protocols(), scheme)
}

// fetch runs a git command that reaches a remote, without the CEO's
// credentials: no global or system config (credential helpers, a keychain,
// url rewrites), no credential helper of the repo, no SSH agent, no prompt,
// an empty home (no .netrc), and only the allowed protocols, for the
// submodules a nested repo asks for too. An agent picks these URLs: lending
// it the CEO's credentials would let it pull any private repo the CEO can
// reach into its sandbox, and from there out to the network.
func (g *CLI) fetch(ctx context.Context, dir string, args ...string) (string, error) {
	home, err := os.MkdirTemp("", "foreman-fetch-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(home)
	config := []string{"-c", "protocol.allow=never", "-c", "credential.helper=", "-c", "http.extraHeader="}
	for _, p := range g.protocols() {
		config = append(config, "-c", "protocol."+p+".allow=always")
	}
	// A remote that never answers fails rather than hold an agent's start.
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	cmd := command(ctx, dir, append(config, args...)...)
	// A session of its own has no terminal for ssh to ask anything on.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = slices.DeleteFunc(cmd.Env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains([]string{"HOME", "XDG_CONFIG_HOME", "SSH_AUTH_SOCK", "GIT_ASKPASS", "SSH_ASKPASS", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM"}, name)
	})
	cmd.Env = append(cmd.Env, "HOME="+home, "XDG_CONFIG_HOME="+home, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "SSH_ASKPASS_REQUIRE=never", "GCM_INTERACTIVE=never")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errOut.String())
		for _, s := range []string{"terminal prompts disabled", "Authentication failed", "could not read Username"} {
			if strings.Contains(msg, s) {
				return "", fmt.Errorf("%w: %s", ErrNeedsCredentials, msg)
			}
		}
		return "", fmt.Errorf("git fetch: %w: %s", err, msg)
	}
	return out.String(), nil
}

// .gitmodules is the agent's to edit, and so may be a symlink to any host
// file, or a FIFO: git config --file would read and write through the one
// and hang on the other. So Foreman reads it from the index (gitmodulesBlob),
// which agents can't write and where git keeps a symlink as its text, and
// writes it into a copy of its own, put in place by rename, which replaces
// whatever is at the path and never follows it.

// gitmodulesBlob is .gitmodules as the index holds it.
const gitmodulesBlob = ":.gitmodules"

// maxGitmodules is the most of a worktree's .gitmodules Foreman reads.
const maxGitmodules int64 = 1 << 20

// committedGitmodules is .gitmodules as the index holds it, nil when there is
// none, to add a submodule to. The worktree's must be the same: changes not
// committed would be lost (ErrGitmodulesChanged), and anything but a regular file
// (a symlink, a FIFO) counts as a change. It is read without following a
// symlink or waiting on a FIFO.
func committedGitmodules(ctx context.Context, dir string) ([]byte, error) {
	entry, err := run(ctx, dir, "ls-files", "--stage", "-z", "--", ".gitmodules")
	if err != nil {
		return nil, err
	}
	var committed []byte
	if entry = strings.TrimSuffix(entry, "\x00"); entry != "" {
		fields := strings.Fields(entry)
		if strings.Contains(entry, "\x00") || len(fields) < 3 || fields[0] != "100644" || fields[2] != "0" {
			return nil, fmt.Errorf("%w (a conflict, or a link)", ErrGitmodulesChanged)
		}
		blob, err := run(ctx, dir, "cat-file", "blob", fields[1])
		if err != nil {
			return nil, err
		}
		committed = []byte(blob)
	}
	worktree, present, err := readRegular(filepath.Join(dir, ".gitmodules"), maxGitmodules)
	if err != nil {
		return nil, err
	}
	if present != (entry != "") || !bytes.Equal(worktree, committed) {
		return nil, ErrGitmodulesChanged
	}
	return committed, nil
}

// readRegular reads a regular file at most limit bytes long, through no
// symlink and without waiting on a FIFO. present is false when nothing is
// at path; anything but a regular file (or one too long) reads as nil, still
// present.
func readRegular(path string, limit int64) (data []byte, present bool, err error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, false, nil
	case errors.Is(err, syscall.ELOOP), errors.Is(err, syscall.ENXIO):
		return nil, true, nil // a symlink; a socket
	case err != nil:
		return nil, true, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, true, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, true, nil
	}
	data, err = io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, true, err
	}
	return data, true, nil
}

// addToGitmodules adds the submodule at path, from url, to gitmodules (the
// committed .gitmodules), and puts the result in the index and the worktree.
// git config edits a copy in a folder of Foreman's; the worktree's file is
// replaced by rename, never written through.
func addToGitmodules(ctx context.Context, dir string, gitmodules []byte, path, url string) error {
	tmp, err := os.MkdirTemp("", "foreman-gitmodules-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	file := filepath.Join(tmp, "gitmodules")
	if err := os.WriteFile(file, gitmodules, 0o644); err != nil {
		return err
	}
	// Run in the worktree, as Foreman's git always is there: from tmp, git
	// would look for a repo in the folders above it.
	for _, kv := range [][2]string{{"path", path}, {"url", url}} {
		if _, err := run(ctx, dir, "config", "--file", file, "submodule."+path+"."+kv[0], kv[1]); err != nil {
			return err
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	// From stdin: no filter the worktree's attributes name runs.
	hash := command(ctx, dir, "hash-object", "-w", "--stdin")
	hash.Stdin = bytes.NewReader(data)
	blob, err := output(hash, []string{"hash-object"})
	if err != nil {
		return err
	}
	if err := renameInto(dir, ".gitmodules", data); err != nil {
		return err
	}
	_, err = run(ctx, dir, "update-index", "--add", "--cacheinfo", "100644,"+strings.TrimSpace(blob)+",.gitmodules")
	return err
}

// renameInto puts data at name in the folder dir: written to a new file there,
// then renamed over name, so whatever was at name (a symlink, a FIFO) is
// replaced, never followed.
func renameInto(dir, name string, data []byte) error {
	f, err := os.CreateTemp(dir, "."+name+".foreman-*")
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	merr := f.Chmod(0o644) // on the file made, never by its path
	cerr := f.Close()
	if err := cmp.Or(werr, merr, cerr); err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	if err := os.Rename(f.Name(), filepath.Join(dir, name)); err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	return nil
}

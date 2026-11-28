package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
)

// Agents can write anything in their sandboxes, a worktree's .git file
// included. Git finds a repo's git folder through that file, and runs what
// that folder's config says (a filter, the fsmonitor, a diff driver) as the
// CEO. So Foreman's git never takes a git folder from a sandbox: for a folder
// in one, it takes the worktree's record in the code repo's own git folder,
// which agents can only read (mounted read-only), and passes it with
// --git-dir and --work-tree (wiki/product/architecture/security.md#agent-isolation).

// Agents says where the agents' sandboxes are and which code repos they get
// worktrees of: what Foreman's git trusts, from Foreman's own data.
type Agents struct {
	Sandboxes string // the folder holding every agent's sandbox
	// Repos lists the code repos' folders. Called for every git command in
	// a sandbox, so it must never wait on a lock held while one runs.
	Repos func() []string
}

// ErrNotOwnWorktree means a folder in the sandboxes that is not a worktree
// Foreman made: no code repo's record names it, or it is reached through a
// symlink.
var ErrNotOwnWorktree = errors.New("git: not a worktree Foreman made")

// agents is set once at start (Guard), and read by every git command
// (command): a package value because command is the one place every git
// command goes through.
var agents atomic.Pointer[Agents]

// Guard makes every git command in a folder inside a.Sandboxes run on the
// git folder Foreman made for it, never one an agent points at. Foreman
// calls it once, before any agent starts.
func Guard(a Agents) { agents.Store(&a) }

// locate says how to run git in dir. Outside the sandboxes, as git finds it
// (both ""). Inside, the git folder Foreman made for it and dir itself: a
// worktree's record in its code repo, or, for a submodule's folder, the
// submodule's git folder in that record's modules/ whose core.worktree names
// it (Foreman sets it: relinkSubmodules, checkout). Any other folder is
// refused (ErrNotOwnWorktree): git would find its git folder through a .git
// the agent can write, or walk up to the worktree's. It never reads a file
// an agent can write, and resolves no symlink an agent could have made.
func locate(dir string) (gitDir, workTree string, err error) {
	a := agents.Load()
	if a == nil || a.Sandboxes == "" || dir == "" {
		return "", "", nil
	}
	sandboxes, err := filepath.EvalSymlinks(a.Sandboxes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", nil // no sandbox yet, so dir is in none
		}
		return "", "", err
	}
	path, inside := inSandboxes(dir, a.Sandboxes, sandboxes)
	if !inside {
		return "", "", nil
	}
	refused := fmt.Errorf("%w: %s", ErrNotOwnWorktree, dir)
	for _, repo := range a.Repos() {
		record, root, ok := recordOf(repo, path, a.Sandboxes, sandboxes)
		if !ok {
			continue
		}
		// A worktree or submodule an agent replaced with a symlink would
		// have Foreman's git write wherever it points.
		if real, err := filepath.EvalSymlinks(path); err != nil || real != path {
			return "", "", refused
		}
		if root == path {
			return record, root, nil
		}
		if module, ok := moduleOf(record, path, a.Sandboxes, sandboxes); ok {
			return module, path, nil
		}
		return "", "", refused
	}
	return "", "", refused
}

// moduleOf finds, among the submodule git folders in gitDir's modules/ (and
// theirs, for nested submodules), the one whose core.worktree names path.
// A submodule's name may hold slashes, so its git folder may be deeper.
func moduleOf(gitDir, path, configured, sandboxes string) (string, bool) {
	var find func(dir string) (string, bool)
	find = func(dir string) (string, bool) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", false
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			sub := filepath.Join(dir, e.Name())
			if _, err := os.Stat(filepath.Join(sub, "HEAD")); err != nil {
				if m, ok := find(sub); ok { // a name with a slash
					return m, true
				}
				continue
			}
			if p, ok := inSandboxes(worktreeOf(sub), configured, sandboxes); ok && p == path {
				return sub, true
			}
			if m, ok := find(filepath.Join(sub, "modules")); ok {
				return m, true
			}
		}
		return "", false
	}
	return find(filepath.Join(gitDir, "modules"))
}

// worktreeOf is the folder a submodule git folder's core.worktree names, as
// an absolute path; "" without one. Read from its config file only (no
// includes, nothing run): the file sits in the code repo's git folder, which
// is outside the sandboxes, so run's locate passes it through. A read of one
// file: there is no caller's context to cancel it.
func worktreeOf(module string) string {
	out, err := run(context.Background(), module, "config", "--file", filepath.Join(module, "config"), "--get", "core.worktree")
	named := strings.TrimSpace(out)
	if err != nil || named == "" {
		return ""
	}
	if !filepath.IsAbs(named) {
		named = filepath.Join(module, named)
	}
	return filepath.Clean(named)
}

// inSandboxes is p as a path from the sandboxes' real folder, when it is in
// them: reached through the configured folder or its real one, so no symlink
// inside a sandbox is ever resolved.
func inSandboxes(p, configured, real string) (string, bool) {
	p = filepath.Clean(p)
	for _, root := range []string{filepath.Clean(configured), real} {
		if rel, err := filepath.Rel(root, p); err == nil && filepath.IsLocal(rel) {
			return filepath.Join(real, rel), true
		}
	}
	return "", false
}

// recordOf finds the record, in repo's git folder, of the worktree at path
// or holding it: the folder in .git/worktrees whose gitdir file names
// <root>/.git. Git writes it there on the host, and agents can't change it.
func recordOf(repo, path, configured, sandboxes string) (record, root string, ok bool) {
	gitDir, err := filepath.EvalSymlinks(filepath.Join(repo, ".git"))
	if err != nil {
		return "", "", false
	}
	entries, err := os.ReadDir(filepath.Join(gitDir, "worktrees"))
	if err != nil {
		return "", "", false
	}
	for _, e := range entries {
		record := filepath.Join(gitDir, "worktrees", e.Name())
		data, err := os.ReadFile(filepath.Join(record, "gitdir"))
		if err != nil {
			continue
		}
		named := strings.TrimSpace(string(data))
		if !filepath.IsAbs(named) {
			named = filepath.Join(record, named) // worktree.useRelativePaths
		}
		p, ok := inSandboxes(named, configured, sandboxes)
		if !ok || filepath.Base(p) != ".git" {
			continue
		}
		if root := filepath.Dir(p); root == path || within(path, root) {
			return record, root, true
		}
	}
	return "", "", false
}

// within says whether p is inside folder.
func within(p, folder string) bool {
	rel, err := filepath.Rel(folder, p)
	return err == nil && rel != "." && filepath.IsLocal(rel)
}

// OwnWorktree says whether a shell in worktree would run git only on the git
// folders Foreman made for it, as a git-aware shell prompt does through each
// .git it finds. The worktree must be one Foreman's git trusts (locate) of
// repo, its .git a plain file naming that same record, and every other .git
// in it a plain file naming a submodule's folder in the record's modules/:
// git status at the root goes into each submodule through its .git. It only
// reads files: running git in a folder an agent controls is the danger.
func OwnWorktree(repo, worktree string) bool {
	// root is the worktree as locate found it, from the sandboxes' real
	// folder: worktree itself may be reached through a symlink to them.
	record, root, err := locate(worktree)
	if err != nil || record == "" {
		return false
	}
	// A worktree's own record, not a submodule's (worktree is its root).
	gitDir, err := filepath.EvalSymlinks(filepath.Join(repo, ".git"))
	if err != nil || filepath.Dir(record) != filepath.Join(gitDir, "worktrees") {
		return false
	}
	if target, ok := gitLink(root); !ok || target != record {
		return false
	}
	modules := filepath.Join(record, "modules")
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() != ".git" || p == filepath.Join(root, ".git") {
			return nil
		}
		if target, ok := gitLink(filepath.Dir(p)); !ok || !within(target, modules) {
			return errNotOwn
		}
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
	return err == nil
}

var errNotOwn = errors.New("not Foreman's")

// gitLink is where dir's .git points, as a real path, when it is a plain
// file (not a folder, not a symlink).
func gitLink(dir string) (string, bool) {
	if info, err := os.Lstat(filepath.Join(dir, ".git")); err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return gitFile(dir)
}

// repairRecord links a worktree and its record again after one of them
// moved, as git worktree repair would, and says whether it did. The record
// is the one of this repo (common) named as the worktree's .git names it,
// which the agent can write, so that name is only a hint: the record must
// still name this worktree (the repo moved), or name a folder that is gone
// and was this same worktree before the move, the same
// <project>/<agent>/<repo> (Foreman's folder moved). Never another agent's
// worktree, live or gone. Foreman writes both links; git never reads the
// agent's file.
func repairRecord(common, worktree string) bool {
	link := filepath.Join(worktree, ".git")
	if info, err := os.Lstat(link); err != nil || !info.Mode().IsRegular() {
		return false
	}
	data, err := os.ReadFile(link)
	if err != nil {
		return false
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
	name := filepath.Base(target)
	if !ok || !filepath.IsLocal(name) {
		return false
	}
	record := filepath.Join(common, "worktrees", name)
	data, err = os.ReadFile(filepath.Join(record, "gitdir"))
	if err != nil {
		return false
	}
	named := strings.TrimSpace(string(data))
	if !filepath.IsAbs(named) {
		named = filepath.Join(record, named)
	}
	if !samePath(named, link) {
		if _, err := os.Lstat(named); err == nil {
			return false // another worktree, still there
		}
		if tail(named, 4) != tail(link, 4) {
			return false // another agent's, or another repo's
		}
		if err := os.WriteFile(filepath.Join(record, "gitdir"), []byte(link+"\n"), 0o644); err != nil {
			return false
		}
	}
	return writeLink(worktree, record) == nil
}

// followMove relinks the records of the worktrees that moved with the
// sandboxes (the CEO moved Foreman's folder): each record of this repo
// (common) whose worktree is gone and sat in a sandboxes folder (one named
// as the sandboxes are now, worktrees/ in Foreman's folder), to the folder
// at the same <project>/<agent>/<repo> in the sandboxes now, when that
// folder holds a worktree's .git that no live record names already. Before
// a prune, which would drop those records and leave every moved worktree
// without one. It reads no file an agent can write: each sandbox is only
// its own agent's, so the folder found is the record's own worktree; a
// worktree of the CEO's own is never taken for one. worktree tells how
// deep worktrees sit in the sandboxes.
func followMove(common, worktree string) {
	a := agents.Load()
	if a == nil || a.Sandboxes == "" {
		return
	}
	root, err := filepath.EvalSymlinks(a.Sandboxes)
	if err != nil {
		return
	}
	path, ok := inSandboxes(worktree, a.Sandboxes, root)
	if !ok {
		return
	}
	rel, _ := filepath.Rel(root, path)
	depth := len(strings.Split(rel, string(filepath.Separator)))
	entries, err := os.ReadDir(filepath.Join(common, "worktrees"))
	if err != nil {
		return
	}
	named := map[string]string{} // record → the .git its gitdir names
	var live []string
	for _, e := range entries {
		record := filepath.Join(common, "worktrees", e.Name())
		data, err := os.ReadFile(filepath.Join(record, "gitdir"))
		if err != nil {
			continue
		}
		link := strings.TrimSpace(string(data))
		if !filepath.IsAbs(link) {
			link = filepath.Join(record, link)
		}
		named[record] = link
		if _, err := os.Lstat(link); err == nil {
			live = append(live, link)
		}
	}
	for record, link := range named {
		if slices.Contains(live, link) {
			continue // still there
		}
		old := strings.Split(filepath.Clean(filepath.Dir(link)), string(filepath.Separator))
		if len(old) <= depth || old[len(old)-depth-1] != filepath.Base(root) {
			continue // not an agent's worktree
		}
		dir := filepath.Join(root, tail(filepath.Dir(link), depth))
		if real, err := filepath.EvalSymlinks(dir); err != nil || real != dir {
			continue
		}
		if info, err := os.Lstat(filepath.Join(dir, ".git")); err != nil || !info.Mode().IsRegular() {
			continue
		}
		if slices.ContainsFunc(live, func(l string) bool { return samePath(l, filepath.Join(dir, ".git")) }) {
			continue // another record's live worktree
		}
		if err := os.WriteFile(filepath.Join(record, "gitdir"), []byte(filepath.Join(dir, ".git")+"\n"), 0o644); err == nil {
			_ = writeLink(dir, record)
			live = append(live, filepath.Join(dir, ".git"))
		}
	}
}

// tail is the last n elements of path p.
func tail(p string, n int) string {
	parts := strings.Split(filepath.Clean(p), string(filepath.Separator))
	return filepath.Join(parts[max(0, len(parts)-n):]...)
}

// samePath says whether a and b name the same file.
func samePath(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// writeLink makes dir's .git a file naming gitDir. Written beside it and
// renamed over it, so a symlink an agent put there is replaced, never
// followed.
func writeLink(dir, gitDir string) error {
	tmp, err := os.CreateTemp(dir, ".git-link-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString("gitdir: " + gitDir + "\n"); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, ".git"))
}

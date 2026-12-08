package git

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// The git writes agents ask for through their team tools, run in their own
// worktrees (wiki/product/architecture/sandboxes-and-git.md#agents-and-git).

// Author is who a commit is by: an agent, never the CEO's identity.
type Author struct{ Name, Email string }

// config makes a commit the agent's: its name, and never the CEO's signature,
// whatever the CEO's git config says (the CEO, 2026-11-06).
func (a Author) config() []string {
	return []string{"-c", "user.name=" + a.Name, "-c", "user.email=" + a.Email, "-c", "commit.gpgsign=false"}
}

var (
	// ErrUncommitted means the worktree has changes, or an unfinished merge.
	ErrUncommitted = errors.New("git: uncommitted changes")
	// ErrBadBranch means the name isn't a valid branch name.
	ErrBadBranch = errors.New("git: not a valid branch name")
	// ErrNoMerge means there is no unfinished merge to abort.
	ErrNoMerge = errors.New("git: no merge in progress")
	// ErrNotDetached: the worktree is on a branch, not idle.
	ErrNotDetached = errors.New("git: the worktree is on a branch")
)

// ConflictsError lists the files of an unfinished merge that still hold
// conflict markers.
type ConflictsError struct{ Files []string }

func (e *ConflictsError) Error() string {
	return "git: conflict markers left in " + strings.Join(e.Files, ", ")
}

// ValidBranch reports whether name is a valid branch name.
func ValidBranch(ctx context.Context, name string) bool {
	_, err := run(ctx, ".", "check-ref-format", "--branch", name)
	return err == nil && !strings.HasPrefix(name, "-")
}

// BranchPrefix is what an agent's branches on a project start with:
// wt/<project>/<agent>/ for a member, lead/<project>/<team>/ for the lead
// (wiki/product/architecture/sandboxes-and-git.md#branches). The project is
// in it, so one team can work on two projects that share a repo (the CEO,
// 2026-11-03).
func BranchPrefix(project, agent, team string, lead bool) string {
	if lead {
		return "lead/" + project + "/" + team + "/"
	}
	return "wt/" + project + "/" + agent + "/"
}

// AgentBranch says whether branch is in an agents' namespace (wt/*,
// lead/*): agents write those, so a merge never goes into one, and none is a
// repo's default branch.
func AgentBranch(branch string) bool {
	return strings.HasPrefix(branch, "wt/") || strings.HasPrefix(branch, "lead/")
}

// HasBranch reports whether the repo of dir has the branch.
func (g *CLI) HasBranch(ctx context.Context, dir, branch string) bool {
	_, err := run(ctx, dir, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	return err == nil
}

// Ahead is how many commits branch has that base hasn't.
func (g *CLI) Ahead(ctx context.Context, dir, branch, base string) (int, error) {
	out, err := run(ctx, dir, "rev-list", "--count", "refs/heads/"+base+"..refs/heads/"+branch)
	if err != nil {
		return 0, err
	}
	var n int
	_, err = fmt.Sscan(out, &n)
	return n, err
}

// Branches lists the repo's branches whose names start with prefix
// (lead/ledger/atlas/), sorted.
func (g *CLI) Branches(ctx context.Context, dir, prefix string) ([]string, error) {
	out, err := run(ctx, dir, "for-each-ref", "--format=%(refname:short)", "refs/heads/"+prefix)
	if err != nil {
		return nil, err
	}
	var list []string
	for _, b := range strings.Fields(out) {
		if strings.HasPrefix(b, prefix) {
			list = append(list, b)
		}
	}
	slices.Sort(list)
	return list, nil
}

// Holders lists the branches whose history holds all of branch: where its
// commits are. local are dir's branches but branch itself (feature/x);
// upstream a remote's as fetched (origin/main), but a remote's HEAD. Each
// sorted.
func (g *CLI) Holders(ctx context.Context, dir, branch string) (local, upstream []string, err error) {
	if !ValidBranch(ctx, branch) {
		return nil, nil, ErrBadBranch
	}
	out, err := run(ctx, dir, "for-each-ref", "--format=%(refname)", "--contains", "refs/heads/"+branch, "refs/heads/", "refs/remotes/")
	if err != nil {
		return nil, nil, err
	}
	for _, ref := range strings.Fields(out) {
		if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			if name != branch {
				local = append(local, name)
			}
		} else if name := strings.TrimPrefix(ref, "refs/remotes/"); !strings.HasSuffix(name, "/HEAD") {
			upstream = append(upstream, name)
		}
	}
	slices.Sort(local)
	slices.Sort(upstream)
	return local, upstream, nil
}

// Contains reports whether branch into has branch's head in its history:
// branch was merged into it (or into is branch itself, or ahead of it).
func (g *CLI) Contains(ctx context.Context, dir, into, branch string) (bool, error) {
	return g.InHistory(ctx, dir, into, "refs/heads/"+branch)
}

// InHistory reports whether commit (a hash or a ref) is in branch's history.
func (g *CLI) InHistory(ctx context.Context, dir, branch, commit string) (bool, error) {
	_, err := run(ctx, dir, "merge-base", "--is-ancestor", commit, "refs/heads/"+branch)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &exit) && exit.ExitCode() == 1: // not an ancestor
		return false, nil
	}
	return false, err
}

// Clean reports whether the worktree has no changes and no unfinished merge.
// Changes inside a submodule count, whatever .gitmodules says to ignore.
func (g *CLI) Clean(ctx context.Context, dir string) (bool, error) {
	out, err := run(ctx, dir, "status", "--porcelain", "--ignore-submodules=all")
	if err != nil {
		return false, err
	}
	states, err := submoduleStates(ctx, dir)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(states, func(s subState) bool { return s.moved || s.changed }) {
		return false, nil
	}
	merging, err := g.Merging(ctx, dir)
	return strings.TrimSpace(out) == "" && !merging, err
}

// Changed reports whether file (relative to dir) differs from what is
// committed: edited, staged, or not committed yet at all.
func (g *CLI) Changed(ctx context.Context, dir, file string) (bool, error) {
	out, err := run(ctx, dir, "status", "--porcelain", "--", file)
	return strings.TrimSpace(out) != "", err
}

// Merging reports whether the worktree is in an unfinished merge.
func (g *CLI) Merging(ctx context.Context, dir string) (bool, error) {
	head, err := run(ctx, dir, "rev-parse", "--path-format=absolute", "--git-path", "MERGE_HEAD")
	if err != nil {
		return false, err
	}
	_, err = os.Stat(strings.TrimSpace(head))
	return err == nil, nil
}

// Freshen moves an idle worktree, detached on no branch, up to the head of
// branch def, when its commit is in def's history and it holds nothing not
// committed: an idle desk follows the default branch. A worktree on a branch
// stays as it is. moved says it did.
func (g *CLI) Freshen(ctx context.Context, worktree, def string) (moved bool, err error) {
	if !ValidBranch(ctx, def) {
		return false, ErrBadBranch
	}
	defer g.lock(ctx, worktree)()
	return g.freshen(ctx, worktree, def)
}

func (g *CLI) freshen(ctx context.Context, tree, def string) (bool, error) {
	if on, err := g.Branch(ctx, tree); err != nil || on != "" {
		return false, err
	}
	head, err := g.Resolve(ctx, tree, "HEAD")
	if err != nil {
		return false, err
	}
	target, err := g.Resolve(ctx, tree, "refs/heads/"+def)
	if err != nil || head == target {
		return false, err
	}
	if in, err := g.InHistory(ctx, tree, def, head); err != nil || !in {
		return false, err
	}
	if clean, err := g.Clean(ctx, tree); err != nil || !clean {
		return false, err
	}
	_, err = run(ctx, tree, "reset", "--quiet", "--keep", target)
	return err == nil, err
}

// Switch checks the worktree out on branch, creating it from base (a branch,
// else any commit git can name: origin/main, a hash) when the repo doesn't
// have it yet; created says it did. A worktree with changes is
// refused (ErrUncommitted), so no work is carried from one branch to another.
func (g *CLI) Switch(ctx context.Context, dir, branch, base string) (created bool, err error) {
	if !ValidBranch(ctx, branch) {
		return false, ErrBadBranch
	}
	defer g.lock(ctx, dir)()
	if clean, err := g.Clean(ctx, dir); err != nil {
		return false, err
	} else if !clean {
		return false, ErrUncommitted
	}
	if g.HasBranch(ctx, dir, branch) {
		_, err := run(ctx, dir, "checkout", "--quiet", branch)
		return false, err
	}
	start, err := g.Resolve(ctx, dir, "refs/heads/"+base) // a branch first, over a tag of that name
	if err != nil {
		if start, err = g.Resolve(ctx, dir, base); err != nil {
			return false, fmt.Errorf("no branch or commit %q to start %s from", base, branch)
		}
	}
	// At the commit, so a remote's branch (origin/main) isn't set as upstream.
	_, err = run(ctx, dir, "checkout", "--quiet", "-b", branch, start)
	return err == nil, err
}

// CommitAll commits everything changed in the worktree on the branch checked
// out there, by the author, and returns the commit. After a merge with
// conflicts it concludes the merge, unless a submodule is still conflicted
// (*SubmoduleConflictError) or a conflicted file still holds markers
// (*ConflictsError). A repo inside the worktree that isn't a submodule is
// refused (*NestedReposError): git would commit a pointer to it, nothing more.
// A submodule whose folder is gone is committed as removed; one whose folder
// holds files of the agent's own is refused (*ReplacedSubmodulesError).
func (g *CLI) CommitAll(ctx context.Context, dir, message string, by Author) (string, error) {
	defer g.lock(ctx, dir)()
	if paths, err := unmergedSubmodules(ctx, dir); err != nil {
		return "", err
	} else if len(paths) > 0 {
		return "", &SubmoduleConflictError{Paths: paths}
	}
	if paths, err := nestedRepos(ctx, dir); err != nil {
		return "", err
	} else if len(paths) > 0 {
		return "", &NestedReposError{Paths: paths}
	}
	if files, err := g.markersLeft(ctx, dir); err != nil {
		return "", err
	} else if len(files) > 0 {
		return "", &ConflictsError{Files: files}
	}
	gone, err := removedSubmodules(ctx, dir)
	if err != nil {
		return "", err
	}
	if len(gone) > 0 {
		if _, err := run(ctx, dir, append([]string{"update-index", "--force-remove", "--"}, gone...)...); err != nil {
			return "", err
		}
	}
	add, err := addAll(ctx, dir)
	if err != nil {
		return "", err
	}
	if _, err := run(ctx, dir, add...); err != nil {
		return "", err
	}
	merging, err := g.Merging(ctx, dir)
	if err != nil {
		return "", err
	}
	// Pins count (the index against HEAD: no submodule's files are read).
	if _, err := run(ctx, dir, "diff", "--cached", "--quiet", "--ignore-submodules=none"); err == nil && !merging {
		return "", ErrNothingToCommit
	}
	args := append(by.config(), "commit", "--quiet", "--no-verify", "-m", message)
	if _, err := run(ctx, dir, args...); err != nil {
		return "", err
	}
	head, err := run(ctx, dir, "rev-parse", "HEAD")
	return strings.TrimSpace(head), err
}

// markersLeft are the files of an unfinished merge whose conflict markers
// are still in them. Each is read inside the worktree, as the agent left it:
// only a regular file up to maxMarkersFile is checked, so a FIFO or a symlink
// out is never read (git add then refuses what isn't a file).
func (g *CLI) markersLeft(ctx context.Context, dir string) ([]string, error) {
	unmerged, err := g.unmerged(ctx, dir)
	if err != nil {
		return nil, err
	}
	var left []string
	for _, f := range unmerged {
		data, err := readIn(dir, filepath.Join(dir, f), maxMarkersFile)
		if err != nil {
			continue // deleted (resolved by removing it), or not a file to check
		}
		if hasMarkers(string(data)) {
			left = append(left, f)
		}
	}
	return left, nil
}

// unmerged are the files a merge left conflicted.
func (g *CLI) unmerged(ctx context.Context, dir string) ([]string, error) {
	out, err := run(ctx, dir, "diff", "--name-only", "-z", "--diff-filter=U")
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 }), nil
}

// maxMarkersFile is the largest conflicted file checked for markers.
const maxMarkersFile = 16 << 20

func hasMarkers(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "<<<<<<< ") || strings.HasPrefix(line, ">>>>>>> ") {
			return true
		}
	}
	return false
}

// Merge merges branch into the branch checked out in the worktree, by the
// author. On a conflict the markers stay in the files, which it returns; the
// agent resolves them and commits. A worktree with changes is refused
// (ErrUncommitted), so a merge never mixes with unsaved work.
//
// Merging submodule pins never opens the agent's submodule repos. When both
// sides move a pin, git merge would look inside the submodule through the
// submodule folder's .git, which the agent can write, and search whatever
// object stores that names. So the merge is worked out on the worktree's
// git folder alone (mergeTree), where git finds submodules only in Foreman's
// copies, then applied to the worktree. A fast-forward merges no pin: git
// does it as always. (Applying it, like any git command that compares the
// index with the files, still reads a submodule's HEAD and config through
// that .git.) If applying fails partway, the worktree is put back as it
// was, so no half-applied merge is left for the agent to commit.
func (g *CLI) Merge(ctx context.Context, dir, branch string, by Author) (conflicts []string, err error) {
	if !ValidBranch(ctx, branch) {
		return nil, ErrBadBranch
	}
	defer g.lock(ctx, dir)()
	if clean, err := g.Clean(ctx, dir); err != nil {
		return nil, err
	} else if !clean {
		return nil, ErrUncommitted
	}
	head, err := g.Resolve(ctx, dir, "HEAD")
	if err != nil {
		return nil, err
	}
	theirs, err := g.Resolve(ctx, dir, branch)
	if err != nil {
		return nil, err
	}
	switch {
	case ancestor(ctx, dir, theirs, head): // already there
		return nil, nil
	case ancestor(ctx, dir, head, theirs):
		_, err := run(ctx, dir, "merge", "--ff-only", "--quiet", theirs)
		return nil, err
	}
	gitDir, err := run(ctx, dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil, err
	}
	gitDir = strings.TrimSpace(gitDir)
	tree, stages, err := mergeTree(ctx, gitDir, "HEAD", branch)
	if err != nil {
		return nil, err
	}
	// merge-tree read the branch by name, for git's own marker labels: it
	// must still be the commit the merge records (the CEO may commit to it).
	if now, err := g.Resolve(ctx, dir, branch); err != nil || now != theirs {
		return nil, cmp.Or(err, fmt.Errorf("%w: %s changed during the merge: merge again", ErrMoved, branch))
	}
	current, err := g.Branch(ctx, dir)
	if err != nil {
		return nil, err
	}
	message := mergeMessage(branch, current)
	if len(stages) == 0 {
		args := append(by.config(), "commit-tree", tree, "-p", head, "-p", theirs, "-m", message)
		commit, err := run(ctx, dir, args...)
		if err != nil {
			return nil, err
		}
		commit = strings.TrimSpace(commit)
		if _, err := run(ctx, dir, "read-tree", "-m", "-u", head, commit); err != nil {
			return nil, err
		}
		if _, err := run(ctx, dir, "update-ref", "-m", "merge "+branch, "HEAD", commit, head); err != nil {
			return nil, undoMerge(ctx, dir, gitDir, head, nil, err)
		}
		return nil, nil
	}
	// The conflicted files, with their markers, into the worktree; then
	// each one's stages into the index, in place of its merged entry, and
	// the merge left open, as git merge leaves it: unmerged, AbortMerge and
	// the agent's commit work on it as on any.
	if _, err := run(ctx, dir, "read-tree", "-m", "-u", head, tree); err != nil {
		return nil, err
	}
	zero := strings.Repeat("0", len(head))
	var info strings.Builder
	seen := map[string]bool{}
	for _, s := range stages {
		if !seen[s.path] {
			seen[s.path] = true
			fmt.Fprintf(&info, "0 %s\t%s\x00", zero, s.path)
		}
		fmt.Fprintf(&info, "%s\x00", s.line)
	}
	index := command(ctx, dir, "update-index", "-z", "--index-info")
	index.Stdin = strings.NewReader(info.String())
	if _, err := output(index, []string{"update-index"}); err != nil {
		return nil, undoMerge(ctx, dir, gitDir, head, nil, err)
	}
	if conflicts, err = g.unmerged(ctx, dir); err != nil {
		return nil, undoMerge(ctx, dir, gitDir, head, nil, err)
	}
	// MERGE_MSG first: MERGE_HEAD is what makes the merge open.
	message += "\n\n# Conflicts:\n#\t" + strings.Join(conflicts, "\n#\t") + "\n"
	var written []string
	for _, f := range [][2]string{{"MERGE_MSG", message}, {"MERGE_HEAD", theirs + "\n"}} {
		if err := os.WriteFile(filepath.Join(gitDir, f[0]), []byte(f[1]), 0o644); err != nil {
			return nil, undoMerge(ctx, dir, gitDir, head, written, err)
		}
		written = append(written, f[0])
	}
	return conflicts, nil
}

// undoMerge puts a worktree a merge was applied to back at head, the commit
// it was on, index and files, and removes the merge files written (in the
// worktree's git folder gitDir), after err: a half-applied merge must not be
// committed as if it were the agent's work.
func undoMerge(ctx context.Context, dir, gitDir, head string, written []string, err error) error {
	if _, undo := run(ctx, dir, "read-tree", "--reset", "-u", head); undo != nil {
		return errors.Join(err, fmt.Errorf("putting the worktree back: %w", undo))
	}
	for _, name := range written {
		if rm := os.Remove(filepath.Join(gitDir, name)); rm != nil {
			return errors.Join(err, rm)
		}
	}
	return err
}

// mergeMessage is git merge's own message for merging ref into the branch
// current: "Merge branch 'x' into topic", the "into" left out on main or
// master.
func mergeMessage(ref, current string) string {
	what := "branch '" + strings.TrimPrefix(ref, "refs/heads/") + "'"
	if name, ok := strings.CutPrefix(ref, "refs/remotes/"); ok {
		what = "remote-tracking branch '" + name + "'"
	}
	if current == "" || current == "main" || current == "master" {
		return "Merge " + what
	}
	return "Merge " + what + " into " + current
}

// stage is one conflicted file's entry at one stage (base, ours, theirs),
// as git merge-tree prints it and update-index --index-info reads it:
// "<mode> <object> <stage>\t<path>".
type stage struct{ line, path string }

// mergeTree works out merging theirs into ours (commits) on the git folder
// gitDir alone, without touching any worktree: the tree it makes (the
// conflicted files holding their markers) and each conflicted file's stages,
// none when it merges cleanly. ours and theirs name commits as the markers
// show them (HEAD, a branch).
//
// git runs from inside gitDir, given no work tree, so it takes gitDir itself
// for one: a folder of Foreman's, which agents can't write, with no
// submodule checked out. It then finds a submodule's repo only in gitDir's
// modules/, Foreman's copy, never through a .git in a worktree. Run from the
// worktree, git would take that for the work tree, and open the agent's
// submodule repos again. (--bare is no way out: git then merges no
// submodule pin at all.)
func mergeTree(ctx context.Context, gitDir, ours, theirs string) (tree string, stages []stage, err error) {
	cmd := command(ctx, gitDir, "--git-dir="+gitDir, "merge-tree", "--write-tree", "-z", ours, theirs)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit) && exit.ExitCode() == 1: // conflicts
	case err != nil:
		return "", nil, fmt.Errorf("git merge-tree: %w: %s", err, strings.TrimSpace(errOut.String()))
	}
	fields := strings.Split(out.String(), "\x00")
	tree = fields[0]
	if err == nil {
		return tree, nil, nil
	}
	// The conflicted file info, up to an empty field (then git's messages).
	for _, f := range fields[1:] {
		if f == "" {
			break
		}
		_, path, ok := strings.Cut(f, "\t")
		if !ok {
			return "", nil, fmt.Errorf("git merge-tree: unexpected output %q", f)
		}
		stages = append(stages, stage{line: f, path: path})
	}
	if len(stages) == 0 {
		return "", nil, fmt.Errorf("git merge-tree: conflicts but no conflicted files: %s", strings.TrimSpace(errOut.String()))
	}
	return tree, stages, nil
}

// Name puts an idle worktree (detached, on no branch) on a new branch made
// where it stands, keeping what it holds not committed: an agent that started
// editing while idle names its topic (ErrNotDetached on a branch,
// ErrBranchExists when the repo has the branch).
func (g *CLI) Name(ctx context.Context, dir, branch string) error {
	if !ValidBranch(ctx, branch) {
		return ErrBadBranch
	}
	defer g.lock(ctx, dir)()
	if on, err := g.Branch(ctx, dir); err != nil {
		return err
	} else if on != "" {
		return ErrNotDetached
	}
	if g.HasBranch(ctx, dir, branch) {
		return ErrBranchExists
	}
	_, err := run(ctx, dir, "checkout", "--quiet", "-b", branch)
	return err
}

// Branch is the branch checked out in the worktree: "" when it is on none
// (detached: an idle worktree).
func (g *CLI) Branch(ctx context.Context, dir string) (string, error) {
	out, err := run(ctx, dir, "branch", "--show-current")
	return strings.TrimSpace(out), err
}

// AbortMerge backs out of an unfinished merge: the branch is as it was before
// it, and so are the files.
func (g *CLI) AbortMerge(ctx context.Context, dir string) error {
	defer g.lock(ctx, dir)()
	merging, err := g.Merging(ctx, dir)
	if err != nil {
		return err
	}
	if !merging {
		return ErrNoMerge
	}
	_, err = run(ctx, dir, "merge", "--abort")
	return err
}

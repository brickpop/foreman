package workflow

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/brickpop/foreman/internal/git"
	"github.com/brickpop/foreman/internal/store"
	"github.com/brickpop/foreman/internal/teamtools"
)

// Reviews: the merge requests of one lead branch, read and decided together
// by the CEO, with comments that go back to the lead
// (wiki/product/features/reviews.md, wiki/product/models/review.md).

// A review's status, derived from its merge requests.
const (
	ReviewNeedsYou         = "needs-review"
	ReviewChangesRequested = "changes-requested" // waiting on the lead
	ReviewMerged           = "merged"            // nothing open, something merged
	ReviewDismissed        = "dismissed"         // nothing open, nothing merged
	ReviewWithdrawn        = "withdrawn"         // the lead, or Foreman, took it back
)

var (
	// ErrInvalid is a request about a review that can't be done as asked: the
	// error says why, for the CEO.
	ErrInvalid = errors.New("workflow: invalid")
	// ErrSent means the comment was sent already: it stays as the lead got it.
	ErrSent = errors.New("workflow: the comment was sent already")
)

// Review is one review as the CEO reads it.
type Review struct {
	store.Review  `tstype:",extends"`
	Status        string               `json:"status"`
	Entry         string               `json:"entry"`      // the wiki entry its latest request named
	EntryTitle    string               `json:"entryTitle"` // that entry's title
	DeploymentID  string               `json:"deploymentId"`
	Lead          string               `json:"lead"` // the instance that asked
	UpdatedAt     time.Time            `json:"updatedAt"`
	MergeRequests []store.MergeRequest `json:"mergeRequests"`
	Comments      []Comment            `json:"comments"` // only when read on its own
}

// Comment is a comment where it is now: a line comment follows its line as
// the lead's commits move it, and is outdated once that line changed.
type Comment struct {
	store.ReviewComment `tstype:",extends"`
	Now                 int    `json:"now"`     // its line on the branch's head; Line while it can't move
	NowPath             string `json:"nowPath"` // its file there: Path, unless the lead renamed it since
	Outdated            bool   `json:"outdated"`
}

// Dismiss is the CEO's Dismiss of a review: what becomes of its branches and team.
type Dismiss struct {
	Note         string `json:"note"` // to the lead, when its team keeps working
	DropBranches bool   `json:"dropBranches"`
	StopTeam     bool   `json:"stopTeam"`
}

// Dismissed is what a dismissal did not do as asked: the branches it couldn't drop.
type Dismissed struct {
	Kept []KeptBranch `json:"kept"`
}

// KeptBranch is a branch a dismissal kept, and why, for the CEO.
type KeptBranch struct {
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
	Why    string `json:"why"`
}

// Withdrawn is a review the lead withdrew, or Foreman did (By "foreman")
// when the CEO merged another holding all of it: the review.withdrawn event.
type Withdrawn struct {
	Review       store.Review `json:"review"`
	DeploymentID string       `json:"deploymentId"`
	Lead         string       `json:"lead"`       // the instance whose review it was
	By           string       `json:"by"`         // lead or foreman
	LostDrafts   int          `json:"lostDrafts"` // the CEO's draft comments on it, gone with it
}

// RepoDiff is one repo's change in a review.
type RepoDiff struct {
	Repo   string `json:"repo"`
	Target string `json:"target"` // the branch it merges into
	Head   string `json:"head"`   // the branch's head the diff was made at
	Since  string `json:"since"`  // with since: the head it starts from ("" for against its target)
	Diff   string `json:"diff"`
	// Gone: a decided repo whose change can't be shown (not recorded, or
	// git no longer has its commits).
	Gone bool `json:"gone"`
	// TargetGone: an open repo whose target's branch went outside Foreman: no
	// diff and no head, so it can't merge until the CEO picks another target.
	TargetGone bool `json:"targetGone"`
	// Submodules are the submodules an open branch adds, or whose URL it
	// changes, since it parted from its target, by path: once merged, the
	// CEO's own git fetches them with the CEO's credentials. Empty when none,
	// and for a decided repo.
	Submodules []SubmoduleChange `json:"submodules"`
	// SubmodulesUnread says why an open repo's submodules couldn't be read
	// (a malformed .gitmodules, say): the review shows that rather than
	// none. "" once read.
	SubmodulesUnread string `json:"submodulesUnread"`
}

// SubmoduleChange is a submodule a branch adds (Was empty) or points at
// another URL, or whose path its .gitmodules names twice, as that file says.
// A relative URL shows resolved against the repo's origin.
type SubmoduleChange struct {
	Path string `json:"path"`
	// URLs are every URL the branch's .gitmodules names for the path: one,
	// unless Twice.
	URLs []string `json:"urls"`
	Was  []string `json:"was"` // the URLs on the target's side; empty for a new one
	// Twice: more than one submodule section names this path (or one names
	// two URLs): which one git fetches can't be told from the file, so all show.
	Twice bool `json:"twice"`
}

// status is a review's state from its merge requests, and its withdrawal.
func status(r store.Review, mrs []store.MergeRequest) string {
	merged := false
	for _, mr := range mrs {
		switch mr.State {
		case store.MergeOpen:
			if r.ChangesRequestedAt.IsZero() {
				return ReviewNeedsYou
			}
			return ReviewChangesRequested
		case store.MergeMerged:
			merged = true
		}
	}
	switch {
	case !r.WithdrawnAt.IsZero():
		return ReviewWithdrawn
	case merged:
		return ReviewMerged
	}
	return ReviewDismissed
}

// Open says whether the CEO can still act on it: comment, merge, request changes, dismiss.
func (v Review) Open() bool { return v.Status == ReviewNeedsYou || v.Status == ReviewChangesRequested }

// doneListed is how many decided reviews ListReviews keeps: the Inbox's last
// ones done.
const doneListed = 20

// ListReviews lists a project's reviews, newest first, without their
// comments: the open ones, and the doneListed decided last.
func (w *Workflow) ListReviews(ctx context.Context, project string) ([]Review, error) {
	all, err := w.projectReviews(ctx, project)
	if err != nil {
		return nil, err
	}
	var done []Review
	for _, v := range all {
		if !v.Open() {
			done = append(done, v)
		}
	}
	slices.SortStableFunc(done, func(a, b Review) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	kept := map[string]bool{}
	for _, v := range done[:min(len(done), doneListed)] {
		kept[v.ID] = true
	}
	return slices.DeleteFunc(all, func(v Review) bool { return !v.Open() && !kept[v.ID] }), nil
}

// projectReviews are all of a project's reviews, newest first, without their
// comments. Their merge requests come in one query, not one per review.
func (w *Workflow) projectReviews(ctx context.Context, project string) ([]Review, error) {
	list, err := w.Reviews.ForProject(ctx, project)
	if err != nil {
		return nil, err
	}
	mrs, err := w.MergeRequests.ForProject(ctx, project)
	if err != nil {
		return nil, err
	}
	of := map[string][]store.MergeRequest{}
	for _, mr := range mrs {
		if mr.ReviewID != "" {
			of[mr.ReviewID] = append(of[mr.ReviewID], mr)
		}
	}
	out := make([]Review, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		out = append(out, w.viewOf(list[i], of[list[i].ID]))
	}
	return out, nil
}

// Review returns one review with its comments, each where it is now.
func (w *Workflow) Review(ctx context.Context, id string) (Review, error) {
	r, err := w.Reviews.Get(ctx, id)
	if err != nil {
		return Review{}, err
	}
	v, err := w.view(ctx, r)
	if err != nil {
		return Review{}, err
	}
	comments, err := w.ReviewComments.ForReview(ctx, id)
	if err != nil {
		return Review{}, err
	}
	heads := w.heads(ctx, v.MergeRequests)
	v.Comments = make([]Comment, len(comments))
	for i, c := range comments {
		v.Comments[i] = w.follow(ctx, v.MergeRequests, heads, c)
	}
	return v, nil
}

func (w *Workflow) view(ctx context.Context, r store.Review) (Review, error) {
	mrs, err := w.MergeRequests.ForReview(ctx, r.ID)
	if err != nil {
		return Review{}, err
	}
	return w.viewOf(r, mrs), nil
}

// viewOf is the review as the screens read it, from its merge requests (oldest first).
func (w *Workflow) viewOf(r store.Review, mrs []store.MergeRequest) Review {
	if mrs == nil {
		mrs = []store.MergeRequest{} // a list, never null, for the screens
	}
	v := Review{Review: r, Status: status(r, mrs), MergeRequests: mrs, UpdatedAt: r.CreatedAt}
	for _, mr := range mrs {
		v.Entry, v.DeploymentID, v.Lead = mr.Entry, mr.DeploymentID, mr.AuthorInstance
		for _, t := range []time.Time{mr.CreatedAt, mr.MergedAt, mr.RejectedAt, r.ChangesRequestedAt, r.WithdrawnAt} {
			if t.After(v.UpdatedAt) {
				v.UpdatedAt = t
			}
		}
	}
	if len(mrs) > 0 {
		v.EntryTitle = w.titleOf(mrs[len(mrs)-1])
	}
	return v
}

// heads are the branch's heads, by repo, for the open merge requests.
func (w *Workflow) heads(ctx context.Context, mrs []store.MergeRequest) map[string]string {
	heads := map[string]string{}
	for _, mr := range mrs {
		if mr.State != store.MergeOpen {
			continue
		}
		if _, dir, err := w.repoOf(mr); err == nil {
			if head, err := w.Git.Resolve(ctx, dir, "refs/heads/"+mr.Branch); err == nil {
				heads[mr.Repo] = head
			}
		}
	}
	return heads
}

// follow places a comment on the branch's head. One on the branch's side
// moves with the lines added or removed above it, and is outdated once its
// own line changed; one on the target's side (a removed line) once its file
// changed, or once its repo merges into another target than the one it was
// read on. A comment in a repo no longer open stays where it was written.
func (w *Workflow) follow(ctx context.Context, mrs []store.MergeRequest, heads map[string]string, c store.ReviewComment) Comment {
	out := Comment{ReviewComment: c, Now: c.Line, NowPath: c.Path}
	head, open := heads[c.Repo]
	if c.Repo == "" || !open {
		return out
	}
	i := slices.IndexFunc(mrs, func(mr store.MergeRequest) bool { return mr.Repo == c.Repo })
	target, dir, err := w.repoOf(mrs[i])
	switch {
	case err != nil:
		return out
	case c.Side == "old" && c.Target != target:
		out.Outdated = true // its line was the other target's
		return out
	case head == c.Commit:
		return out
	}
	diff, err := w.Git.Compare(ctx, dir, c.Commit, head, 0, c.Path)
	switch {
	case err != nil:
		out.Outdated = true // its commit is gone: nowhere to place it
	case c.Side == "old":
		out.Outdated = diff != ""
	default:
		// Its file gone from that path: renamed since (the CEO, 2026-11-04), it follows the
		// file, which a diff of that path alone can't see; deleted, it's outdated.
		if deleted(diff) {
			if all, err := w.Git.Compare(ctx, dir, c.Commit, head, 0); err == nil {
				if to, section, ok := renamed(all, c.Path); ok {
					out.NowPath, diff = to, section
				}
			}
		}
		out.Now, out.Outdated = followLine(diff, c.Line)
	}
	return out
}

// deleted says whether a diff of one path deletes its file.
func deleted(diff string) bool {
	return slices.Contains(strings.Split(diff, "\n"), "+++ /dev/null")
}

// renamed finds, in a whole change's diff, the file renamed from path: its
// path now, and its section (whose hunks are the edits made with the rename).
func renamed(diff, path string) (to, section string, ok bool) {
	for _, s := range strings.Split(diff, "\ndiff --git ") {
		var from string
		for _, l := range strings.Split(s, "\n") {
			if strings.HasPrefix(l, "@@ ") {
				break // the header ends at its first hunk
			}
			if p, found := strings.CutPrefix(l, "rename from "); found {
				from = unquote(p)
			}
			if p, found := strings.CutPrefix(l, "rename to "); found && from == path {
				return unquote(p), s, true
			}
		}
	}
	return "", "", false
}

// unquote reads a path as git prints it: quoted, C-style, when it holds a
// quote, a backslash, a control or a non-ASCII byte.
func unquote(p string) string {
	if u, err := strconv.Unquote(p); err == nil && strings.HasPrefix(p, `"`) {
		return u
	}
	return p
}

// followLine is where line (of the old side of a `git diff -U0`) is on its
// new side: moved by the hunks above it, outdated when a hunk changed it.
func followLine(diff string, line int) (int, bool) {
	shift := 0
	for _, l := range strings.Split(diff, "\n") {
		if !strings.HasPrefix(l, "@@ ") {
			continue
		}
		oldStart, oldCount, newCount, ok := hunkRange(l)
		if !ok {
			return line, true
		}
		switch {
		case oldCount > 0 && line >= oldStart && line < oldStart+oldCount:
			return line, true
		case oldCount > 0 && oldStart+oldCount <= line, oldCount == 0 && oldStart < line:
			shift += newCount - oldCount
		}
	}
	return line + shift, false
}

// hunkRange reads `@@ -a,b +c,d @@` (a count is 1 when left out).
func hunkRange(header string) (oldStart, oldCount, newCount int, ok bool) {
	fields := strings.Fields(header)
	if len(fields) < 3 || !strings.HasPrefix(fields[1], "-") || !strings.HasPrefix(fields[2], "+") {
		return 0, 0, 0, false
	}
	span := func(s string) (int, int, bool) {
		start, count, found := strings.Cut(s[1:], ",")
		a, err := strconv.Atoi(start)
		if err != nil {
			return 0, 0, false
		}
		if !found {
			return a, 1, true
		}
		b, err := strconv.Atoi(count)
		return a, b, err == nil
	}
	oldStart, oldCount, ok1 := span(fields[1])
	_, newCount, ok2 := span(fields[2])
	return oldStart, oldCount, newCount, ok1 && ok2
}

// ReviewDiff is each repo's change in a review: against its target (what a
// merge takes), or with since only what the lead did since the CEO last
// requested changes (a repo never reviewed yet shows against its target).
func (w *Workflow) ReviewDiff(ctx context.Context, id string, since bool) ([]RepoDiff, error) {
	if _, err := w.Reviews.Get(ctx, id); err != nil {
		return nil, err
	}
	mrs, err := w.MergeRequests.ForReview(ctx, id)
	if err != nil {
		return nil, err
	}
	out := []RepoDiff{}
	for _, mr := range mrs {
		target, dir, err := w.repoOf(mr)
		if err != nil {
			return nil, err
		}
		d := RepoDiff{Repo: mr.Repo, Target: target, Submodules: []SubmoduleChange{}}
		// A decided one shows the change as it was decided: its target has moved,
		// and its branch may be gone.
		if mr.State != store.MergeOpen {
			out = append(out, w.decidedDiff(ctx, dir, d, mr))
			continue
		}
		if !w.Git.HasBranch(ctx, dir, target) {
			d.TargetGone = true
			out = append(out, d)
			continue
		}
		if d.Head, err = w.Git.Resolve(ctx, dir, "refs/heads/"+mr.Branch); err != nil {
			return nil, err
		}
		// Against the target whatever since says: it is what a merge brings in.
		if changes, err := w.submoduleChanges(ctx, dir, target, d.Head); err != nil {
			d.SubmodulesUnread = err.Error()
		} else {
			d.Submodules = changes
		}
		if since && mr.ReviewedHead != "" {
			d.Since = mr.ReviewedHead
			d.Diff, err = w.Git.Compare(ctx, dir, mr.ReviewedHead, d.Head, 3)
		} else {
			d.Diff, err = w.Git.Diff(ctx, dir, target, d.Head)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// submoduleChanges are the submodules head adds, or points at another URL,
// since it parted from target, and any path its .gitmodules names twice, by
// path; a submodule it removes isn't one.
func (w *Workflow) submoduleChanges(ctx context.Context, dir, target, head string) ([]SubmoduleChange, error) {
	out := []SubmoduleChange{}
	base, err := w.Git.PartedFrom(ctx, dir, target, head)
	if err != nil || base == "" {
		// No parting point: the target already has head, so a merge brings nothing.
		return out, err
	}
	was, err := w.Git.SubmoduleURLs(ctx, dir, base)
	if err != nil {
		return nil, err
	}
	now, err := w.Git.SubmoduleURLs(ctx, dir, head)
	if err != nil {
		return nil, err
	}
	for _, path := range slices.Sorted(maps.Keys(now)) {
		if old := was[path]; !slices.Equal(old.URLs, now[path].URLs) || now[path].Twice {
			out = append(out, SubmoduleChange{Path: path, URLs: now[path].URLs, Was: append([]string{}, old.URLs...), Twice: now[path].Twice})
		}
	}
	return out, nil
}

// AddComment keeps a draft comment on an open review: on a line of a repo it
// has open (its side, line and the head it was read at), or general (no repo).
func (w *Workflow) AddComment(ctx context.Context, reviewID string, c store.ReviewComment) (store.ReviewComment, error) {
	v, err := w.openReview(ctx, reviewID)
	if err != nil {
		return c, err
	}
	c = store.ReviewComment{ReviewID: reviewID, Repo: c.Repo, Path: c.Path, Side: c.Side, Line: c.Line, Commit: c.Commit, Snippet: teamtools.Cut(c.Snippet, maxSnippet), Body: strings.TrimSpace(c.Body)}
	if err := validComment(v, c); err != nil {
		return c, err
	}
	for _, mr := range v.MergeRequests {
		if mr.Repo == c.Repo && mr.State == store.MergeOpen {
			c.Target = mr.Target
		}
	}
	return w.ReviewComments.Save(ctx, c)
}

func validComment(v Review, c store.ReviewComment) error {
	switch {
	case c.Body == "":
		return fmt.Errorf("%w: write the comment", ErrInvalid)
	case teamtools.TooLong(c.Body, teamtools.MaxBody):
		return fmt.Errorf("%w: a comment is at most %d characters", ErrInvalid, teamtools.MaxBody)
	case c.Repo == "":
		if c.Path != "" || c.Line != 0 || c.Side != "" || c.Commit != "" {
			return fmt.Errorf("%w: a general comment names no file", ErrInvalid)
		}
		return nil
	case !slices.ContainsFunc(v.MergeRequests, func(mr store.MergeRequest) bool { return mr.Repo == c.Repo && mr.State == store.MergeOpen }):
		return fmt.Errorf("%w: %s isn't open in this review", ErrInvalid, c.Repo)
	case c.Path == "" || c.Line < 1 || (c.Side != "new" && c.Side != "old") || c.Commit == "":
		return fmt.Errorf("%w: a line comment names its file, side (new or old), line and the commit it was read at", ErrInvalid)
	}
	return nil
}

// maxSnippet is the most of a commented line kept with its comment, only to
// show where it was: a long line (minified code, a long string) is cut, never
// a reason to refuse the comment.
const maxSnippet = 500

// EditComment rewrites a draft comment's text.
func (w *Workflow) EditComment(ctx context.Context, reviewID, id, body string) (store.ReviewComment, error) {
	c, err := w.draft(ctx, reviewID, id)
	if err != nil {
		return c, err
	}
	v, err := w.openReview(ctx, reviewID)
	if err != nil {
		return c, err
	}
	c.Body = strings.TrimSpace(body)
	if err := validComment(v, c); err != nil {
		return c, err
	}
	return w.ReviewComments.Save(ctx, c)
}

// DeleteComment drops a draft comment.
func (w *Workflow) DeleteComment(ctx context.Context, reviewID, id string) error {
	if _, err := w.draft(ctx, reviewID, id); err != nil {
		return err
	}
	return w.ReviewComments.Delete(ctx, id)
}

// draft is a review's draft comment: ErrNotFound for one of another review,
// ErrSent for one sent already.
func (w *Workflow) draft(ctx context.Context, reviewID, id string) (store.ReviewComment, error) {
	c, err := w.ReviewComments.Get(ctx, id)
	switch {
	case err != nil:
		return c, err
	case c.ReviewID != reviewID:
		return c, store.ErrNotFound
	case c.State != store.CommentDraft:
		return c, ErrSent
	}
	return c, nil
}

// openReview is a review with something open to decide: ErrNotOpen otherwise.
func (w *Workflow) openReview(ctx context.Context, id string) (Review, error) {
	r, err := w.Reviews.Get(ctx, id)
	if err != nil {
		return Review{}, err
	}
	v, err := w.view(ctx, r)
	if err != nil {
		return Review{}, err
	}
	if !v.Open() {
		return v, ErrNotOpen
	}
	return v, nil
}

// RequestChanges sends the review's draft comments, and the CEO's note, to
// the lead in one message, and the review waits on the lead: its request is
// resolved until the lead's next request_merge. The branch heads are kept,
// so that next time the CEO can read only what changed since.
func (w *Workflow) RequestChanges(ctx context.Context, id, note string) error {
	v, err := w.openReview(ctx, id)
	if err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	if teamtools.TooLong(note, teamtools.MaxBody) {
		return fmt.Errorf("%w: the note is at most %d characters", ErrInvalid, teamtools.MaxBody)
	}
	comments, err := w.ReviewComments.ForReview(ctx, id)
	if err != nil {
		return err
	}
	heads := w.heads(ctx, v.MergeRequests)
	var drafts []Comment
	for _, c := range comments {
		if c.State == store.CommentDraft {
			drafts = append(drafts, w.follow(ctx, v.MergeRequests, heads, c))
		}
	}
	if len(drafts) == 0 && note == "" {
		return fmt.Errorf("%w: write a comment or a note for the lead", ErrInvalid)
	}
	var lead store.MergeRequest
	now := time.Now().UTC()
	for _, mr := range v.MergeRequests {
		if mr.State != store.MergeOpen {
			continue
		}
		lead = mr
		if head, ok := heads[mr.Repo]; ok {
			mr.ReviewedHead = head
			w.saveMerge(ctx, mr)
		}
	}
	for _, c := range drafts {
		c.State, c.SentAt = store.CommentSent, now
		if _, err := w.ReviewComments.Save(ctx, c.ReviewComment); err != nil {
			return err
		}
	}
	r := v.Review
	r.ChangesRequestedAt, r.ChangesNote = now, note
	if _, err := w.Reviews.Save(ctx, r); err != nil {
		return err
	}
	w.resolveReview(ctx, id, "changes requested")
	w.tell(ctx, lead, "ceo", changesMessage(v, note, drafts))
	return nil
}

// commentText is a comment as the lead reads it: where it is on the branch
// now, the line's text, then the comment; a general one is its text.
func commentText(c Comment) string {
	var b strings.Builder
	switch {
	case c.Repo == "":
		return c.Body
	case c.Side == "old":
		fmt.Fprintf(&b, "%s %s, removed line %d", c.Repo, c.Path, c.Line)
	default:
		fmt.Fprintf(&b, "%s %s:%d", c.Repo, c.NowPath, c.Now)
	}
	if c.Outdated {
		b.WriteString(" (changed since)")
	}
	if c.Snippet != "" {
		fmt.Fprintf(&b, " `%s`", strings.TrimSpace(c.Snippet))
	}
	return b.String() + ": " + c.Body
}

// changesMessage is what the lead reads: each comment where it is on the
// branch now, then what to do.
func changesMessage(v Review, note string, comments []Comment) string {
	var b strings.Builder
	fmt.Fprintf(&b, "From the CEO: changes requested on %s (%s).", v.Branch, v.Entry)
	if note != "" {
		b.WriteString("\n\n" + note)
	}
	for _, c := range comments {
		b.WriteString("\n\n- " + commentText(c))
	}
	b.WriteString("\n\nFix them, commit(), then call request_merge again on the same branch.")
	return b.String()
}

// MergeReview merges the review's open merge requests in the repos named,
// each at the head the CEO read (heads: repo → commit), against its target
// onto where it lands: landing when the CEO names one (any branch name but an
// agent's; its target's own name lands on it), else where the lead proposed,
// else the target itself (the CEO, 2026-11-11). Nothing merges unless every
// repo picked can land: its landing not a branch yet, or one at its target's
// head. The others stay open in the review. A repo that can't be merged (a
// conflict, the CEO's local changes, a branch that moved since) stops
// nothing else; the error names it. Once nothing is open in it, its draft
// comments are dropped.
func (w *Workflow) MergeReview(ctx context.Context, id string, heads map[string]string, landing string) error {
	v, err := w.openReview(ctx, id)
	if err != nil {
		return err
	}
	if len(heads) == 0 {
		return fmt.Errorf("%w: pick the repos to merge", ErrInvalid)
	}
	var picked []store.MergeRequest
	for _, repo := range slices.Sorted(maps.Keys(heads)) {
		i := slices.IndexFunc(v.MergeRequests, func(mr store.MergeRequest) bool { return mr.Repo == repo && mr.State == store.MergeOpen })
		if i < 0 {
			return fmt.Errorf("%w: %s has nothing open in this review", ErrNotOpen, repo)
		}
		if heads[repo] == "" {
			return fmt.Errorf("%w: name the commit of %s you read", ErrInvalid, repo)
		}
		mr := v.MergeRequests[i]
		if landing != "" {
			mr.Landing = landing
			if landing == mr.Target {
				mr.Landing = ""
			}
		}
		picked = append(picked, mr)
	}
	if landing != "" && (!git.ValidBranch(ctx, landing) || git.AgentBranch(landing)) {
		return fmt.Errorf("%w: %q isn't a branch name of yours", ErrInvalid, landing)
	}
	var taken []string
	for _, mr := range picked {
		target, dir, err := w.repoOf(mr)
		if err != nil {
			return err
		}
		if mr.Landing != "" && !w.landable(ctx, dir, target, mr.Landing) {
			taken = append(taken, fmt.Sprintf("%s (%s)", mr.Repo, mr.Landing))
		}
	}
	if len(taken) > 0 {
		return fmt.Errorf("%w: a branch of that name is in %s already, at another commit than the one it merges into: land it under another name", ErrInvalid, strings.Join(taken, ", "))
	}
	var failed []error
	for _, mr := range picked {
		if err := w.mergeToTarget(ctx, mr, heads[mr.Repo]); err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", mr.Repo, err))
		}
	}
	// Merged in every repo, the review is closed: its drafts can't be sent any
	// more (the CEO, 2026-11-03: Merge warns that they're lost).
	if _, err := w.openReview(ctx, id); errors.Is(err, ErrNotOpen) {
		w.dropDrafts(ctx, id)
	}
	return errors.Join(failed...)
}

// DismissReview ends the review unmerged, in every repo still open in it: the
// work isn't wanted (the CEO, 2026-10-21). Its work items leave In flight.
// With StopTeam its deployment stops first (nothing is dismissed when it can't),
// and nobody is told; while it keeps running, the lead is told to stop work
// on it, with the CEO's note. With DropBranches its branches go: the lead
// branch and the members' branches it carried, each kept under
// refs/foreman/dismissed/ (a branch checked out moves to its target instead, what its
// worktree held not committed kept too), only while no agent works in them:
// ErrInvalid when the team runs on. A branch that can't go (a git error)
// stays, listed in Dismissed with why.
func (w *Workflow) DismissReview(ctx context.Context, id string, c Dismiss) (Dismissed, error) {
	v, err := w.openReview(ctx, id)
	if err != nil {
		return Dismissed{}, err
	}
	running, err := w.Teams.Active(ctx, v.DeploymentID)
	if err != nil {
		return Dismissed{}, err
	}
	if c.DropBranches && running && !c.StopTeam {
		return Dismissed{}, fmt.Errorf("%w: stop the team to drop its branches: its agents work in them", ErrInvalid)
	}
	if running && c.StopTeam {
		if err := w.Teams.Stop(ctx, v.DeploymentID); err != nil {
			return Dismissed{}, fmt.Errorf("stopping the team: %w", err)
		}
	}
	note := strings.TrimSpace(c.Note)
	dismissed := Dismissed{Kept: []KeptBranch{}} // [] on the wire, never null
	var lead store.MergeRequest
	var repos []string
	for _, mr := range v.MergeRequests {
		if mr.State != store.MergeOpen {
			continue
		}
		w.reject(ctx, mr, note)
		lead, repos = mr, append(repos, mr.Repo)
		if !c.DropBranches {
			continue
		}
		for _, branch := range w.branchesOf(ctx, mr) {
			if err := w.dropBranch(ctx, mr, branch, id); err != nil {
				dismissed.Kept = append(dismissed.Kept, KeptBranch{Repo: mr.Repo, Branch: branch, Why: err.Error()})
			}
		}
	}
	w.resolveReview(ctx, id, "dismissed")
	if running && !c.StopTeam {
		text := fmt.Sprintf("From Foreman: the CEO dismissed the review of %s without merging (%s). Stop work on it, and don't request it again.", v.Branch, strings.Join(repos, ", "))
		if note != "" {
			text += " The CEO's note: " + note
		}
		w.tell(ctx, lead, store.FromForeman, text)
	}
	return dismissed, nil
}

// branchesOf are a merge request's branches in its repo: the lead branch,
// then the members' branches its work items carry.
func (w *Workflow) branchesOf(ctx context.Context, mr store.MergeRequest) []string {
	_, dir, err := w.repoOf(mr)
	if err != nil {
		return nil
	}
	branches := []string{mr.Branch}
	items, _ := w.WorkItems.ForDeployment(ctx, mr.DeploymentID)
	for _, item := range items {
		if item.MergeRequestID == mr.ID && !slices.Contains(branches, item.Branch) && w.Git.HasBranch(ctx, dir, item.Branch) {
			branches = append(branches, item.Branch)
		}
	}
	return branches
}

// dropBranch discards one of a dismissed review's branches in a merge
// request's repo, keeping its head under refs/foreman/dismissed/<time>/<review>/.
// One checked out moves to the default branch, as idle desks do, whatever the
// review's target.
func (w *Workflow) dropBranch(ctx context.Context, mr store.MergeRequest, branch, review string) error {
	_, dir, err := w.repoOf(mr)
	if err != nil {
		return err
	}
	project, err := w.Config.Project(mr.ProjectID)
	if err != nil {
		return err
	}
	defer w.pruneBackups(ctx, dir)
	return w.Git.DropBranch(ctx, dir, branch, git.BackupRef("dismissed", w.Now(), review+"/"+branch), project.Default(mr.Repo))
}

// decidedDiff is a decided repo's change, from where its branch parted from
// its target to the head recorded as it left open.
func (w *Workflow) decidedDiff(ctx context.Context, dir string, d RepoDiff, mr store.MergeRequest) RepoDiff {
	if mr.Head == "" || mr.Base == "" {
		d.Gone = true
		return d
	}
	diff, err := w.Git.Compare(ctx, dir, mr.Base, mr.Head, 3)
	if err != nil {
		d.Gone = true
		return d
	}
	d.Head, d.Diff = mr.Head, diff
	return d
}

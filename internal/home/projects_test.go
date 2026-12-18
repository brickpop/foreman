package home

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/brickpop/foreman/internal/profiles"
	"github.com/brickpop/foreman/internal/store"
)

func entries(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names
}

// A new project is a record and its HQ at <folder>/projects/<id>/hq,
// committed, with no repos yet and the default profile; its files, its
// agents' worktrees and harness folders follow from its id. A name is a
// slug, and taken in any case (one from before slugs may have capitals).
// Nothing but its harness folders goes in Foreman's home.
func TestNewProject(t *testing.T) {
	h := loaded(t, nil)
	p, _, err := h.NewProject(ctx, "dev-project", "", "")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(h.Folder(), "projects", "dev-project")
	if p.ID != "dev-project" || p.Path != filepath.Join(dir, "hq") || p.Files != filepath.Join(dir, "files") || p.Profile != "default" || len(p.Repos) != 0 || len(p.Problems) != 0 {
		t.Errorf("project %+v", p)
	}
	if p.Sandbox("mara") != filepath.Join(h.Folder(), "worktrees", "dev-project", "mara") || p.HarnessDir("mara") != h.Path("harness", "dev-project", "mara") {
		t.Errorf("sandbox %s, harness %s", p.Sandbox("mara"), p.HarnessDir("mara"))
	}
	if want, _ := starterFile("dev-project", "project.toml"); p.Source != want {
		t.Errorf("project.toml %q %+v", p.Source, p.Config)
	}
	if log := gitOut(t, p.Path, "log", "--format=%s"); log != "Project HQ" {
		t.Errorf("HQ log %q", log)
	}
	if status := gitOut(t, p.Path, "status", "--porcelain"); status != "" {
		t.Errorf("left uncommitted: %q", status)
	}
	if list := h.Projects(); len(list) != 1 || list[0].ID != "dev-project" {
		t.Errorf("projects %+v", list)
	}
	if got := entries(t, h.Root()); slices.Contains(got, "projects") || slices.Contains(got, "worktrees") {
		t.Errorf("the home holds a project's files: %v", got)
	}
	// A restart finds it: it is a record, its folder found by its id.
	reload(t, h)
	if got, err := h.Project("dev-project"); err != nil || got.Path != p.Path {
		t.Errorf("after a restart: %+v %v", got, err)
	}
	for name, want := range map[string]error{
		"dev-project": ErrExists,
		// A project's name is its folder's: a slug (the CEO, 2026-11-02).
		"Dev-Project":           ErrInvalid,
		"my_app":                ErrInvalid,
		"app.v2":                ErrInvalid,
		"-lead":                 ErrInvalid,
		"trail-":                ErrInvalid,
		"a--b":                  ErrInvalid,
		"../escape":             ErrInvalid,
		"a b":                   ErrInvalid,
		"":                      ErrInvalid,
		".hidden":               ErrInvalid,
		"with/slash":            ErrInvalid,
		strings.Repeat("x", 64): ErrInvalid,
	} {
		if _, _, err := h.NewProject(ctx, name, "", ""); !errors.Is(err, want) {
			t.Errorf("%q: %v, want %v", name, err, want)
		}
	}
	for id, says := range map[string]string{
		"dev-project": "Another project has the id dev-project already: pick another name.",
		"a b":         "A project id is lowercase letters, digits and single hyphens, at most 63 characters (my-portfolio).",
	} {
		if _, _, err := h.NewProject(ctx, id, "", ""); err == nil || Sentence(err) != says {
			t.Errorf("%q: %v, want %q", id, err, says)
		}
	}
	if got := entries(t, filepath.Dir(dir)); !slices.Equal(got, []string{"dev-project"}) {
		t.Errorf("projects/ holds %v", got)
	}
}

// A project removed with its HQ kept leaves it there; a new project of that
// name takes it over as it is, its history and edits included. A clone, or
// a folder there that isn't a git repo of its own, is refused, and a refused
// takeover never deletes the folder.
func TestNewProjectTakesOverAKeptHQ(t *testing.T) {
	h := loaded(t, nil)
	p, _, err := h.NewProject(ctx, "ledger", "", "")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(p.Path, "notes.md"), "kept\n")
	gitOut(t, p.Path, "add", "-A")
	gitOut(t, p.Path, "commit", "--quiet", "-m", "Notes")
	if err := h.RemoveProject(ctx, "ledger", false, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.NewProject(ctx, "ledger", "", p.Path); !errors.Is(err, ErrExists) || !strings.Contains(err.Error(), "without Clone") {
		t.Errorf("a clone over it: %v", err)
	}
	if !exists(filepath.Join(p.Path, "notes.md")) {
		t.Fatal("a refused takeover deleted the kept HQ")
	}
	// A row left in the database with no record in projects.toml (the CEO
	// took it out by hand) is another project's history: it goes.
	if err := h.machine.SetProfile(ctx, "ledger", "work"); err != nil {
		t.Fatal(err)
	}
	got, created, err := h.NewProject(ctx, "ledger", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if created || got.Path != p.Path || got.Source != p.Source || len(got.Problems) != 0 || got.Profile != profiles.Default {
		t.Errorf("taken over (created %v) %+v", created, got)
	}
	if log := gitOut(t, got.Path, "log", "--format=%s"); log != "Notes\nProject HQ" {
		t.Errorf("its history changed: %q", log)
	}

	// An hq/ that isn't a repo's top, or a symlink to one elsewhere, is refused.
	loose := filepath.Join(h.Folder(), "projects", "loose", "hq")
	writeFile(t, filepath.Join(loose, "project.toml"), "")
	linked := filepath.Join(h.Folder(), "projects", "linked", "hq")
	if err := os.MkdirAll(filepath.Dir(linked), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(codeRepo(t, "dev/elsewhere"), linked); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"loose", "linked"} {
		if _, _, err := h.NewProject(ctx, name, "", ""); !errors.Is(err, ErrExists) || !strings.Contains(err.Error(), "isn't a git repo") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if !exists(filepath.Join(loose, "project.toml")) || !exists(linked) {
		t.Error("a refused takeover removed the folder")
	}
}

// failingGit fails the commit named fail.
type failingGit struct {
	Git
	fail string
}

func (g failingGit) Commit(ctx context.Context, dir, message string, files ...string) error {
	if message == g.fail {
		return errors.New("disk full")
	}
	return g.Git.Commit(ctx, dir, message, files...)
}

// A failed step leaves no folder and no record behind.
func TestAFailedStepLeavesNothingBehind(t *testing.T) {
	h := loaded(t, nil)
	real := h.git
	h.git = failingGit{real, "Project HQ"}
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err == nil {
		t.Error("new project: no error")
	}
	if exists(filepath.Join(h.Folder(), "projects", "ledger")) || len(h.Projects()) != 0 {
		t.Errorf("left behind: %v %+v", exists(filepath.Join(h.Folder(), "projects", "ledger")), h.Projects())
	}
	h.git = real
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	h.git = failingGit{real, "First commit"}
	path := filepath.Join(os.Getenv("HOME"), "dev", "api")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := h.NewRepo(ctx, "ledger", "api", path); err == nil {
		t.Error("new repo: no error")
	}
	if p, _ := h.Project("ledger"); exists(path) || len(p.Repos) != 0 {
		t.Errorf("left behind: %v %+v", exists(path), p.Repos)
	}
}

// A repo is any git repo's top folder in the CEO's home folder, with a commit:
// in several projects at once, but once per project, under a name unique in
// it.
func TestAddRepo(t *testing.T) {
	h := loaded(t, nil)
	for _, id := range []string{"aragon", "app-only"} {
		if _, _, err := h.NewProject(ctx, id, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	app, sdk := codeRepo(t, "dev/aragon/app"), codeRepo(t, "dev/aragon/sdk")
	// The id is made from the name; a name that reads as it is kept as "".
	if _, err := h.AddRepo(ctx, "aragon", " App ", app, ""); err != nil {
		t.Fatal(err)
	}
	p, err := h.AddRepo(ctx, "aragon", "SDK", sdk+"/", "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Repos, []Repo{{ID: "app", Path: app, Default: "main", root: gitOut(t, app, "rev-parse", "HEAD")}, {ID: "sdk", Name: "SDK", Path: sdk, Default: "main", root: gitOut(t, sdk, "rev-parse", "HEAD")}}) || len(p.Problems) != 0 {
		t.Errorf("aragon %+v", p)
	}
	if p, err := h.AddRepo(ctx, "app-only", "app", app, ""); err != nil || len(p.Repos) != 1 {
		t.Errorf("one repo in two projects: %+v %v", p, err)
	}

	// What can't be one of its repos.
	link := filepath.Join(os.Getenv("HOME"), "app-link")
	if err := os.Symlink(app, link); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(os.Getenv("HOME"), "empty")
	gitOut(t, filepath.Dir(empty), "init", "--quiet", empty)
	worktree := filepath.Join(os.Getenv("HOME"), "wt")
	gitOut(t, app, "worktree", "add", "--quiet", worktree)
	outside := codeRepo(t, filepath.Join(t.TempDir(), "outside"))
	inHome := codeRepo(t, h.Path("sandboxes", "aragon", "mara", "app"))
	plain := filepath.Join(os.Getenv("HOME"), "plain")
	writeFile(t, filepath.Join(plain, "x"), "")
	for _, tc := range []struct {
		name, repo, path string
		want             error
		says             string
	}{
		{"the same id", "app", codeRepo(t, "dev/other"), ErrExists, "Another repo has the id app already: pick another name."},
		{"the same id, from other words", "APP!", codeRepo(t, "dev/other2"), ErrExists, "Another repo has the id app already: pick another name."},
		{"the HQ's id", " hq ", codeRepo(t, "dev/p"), ErrInvalid, "“HQ” is the project’s HQ: pick another name."},
		{"no letter or digit", "日本!", codeRepo(t, "dev/q"), ErrInvalid, "A repo's name needs a letter or digit (a–z, 0–9): its id is made from them."},
		{"no name", "  ", codeRepo(t, "dev/q2"), ErrInvalid, "needs a letter or digit"},
		{"too long", strings.Repeat("a", maxDisplayName+1), codeRepo(t, "dev/q3"), ErrInvalid, "A name has at most 80 characters."},
		{"two lines", "a\nb", codeRepo(t, "dev/q4"), ErrInvalid, "A name is one line."},
		{"the same folder", "app2", app, ErrExists, "aragon's repo app"},
		{"the same folder by a symlink", "app2", link, ErrExists, "aragon's repo app"},
		{"a relative path", "rel", "dev/aragon/app", ErrInvalid, "not an absolute path"},
		{"a missing folder", "gone", filepath.Join(os.Getenv("HOME"), "gone"), ErrInvalid, "is missing"},
		{"not a repo", "plain", plain, ErrInvalid, "not a git repo's top folder"},
		{"a repo's subfolder", "sub", filepath.Join(app, "."+string(filepath.Separator)+"..", "app", ".git"), ErrInvalid, "not a git repo's top folder"},
		{"a linked worktree (.git is a file)", "wt", worktree, ErrInvalid, "not a git repo's top folder"},
		{"no commit yet", "empty", empty, ErrInvalid, "has no commit yet"},
		{"outside the CEO's home folder", "out", outside, ErrInvalid, "outside your home folder"},
		{"inside Foreman's home", "in", inHome, ErrInvalid, "inside Foreman's home"},
	} {
		_, err := h.AddRepo(ctx, "aragon", tc.repo, tc.path, "")
		if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: %v, want %v saying %q", tc.name, err, tc.want, tc.says)
		}
	}
	if p, _ := h.Project("aragon"); len(p.Repos) != 2 {
		t.Errorf("a refusal added a repo: %+v", p.Repos)
	}
	if _, err := h.AddRepo(ctx, "nope", "app", app, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such project: %v", err)
	}
}

// A repo that moves, goes or is replaced is a problem on its project (which
// blocks its agents), until it is located again: only the same repo is
// accepted. Removing one is refused while a team is deployed on the project.
func TestMissingReposAreLocatedOrRemoved(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	api := codeRepo(t, "dev/api")
	if _, err := h.AddRepo(ctx, "ledger", "api", api, ""); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(os.Getenv("HOME"), "src", "api")
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(api, moved); err != nil {
		t.Fatal(err)
	}
	h.reload()
	p, _ := h.Project("ledger")
	if p.Repos[0].Ready() || !strings.Contains(p.Repos[0].Problem, api+" is missing") || len(p.Problems) > 0 {
		t.Errorf("a moved repo: %+v", p)
	}

	// A missing repo isn't a problem of project.toml's: an edit made
	// meanwhile is read, not left for the last good config.
	writeFile(t, filepath.Join(p.Path, "project.toml"), "description = \"Settles accounts.\"\n")
	h.reload()
	if p, _ := h.Project("ledger"); p.Config.Description != "Settles accounts." {
		t.Errorf("project.toml edited while a repo is missing: %+v", p.Config)
	}

	// Another repo isn't it, even with the same name.
	other := codeRepo(t, "elsewhere/api")
	if _, err := h.LocateRepo(ctx, "ledger", "api", other); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "is another repo") {
		t.Errorf("locating another repo: %v", err)
	}
	clone := filepath.Join(os.Getenv("HOME"), "clone")
	gitOut(t, os.Getenv("HOME"), "clone", "--quiet", moved, clone)
	for _, where := range []string{clone, moved} { // a clone holds its first commit too
		p, err := h.LocateRepo(ctx, "ledger", "api", where)
		if err != nil || p.Repos[0].Path != where || !p.Repos[0].Ready() || len(p.Problems) != 0 {
			t.Errorf("located at %s: %+v %v", where, p, err)
		}
	}
	if _, err := h.LocateRepo(ctx, "ledger", "web", moved); !errors.Is(err, ErrNotFound) {
		t.Errorf("locating a repo the project hasn't: %v", err)
	}

	// The folder now holds another repo.
	if err := os.RemoveAll(moved); err != nil {
		t.Fatal(err)
	}
	codeRepo(t, moved)
	h.reload()
	if p, _ := h.Project("ledger"); !strings.Contains(p.Repos[0].Problem, "is another repo now") {
		t.Errorf("replaced: %+v", p.Repos)
	}

	deployed := true
	h.deployed = func(_ context.Context, project string) bool { return project == "ledger" && deployed }
	if _, err := h.RemoveRepo(ctx, "ledger", "api"); !errors.Is(err, ErrDeployed) {
		t.Errorf("removing under a deployed team: %v", err)
	}
	deployed = false
	p, err := h.RemoveRepo(ctx, "ledger", "api")
	if err != nil || len(p.Repos) != 0 || len(p.Problems) != 0 {
		t.Errorf("removed: %+v %v", p, err)
	}
	if !exists(moved) {
		t.Error("removing a repo deleted its folder")
	}
	if _, err := h.RemoveRepo(ctx, "ledger", "api"); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing it again: %v", err)
	}
}

// A new repo is made empty, on the project's main branch, at a new folder
// in an existing one inside the folder repos are added from.
func TestNewRepo(t *testing.T) {
	h := loaded(t, nil)
	p, _, err := h.NewProject(ctx, "ledger", "", "")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(os.Getenv("HOME"), "dev", "ledger-api")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err = h.NewRepo(ctx, "ledger", "api", path)
	if err != nil || len(p.Repos) != 1 || p.Repos[0].Path != path || !p.Repos[0].Ready() {
		t.Fatalf("%+v %v", p, err)
	}
	if branch := gitOut(t, path, "branch", "--show-current"); branch != "main" || p.Repos[0].Default != "main" {
		t.Errorf("branch %q", branch)
	}
	if log := gitOut(t, path, "log", "--format=%s", "--name-only"); log != "First commit\n\nREADME.md" {
		t.Errorf("log %q", log)
	}
	for _, tc := range []struct{ name, path, says string }{
		{"a folder that exists", path, "already exists"},
		{"a relative path", "dev/x", "not an absolute path"},
		{"in a folder that doesn't exist", filepath.Join(os.Getenv("HOME"), "nope", "x"), "a new folder in an existing one"},
		{"outside the CEO's home folder", filepath.Join(t.TempDir(), "x"), "outside your home folder"},
		{"inside Foreman's home", h.Path("x"), "inside Foreman's home"},
	} {
		if _, err := h.NewRepo(ctx, "ledger", "web", tc.path); err == nil || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// A project's profile is its own, else the default; a profile is a name,
// never a path.
func TestSetProfile(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	var changes []Change
	h.notify = func(c Change) { changes = append(changes, c) }
	if p, _, err := h.SetProfile(ctx, "ledger", "work", "", nil); err != nil || p.Profile != "work" {
		t.Errorf("%+v %v", p, err)
	}
	if len(changes) != 1 || changes[0].Kind != "projects" {
		t.Errorf("changes %+v", changes)
	}
	reload(t, h)
	if p, _ := h.Project("ledger"); p.Profile != "work" {
		t.Errorf("after a restart: %q", p.Profile)
	}
	if p, _, err := h.SetProfile(ctx, "ledger", "default", "", nil); err != nil || p.Profile != "default" {
		t.Errorf("back to the default: %+v %v", p, err)
	}
	for _, bad := range []string{"../../etc", "Work", ""} {
		if _, _, err := h.SetProfile(ctx, "ledger", bad, "", nil); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, _, err := h.SetProfile(ctx, "nope", "work", "", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such project: %v", err)
	}
}

// An agent's override is kept per project, team and agent: "" clears it,
// "default" is one. Each change returns the agents whose profile it changed,
// worked out from what it saved: none when nothing changed. A project's
// change switches only the roster's agents without an override.
func TestAgentProfilesAndWhoTheySwitch(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	set := func(team, agent, profile string, want ...string) Project {
		t.Helper()
		p, switched, err := h.SetAgentProfile(ctx, "ledger", team, agent, profile)
		if err != nil || !slices.Equal(switched, want) {
			t.Fatalf("%s/%s → %q: switched %v %v, want %v", team, agent, profile, switched, err, want)
		}
		return p
	}
	p := set("atlas", "revy", "codex", "revy")
	if got := p.ProfileOf("atlas", "revy"); got != "codex" {
		t.Errorf("revy runs on %q", got)
	}
	if got := p.ProfileOf("ATLAS", "Revy"); got != "codex" {
		t.Errorf("revy, asked in another case, runs on %q: names match in any case", got)
	}
	if got := p.ProfileOf("other", "revy"); got != "default" {
		t.Errorf("another team's revy runs on %q: the project's", got)
	}
	set("atlas", "revy", "codex") // unchanged
	set("atlas", "tove", "default")
	p = set("atlas", "revy", "", "revy")
	if _, ok := p.AgentProfiles["atlas"]["revy"]; ok || p.AgentProfiles["atlas"]["tove"] != "default" {
		t.Errorf("overrides %v", p.AgentProfiles)
	}
	set("atlas", "revy", "") // nothing to clear
	set("atlas", "revy", "codex", "revy")

	roster := []string{"mara", "revy", "tove"}
	p, switched, err := h.SetProfile(ctx, "ledger", "work", "atlas", roster)
	if err != nil || !slices.Equal(switched, []string{"mara"}) {
		t.Errorf("the project's switch: %v %v; only mara has no override", switched, err)
	}
	if p, switched, err = h.SetProfile(ctx, "ledger", "work", "atlas", roster); err != nil || len(switched) != 0 {
		t.Errorf("unchanged: %v %v", switched, err)
	}
	reload(t, h)
	if p, _ = h.Project("ledger"); p.ProfileOf("atlas", "revy") != "codex" || p.ProfileOf("atlas", "tove") != "default" || p.ProfileOf("atlas", "mara") != "work" {
		t.Errorf("after a restart: %v, project %s", p.AgentProfiles, p.Profile)
	}
	for _, bad := range []string{"../x", "Codex"} {
		if _, _, err := h.SetAgentProfile(ctx, "ledger", "atlas", "revy", bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, _, err := h.SetAgentProfile(ctx, "nope", "atlas", "revy", "codex"); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such project: %v", err)
	}
	if err := h.RemoveProject(ctx, "ledger", false, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	if p, _ := h.Project("ledger"); len(p.AgentProfiles) != 0 {
		t.Errorf("the overrides outlived their project: %v", p.AgentProfiles)
	}
}

// A project's switch and the clearing of an override, at once: whichever
// saves first, the agent whose profile ends up changed is in one of the
// two switched sets, so it is stopped.
func TestAConcurrentClearStillSwitchesTheAgent(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	for range 20 {
		if _, _, err := h.SetProfile(ctx, "ledger", "default", "", nil); err != nil {
			t.Fatal(err)
		}
		if _, _, err := h.SetAgentProfile(ctx, "ledger", "atlas", "revy", "codex"); err != nil {
			t.Fatal(err)
		}
		var project, agent []string
		var wg sync.WaitGroup
		wg.Go(func() { _, project, _ = h.SetProfile(ctx, "ledger", "work", "atlas", []string{"mara", "revy"}) })
		wg.Go(func() { _, agent, _ = h.SetAgentProfile(ctx, "ledger", "atlas", "revy", "") })
		wg.Wait()
		if !slices.Contains(project, "revy") && !slices.Contains(agent, "revy") {
			t.Fatalf("revy went from codex to work, switched by neither: %v %v", project, agent)
		}
	}
}

// Hiding changes only where a project is listed: never refused, a team on it
// or not. Each is announced, and survives a restart.
func TestSetHidden(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	h.deployed = func(_ context.Context, project string) bool { return project == "ledger" }
	var changes []Change
	h.notify = func(c Change) { changes = append(changes, c) }
	if p, err := h.SetHidden(ctx, "ledger", true); err != nil || !p.Hidden {
		t.Errorf("hidden with a team on it: %+v %v", p, err)
	}
	if len(changes) != 1 || changes[0].Kind != "projects" {
		t.Errorf("changes %+v", changes)
	}
	reload(t, h)
	if p, _ := h.Project("ledger"); !p.Hidden || !exists(p.Path) {
		t.Errorf("after a restart: %+v", p)
	}
	if p, err := h.SetHidden(ctx, "ledger", false); err != nil || p.Hidden {
		t.Errorf("shown: %+v %v", p, err)
	}
	if _, err := h.SetHidden(ctx, "nope", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such project: %v", err)
	}
}

// An HQ without the scaffold (made elsewhere, or its files deleted)
// gets only what it lacks, committed on its own.
func TestScaffoldFillsWhatIsMissing(t *testing.T) {
	h := loaded(t, nil)
	p, _, err := h.NewProject(ctx, "old", "", "")
	if err != nil {
		t.Fatal(err)
	}
	repo := p.Path
	gitOut(t, repo, "rm", "--quiet", "-r", "wiki.toml", "index.md", "spec", "backlog", "technical-debt.md", "AGENTS.md", ".gitignore")
	writeFile(t, filepath.Join(repo, "spec.md"), "# Spec\n")
	gitOut(t, repo, "add", ".")
	gitOut(t, repo, "commit", "--quiet", "-m", "agents")
	got, err := h.Missing("old")
	if err != nil || len(got) != 7 {
		t.Fatalf("missing %+v %v", got, err)
	}
	// The wiki can't be read without its files; it can without AGENTS.md.
	for i, want := range []struct {
		file     string
		required bool
	}{{"wiki.toml", true}, {"index.md", true}, {"AGENTS.md", false}, {".gitignore", false}, {"spec/index.md", false}, {"backlog/index.md", false}, {"technical-debt.md", false}} {
		if got[i].File != want.file || got[i].Required != want.required || got[i].Why == "" {
			t.Errorf("missing[%d] = %+v, want %+v", i, got[i], want)
		}
	}
	// The CEO's own draft index stays: never overwritten.
	writeFile(t, filepath.Join(repo, "index.md"), "# Mine\n")
	if err := h.Scaffold(ctx, "old"); err != nil {
		t.Fatal(err)
	}
	if got, _ := h.Missing("old"); len(got) != 0 {
		t.Errorf("still missing %v", got)
	}
	if data, _ := os.ReadFile(filepath.Join(repo, "index.md")); string(data) != "# Mine\n" {
		t.Errorf("index.md overwritten: %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(repo, "AGENTS.md")); !strings.Contains(string(data), "type: task") {
		t.Errorf("AGENTS.md = %q", data)
	}
	if log := gitOut(t, repo, "log", "-1", "--format=%s", "--name-only"); log != "HQ: add wiki.toml, AGENTS.md, .gitignore, spec/index.md, backlog/index.md, technical-debt.md\n\n.gitignore\nAGENTS.md\nbacklog/index.md\nspec/index.md\ntechnical-debt.md\nwiki.toml" {
		t.Errorf("commit %q", log)
	}
	// Nothing missing: nothing written, nothing committed.
	head := gitOut(t, repo, "rev-parse", "HEAD")
	if err := h.Scaffold(ctx, "old"); err != nil || gitOut(t, repo, "rev-parse", "HEAD") != head {
		t.Errorf("a second scaffold: %v", err)
	}
	for _, id := range []string{"nope", "../old"} {
		if _, err := h.Missing(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Missing(%q): %v", id, err)
		}
		if err := h.Scaffold(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Scaffold(%q): %v", id, err)
		}
	}
}

// The scaffold list and the starter folder are one thing: neither has a file
// the other lacks.
func TestScaffoldIsTheStarterFolder(t *testing.T) {
	var files []string
	_ = fs.WalkDir(starter, "starter", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, strings.TrimPrefix(p, "starter/"))
		}
		return err
	})
	var listed []string
	for _, f := range scaffold {
		listed = append(listed, f.File)
	}
	slices.Sort(files)
	slices.Sort(listed)
	if !slices.Equal(files, listed) {
		t.Errorf("starter folder %v, scaffold %v", files, listed)
	}
}

// A new project's wiki is named after it and passes the engine's check.
func TestNewProjectWikiChecks(t *testing.T) {
	h := loaded(t, nil)
	p, _, err := h.NewProject(ctx, "ledger", "", "")
	if err != nil {
		t.Fatal(err)
	}
	repo := p.Path
	for _, f := range scaffold {
		data, err := os.ReadFile(filepath.Join(repo, f.File))
		if err != nil || strings.Contains(string(data), "{project}") {
			t.Errorf("%s: %v, unreplaced: %v", f.File, err, strings.Contains(string(data), "{project}"))
		}
	}
	if data, _ := os.ReadFile(filepath.Join(repo, "index.md")); !strings.Contains(string(data), "# ledger\n") {
		t.Errorf("index.md = %q", data)
	}
	// The wiki's index, secrets and clutter never show as changes to commit.
	for _, f := range []string{".wiki/index.db", ".env", ".DS_Store", "backlog/task.md.swp", ".obsidian/workspace.json"} {
		writeFile(t, filepath.Join(repo, f), "x")
	}
	writeFile(t, filepath.Join(repo, "spec", "flow.png"), "x")
	if status := gitOut(t, repo, "status", "--porcelain", "--untracked-files=all"); status != "?? spec/flow.png" {
		t.Errorf("status %q", status)
	}
	bin, err := exec.LookPath("wiki")
	if err != nil {
		t.Skip("the wiki CLI isn't installed")
	}
	if out, err := exec.Command(bin, "--root", repo, "check").CombinedOutput(); err != nil || !strings.Contains(string(out), "no issues") {
		t.Errorf("wiki check: %v\n%s", err, out)
	}
}

// A project's HQ can be cloned, from a local path here; a clone that fails
// leaves nothing behind, and a URL can't run a command.
func TestCloneAnHQ(t *testing.T) {
	h := loaded(t, nil)
	src, _, err := h.NewProject(ctx, "origin", "", "")
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := h.NewProject(ctx, "copy", "", src.Path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != src.Source || len(p.Problems) != 0 || gitOut(t, p.Path, "log", "--format=%s") != "Project HQ" {
		t.Errorf("cloned %+v", p)
	}
	marker := filepath.Join(t.TempDir(), "ran")
	for _, source := range []string{filepath.Join(t.TempDir(), "nope"), "--upload-pack=touch " + marker, "ext::sh -c touch% " + marker} {
		if _, _, err := h.NewProject(ctx, "bad", "", source); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", source, err)
		}
		if exists(h.Path("projects", "bad")) {
			t.Errorf("%s: left its folder", source)
		}
		if _, err := h.Project("bad"); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: left its record", source)
		}
	}
	if exists(marker) {
		t.Error("a URL ran a command")
	}
}

// sandboxWorktree makes the agent's worktree of a project's repo, as a start
// would.
func sandboxWorktree(t *testing.T, h *Home, project, agent, repo, path string) string {
	t.Helper()
	wt := filepath.Join(h.Sandbox(project, agent), repo)
	if err := os.MkdirAll(filepath.Dir(wt), 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, path, "worktree", "add", "--quiet", "-b", "wt/"+agent+"/main", wt, "main")
	return wt
}

// Renaming a repo moves its agents' worktrees with it; refused while a team
// is deployed, while the repo is missing, and onto a taken or bad name.
func TestRenameRepo(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	api := codeRepo(t, "dev/api")
	web := codeRepo(t, "dev/web")
	for name, path := range map[string]string{"api": api, "web": web} {
		if _, err := h.AddRepo(ctx, "ledger", name, path, ""); err != nil {
			t.Fatal(err)
		}
	}
	old := sandboxWorktree(t, h, "ledger", "mara", "api", api)
	deployed := true
	h.deployed = func(context.Context, string) bool { return deployed }
	if _, err := h.RenameRepo(ctx, "ledger", "api", "ledger-api"); !errors.Is(err, ErrDeployed) {
		t.Errorf("while deployed: %v", err)
	}
	deployed = false
	for newName, want := range map[string]error{"WEB": ErrExists, "hq": ErrInvalid, "!!!": ErrInvalid} {
		if _, err := h.RenameRepo(ctx, "ledger", "api", newName); !errors.Is(err, want) {
			t.Errorf("onto %q: %v", newName, err)
		}
	}
	if _, err := h.RenameRepo(ctx, "ledger", "nope", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such repo: %v", err)
	}
	p, err := h.RenameRepo(ctx, "ledger", "api", "ledger-api")
	if err != nil {
		t.Fatal(err)
	}
	if dir, ok := p.RepoDir("ledger-api"); !ok || dir != api {
		t.Errorf("renamed: %+v", p.Repos)
	}
	moved := filepath.Join(h.Sandbox("ledger", "mara"), "ledger-api")
	if exists(old) || gitOut(t, moved, "branch", "--show-current") != "wt/mara/main" {
		t.Errorf("the worktree didn't move")
	}
	// Resolved: git names it by its real path (macOS: /var is /private/var).
	real, err := filepath.EvalSymlinks(moved)
	if err != nil {
		t.Fatal(err)
	}
	if list := gitOut(t, api, "worktree", "list", "--porcelain"); !strings.Contains(list, "worktree "+real) {
		t.Errorf("the repo doesn't know the moved worktree:\n%s", list)
	}
	// A missing repo can't move its worktrees.
	if err := os.Rename(web, web+"-moved"); err != nil {
		t.Fatal(err)
	}
	h.reload()
	if _, err := h.RenameRepo(ctx, "ledger", "web", "site"); !errors.Is(err, ErrInvalid) {
		t.Errorf("a missing repo: %v", err)
	}
}

// Removing a project takes its record, its logs and its harness folders; its
// worktrees and its HQ go only when asked, its code repos keep
// their branches, its files stay, and its emptied folders go.
func TestRemoveProject(t *testing.T) {
	h := loaded(t, nil)
	for _, id := range []string{"ledger", "relay"} {
		if _, _, err := h.NewProject(ctx, id, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	api := codeRepo(t, "dev/api")
	for _, id := range []string{"ledger", "relay"} {
		if _, err := h.AddRepo(ctx, id, "api", api, ""); err != nil {
			t.Fatal(err)
		}
	}
	ledger, _ := h.Project("ledger")
	sandboxWorktree(t, h, "ledger", "mara", "api", api)
	writeFile(t, filepath.Join(ledger.HarnessDir("mara"), "claude-code", "CLAUDE.md"), "x")
	writeFile(t, h.Path("logs", "mara@ledger", "1.log"), "x")
	writeFile(t, h.Path("logs", "kai@relay", "1.log"), "x")
	// Any project, hidden or not (relay is), but never while deployed.
	if _, err := h.SetHidden(ctx, "relay", true); err != nil {
		t.Fatal(err)
	}
	deployed := true
	h.deployed = func(_ context.Context, project string) bool { return deployed && project == "ledger" }
	if err := h.RemoveProject(ctx, "ledger", false, true); !errors.Is(err, ErrDeployed) {
		t.Errorf("while deployed: %v", err)
	}
	deployed = false
	if err := h.RemoveProject(ctx, "ledger", false, true); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Project("ledger"); !errors.Is(err, ErrNotFound) {
		t.Errorf("still a project: %v", err)
	}
	if exists(ledger.Sandbox("mara")) || exists(h.Path("harness", "ledger")) || exists(h.Path("logs", "mara@ledger")) || !exists(h.Path("logs", "kai@relay")) {
		t.Error("worktrees, harness folders or logs: wrong ones left")
	}
	if !exists(filepath.Join(ledger.Path, "project.toml")) {
		t.Error("the HQ went, unasked")
	}
	if list := gitOut(t, api, "worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != 1 {
		t.Errorf("the repo still has the sandbox's worktree:\n%s", list)
	}
	if gitOut(t, api, "branch", "--list", "wt/mara/main") == "" {
		t.Error("the agent's branch went")
	}
	reload(t, h)
	if _, err := h.Project("ledger"); !errors.Is(err, ErrNotFound) {
		t.Error("back after a restart")
	}

	// Its worktrees kept unless asked; its HQ gone when asked; its files
	// kept, and its folders gone when nothing else is left in them.
	relay, _ := h.Project("relay")
	tree := sandboxWorktree(t, h, "relay", "kai", "api", api)
	if err := relay.MakeFiles(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(relay.Files, FilesShared, "data.csv"), "x")
	if err := h.RemoveProject(ctx, "relay", true, false); err != nil {
		t.Fatal(err)
	}
	if exists(relay.Path) || !exists(tree) || !strings.Contains(gitOut(t, api, "worktree", "list"), tree) {
		t.Errorf("HQ %v, worktree %v", exists(relay.Path), exists(tree))
	}
	if got := entries(t, relay.Files); !slices.Equal(got, []string{FilesShared}) {
		t.Errorf("files left %v", got)
	}
	if err := h.RemoveProject(ctx, "relay", true, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("removed twice: %v", err)
	}
	if _, _, err := h.NewProject(ctx, "books", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.RemoveProject(ctx, "books", true, true); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(h.Folder(), "projects", "books")) || exists(filepath.Join(h.Folder(), "worktrees", "books")) {
		t.Error("an empty folder stayed")
	}
}

// A project is gone when its HQ's folder is, or every code repo's
// folder; one of several missing isn't gone.
func TestGone(t *testing.T) {
	h := loaded(t, nil)
	p, _, _ := h.NewProject(ctx, "ledger", "", "")
	if p.Gone() != "" {
		t.Error("a project without repos is gone")
	}
	api, web := codeRepo(t, "dev/api"), codeRepo(t, "dev/web")
	h.AddRepo(ctx, "ledger", "api", api, "")
	p, _ = h.AddRepo(ctx, "ledger", "web", web, "")
	_ = os.RemoveAll(api)
	if p.Gone() != "" {
		t.Error("gone with one repo left")
	}
	_ = os.RemoveAll(web)
	if p.Gone() != "all its code repos are missing" {
		t.Errorf("all repos missing: %q", p.Gone())
	}
	_ = os.RemoveAll(p.Path)
	if !strings.Contains(p.Gone(), "its HQ") {
		t.Errorf("HQ deleted: %q", p.Gone())
	}
}

// A repo's main branch is main when it has one; otherwise the CEO picks one
// of its branches (RepoBranches lists them), and can change it later.
func TestARepoHasItsOwnDefaultBranch(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "aragon", "", ""); err != nil {
		t.Fatal(err)
	}
	app := codeRepo(t, "dev/app")
	poc := codeRepo(t, "dev/poc")
	gitOut(t, poc, "branch", "-m", "main", "master")
	gitOut(t, poc, "switch", "--quiet", "-c", "feature")

	b, err := h.RepoBranches(ctx, poc)
	if err != nil || !slices.Equal(b.Branches, []string{"feature", "master"}) || b.Current != "feature" {
		t.Errorf("%+v: %v", b, err)
	}
	// A repo without a commit has no branch yet: an empty list, not null (AddRepo then says why).
	empty := filepath.Join(os.Getenv("HOME"), "dev", "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, empty, "init", "--quiet")
	if b, err := h.RepoBranches(ctx, empty); err != nil || b.Branches == nil || len(b.Branches) != 0 {
		t.Errorf("a repo without a commit: %#v %v", b, err)
	} else if out, _ := json.Marshal(b); !strings.Contains(string(out), `"branches":[]`) {
		t.Errorf("sent as %s", out)
	}
	if _, err := h.RepoBranches(ctx, filepath.Join(t.TempDir(), "x")); !errors.Is(err, ErrInvalid) {
		t.Errorf("branches of no repo: %v", err)
	}
	for name, tc := range map[string]struct{ def, says string }{
		"no main, none picked": {"", "has no branch main: pick its default branch"},
		"a branch it hasn't":   {"trunk", `has no branch "trunk"`},
		"an agent's branch":    {"wt/tove/x", "agents write it"},
	} {
		if _, err := h.AddRepo(ctx, "aragon", "poc", poc, tc.def); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := h.AddRepo(ctx, "aragon", "app", app, ""); err != nil {
		t.Fatal(err)
	}
	p, err := h.AddRepo(ctx, "aragon", "poc", poc, "master")
	if err != nil || p.Repos[0].Default != "main" || p.Repos[1].Default != "master" {
		t.Fatalf("%+v %v", p.Repos, err)
	}

	if _, err := h.SetRepoDefault(ctx, "aragon", "poc", "trunk"); !errors.Is(err, ErrInvalid) {
		t.Errorf("a default it hasn't: %v", err)
	}
	if _, err := h.SetRepoDefault(ctx, "aragon", "nope", "main"); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such repo: %v", err)
	}
	// Agents write their own branches: none is ever the default.
	gitOut(t, poc, "branch", "lead/atlas/x")
	if _, err := h.SetRepoDefault(ctx, "aragon", "poc", "lead/atlas/x"); !errors.Is(err, ErrInvalid) {
		t.Errorf("a lead branch as the default: %v", err)
	}
	if p, err = h.SetRepoDefault(ctx, "aragon", "poc", "feature"); err != nil || p.Repos[1].Default != "feature" || p.Repos[0].Default != "main" {
		t.Errorf("changed: %+v %v", p.Repos, err)
	}
	// Kept in the record: a reload still has it.
	h.reload()
	if p, _ := h.Project("aragon"); p.Repos[1].Default != "feature" {
		t.Errorf("after a reload: %+v", p.Repos)
	}
}

// A project's name is only how it shows: any words, while a team runs too,
// kept across a restart; "" shows it by its id again.
func TestSetName(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	h.deployed = func(context.Context, string) bool { return true }
	var changes []Change
	h.notify = func(c Change) { changes = append(changes, c) }
	if p, err := h.SetName(ctx, "ledger", "  Ledger · v2 (EUR) "); err != nil || p.Name != "Ledger · v2 (EUR)" || p.ID != "ledger" {
		t.Errorf("%+v %v", p, err)
	}
	if len(changes) != 1 || changes[0].Kind != "projects" {
		t.Errorf("changes %+v", changes)
	}
	reload(t, h)
	if p, _ := h.Project("ledger"); p.Name != "Ledger · v2 (EUR)" || !exists(p.Path) {
		t.Errorf("after a restart: %+v", p)
	}
	for _, bad := range []string{strings.Repeat("é", maxDisplayName+1), "two\nlines", "tab\there"} {
		if _, err := h.SetName(ctx, "ledger", bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if p, err := h.SetName(ctx, "ledger", strings.Repeat("é", maxDisplayName)); err != nil || p.Name == "" {
		t.Errorf("at the limit, in characters not bytes: %v", err)
	}
	if p, err := h.SetName(ctx, "ledger", " Ledger "); err != nil || p.Name != "" {
		t.Errorf("its id made readable: %+v %v", p, err)
	}
	if _, err := h.SetName(ctx, "ledger", "Books"); err != nil {
		t.Fatal(err)
	}
	if p, err := h.SetName(ctx, "ledger", " "); err != nil || p.Name != "" {
		t.Errorf("cleared: %+v %v", p, err)
	}
	if _, err := h.SetName(ctx, "nope", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such project: %v", err)
	}
}

// A new project keeps the name typed for it, checked as SetName checks it;
// one that reads as its id made readable is stored as "". A takeover keeps
// the name too.
func TestNewProjectKeepsItsName(t *testing.T) {
	h := loaded(t, nil)
	if p, _, err := h.NewProject(ctx, "my-cafe", "  My Café! ", ""); err != nil || p.Name != "My Café!" {
		t.Errorf("kept: %+v %v", p, err)
	}
	reload(t, h)
	if p, _ := h.Project("my-cafe"); p.Name != "My Café!" {
		t.Errorf("after a restart: %+v", p)
	}
	if p, _, err := h.NewProject(ctx, "ledger", "Ledger", ""); err != nil || p.Name != "" {
		t.Errorf("its id made readable: %+v %v", p, err)
	}
	for _, bad := range []string{strings.Repeat("é", maxDisplayName+1), "two\nlines"} {
		if _, _, err := h.NewProject(ctx, "bad", bad, ""); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	// Shown as another's name, display or readable id, in any case.
	for _, taken := range []string{"my café!", "LEDGER"} {
		if _, _, err := h.NewProject(ctx, "other", taken, ""); !errors.Is(err, ErrExists) {
			t.Errorf("%q: %v", taken, err)
		}
	}
	if _, err := h.Project("other"); err == nil || exists(filepath.Join(h.Folder(), "projects", "other")) {
		t.Error("a refused name left the project behind")
	}
	// Its id reads as another's name, but its own name doesn't: allowed.
	if _, err := h.SetName(ctx, "ledger", "Books"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.NewProject(ctx, "books", "Books · 2026", ""); err != nil {
		t.Errorf("an id reading as another's name, shown otherwise: %v", err)
	}

	if err := h.RemoveProject(ctx, "my-cafe", false, false); err != nil {
		t.Fatal(err)
	}
	if p, created, err := h.NewProject(ctx, "my-cafe", "Café · again", ""); err != nil || created || p.Name != "Café · again" {
		t.Errorf("taken over (created %v): %+v %v", created, p, err)
	}
}

// The refusal quotes the other project as it shows, not the name typed: a
// rename, Unicode case folding included, and a new project's id.
func TestTheProjectRefusalNamesTheOtherProject(t *testing.T) {
	h := loaded(t, nil)
	for id, name := range map[string]string{"store": "", "ledger": "Ledger · EUR", "tools": ""} {
		if _, _, err := h.NewProject(ctx, id, name, ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name string
		do   func() error
		want string
	}{
		{"ſ folds to s", func() error { _, err := h.SetName(ctx, "tools", "ſtore"); return err }, "Store"},
		{"another case", func() error { _, err := h.SetName(ctx, "tools", "LEDGER · eur"); return err }, "Ledger · EUR"},
	} {
		err := tc.do()
		if want := "Another project shows as “" + tc.want + "” already: pick another name."; !errors.Is(err, ErrExists) || Sentence(err) != want {
			t.Errorf("%s: %v, want %q", tc.name, err, want)
		}
	}
	if _, err := h.SetName(ctx, "ledger", "Old Store"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.NewProject(ctx, "old-store", "", ""); !errors.Is(err, ErrExists) || Sentence(err) != "Another project shows as “Old Store” already: pick another name." {
		t.Errorf("a new project's id, made readable (Old store): %v", err)
	}
}

// Two projects never read the same, in any case: a display name taken by
// another's (or by another's id made readable) is refused, and so is a new
// project whose id reads as another's name.
func TestProjectNamesAreUnique(t *testing.T) {
	h := loaded(t, nil)
	for _, id := range []string{"ledger", "big-ledger"} {
		if _, _, err := h.NewProject(ctx, id, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.SetName(ctx, "big-ledger", "Ledger"); !errors.Is(err, ErrExists) {
		t.Errorf("another's id, made readable: %v", err)
	}
	if _, err := h.SetName(ctx, "big-ledger", "big LEDGER"); err != nil {
		t.Errorf("its own readable id, in another case: %v", err)
	}
	if _, err := h.SetName(ctx, "ledger", "Ledger · EUR"); err != nil {
		t.Fatal(err)
	}
	// Ledger is free now: ledger shows as Ledger · EUR.
	if p, err := h.SetName(ctx, "big-ledger", "Ledger"); err != nil || p.Name != "Ledger" {
		t.Errorf("a name freed: %+v %v", p, err)
	}
	if _, err := h.SetName(ctx, "ledger", ""); !errors.Is(err, ErrExists) || err.Error() != "home: exists: Another project shows as “Ledger” already: pick another name." {
		t.Errorf("back to its id, which reads as another's name: %v", err)
	}
	// Unicode case folding: ſ (long s) folds to s, so "ſtore" shows as "Store". JavaScript's
	// lowercase keeps them apart: the UI leaves this to the server.
	if _, err := h.SetName(ctx, "ledger", "Store"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SetName(ctx, "big-ledger", "ſtore"); !errors.Is(err, ErrExists) {
		t.Errorf("showing as another project once case-folded: %v", err)
	}
	if _, err := h.SetName(ctx, "ledger", "Ledger · EUR"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.NewProject(ctx, "ledger-eur", "", ""); err != nil {
		t.Errorf("an id reading differently: %v", err)
	}
	if _, err := h.SetName(ctx, "ledger-eur", "ledger · eur"); !errors.Is(err, ErrExists) {
		t.Errorf("another's display name, in another case: %v", err)
	}
	if _, err := h.SetName(ctx, "ledger", "Big ledger"); err != nil {
		t.Errorf("big-ledger's readable id, no longer shown: %v", err)
	}
	if _, _, err := h.NewProject(ctx, "big-ledger-2", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SetName(ctx, "big-ledger", ""); !errors.Is(err, ErrExists) {
		t.Errorf("cleared to an id that reads as ledger's name: %v", err)
	}
	if _, err := h.SetName(ctx, "ledger", "Old ledger"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.NewProject(ctx, "old-ledger", "", ""); !errors.Is(err, ErrExists) || !strings.Contains(err.Error(), "Another project shows as “Old ledger” already") {
		t.Errorf("a new project reading as another's name: %v", err)
	}
}

// The server reads ids as the UI does (app.test.ts, readable).
func TestReadable(t *testing.T) {
	for id, want := range map[string]string{"my-portfolio": "My portfolio", "api": "Api", "my__data--set_": "My data set", "Ledger.v2": "Ledger.v2", "": ""} {
		if got := readable(id); got != want {
			t.Errorf("%q: %q, want %q", id, got, want)
		}
	}
}

// Slug follows testdata/slugs.json, the table the UI's slug is tested
// against too, and every id it makes is a valid repo name.
func TestSlug(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "slugs.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Words, Slug string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range cases {
		got := Slug(c.Words)
		if got != c.Slug {
			t.Errorf("Slug(%q) = %q, want %q", c.Words, got, c.Slug)
		}
		if got != "" && !validName(got) {
			t.Errorf("Slug(%q) = %q, not a valid repo name", c.Words, got)
		}
	}
}

// repoOf is p's repo id, the zero repo if none.
func repoOf(p Project, id string) Repo {
	i := slices.IndexFunc(p.Repos, func(r Repo) bool { return r.ID == id })
	if i < 0 {
		return Repo{}
	}
	return p.Repos[i]
}

// editRecords changes a project's repos in projects.toml as a sync with
// another machine would bring them, this machine's rows and worktrees left
// as they are, and reloads.
func editRecords(t *testing.T, h *Home, project string, change func(repos map[string]RepoRecord)) {
	t.Helper()
	records := readRecords(t, h)
	change(records[project].Repos)
	data, err := encode(records)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, h.HQ(projectsFile), string(data))
	h.reload()
}

// Renaming an older repo to an id in another case only (Ledger to ledger)
// moves its worktrees in two steps, which a Mac's filesystem needs, and
// carries its open merge requests along.
func TestRenameRepoChangingCaseOnly(t *testing.T) {
	h, db, err := loadWithDB(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.NewProject(ctx, "books", "", ""); err != nil {
		t.Fatal(err)
	}
	api := codeRepo(t, "dev/api")
	if _, err := h.AddRepo(ctx, "books", "api", api, ""); err != nil {
		t.Fatal(err)
	}
	olderRepo(t, h, "books", "api", "Ledger")
	sandboxWorktree(t, h, "books", "mara", "Ledger", api)
	mrs := db.MergeRequests()
	open, _ := mrs.Save(ctx, store.MergeRequest{ProjectID: "books", AuthorInstance: "mara@books", Repo: "Ledger", Branch: "lead/atlas/integration"})

	p, err := h.RenameRepo(ctx, "books", "Ledger", "Ledger")
	if err != nil {
		t.Fatal(err)
	}
	if r := repoOf(p, "ledger"); r.Path != api || r.Name != "" || len(p.Repos) != 1 {
		t.Errorf("renamed: %+v", p.Repos)
	}
	sandbox := h.Sandbox("books", "mara")
	moved := filepath.Join(sandbox, "ledger")
	if names := entries(t, sandbox); !slices.Equal(names, []string{"ledger"}) || gitOut(t, moved, "branch", "--show-current") != "wt/mara/main" {
		t.Errorf("mara's worktrees: %v", names)
	}
	real, err := filepath.EvalSymlinks(moved)
	if err != nil {
		t.Fatal(err)
	}
	if list := gitOut(t, api, "worktree", "list", "--porcelain"); !strings.Contains(list, "worktree "+real+"\n") {
		t.Errorf("the repo doesn't know the moved worktree:\n%s", list)
	}
	if got, _ := mrs.Get(ctx, open.ID); got.Repo != "ledger" {
		t.Errorf("the open merge request is on %q", got.Repo)
	}
	if repos := readRecords(t, h)["books"].Repos; len(repos) != 1 || repos["ledger"].RootCommit == "" {
		t.Errorf("projects.toml: %+v", repos)
	}
}

// A repo's id is made from its name. Repos added before keep their ids and
// show them readable; no repo is added showing as one of them, and renaming
// one gives it an id made from its name. A rename that keeps the id changes
// only how the repo shows. No rename while a team is deployed.
func TestRepoNames(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	api, web := codeRepo(t, "dev/api"), codeRepo(t, "dev/web")
	for name, path := range map[string]string{"api": api, "web": web} {
		if _, err := h.AddRepo(ctx, "ledger", name, path, ""); err != nil {
			t.Fatal(err)
		}
	}
	// As added before: Ledger_API and Web.
	for from, to := range map[string]string{"api": "Ledger_API", "web": "Web"} {
		if err := h.machine.RenameRepo(ctx, "ledger", from, to); err != nil {
			t.Fatal(err)
		}
	}
	editRecords(t, h, "ledger", func(repos map[string]RepoRecord) {
		for from, to := range map[string]string{"api": "Ledger_API", "web": "Web"} {
			r := repos[from]
			r.DisplayName = ""
			repos[to] = r
			delete(repos, from)
		}
	})
	if p, _ := h.Project("ledger"); len(p.Problems) != 0 || p.Repos[0].ID != "Ledger_API" || p.Repos[0].Shown() != "Ledger API" {
		t.Fatalf("an older repo: %+v", p)
	}
	other := codeRepo(t, "dev/other")
	if _, err := h.AddRepo(ctx, "ledger", "Ledger API", other, ""); err == nil || Sentence(err) != "Another repo shows as “Ledger API” already: pick another name." {
		t.Errorf("showing as an older repo: %v", err)
	}
	// The id the words make is named, though the older one is Web.
	if _, err := h.AddRepo(ctx, "ledger", "web!", other, ""); err == nil || Sentence(err) != "Another repo has the id web already: pick another name." {
		t.Errorf("an older id in another case: %v", err)
	}
	// Unicode case folding: ſ (long s) folds to s, so "ſtore" shows as "Store", though its
	// id is tore. JavaScript's lowercase keeps them apart: the UI leaves this to the server.
	if _, err := h.AddRepo(ctx, "ledger", "Store", codeRepo(t, "dev/store"), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.AddRepo(ctx, "ledger", "ſtore", other, ""); err == nil || Sentence(err) != "Another repo shows as “Store” already: pick another name." {
		t.Errorf("showing as another repo once case-folded: %v", err)
	}

	old := sandboxWorktree(t, h, "ledger", "mara", "Ledger_API", api)
	deployed := true
	h.deployed = func(context.Context, string) bool { return deployed }
	for _, name := range []string{"Ledger API", "Ledger_API"} {
		if _, err := h.RenameRepo(ctx, "ledger", "Ledger_API", name); !errors.Is(err, ErrDeployed) || Sentence(err) != "Stop the team on this project first to rename a repo." {
			t.Errorf("renamed to %q while deployed: %v", name, err)
		}
	}
	if _, err := h.RemoveRepo(ctx, "ledger", "Web"); !errors.Is(err, ErrDeployed) || Sentence(err) != "Stop the team on this project first to remove a repo." {
		t.Errorf("removed while deployed: %v", err)
	}
	deployed = false

	p, err := h.RenameRepo(ctx, "ledger", "Ledger_API", "Ledger API")
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(h.Sandbox("ledger", "mara"), "ledger-api")
	if r := repoOf(p, "ledger-api"); r.Name != "Ledger API" || r.Path != api || exists(old) || !exists(moved) {
		t.Errorf("an older repo renamed: %+v", p.Repos)
	}
	p, err = h.RenameRepo(ctx, "ledger", "ledger-api", "  Ledger api ")
	if r := repoOf(p, "ledger-api"); err != nil || r.Path != api || r.Name != "" || !exists(moved) {
		t.Errorf("renamed, keeping its id: %+v %v", p.Repos, err)
	}
	if got := readRecords(t, h)["ledger"].Repos["ledger-api"].DisplayName; got != "" {
		t.Errorf("the name kept as %q", got)
	}

	// A change of case only moves its worktrees too.
	sandboxWorktree(t, h, "ledger", "mara", "Web", web)
	p, err = h.RenameRepo(ctx, "ledger", "Web", "Web")
	if err != nil {
		t.Fatal(err)
	}
	lower := filepath.Join(h.Sandbox("ledger", "mara"), "web")
	if r := repoOf(p, "web"); r.Path != web || r.Name != "" || gitOut(t, lower, "branch", "--show-current") != "wt/mara/main" {
		t.Errorf("Web renamed to web: %+v", p.Repos)
	}
	if names := entries(t, h.Sandbox("ledger", "mara")); !slices.Equal(names, []string{"ledger-api", "web"}) {
		t.Errorf("mara's worktrees: %v", names)
	}
}

// brokenMoves fails each worktree move that fail picks.
type brokenMoves struct {
	Git
	fail func(from, to string) bool
}

func (g brokenMoves) MoveWorktree(ctx context.Context, repo, from, to string) error {
	if g.fail(from, to) {
		return errors.New("disk full")
	}
	return g.Git.MoveWorktree(ctx, repo, from, to)
}

// A case-only rename whose second move fails puts every worktree back, the
// half-moved one included; one that can't go back is named, with where it is.
func TestRenameRepoCaseOnlyRollsBack(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "books", "", ""); err != nil {
		t.Fatal(err)
	}
	api := codeRepo(t, "dev/api")
	if _, err := h.AddRepo(ctx, "books", "api", api, ""); err != nil {
		t.Fatal(err)
	}
	olderRepo(t, h, "books", "api", "Ledger")
	mara, tove := h.Sandbox("books", "mara"), h.Sandbox("books", "tove")
	sandboxWorktree(t, h, "books", "mara", "Ledger", api)
	sandboxWorktree(t, h, "books", "tove", "Ledger", api)
	real := h.git
	toveSecond := filepath.Join(tove, "ledger.renaming") // mara moved fully, tove half
	toveSecondLeg := func(from, to string) bool { return from == toveSecond && to == filepath.Join(tove, "ledger") }
	h.git = brokenMoves{real, toveSecondLeg}
	if _, err := h.RenameRepo(ctx, "books", "Ledger", "Ledger"); err == nil || strings.Contains(err.Error(), "back failed") {
		t.Errorf("second move: %v", err)
	}
	if m, tv := entries(t, mara), entries(t, tove); !slices.Equal(m, []string{"Ledger"}) || !slices.Equal(tv, []string{"Ledger"}) {
		t.Errorf("not put back: mara %v, tove %v", m, tv)
	}
	if p, _ := h.Project("books"); repoOf(p, "Ledger").Path != api {
		t.Errorf("the row moved: %+v", p.Repos)
	}

	// mara's worktree can't go back: the error says where it is.
	h.git = brokenMoves{real, func(from, to string) bool { return toveSecondLeg(from, to) || from == filepath.Join(mara, "ledger") }}
	_, err := h.RenameRepo(ctx, "books", "Ledger", "Ledger")
	want := filepath.Join(mara, "Ledger") + " is at " + filepath.Join(mara, "ledger")
	if err == nil || !strings.Contains(err.Error(), "Moving worktrees back failed: "+want) {
		t.Errorf("stuck: %v, want it to say %q", err, want)
	}
	if m, tv := entries(t, mara), entries(t, tove); !slices.Equal(m, []string{"ledger"}) || !slices.Equal(tv, []string{"Ledger"}) {
		t.Errorf("mara %v, tove %v", m, tv)
	}
}

// When projects.toml can't be written, the worktrees and the row go back. If
// they can't, all of it stays at the new id, said in the error, and the next
// load follows the record back, as for a rename made on another machine.
// Written but not committed, the rename stands.
func TestRenameRepoRecordFailureRollsBack(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "", ""); err != nil {
		t.Fatal(err)
	}
	api := codeRepo(t, "dev/api")
	if _, err := h.AddRepo(ctx, "ledger", "api", api, ""); err != nil {
		t.Fatal(err)
	}
	old := sandboxWorktree(t, h, "ledger", "mara", "api", api)
	moved := filepath.Join(h.Sandbox("ledger", "mara"), "core")
	// projects.toml changed since it was read: the write refuses, before
	// writing anything.
	stale := func() { h.snap.records.Version = "stale" }
	stale()
	if _, err := h.RenameRepo(ctx, "ledger", "api", "core"); !errors.Is(err, ErrConflict) {
		t.Errorf("record failure: %v", err)
	}
	if p, _ := h.Project("ledger"); !exists(old) || exists(moved) || repoOf(p, "api").Path != api {
		t.Errorf("not put back: %v %v %+v", exists(old), exists(moved), p.Repos)
	}

	// Nothing moves back to api.
	real := h.git
	h.git = brokenMoves{real, func(from, _ string) bool { return from == moved }}
	stale()
	_, err := h.RenameRepo(ctx, "ledger", "api", "core")
	if err == nil || !strings.Contains(err.Error(), "Moving it back to api failed too: disk full") {
		t.Errorf("both failed: %v", err)
	}
	if exists(old) || !exists(moved) {
		t.Errorf("the worktree should stay at core: %v %v", exists(old), exists(moved))
	}
	// Following it back fails too: the repo's problem says why, and it stays.
	h.reload()
	if p, _ := h.Project("ledger"); !strings.Contains(repoOf(p, "api").Problem, "disk full") || !exists(moved) {
		t.Errorf("follow failing: %+v", p.Repos)
	}
	// Then it follows.
	h.git = real
	h.reload()
	if p, _ := h.Project("ledger"); repoOf(p, "api").Path != api || repoOf(p, "api").Problem != "" || !exists(old) || exists(moved) {
		t.Errorf("not followed back: %+v %v %v", p.Repos, exists(old), exists(moved))
	}

	// Written, not committed: renamed all the same, and said.
	h.git = failingGit{real, "Projects: rename ledger's api to core"}
	_, err = h.RenameRepo(ctx, "ledger", "api", "core")
	if p, _ := h.Project("ledger"); !errors.Is(err, ErrNotCommitted) || repoOf(p, "core").Path != api || exists(old) || !exists(moved) {
		t.Errorf("not committed: %v %+v", err, p.Repos)
	}
}

// The lead writes the HQ: a scaffold folder it made a symlink to a host
// folder never gets the starter files there.
func TestScaffoldNeverWritesThroughASymlink(t *testing.T) {
	h := loaded(t, nil)
	p, _, err := h.NewProject(ctx, "ledger", "", "")
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.RemoveAll(filepath.Join(p.Path, "backlog")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(p.Path, "backlog")); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(p.Path, "technical-debt.md"))
	err = h.Scaffold(ctx, "ledger")
	t.Logf("scaffold: %v", err)
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Errorf("written outside the HQ: %v", entries)
	}
}

// Each refusal of a name or an id says which request field it is about
// (FieldError): name for a project's or a repo's name, id for a new
// project's id, and errors.Is still finds its kind; any other refusal says
// none.
func TestNameRefusalsSayTheirField(t *testing.T) {
	h := loaded(t, nil)
	if _, _, err := h.NewProject(ctx, "ledger", "Ledger Books", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.NewProject(ctx, "tools", "", ""); err != nil {
		t.Fatal(err)
	}
	app, web := codeRepo(t, "dev/app"), codeRepo(t, "dev/web")
	if _, err := h.AddRepo(ctx, "ledger", "App", app, ""); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("x", maxDisplayName+1)
	field := func(err error) string {
		var f *FieldError
		if errors.As(err, &f) {
			return f.Field
		}
		return ""
	}
	for _, tc := range []struct {
		name  string
		do    func() error
		kind  error
		field string
	}{
		{"a bad project id", func() error { _, _, err := h.NewProject(ctx, "Bad Id", "", ""); return err }, ErrInvalid, "id"},
		{"a project id taken", func() error { _, _, err := h.NewProject(ctx, "ledger", "", ""); return err }, ErrExists, "id"},
		{"a new project's name too long", func() error { _, _, err := h.NewProject(ctx, "new", long, ""); return err }, ErrInvalid, "name"},
		{"a new project's name shown already", func() error { _, _, err := h.NewProject(ctx, "new", "ledger books", ""); return err }, ErrExists, "name"},
		{"a new project's id shown already", func() error { _, _, err := h.NewProject(ctx, "ledger-books", "", ""); return err }, ErrExists, "id"},
		{"a project name too long", func() error { _, err := h.SetName(ctx, "tools", long); return err }, ErrInvalid, "name"},
		{"a project name shown already", func() error { _, err := h.SetName(ctx, "tools", "LEDGER BOOKS"); return err }, ErrExists, "name"},
		{"a repo name with no letter", func() error { _, err := h.AddRepo(ctx, "ledger", "!!!", web, ""); return err }, ErrInvalid, "name"},
		{"the HQ's name", func() error { _, err := h.AddRepo(ctx, "ledger", "HQ", web, ""); return err }, ErrInvalid, "name"},
		{"a repo name taken", func() error { _, err := h.AddRepo(ctx, "ledger", "app", web, ""); return err }, ErrExists, "name"},
		{"a new repo's name taken", func() error {
			_, err := h.NewRepo(ctx, "ledger", "App", filepath.Join(os.Getenv("HOME"), "dev", "fresh"))
			return err
		}, ErrExists, "name"},
		{"a clone's name taken", func() error {
			_, err := h.CloneRepo(ctx, "ledger", "App", "https://example.invalid/x.git", "")
			return err
		}, ErrExists, "name"},
		{"a rename to a name too long", func() error { _, err := h.RenameRepo(ctx, "ledger", "app", long); return err }, ErrInvalid, "name"},
		// Not about a name: no field.
		{"a path that isn't absolute", func() error { _, err := h.AddRepo(ctx, "ledger", "web", "dev/web", ""); return err }, ErrInvalid, ""},
		{"a clone URL that's a path", func() error { _, err := h.CloneRepo(ctx, "ledger", "web", "/local/path", ""); return err }, ErrInvalid, ""},
	} {
		err := tc.do()
		if !errors.Is(err, tc.kind) || field(err) != tc.field {
			t.Errorf("%s: %v (field %q), want %v with field %q", tc.name, err, field(err), tc.kind, tc.field)
		}
	}
}

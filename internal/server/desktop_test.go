package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/access"
	"github.com/brickpop/foreman/internal/desktop"
	"github.com/brickpop/foreman/internal/git"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/store"
)

// fakeDesktop records the folders it opened, in the file manager or a
// terminal; without a desktop or a terminal, or for a folder named in
// refuse, it refuses as desktop.Opener does.
type fakeDesktop struct {
	can, terminal bool
	refuse        string
	opened        []string
	terminals     []string
}

func (f *fakeDesktop) CanOpen() bool { return f.can }
func (f *fakeDesktop) Open(dir string) error {
	switch {
	case !f.can:
		return desktop.ErrUnavailable
	case dir == f.refuse:
		return fmt.Errorf("%w: %s", desktop.ErrNotAFolder, dir)
	}
	f.opened = append(f.opened, dir)
	return nil
}

func (f *fakeDesktop) CanTerminal() bool { return f.terminal }
func (f *fakeDesktop) Terminal(dir string) error {
	switch {
	case !f.terminal:
		return desktop.ErrNoTerminal
	case dir == f.refuse:
		return fmt.Errorf("%w: %s", desktop.ErrNotAFolder, dir)
	}
	f.terminals = append(f.terminals, dir)
	return nil
}

// withDesktop serves a project ledger whose folders are in ws, with its agent
// tove and its code repos books and my.site (in ws/repos).
func withDesktop(d *fakeDesktop, ws string) http.Handler {
	agents := &fakeAgents{list: []store.Instance{{ID: "tove@ledger", DeploymentID: "atlas@ledger", SandboxPath: filepath.Join(ws, "agents", "tove")}}}
	repos := []home.Repo{{ID: "books", Path: filepath.Join(ws, "repos", "books")}, {ID: "my.site", Path: filepath.Join(ws, "repos", "my.site")}}
	config := fakeConfig{projects: []home.Project{{ID: "ledger", Path: filepath.Join(ws, "hq"), Files: filepath.Join(ws, "files"), Repos: repos}}}
	return New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Agents: agents, Config: config, Desktop: d, UI: builtUI})
}

// The UI asks once whether to show the Folder and Terminal buttons at all.
func TestDesktopSaysWhetherItCanOpen(t *testing.T) {
	for _, d := range []fakeDesktop{{}, {can: true}, {terminal: true}, {can: true, terminal: true}} {
		var got map[string]bool
		decodeBody(t, get(t, withDesktop(&d, ""), "/api/desktop"), &got)
		if got["canOpen"] != d.can || got["canTerminal"] != d.terminal {
			t.Errorf("got %v, want canOpen %v, canTerminal %v", got, d.can, d.terminal)
		}
	}
}

// The server opens the folder it works out from an instance, or from a
// project and one of its file folders (each made first) or its HQ, so it opens before
// any agent has started; the browser never names a path, so no other folder
// can be opened.
func TestOpenFolders(t *testing.T) {
	ws := t.TempDir()
	files := filepath.Join(ws, "files")
	tove := filepath.Join(ws, "agents", "tove")
	d := &fakeDesktop{can: true}
	h := withDesktop(d, ws)
	for _, body := range []string{
		`{"instance":"tove@ledger"}`,
		`{"project":"ledger","folder":"inbox"}`,
		`{"project":"ledger","folder":"shared"}`,
		`{"project":"ledger","folder":"hq"}`,
	} {
		if w := send(h, "POST", "/api/desktop/open", body); w.Code != http.StatusNoContent {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	want := []string{tove, filepath.Join(files, "inbox"), filepath.Join(files, "shared"), filepath.Join(ws, "hq")}
	if !slices.Equal(d.opened, want) {
		t.Errorf("opened %v, want %v", d.opened, want)
	}
	if _, err := os.Stat(tove); err != nil {
		t.Errorf("the agent's folder wasn't made: %v", err)
	}
	for _, f := range home.FileFolders {
		if _, err := os.Stat(filepath.Join(files, f)); err != nil {
			t.Errorf("%s wasn't made: %v", f, err)
		}
	}
	// The HQ is opened where it is and never made. If it is missing, opening it fails.
	if _, err := os.Stat(filepath.Join(ws, "hq")); !os.IsNotExist(err) {
		t.Errorf("the HQ was made: %v", err)
	}
}

// Every request that doesn't name exactly one known folder is refused, and
// nothing is opened.
func TestOpenRefuses(t *testing.T) {
	ws := t.TempDir()
	for _, tc := range []struct {
		name, body string
		desk       *fakeDesktop
		code       int
		errCode    string
	}{
		{"no desktop", `{"instance":"tove@ledger"}`, &fakeDesktop{}, http.StatusConflict, "NO_DESKTOP"},
		{"unknown instance", `{"instance":"nope@ledger"}`, &fakeDesktop{can: true}, http.StatusNotFound, "NOT_FOUND"},
		{"unknown project", `{"project":"nope","folder":"inbox"}`, &fakeDesktop{can: true}, http.StatusNotFound, "NOT_FOUND"},
		{"another folder", `{"project":"ledger","folder":"../project"}`, &fakeDesktop{can: true}, http.StatusBadRequest, "INVALID"},
		{"an HQ not on this machine", `{"project":"ledger","folder":"hq"}`, &fakeDesktop{can: true, refuse: filepath.Join(ws, "hq")}, http.StatusConflict, "NOT_A_FOLDER"},
		{"an unknown project's HQ", `{"project":"nope","folder":"hq"}`, &fakeDesktop{can: true}, http.StatusNotFound, "NOT_FOUND"},
		{"no folder", `{"project":"ledger"}`, &fakeDesktop{can: true}, http.StatusBadRequest, "INVALID"},
		{"both", `{"instance":"tove@ledger","project":"ledger","folder":"inbox"}`, &fakeDesktop{can: true}, http.StatusBadRequest, "INVALID"},
		{"neither", `{}`, &fakeDesktop{can: true}, http.StatusBadRequest, "INVALID"},
		{"a path", `{"path":"/etc"}`, &fakeDesktop{can: true}, http.StatusBadRequest, "INVALID"},
		{"not JSON", `nope`, &fakeDesktop{can: true}, http.StatusBadRequest, "INVALID"},
		{"refused by the opener", `{"instance":"tove@ledger"}`, &fakeDesktop{can: true, refuse: filepath.Join(ws, "agents", "tove")}, http.StatusConflict, "NOT_A_FOLDER"},
	} {
		w := send(withDesktop(tc.desk, ws), "POST", "/api/desktop/open", tc.body)
		var got struct{ Code string }
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		if w.Code != tc.code || got.Code != tc.errCode || len(tc.desk.opened) != 0 {
			t.Errorf("%s: %d %s, opened %v; want %d %s", tc.name, w.Code, w.Body, tc.desk.opened, tc.code, tc.errCode)
		}
	}
}

// linkWorktree makes tove's worktree of repo in ws as git links one: its .git
// file names a record in the repo's git folder, which names it back. Foreman's
// git trusts the agents' folder in ws, with ledger's repos, as at start
// (git.Guard). It returns the worktree.
func linkWorktree(t *testing.T, ws, repo string) string {
	t.Helper()
	git.Guard(git.Agents{Sandboxes: filepath.Join(ws, "agents"), Repos: func() []string {
		return []string{filepath.Join(ws, "repos", "books"), filepath.Join(ws, "repos", "my.site")}
	}})
	t.Cleanup(func() { git.Guard(git.Agents{}) })
	dir := filepath.Join(ws, "agents", "tove", repo)
	record := filepath.Join(ws, "repos", repo, ".git", "worktrees", repo)
	for _, d := range []string{dir, record} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: "+record+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(record, "gitdir"), []byte(filepath.Join(dir, ".git")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// The server opens a terminal at the agent's worktree of the repo named,
// which it works out itself (a repo may be named my.site).
func TestTerminalAtAWorktree(t *testing.T) {
	ws := t.TempDir()
	books, site := linkWorktree(t, ws, "books"), linkWorktree(t, ws, "my.site")
	d := &fakeDesktop{terminal: true}
	h := withDesktop(d, ws)
	for _, repo := range []string{"books", "my.site"} {
		if w := send(h, "POST", "/api/desktop/terminal", `{"instance":"tove@ledger","repo":"`+repo+`"}`); w.Code != http.StatusNoContent {
			t.Fatalf("%s: %d %s", repo, w.Code, w.Body)
		}
	}
	// The resolved folder is all that reaches the terminal.
	if want := []string{books, site}; !slices.Equal(d.terminals, want) {
		t.Errorf("opened %v, want %v", d.terminals, want)
	}
}

// The access guard covers the terminal like every other route: a page on
// another site can't open one, nor a request without the token or to
// another host; the same request from Foreman's own page does.
func TestTerminalNeedsTheAccessGuard(t *testing.T) {
	ws := t.TempDir()
	books := linkWorktree(t, ws, "books")
	d := &fakeDesktop{terminal: true}
	agents := &fakeAgents{list: []store.Instance{{ID: "tove@ledger", DeploymentID: "atlas@ledger", SandboxPath: filepath.Join(ws, "agents", "tove")}}}
	repos := []home.Repo{{ID: "books", Path: filepath.Join(ws, "repos", "books")}}
	config := fakeConfig{projects: []home.Project{{ID: "ledger", Files: filepath.Join(ws, "files"), Repos: repos}}}
	guard := access.NewTokenGuard("s3cret", access.LocalHosts("8888"), "8888")
	h := New(Options{Guard: guard, Home: fakeHome("/home/ceo/.foreman"), Agents: agents, Config: config, Desktop: d, UI: builtUI})
	post := func(host, origin, token string) int {
		r := httptest.NewRequest("POST", "/api/desktop/terminal", strings.NewReader(`{"instance":"tove@ledger","repo":"books"}`))
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for _, tc := range []struct {
		name                string
		host, origin, token string
		want                int
	}{
		{"another site's page", "127.0.0.1:8888", "http://evil.example", "s3cret", http.StatusForbidden},
		{"another port's page", "127.0.0.1:8888", "http://127.0.0.1:9999", "s3cret", http.StatusForbidden},
		{"no token", "127.0.0.1:8888", "http://127.0.0.1:8888", "", http.StatusUnauthorized},
		{"a wrong token", "127.0.0.1:8888", "http://127.0.0.1:8888", "guess", http.StatusUnauthorized},
		{"another host (DNS rebinding)", "evil.example:8888", "http://evil.example:8888", "s3cret", http.StatusForbidden},
	} {
		if got := post(tc.host, tc.origin, tc.token); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
	if len(d.terminals) != 0 {
		t.Fatalf("a refused request opened %v", d.terminals)
	}
	if got := post("127.0.0.1:8888", "http://127.0.0.1:8888", "s3cret"); got != http.StatusNoContent || !slices.Equal(d.terminals, []string{books}) {
		t.Errorf("Foreman's own page: %d, opened %v", got, d.terminals)
	}
}

// Every request that doesn't name an agent's worktree of a repo of its
// project is refused with a sentence, and no terminal opens: a path, a repo
// that climbs out, one the project lacks, one not checked out yet, a
// worktree an agent turned into a symlink out of its sandbox, and one whose
// .git it pointed at a git folder of its own (whose config could run any
// command when a shell prompt calls git status).
func TestTerminalRefuses(t *testing.T) {
	ws := t.TempDir()
	books := linkWorktree(t, ws, "books")
	planted := filepath.Join(ws, "agents", "tove", "ledger")
	if err := os.MkdirAll(filepath.Join(planted, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(ws, "outside")
	if err := os.MkdirAll(filepath.Join(outside, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	site := filepath.Join(ws, "agents", "tove", "my.site")
	for _, tc := range []struct {
		name, body string
		desk       *fakeDesktop
		site       string // what my.site is: "", "link" (a symlink to outside), "dangling" (a symlink to nothing), "planted" (its .git a file naming planted's), "folder" (its .git a folder) or "submodule" (a worktree whose lib/.git names planted's)
		code       int
		errCode    string
	}{
		{"no terminal", `{"instance":"tove@ledger","repo":"books"}`, &fakeDesktop{can: true}, "", http.StatusConflict, "NO_TERMINAL"},
		{"unknown agent", `{"instance":"nope@ledger","repo":"books"}`, &fakeDesktop{terminal: true}, "", http.StatusNotFound, "NOT_FOUND"},
		{"unknown repo", `{"instance":"tove@ledger","repo":"nope"}`, &fakeDesktop{terminal: true}, "", http.StatusNotFound, "NOT_FOUND"},
		{"a repo climbing out", `{"instance":"tove@ledger","repo":"../../outside"}`, &fakeDesktop{terminal: true}, "", http.StatusNotFound, "NOT_FOUND"},
		{"an absolute repo", `{"instance":"tove@ledger","repo":"` + outside + `"}`, &fakeDesktop{terminal: true}, "", http.StatusNotFound, "NOT_FOUND"},
		{"not checked out", `{"instance":"tove@ledger","repo":"my.site"}`, &fakeDesktop{terminal: true}, "", http.StatusConflict, "NO_WORKTREE"},
		{"a symlink out of the sandbox", `{"instance":"tove@ledger","repo":"my.site"}`, &fakeDesktop{terminal: true}, "link", http.StatusConflict, "NOT_A_FOLDER"},
		{"a dangling symlink", `{"instance":"tove@ledger","repo":"my.site"}`, &fakeDesktop{terminal: true}, "dangling", http.StatusConflict, "NOT_A_FOLDER"},
		{"a planted .git", `{"instance":"tove@ledger","repo":"my.site"}`, &fakeDesktop{terminal: true}, "planted", http.StatusConflict, "NOT_A_WORKTREE"},
		{"a .git folder of its own", `{"instance":"tove@ledger","repo":"my.site"}`, &fakeDesktop{terminal: true}, "folder", http.StatusConflict, "NOT_A_WORKTREE"},
		{"a planted submodule .git", `{"instance":"tove@ledger","repo":"my.site"}`, &fakeDesktop{terminal: true}, "submodule", http.StatusConflict, "NOT_A_WORKTREE"},
		{"refused by the terminal", `{"instance":"tove@ledger","repo":"books"}`, &fakeDesktop{terminal: true, refuse: books}, "", http.StatusConflict, "NOT_A_FOLDER"},
		{"a path", `{"path":"/etc"}`, &fakeDesktop{terminal: true}, "", http.StatusBadRequest, "INVALID"},
		{"no repo", `{"instance":"tove@ledger"}`, &fakeDesktop{terminal: true}, "", http.StatusBadRequest, "INVALID"},
		{"no agent", `{"repo":"books"}`, &fakeDesktop{terminal: true}, "", http.StatusBadRequest, "INVALID"},
		{"not JSON", `nope`, &fakeDesktop{terminal: true}, "", http.StatusBadRequest, "INVALID"},
		// Nothing but instance and repo: no field can carry a command, an
		// argument or a path to the terminal.
		{"a command", `{"instance":"tove@ledger","repo":"books","command":"rm -rf ~"}`, &fakeDesktop{terminal: true}, "", http.StatusBadRequest, "INVALID"},
		{"arguments", `{"instance":"tove@ledger","repo":"books","args":["-e","sh"]}`, &fakeDesktop{terminal: true}, "", http.StatusBadRequest, "INVALID"},
		{"a path beside", `{"instance":"tove@ledger","repo":"books","path":"/etc"}`, &fakeDesktop{terminal: true}, "", http.StatusBadRequest, "INVALID"},
		{"a second value", `{"instance":"tove@ledger","repo":"books"} {"command":"sh"}`, &fakeDesktop{terminal: true}, "", http.StatusBadRequest, "INVALID"},
	} {
		if err := os.RemoveAll(site); err != nil {
			t.Fatal(err)
		}
		var err error
		switch tc.site {
		case "link":
			err = os.Symlink(outside, site)
		case "dangling":
			err = os.Symlink(filepath.Join(ws, "nowhere"), site)
		case "planted":
			if err = os.Mkdir(site, 0o755); err == nil {
				err = os.WriteFile(filepath.Join(site, ".git"), []byte("gitdir: "+filepath.Join(planted, ".git")+"\n"), 0o644)
			}
		case "folder":
			err = os.MkdirAll(filepath.Join(site, ".git"), 0o755)
		case "submodule":
			lib := filepath.Join(linkWorktree(t, ws, "my.site"), "lib")
			if err = os.Mkdir(lib, 0o755); err == nil {
				err = os.WriteFile(filepath.Join(lib, ".git"), []byte("gitdir: "+filepath.Join(planted, ".git")+"\n"), 0o644)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		w := send(withDesktop(tc.desk, ws), "POST", "/api/desktop/terminal", tc.body)
		var got struct{ Code, Error string }
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		if w.Code != tc.code || got.Code != tc.errCode || len(tc.desk.terminals) != 0 {
			t.Errorf("%s: %d %s, opened %v; want %d %s", tc.name, w.Code, w.Body, tc.desk.terminals, tc.code, tc.errCode)
		}
		if !strings.HasSuffix(got.Error, ".") {
			t.Errorf("%s: %q is not a sentence", tc.name, got.Error)
		}
	}
}

// The file manager opens an agent's worktree through the same lookup as the
// terminal, with the same refusals; the instance alone still opens its
// sandbox.
func TestOpenAWorktree(t *testing.T) {
	ws := t.TempDir()
	books := linkWorktree(t, ws, "books")
	planted := filepath.Join(ws, "agents", "tove", "my.site")
	if err := os.MkdirAll(filepath.Join(planted, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := &fakeDesktop{can: true}
	h := withDesktop(d, ws)
	if w := send(h, "POST", "/api/desktop/open", `{"instance":"tove@ledger","repo":"books"}`); w.Code != http.StatusNoContent {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if want := []string{books}; !slices.Equal(d.opened, want) {
		t.Errorf("opened %v, want %v", d.opened, want)
	}
	for _, tc := range []struct {
		name, body string
		desk       *fakeDesktop
		code       int
		errCode    string
	}{
		{"no desktop", `{"instance":"tove@ledger","repo":"books"}`, &fakeDesktop{}, http.StatusConflict, "NO_DESKTOP"},
		{"unknown repo", `{"instance":"tove@ledger","repo":"../../outside"}`, &fakeDesktop{can: true}, http.StatusNotFound, "NOT_FOUND"},
		{"a planted .git", `{"instance":"tove@ledger","repo":"my.site"}`, &fakeDesktop{can: true}, http.StatusConflict, "NOT_A_WORKTREE"},
		{"a repo and a project", `{"instance":"tove@ledger","repo":"books","project":"ledger","folder":"inbox"}`, &fakeDesktop{can: true}, http.StatusBadRequest, "INVALID"},
		{"a repo alone", `{"repo":"books"}`, &fakeDesktop{can: true}, http.StatusBadRequest, "INVALID"},
	} {
		w := send(withDesktop(tc.desk, ws), "POST", "/api/desktop/open", tc.body)
		var got struct{ Code, Error string }
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		if w.Code != tc.code || got.Code != tc.errCode || len(tc.desk.opened) != 0 || !strings.HasSuffix(got.Error, ".") {
			t.Errorf("%s: %d %s, opened %v; want %d %s, a sentence", tc.name, w.Code, w.Body, tc.desk.opened, tc.code, tc.errCode)
		}
	}
}

// Without a terminal on the machine, the CEO reads why.
func TestNoTerminalSaysSo(t *testing.T) {
	ws := t.TempDir()
	linkWorktree(t, ws, "books")
	w := send(withDesktop(&fakeDesktop{can: true}, ws), "POST", "/api/desktop/terminal", `{"instance":"tove@ledger","repo":"books"}`)
	var got struct{ Code, Error string }
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got.Code != "NO_TERMINAL" || got.Error != "Foreman found no terminal to open on this machine." {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

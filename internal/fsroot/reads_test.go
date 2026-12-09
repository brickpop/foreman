package fsroot

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// listed is a read in hostReads: how many calls, and why its path is no
// agent's.
type listed struct {
	calls int
	why   string
}

// hostReads are Foreman's file reads outside this package, by file, function
// and call, each of a path no agent can write. Any other read fails
// TestEveryReadIsListed: read it through this package (Read, ReadIn,
// ReadDir, ReadDirIn, Glob) when an agent can write the path, else add it
// here with why it can't.
var hostReads = map[string]listed{
	"internal/git/agents.go moduleOf os.ReadDir":                 {1, "the repo's own git folder, on the host"},
	"internal/git/agents.go recordOf os.ReadDir":                 {1, "the repo's worktree records, on the host"},
	"internal/git/agents.go recordOf os.ReadFile":                {1, "a worktree record's gitdir, on the host"},
	"internal/git/agents.go repairRecord os.ReadFile":            {1, "a worktree record's gitdir, on the host"},
	"internal/git/agents.go followMove os.ReadDir":               {1, "the repo's worktree records, on the host"},
	"internal/git/agents.go followMove os.ReadFile":              {1, "a worktree record's gitdir, on the host"},
	"internal/git/submodules.go addToGitmodules os.ReadFile":     {1, "Foreman's own temporary copy"},
	"internal/harness/pi/pi.go readModels os.ReadFile":           {1, "a Pi profile folder, which no container mounts"},
	"internal/inbox/inbox.go create (*os.Root).OpenFile":         {1, "a new upload file (O_EXCL) in the inbox, which agents mount read-only"},
	"internal/home/browse.go Browse os.ReadDir":                  {1, "the CEO's folder picker: names only, in the CEO's home"},
	"internal/home/folder.go foremanFolder os.ReadFile":          {1, "Foreman's settings"},
	"internal/home/home.go secret os.ReadFile":                   {1, "Foreman's secret, in its home"},
	"internal/home/load.go ensureHQ path/filepath.Glob":          {1, "Foreman's HQ, the CEO's"},
	"internal/home/load.go scan path/filepath.Glob":              {1, "Foreman's HQ, the CEO's"},
	"internal/home/load.go scan os.ReadFile":                     {4, "Foreman's HQ and settings, the CEO's"},
	"internal/home/projects.go starterFile (embed.FS).ReadFile":  {1, "embedded in the binary"},
	"internal/home/projects.go moveRepo os.ReadDir":              {1, "Foreman's worktrees folder: names only"},
	"internal/home/projects.go RemoveProject path/filepath.Glob": {1, "Foreman's session logs"},
	"internal/home/restore.go swapContents os.ReadDir":           {2, "Foreman's folders, while it restores them"},
	"internal/home/save.go write os.ReadFile":                    {1, "Foreman's HQ and settings, the CEO's"},
	"internal/home/watch.go watchDirs os.ReadDir":                {1, "Foreman's projects folder: names only"},
	"internal/profiles/profiles.go List os.ReadDir":              {1, "Foreman's profiles folder: names only"},
	"internal/profiles/profiles.go SetHarness os.ReadDir":        {1, "a profile folder: names only"},
	"internal/runner/podman/shared.go lock os.OpenFile":          {1, "the machine's image build state, Foreman's"},
	"internal/runner/podman/shared.go busy os.OpenFile":          {1, "the machine's image build state, Foreman's"},
	"internal/runner/podman/shared.go appendLog os.OpenFile":     {1, "the machine's image build state, Foreman's"},
	"internal/runner/podman/shared.go state os.ReadFile":         {2, "the machine's image build state, Foreman's"},
	"internal/sessionlog/sessionlog.go openPart os.OpenFile":     {1, "Foreman's session logs"},
	"internal/sessionlog/sessionlog.go prune os.ReadDir":         {1, "Foreman's session logs"},
	"internal/sessionlog/sessionlog.go readTail os.Open":         {1, "Foreman's session logs"},
	"internal/store/store.go migrate io/fs.Glob":                 {1, "embedded in the binary"},
	"internal/store/store.go migrate io/fs.ReadFile":             {1, "embedded in the binary"},
	"internal/userdata/lock.go TakeLock os.OpenFile":             {1, "Foreman's server lock"},
	"internal/userdata/lock.go TakeLock os.ReadFile":             {1, "Foreman's server lock"},
	"cmd/foreman/main.go run os.DirFS":                           {1, "the UI folder the CEO names with -ui, a dev build"},
	"cmd/foreman/agent.go pruneAgents os.ReadDir":                {1, "Foreman's copies of foreman-agent"},
}

// A read of an agent-written path through anything but this package would
// follow a symlink out or wait on a FIFO: every read elsewhere is listed,
// with why its path is Foreman's or the CEO's, as many times as it is
// called. A read is any call, found by type, that opens, reads, lists or
// walks a file or a folder: in os, io/fs, path/filepath and embed, an
// os.Root's and an fs.FS's methods included. Stats are left out
// (security.md says why).
func TestEveryReadIsListed(t *testing.T) {
	cfg := &packages.Config{Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo, Dir: filepath.Join("..", "..")}
	pkgs, err := packages.Load(cfg, "./internal/...", "./cmd/...")
	if err != nil {
		t.Fatal(err)
	}
	top, _ := filepath.Abs(cfg.Dir)
	calls := map[string]int{}
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			t.Fatalf("%s: %v", pkg.PkgPath, pkg.Errors)
		}
		if strings.HasSuffix(pkg.PkgPath, "/internal/fsroot") {
			continue
		}
		for _, f := range pkg.Syntax {
			rel, _ := filepath.Rel(top, pkg.Fset.Position(f.Pos()).Filename)
			for _, read := range reads(pkg.TypesInfo, f) {
				calls[filepath.ToSlash(rel)+" "+read]++
			}
		}
	}
	for key, n := range calls {
		switch listed, ok := hostReads[key]; {
		case !ok:
			t.Errorf("%s: read it through fsroot, or list it in hostReads with why no agent can write its path", key)
		case listed.calls != n:
			t.Errorf("%s: called %d times, listed %d: list each read with why", key, n, listed.calls)
		}
	}
	for key := range hostReads {
		if calls[key] == 0 {
			t.Errorf("%s is listed but gone: take it out of hostReads", key)
		}
	}
}

// readCalls are the names of the calls that read: open, read, list or walk.
var readCalls = []string{"Open", "OpenFile", "ReadFile", "ReadDir", "DirFS", "FS", "Glob", "Walk", "WalkDir", "Sub"}

// reads are the file's read calls, as "<function> <callee>", the callee as
// types names it: os.ReadFile, (*os.Root).Open, (io/fs.FS).Open.
func reads(info *types.Info, f *ast.File) []string {
	var found []string
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			var id *ast.Ident
			switch fun := call.Fun.(type) {
			case *ast.SelectorExpr:
				id = fun.Sel
			case *ast.Ident:
				id = fun
			default:
				return true
			}
			callee, ok := info.Uses[id].(*types.Func)
			if !ok || callee.Pkg() == nil || !slices.Contains(readCalls, callee.Name()) {
				return true
			}
			switch callee.Pkg().Path() {
			case "os", "io/fs", "path/filepath", "embed":
				if callee.FullName() != "(*os.File).ReadDir" { // a folder already open
					found = append(found, fn.Name.Name+" "+callee.FullName())
				}
			}
			return true
		})
	}
	return found
}

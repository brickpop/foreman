package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/brickpop/foreman/internal/desktop"
	"github.com/brickpop/foreman/internal/git"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/store"
)

// Desktop opens folders on the desktop of Foreman's machine, in its file
// manager or in a terminal (implemented by desktop.Opener).
type Desktop interface {
	CanOpen() bool
	// Open opens a folder in the file manager: desktop.ErrUnavailable
	// without a desktop, desktop.ErrNotAFolder for anything but a real folder.
	Open(dir string) error
	CanTerminal() bool
	// Terminal opens a terminal at a folder: desktop.ErrNoTerminal without
	// one, desktop.ErrNotAFolder for anything but a real folder.
	Terminal(dir string) error
}

// openRequest is the body of POST /api/desktop/open: an agent's folder
// (instance), its worktree of a code repo (instance and repo), or one of a
// project's file folders or its HQ (project and folder). The server works
// out the path: the browser never names one.
type openRequest struct {
	Instance string `json:"instance"`
	Repo     string `json:"repo"`
	Project  string `json:"project"`
	Folder   string `json:"folder"` // home.FileFolders, or home.FolderHQ
}

// terminalRequest is the body of POST /api/desktop/terminal: an agent's
// worktree of one of its project's code repos, and nothing else (decodeOnly).
// The server works out the path, as for openRequest; the terminal's command
// line is fixed (desktop.Opener.Terminal).
type terminalRequest struct {
	Instance string `json:"instance"`
	Repo     string `json:"repo"`
}

func desktopRoutes(mux *http.ServeMux, d Desktop, agents Agents, config Config) {
	mux.HandleFunc("GET /api/desktop", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"canOpen": d.CanOpen(), "canTerminal": d.CanTerminal()})
	})
	mux.HandleFunc("POST /api/desktop/open", func(w http.ResponseWriter, r *http.Request) {
		var req openRequest
		if err := decodeOnly(w, r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID", "Send only an agent, a repo, a project or a folder, as JSON.")
			return
		}
		var dir string
		switch {
		case req.Instance != "" && req.Repo != "" && req.Project == "" && req.Folder == "":
			var ok bool
			if dir, ok = findWorktree(w, r, agents, config, req.Instance, req.Repo); !ok {
				return
			}
		case req.Instance != "" && req.Repo == "" && req.Project == "" && req.Folder == "":
			inst, ok := findInstance(w, r, agents, req.Instance)
			if !ok {
				return
			}
			dir = inst.SandboxPath
			// Made on first use, as its first start would: the CEO may drop
			// files in before the agent has run.
			if err := os.MkdirAll(dir, 0o755); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
				return
			}
		case req.Instance == "" && req.Repo == "" && req.Project != "":
			if req.Folder != home.FolderHQ && !slices.Contains(home.FileFolders, req.Folder) {
				writeError(w, http.StatusBadRequest, "INVALID", "Name the folder: inbox, shared or hq.")
				return
			}
			p, err := config.Project(req.Project)
			if errors.Is(err, home.ErrNotFound) {
				writeError(w, http.StatusNotFound, "NOT_FOUND", fmt.Sprintf("There is no project %s.", req.Project))
				return
			}
			if err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
				return
			}
			if req.Folder == home.FolderHQ {
				// Never made: an HQ not on this machine is NOT_A_FOLDER.
				dir = p.Path
				break
			}
			// Made on first use too: before any agent has started.
			if err := p.MakeFiles(); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
				return
			}
			dir = filepath.Join(p.Files, req.Folder)
		default:
			writeError(w, http.StatusBadRequest, "INVALID", "Name an agent, an agent and one of its repos, or a project and a folder.")
			return
		}
		opened(w, dir, d.Open(dir))
	})
	mux.HandleFunc("POST /api/desktop/terminal", func(w http.ResponseWriter, r *http.Request) {
		var req terminalRequest
		if err := decodeOnly(w, r, &req); err != nil || req.Instance == "" || req.Repo == "" {
			writeError(w, http.StatusBadRequest, "INVALID", "Name an agent and one of its repos, and nothing else.")
			return
		}
		if dir, ok := findWorktree(w, r, agents, config, req.Instance, req.Repo); ok {
			opened(w, dir, d.Terminal(dir))
		}
	})
}

// decodeOnly reads a desktop request's one JSON object into v, refusing any
// field v doesn't have and anything after it: no field can carry a command,
// an argument or a path to the program the server runs.
func decodeOnly(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("more than one JSON value")
	}
	return nil
}

// findWorktree finds an agent's worktree of one of its project's code repos,
// the same for the file manager and the terminal, or answers why not.
func findWorktree(w http.ResponseWriter, r *http.Request, agents Agents, config Config, instance, repo string) (string, bool) {
	inst, ok := findInstance(w, r, agents, instance)
	if !ok {
		return "", false
	}
	_, projectID, _ := strings.Cut(inst.DeploymentID, "@")
	p, err := config.Project(projectID)
	if errors.Is(err, home.ErrNotFound) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", fmt.Sprintf("There is no project %s.", projectID))
		return "", false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		return "", false
	}
	// The repo's id comes from the project, never from the request.
	i := slices.IndexFunc(p.Repos, func(r home.Repo) bool { return r.ID == repo })
	if i < 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", fmt.Sprintf("%s has no repo named %s.", p.ID, repo))
		return "", false
	}
	dir, err := worktree(inst.SandboxPath, p.Repos[i])
	switch {
	case errors.Is(err, os.ErrNotExist):
		writeError(w, http.StatusConflict, "NO_WORKTREE", fmt.Sprintf("%s has no branch checked out in %s yet.", inst.ID, p.Repos[i].ID))
	case errors.Is(err, errNotOwnWorktree):
		writeError(w, http.StatusConflict, "NOT_A_WORKTREE", fmt.Sprintf("%s is no longer the worktree Foreman made: a .git in it was changed, so git there could run code the agent planted.", dir))
	case err != nil:
		opened(w, dir, err)
	default:
		return dir, true
	}
	return "", false
}

// findInstance finds an agent's instance by id, or answers 404.
func findInstance(w http.ResponseWriter, r *http.Request, agents Agents, id string) (store.Instance, bool) {
	list, err := agents.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		return store.Instance{}, false
	}
	i := slices.IndexFunc(list, func(i store.Instance) bool { return i.ID == id })
	if i < 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", fmt.Sprintf("There is no agent %s.", id))
		return store.Instance{}, false
	}
	return list[i], true
}

// worktree is an agent's worktree of repo, <sandbox>/<repo id>, as long as
// it is that real folder and still the worktree Foreman made there:
// os.ErrNotExist while the agent has none (no .git in it yet),
// desktop.ErrNotAFolder when it is a symlink (an agent could point one
// anywhere) or the path to it leads out of the sandbox, errNotOwnWorktree
// when an agent changed a .git in it (git.OwnWorktree).
func worktree(sandbox string, repo home.Repo) (string, error) {
	dir := filepath.Join(sandbox, repo.ID)
	info, err := os.Lstat(dir)
	if err != nil {
		return dir, err
	}
	notAFolder := fmt.Errorf("%w: %s", desktop.ErrNotAFolder, dir)
	if !info.IsDir() {
		return dir, notAFolder
	}
	realSandbox, err := filepath.EvalSymlinks(sandbox)
	if err != nil {
		return dir, err
	}
	if real, err := filepath.EvalSymlinks(dir); err != nil || real != filepath.Join(realSandbox, repo.ID) {
		return dir, notAFolder
	}
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
		return dir, err
	}
	if !git.OwnWorktree(repo.Path, dir) {
		return dir, errNotOwnWorktree
	}
	return dir, nil
}

// errNotOwnWorktree: the folder is no longer the worktree Foreman made.
var errNotOwnWorktree = errors.New("not the worktree Foreman made")

// opened answers what the desktop did with folder dir.
func opened(w http.ResponseWriter, dir string, err error) {
	switch {
	case errors.Is(err, desktop.ErrUnavailable):
		writeError(w, http.StatusConflict, "NO_DESKTOP", "This machine has no desktop to open folders on.")
	case errors.Is(err, desktop.ErrNoTerminal):
		writeError(w, http.StatusConflict, "NO_TERMINAL", "Foreman found no terminal to open on this machine.")
	case errors.Is(err, desktop.ErrNotAFolder):
		writeError(w, http.StatusConflict, "NOT_A_FOLDER", fmt.Sprintf("%s is not a folder Foreman opens.", dir))
	case err != nil:
		writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

package git

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/brickpop/foreman/internal/fsroot"
)

// An agent can put a symlink anywhere in its sandbox: at a folder on the way
// to a file Foreman writes (<worktree>/lib → anywhere), not only at the file.
// So Foreman's own file work in a worktree (making a submodule's folder,
// writing its .git link, removing a checkout) goes through an os.Root at the
// agent's whole sandbox, which refuses any path that leads out of it. The
// sandbox itself is the container's mount point: the agent can't replace it.

// inRoot runs do with path as a path inside an os.Root: the agent's sandbox
// holding top, when top is in one, else top itself. path must be top or
// inside it, as written (never resolved: that would follow the agent's
// symlinks).
func inRoot(top, path string, do func(root *os.Root, rel string) error) error {
	inTop, err := filepath.Rel(top, path)
	if err != nil || !filepath.IsLocal(inTop) {
		return fmt.Errorf("%w: %s isn't inside %s", ErrBadPath, path, top)
	}
	dir, base, err := rootOf(top)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return do(root, filepath.Join(base, inTop))
}

// rootOf is the folder an os.Root for top opens at, and top inside it: the
// agent's sandbox (<sandboxes>/<project>/<agent>) for a folder in one, else
// top.
func rootOf(top string) (dir, base string, err error) {
	a := agents.Load()
	if a == nil || a.Sandboxes == "" {
		return top, ".", nil
	}
	sandboxes, err := filepath.EvalSymlinks(a.Sandboxes)
	if errors.Is(err, fs.ErrNotExist) {
		return top, ".", nil
	} else if err != nil {
		return "", "", err
	}
	p, inside := inSandboxes(top, a.Sandboxes, sandboxes)
	if !inside {
		return top, ".", nil
	}
	rel, _ := filepath.Rel(sandboxes, p)
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 2 {
		return "", "", fmt.Errorf("%w: %s", ErrNotOwnWorktree, top)
	}
	return filepath.Join(sandboxes, parts[0], parts[1]), filepath.Join(append([]string{"."}, parts[2:]...)...), nil
}

// mkdirAllIn makes the folder path, and those above it, inside top.
func mkdirAllIn(top, path string) error {
	return inRoot(top, path, func(root *os.Root, rel string) error { return root.MkdirAll(rel, 0o755) })
}

// removeAllIn removes path, and all it holds, inside top.
func removeAllIn(top, path string) error {
	return inRoot(top, path, func(root *os.Root, rel string) error { return root.RemoveAll(rel) })
}

// removeIn removes the file (or empty folder) path inside top.
func removeIn(top, path string) error {
	return inRoot(top, path, func(root *os.Root, rel string) error { return root.Remove(rel) })
}

// lstatIn describes path inside top, a symlink as itself.
func lstatIn(top, path string) (info fs.FileInfo, err error) {
	err = inRoot(top, path, func(root *os.Root, rel string) error {
		info, err = root.Lstat(rel)
		return err
	})
	return info, err
}

// replaceIn puts data at path, inside top, by rename (fsroot.Replace):
// whatever was at path (a symlink, a FIFO) is replaced, never followed.
func replaceIn(top, path string, data []byte) error {
	return inRoot(top, path, func(root *os.Root, rel string) error { return fsroot.Replace(root, rel, data, 0o644) })
}

// readIn reads the regular file path inside top, at most limit bytes
// (fsroot.Read): never through a symlink out, never waiting on a FIFO.
func readIn(top, path string, limit int64) (data []byte, err error) {
	err = inRoot(top, path, func(root *os.Root, rel string) error {
		data, err = fsroot.Read(root, rel, limit)
		return err
	})
	return data, err
}

// readDirIn lists the folder path inside top (fsroot.ReadDir).
func readDirIn(top, path string) (entries []fs.DirEntry, err error) {
	err = inRoot(top, path, func(root *os.Root, rel string) error {
		entries, err = fsroot.ReadDir(root, rel)
		return err
	})
	return entries, err
}

// walkIn walks the folder path inside top (fsroot.WalkDir), giving fn each
// path as under path: never into a symlinked folder, never waiting on a FIFO.
func walkIn(top, path string, fn fs.WalkDirFunc) error {
	return inRoot(top, path, func(root *os.Root, rel string) error {
		return fsroot.WalkDir(root, rel, func(p string, d fs.DirEntry, err error) error {
			inside, _ := filepath.Rel(rel, filepath.FromSlash(p))
			return fn(filepath.Join(path, inside), d, err)
		})
	})
}

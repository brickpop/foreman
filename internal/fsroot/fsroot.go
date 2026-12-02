// Package fsroot is how Foreman puts a file in a folder an agent can write
// (its sandbox, its harness folder, the shared files, the HQ): always inside
// an os.Root at that folder, which refuses any path that leads out of it, and
// never through what is at the path. The agent may have put a symlink there,
// or at a folder on the way, at any time (wiki/product/architecture/security.md#agent-isolation).
package fsroot

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Replace puts data at rel inside root: written to a new file beside it, then
// renamed over it, so whatever is at rel (a file, a symlink, a FIFO) is
// replaced, never written through, even if put there after a check.
func Replace(root *os.Root, rel string, data []byte, mode fs.FileMode) error {
	tmp := beside(rel)
	if err := Create(root, tmp, data, mode); err != nil {
		return err
	}
	return into(root, tmp, rel)
}

// ReplaceLink makes rel inside root a symbolic link to target, as Replace
// puts a file: made under a new name beside it, then renamed over it.
func ReplaceLink(root *os.Root, rel, target string) error {
	tmp := beside(rel)
	if err := root.Symlink(target, tmp); err != nil {
		return err
	}
	return into(root, tmp, rel)
}

// Create writes a new file at rel inside root, never over one: fs.ErrExist
// when anything (a symlink included) is there. Its mode is set on the file
// made, whatever the umask.
func Create(root *os.Root, rel string, data []byte, mode fs.FileMode) error {
	f, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	merr := f.Chmod(mode)
	if err := errors.Join(werr, merr, f.Close()); err != nil {
		_ = root.Remove(rel)
		return err
	}
	return nil
}

// beside is a new name in rel's folder for what replaces rel.
func beside(rel string) string {
	var suffix [8]byte
	_, _ = rand.Read(suffix[:])
	return filepath.Join(filepath.Dir(rel), "."+filepath.Base(rel)+".foreman-"+hex.EncodeToString(suffix[:]))
}

// into renames tmp over rel, removing tmp when it can't.
func into(root *os.Root, tmp, rel string) error {
	if err := root.Rename(tmp, rel); err != nil {
		_ = root.Remove(tmp)
		return err
	}
	return nil
}

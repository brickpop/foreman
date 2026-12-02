package fsroot

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func open(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A symlink the agent put at the path is replaced, and what it names is left
// as it was; a folder on the way that leads out is refused. Nothing is left
// behind, and the mode is the one asked for, whatever the umask.
func TestReplaceReplacesASymlink(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	host := filepath.Join(outside, ".zshenv")
	write(t, host, "the CEO's\n")
	if err := os.Symlink(host, filepath.Join(dir, ".gitmodules")); err != nil {
		t.Fatal(err)
	}
	root := open(t, dir)
	if err := Replace(root, ".gitmodules", []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(dir, ".gitmodules"))
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o644 {
		t.Errorf("not a 0644 file: %v %v", info, err)
	}
	if data, _ := os.ReadFile(host); string(data) != "the CEO's\n" {
		t.Errorf("written through the symlink: %q", data)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "lib")); err != nil {
		t.Fatal(err)
	}
	if err := Replace(root, "lib/x", []byte("x"), 0o644); err == nil {
		t.Error("written through a symlinked folder")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("left behind: %v", entries)
	}
}

// A link replaces whatever is at its path the same way.
func TestReplaceLink(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "auth.json"), "stale copy")
	root := open(t, dir)
	if err := ReplaceLink(root, "auth.json", "/profile/auth.json"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.Readlink(filepath.Join(dir, "auth.json")); err != nil || got != "/profile/auth.json" {
		t.Errorf("link to %q, %v", got, err)
	}
}

// Create never writes over anything, a symlink included.
func TestCreateNeverOverwrites(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	root := open(t, dir)
	if err := Create(root, "a.md", []byte("first"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Create(root, "a.md", []byte("second"), 0o644); !errors.Is(err, fs.ErrExist) {
		t.Errorf("over a file: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "new"), filepath.Join(dir, "b.md")); err != nil {
		t.Fatal(err)
	}
	if err := Create(root, "b.md", []byte("x"), 0o644); err == nil {
		t.Error("created through a symlink")
	}
	if _, err := os.Stat(filepath.Join(outside, "new")); err == nil {
		t.Error("a file was made outside")
	}
}

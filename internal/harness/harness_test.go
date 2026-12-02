package harness

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFilesMakesFoldersAndModes(t *testing.T) {
	dir := t.TempDir()
	files := []File{
		{Path: filepath.Join(dir, "a", "b", "CLAUDE.md"), Data: []byte("prompt"), Mode: 0o600},
		{Path: filepath.Join(dir, "settings.json"), Data: []byte("{}"), Mode: 0o644},
	}
	if err := WriteFiles(dir, files); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		info, err := os.Stat(f.Path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != f.Mode {
			t.Errorf("%s mode %o, want %o", f.Path, info.Mode().Perm(), f.Mode)
		}
		if data, _ := os.ReadFile(f.Path); string(data) != string(f.Data) {
			t.Errorf("%s holds %q", f.Path, data)
		}
	}
}

// A link replaces whatever is at its path, a file or an older link, and
// writes go through it to the target.
func TestWriteFilesLinks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "home", "auth.json")
	target := filepath.Join(dir, "profile", "auth.json")
	if err := WriteFiles(dir, []File{{Path: path, Data: []byte("stale copy"), Mode: 0o600}}); err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{filepath.Join(dir, "old", "auth.json"), target} {
		if err := WriteFiles(dir, []File{{Path: path, Link: link}}); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.Readlink(path); err != nil || got != target {
		t.Fatalf("link to %q (%v), want %q", got, err, target)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("login"), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "login" {
		t.Errorf("read through the link: %q", data)
	}
}

// The agent can write its harness folder: a symlink it put at a file, or at a
// folder above one, never leads Foreman's write to a host file. The file is
// written in the folder instead, or refused; what the symlink names stays.
func TestWriteFilesNeverWritesThroughASymlink(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	zshenv := filepath.Join(outside, ".zshenv")
	if err := os.WriteFile(zshenv, []byte("the CEO's\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// At the file: replaced by the file.
	if err := os.Symlink(zshenv, filepath.Join(dir, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	if err := WriteFiles(dir, []File{{Path: filepath.Join(dir, "CLAUDE.md"), Data: []byte("prompt"), Mode: 0o600}}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(filepath.Join(dir, "CLAUDE.md")); err != nil || !info.Mode().IsRegular() {
		t.Errorf("CLAUDE.md isn't a file of its own: %v %v", info, err)
	}
	// At a folder above it: refused.
	if err := os.Symlink(outside, filepath.Join(dir, "claude-code")); err != nil {
		t.Fatal(err)
	}
	if err := WriteFiles(dir, []File{{Path: filepath.Join(dir, "claude-code", "settings.json"), Data: []byte("{}"), Mode: 0o600}}); err == nil {
		t.Error("written through a symlinked folder")
	}
	if _, err := os.Stat(filepath.Join(outside, "settings.json")); err == nil {
		t.Error("settings.json landed outside the harness folder")
	}
	if data, _ := os.ReadFile(zshenv); string(data) != "the CEO's\n" {
		t.Errorf("the host file changed: %q", data)
	}
	// A file not in the folder at all: refused.
	if err := WriteFiles(dir, []File{{Path: filepath.Join(outside, "x"), Data: []byte("x"), Mode: 0o600}}); err == nil {
		t.Error("a file outside the folder was written")
	}
	// Nothing left behind: each file was made beside its path, then renamed.
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("left in the folder: %v", entries)
	}
}

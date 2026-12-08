package fsroot

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
)

// The refusals of Read: what is at the path isn't a file Foreman reads.
var (
	ErrNotRegular = errors.New("not a regular file") // a FIFO, a socket, a device, a folder
	ErrTooLarge   = errors.New("too large")
	ErrOutside    = errors.New("leads out of the folder") // a symlink out, at the path or on the way
)

// escapes is the error an os.Root gives for a path that leads out of it,
// which os doesn't export: provoked once, to be told apart (ErrOutside).
var escapes = sync.OnceValue(func() error {
	root, err := os.OpenRoot(string(filepath.Separator))
	if err != nil {
		return nil
	}
	defer root.Close()
	var e *fs.PathError
	if _, err := root.Open(filepath.Join("..", "x")); errors.As(err, &e) {
		return e.Err
	}
	return nil
})

// openIn opens rel inside root without blocking, with flag added: a path that
// leads out of root is ErrOutside.
func openIn(root *os.Root, rel string, flag int) (*os.File, error) {
	f, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK|flag, 0)
	if err != nil && escapes() != nil && errors.Is(err, escapes()) {
		return nil, fmt.Errorf("%s: %w", rel, ErrOutside)
	}
	return f, err
}

// Read returns the regular file at rel inside root, at most limit bytes. It
// never leaves root: a symlink, at rel or a folder on the way, is followed
// only while it stays inside, and one that leads out is refused
// (ErrOutside). It never
// waits on what isn't a file: a FIFO or a device is opened without
// blocking, then refused (ErrNotRegular). Nothing at rel is fs.ErrNotExist.
func Read(root *os.Root, rel string, limit int64) ([]byte, error) {
	f, err := openIn(root, rel, syscall.O_NOCTTY)
	if errors.Is(err, syscall.ENXIO) {
		return nil, ErrNotRegular // a socket
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, ErrNotRegular
	case info.Size() > limit:
		return nil, ErrTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(data)) > limit {
		return nil, ErrTooLarge // it grew while read
	}
	return data, err
}

// ReadIn is Read of rel inside the folder dir.
func ReadIn(dir, rel string, limit int64) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return Read(root, rel, limit)
}

// ReadDir lists the folder at rel inside root ("." is root itself), sorted by
// name, the way Read reads a file: never out of root, never waiting on
// what isn't a folder.
func ReadDir(root *os.Root, rel string) ([]fs.DirEntry, error) {
	f, err := openIn(root, rel, syscall.O_DIRECTORY)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := f.ReadDir(-1)
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, err
}

// ReadDirIn is ReadDir of rel inside the folder dir.
func ReadDirIn(dir, rel string) ([]fs.DirEntry, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return ReadDir(root, rel)
}

// WalkDir walks the folder rel inside root as fs.WalkDir does (paths
// relative to root, a slash between folders), listing each folder with
// ReadDir: a symlink is never walked into, and a FIFO is never waited on.
func WalkDir(root *os.Root, rel string, fn fs.WalkDirFunc) error {
	return fs.WalkDir(folders{root}, filepath.ToSlash(rel), fn)
}

// Glob returns the paths inside root, relative to it, that match pattern
// (path.Match's syntax, a slash between folders), listing each folder with
// ReadDir. Only names are read: what a match is (a file, a link, a FIFO) is
// for the caller to find out, with Read.
func Glob(root *os.Root, pattern string) ([]string, error) {
	return fs.Glob(folders{root}, pattern)
}

// folders is root as an fs.FS whose folders Glob lists with ReadDir.
type folders struct{ root *os.Root }

func (d folders) Open(name string) (fs.File, error) { return openIn(d.root, name, 0) }

func (d folders) ReadDir(name string) ([]fs.DirEntry, error) { return ReadDir(d.root, name) }

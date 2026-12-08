package fsroot

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
)

// within fails the test when f takes longer than a second: a read that
// waits on a FIFO would block forever.
func within(t *testing.T, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("blocked")
	}
}

// Read gives a regular file inside the root, and refuses the rest at once:
// a FIFO, a socket, a folder, a symlink out (at the path or on the way),
// a file over the limit. A symlink that stays inside is followed.
func TestReadOnlyRegularFilesInside(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	host := filepath.Join(outside, "secret")
	write(t, host, "the CEO's")
	write(t, filepath.Join(dir, "a"), "abc")
	if err := syscall.Mkfifo(filepath.Join(dir, "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	sock, err := net.Listen("unix", filepath.Join(dir, "sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer sock.Close()
	for _, link := range [][2]string{{host, "out"}, {outside, "up"}, {"a", "in"}} {
		if err := os.Symlink(link[0], filepath.Join(dir, link[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	root := open(t, dir)
	for _, c := range []struct {
		rel   string
		limit int64
		want  string
		err   error
	}{
		{"a", 3, "abc", nil},
		{"in", 3, "abc", nil},
		{"a", 2, "", ErrTooLarge},
		{"fifo", 10, "", ErrNotRegular},
		{"sock", 10, "", ErrNotRegular},
		{"sub", 10, "", ErrNotRegular},
		{"nope", 10, "", fs.ErrNotExist},
	} {
		within(t, func() {
			if got, err := Read(root, c.rel, c.limit); string(got) != c.want || !errors.Is(err, c.err) {
				t.Errorf("%s: %q %v, want %q %v", c.rel, got, err, c.want, c.err)
			}
		})
	}
	for _, rel := range []string{"out", "up/secret"} {
		if got, err := Read(root, rel, 100); !errors.Is(err, ErrOutside) || len(got) > 0 {
			t.Errorf("%s: read %q out of the root, %v", rel, got, err)
		}
	}
	if got, err := ReadIn(dir, "a", 3); string(got) != "abc" || err != nil {
		t.Errorf("ReadIn: %q %v", got, err)
	}
}

// ReadDir lists a folder, sorted, and refuses a FIFO or a folder out at once;
// Glob lists only inside the root, through no symlinked folder that leads out.
func TestListingStaysInside(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	for _, p := range []string{"projects/x", "projects/y"} {
		if err := os.MkdirAll(filepath.Join(dir, p), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dir, "projects/y/b.jsonl"), "")
	write(t, filepath.Join(dir, "projects/x/a.jsonl"), "")
	write(t, filepath.Join(outside, "host.jsonl"), "")
	if err := os.Symlink(outside, filepath.Join(dir, "projects/z")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := open(t, dir)
	within(t, func() {
		if _, err := ReadDir(root, "fifo"); err == nil {
			t.Error("listed a FIFO")
		}
		if _, err := ReadDir(root, "projects/z"); !errors.Is(err, ErrOutside) {
			t.Errorf("listed a folder out of the root: %v", err)
		}
		if entries, err := ReadDirIn(dir, "projects"); len(entries) != 3 || err != nil {
			t.Errorf("ReadDirIn: %v %v", entries, err)
		}
		got, err := Glob(root, "projects/*/*.jsonl")
		if want := []string{"projects/x/a.jsonl", "projects/y/b.jsonl"}; !slices.Equal(got, want) || err != nil {
			t.Errorf("glob %q %v, want %q", got, err, want)
		}
	})
	// A FIFO where a folder is expected is passed over, not waited on.
	if err := os.Rename(filepath.Join(dir, "fifo"), filepath.Join(dir, "projects/w")); err != nil {
		t.Fatal(err)
	}
	within(t, func() {
		if got, _ := Glob(root, "projects/*/*.jsonl"); len(got) != 2 {
			t.Errorf("glob %q", got)
		}
	})
}

// WalkDir walks inside the root: it never goes into a symlinked folder, out
// or not, and passes a FIFO by without waiting on it.
func TestWalkDirStaysInside(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	write(t, filepath.Join(outside, "host"), "")
	if err := os.MkdirAll(filepath.Join(dir, "a", "b"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "a", "b", "f"), "")
	if err := os.Symlink(outside, filepath.Join(dir, "a", "out")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "a", "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := open(t, dir)
	var walked []string
	within(t, func() {
		err := WalkDir(root, "a", func(p string, _ fs.DirEntry, err error) error {
			walked = append(walked, p)
			return err
		})
		if want := []string{"a", "a/b", "a/b/f", "a/fifo", "a/out"}; !slices.Equal(walked, want) || err != nil {
			t.Errorf("walked %q %v, want %q", walked, err, want)
		}
	})
}

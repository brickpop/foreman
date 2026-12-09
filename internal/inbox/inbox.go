// Package inbox saves the images the CEO drops or pastes into a project's
// inbox (files/inbox), which every agent of the project mounts read-only:
// streamed to a temporary file, checked by content, stripped of metadata,
// then linked to a cleaned name no other file has. Nothing is saved on a
// refusal (wiki/product/architecture/api.md, POST /api/projects/:id/inbox).
package inbox

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/brickpop/foreman/internal/fsroot"
)

// MaxImage is the largest image the inbox takes, in bytes: 5 MB, the Claude
// API's own limit per image.
const MaxImage = 5 << 20

// The refusals of Receive.
var (
	ErrTooLarge   = errors.New("over MaxImage")
	ErrNotAnImage = errors.New("not a PNG, JPEG, GIF, WebP or SVG image")
)

// tempPrefix starts the name of an upload's temporary file: hidden, and
// removed by a later upload once it is older than staleAfter (a crash left it).
const (
	tempPrefix = ".upload-"
	staleAfter = time.Hour
)

// Received is an image checked and stripped, in a temporary file of the
// inbox, until Save links it to its name. Discard it when done, saved or not.
type Received struct {
	dir  string
	root *os.Root
	temp string
	ext  string
}

// Receive streams r into a temporary file of the inbox at dir, checks its
// type by content and strips its metadata. Over MaxImage is ErrTooLarge,
// any other content ErrNotAnImage; an error reading r is returned as it is.
// Nothing is left in the inbox when it fails.
func Receive(dir string, r io.Reader) (*Received, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	sweep(root)
	rc := &Received{dir: dir, root: root}
	if err := rc.receive(r); err != nil {
		rc.Discard()
		return nil, err
	}
	return rc, nil
}

func (rc *Received) receive(r io.Reader) error {
	sent, f, err := rc.create()
	if err != nil {
		return err
	}
	rc.temp = sent
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(r, MaxImage+1))
	switch {
	case err != nil:
		return err
	case n > MaxImage:
		return ErrTooLarge
	}
	if rc.ext, err = detect(f, n); err != nil {
		return err
	}
	strip, ok := strippers[rc.ext]
	if !ok {
		return nil // GIF has no metadata block; an SVG's is text the agent reads
	}
	stripped, out, err := rc.create()
	if err != nil {
		return err
	}
	defer out.Close()
	if err := strip(f, n, out); err != nil {
		_ = rc.root.Remove(stripped)
		return err
	}
	rc.temp = stripped
	return rc.root.Remove(sent)
}

// create makes a new temporary file in the inbox, mode 0644 whatever the
// umask, never over anything already there.
func (rc *Received) create() (string, *os.File, error) {
	name := tempPrefix + random(8)
	f, err := rc.root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", nil, err
	}
	if err := f.Chmod(0o644); err != nil {
		f.Close()
		_ = rc.root.Remove(name)
		return "", nil, err
	}
	return name, f, nil
}

// Save links the image to its name in the inbox and returns it. A paste is
// named pasted-<local time>; a drop keeps its name, cleaned. A name already
// taken gets -2, -3 and on (after -1000, 8 random hex characters): the link
// fails on any name that exists, so two uploads never take the same one.
func (rc *Received) Save(name string, paste bool, now time.Time) (Image, error) {
	base := Clean(name)
	if paste {
		base = "pasted-" + now.Format("2006-01-02-150405")
	}
	for i := 1; i <= maxTries; i++ {
		saved := base + suffix(i) + "." + rc.ext
		err := rc.root.Link(rc.temp, saved)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return Image{}, err
		}
		return Image{Name: saved, Path: filepath.Join(rc.dir, saved)}, nil
	}
	return Image{}, fmt.Errorf("no free name for %s.%s", base, rc.ext)
}

// maxTries bounds Save's search for a free name.
const maxTries = 1100

// suffix is what the i-th try adds to a name: nothing, then -2 to -1000,
// then 8 random hex characters.
func suffix(i int) string {
	switch {
	case i == 1:
		return ""
	case i <= 1000:
		return fmt.Sprintf("-%d", i)
	}
	return "-" + random(4)
}

// Discard removes the temporary file (a saved image keeps its own name)
// and closes the inbox. A second call does nothing.
func (rc *Received) Discard() {
	if rc.root == nil {
		return
	}
	if rc.temp != "" {
		_ = rc.root.Remove(rc.temp)
		rc.temp = ""
	}
	_ = rc.root.Close()
	rc.root = nil
}

// sweep removes the temporary files a crashed upload left, once they are
// older than staleAfter: a newer one may be an upload under way.
func sweep(root *os.Root) {
	entries, err := fsroot.ReadDir(root, ".")
	if err != nil {
		return
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), tempPrefix) {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > staleAfter {
			_ = root.Remove(e.Name())
		}
	}
}

// Clean is a dropped file's name as the inbox saves it, without its
// extension (which comes from the content): only its last part, every
// character outside A–Z a–z 0–9 . _ - made a -, at most 100 characters,
// repeated - collapsed and . or - trimmed at both ends, so it is never
// hidden; "image" when nothing is left.
func Clean(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimSuffix(name, filepath.Ext(name))
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	name = b.String()
	if len(name) > 100 {
		name = name[:100] // ASCII only by now
	}
	for strings.Contains(name, "--") {
		name = strings.ReplaceAll(name, "--", "-")
	}
	if name = strings.Trim(name, ".-"); name == "" {
		return "image"
	}
	return name
}

// random is n random bytes, in hex.
func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

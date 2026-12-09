package inbox

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 9, 14, 32, 5, 0, time.Local)

// picture is a small image with every pixel different.
func picture() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for x := range 16 {
		for y := range 16 {
			img.Set(x, y, color.RGBA{uint8(x * 16), uint8(y * 16), uint8(x * y), 255})
		}
	}
	return img
}

func encoded(t *testing.T, encode func(io.Writer, image.Image) error) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := encode(&b, picture()); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func pngBytes(t *testing.T) []byte { return encoded(t, png.Encode) }
func jpegBytes(t *testing.T) []byte {
	return encoded(t, func(w io.Writer, m image.Image) error { return jpeg.Encode(w, m, nil) })
}
func gifBytes(t *testing.T) []byte {
	return encoded(t, func(w io.Writer, m image.Image) error { return gif.Encode(w, m, nil) })
}

// webpBytes is a WebP file of the given chunks, each [fourcc, data].
func webpBytes(chunks ...[2]string) []byte {
	var body bytes.Buffer
	body.WriteString("WEBP")
	for _, c := range chunks {
		body.WriteString(c[0])
		binary.Write(&body, binary.LittleEndian, uint32(len(c[1])))
		body.WriteString(c[1])
		if len(c[1])%2 == 1 {
			body.WriteByte(0)
		}
	}
	var out bytes.Buffer
	out.WriteString("RIFF")
	binary.Write(&out, binary.LittleEndian, uint32(body.Len()))
	out.Write(body.Bytes())
	return out.Bytes()
}

const svg = `<?xml version="1.0"?><!-- a drawing --><svg xmlns="http://www.w3.org/2000/svg"><metadata>made by me</metadata><rect/></svg>`

// save receives data and saves it as name.
func save(t *testing.T, dir string, data []byte, name string, paste bool) (Image, error) {
	t.Helper()
	rc, err := Receive(dir, bytes.NewReader(data))
	if err != nil {
		return Image{}, err
	}
	defer rc.Discard()
	defer rc.Discard() // twice: the second does nothing
	return rc.Save(name, paste, now)
}

func files(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// Each type is taken by its content, whatever its name says, and saved with
// the extension the content gives; anything else is refused, leaving
// nothing behind.
func TestTypeByContent(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		name string
		data []byte
		want string
	}{
		{"shot.png", jpegBytes(t), "shot.jpg"},
		{"shot.jpg", pngBytes(t), "shot.png"},
		{"anim.png", gifBytes(t), "anim.gif"},
		{"photo", webpBytes([2]string{"VP8L", "pixels"}), "photo.webp"},
		{"drawing.png", []byte(svg), "drawing.svg"},
	} {
		got, err := save(t, dir, c.data, c.name, false)
		if err != nil || got.Name != c.want || got.Path != filepath.Join(dir, c.want) {
			t.Errorf("%s: %+v %v, want %s", c.name, got, err, c.want)
		}
	}
	for name, data := range map[string][]byte{
		"doc.pdf":     []byte("%PDF-1.7\n..."),
		"fake.png":    []byte("just text, named .png"),
		"feed.svg":    []byte(`<?xml version="1.0"?><rss><svg/></rss>`),
		"broken.svg":  []byte(`<svg><rect></svg>`),
		"latin1.svg":  []byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><svg>\xe9</svg>"),
		"empty.png":   {},
		"cut.png":     pngBytes(t)[:40],
		"cut.webp":    webpBytes([2]string{"VP8L", "pixels"})[:20],
		"badjpeg.jpg": {0xFF, 0xD8, 0xFF, 0x00},
	} {
		if _, err := save(t, dir, data, name, false); !errors.Is(err, ErrNotAnImage) {
			t.Errorf("%s: %v, want ErrNotAnImage", name, err)
		}
	}
	if got := files(t, dir); len(got) != 5 {
		t.Errorf("the inbox holds %q: only the five images", got)
	}
}

// 5 MB is taken; one byte more is refused without reading the rest.
func TestTheSizeLimit(t *testing.T) {
	dir := t.TempDir()
	gif := gifBytes(t)
	exact := append(gif, make([]byte, MaxImage-len(gif))...) // trailing bytes: still a GIF
	if _, err := save(t, dir, exact, "big.gif", false); err != nil {
		t.Errorf("exactly 5 MB: %v", err)
	}
	endless := io.MultiReader(bytes.NewReader(gif), zeros{})
	if _, err := Receive(dir, endless); !errors.Is(err, ErrTooLarge) {
		t.Errorf("over 5 MB: %v", err)
	}
	if got := files(t, dir); len(got) != 1 {
		t.Errorf("the inbox holds %q", got)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// A reading error (the client went away) is returned as it is, nothing kept.
func TestAReadErrorKeepsNothing(t *testing.T) {
	dir := t.TempDir()
	cut := errors.New("cut")
	if _, err := Receive(dir, io.MultiReader(bytes.NewReader(pngBytes(t)), failing{cut})); !errors.Is(err, cut) {
		t.Errorf("%v", err)
	}
	if got := files(t, dir); len(got) != 0 {
		t.Errorf("left %q", got)
	}
}

type failing struct{ err error }

func (f failing) Read([]byte) (int, error) { return 0, f.err }

func TestClean(t *testing.T) {
	long := strings.Repeat("a", 99) + ".b" + strings.Repeat("c", 200) + ".png" // the cut ends in "."
	for in, want := range map[string]string{
		"../../x.png":            "x",
		".hidden.png":            "hidden",
		`a\b.png`:                "b",
		"Screen Shot 10.04.png":  "Screen-Shot-10.04",
		"bad\x1b[201~\nname.png": "bad-201-name",
		long:                     strings.Repeat("a", 99),
		"日本.png":                 "image",
		"...":                    "image",
		"":                       "image",
		"--a--b--.jpeg":          "a-b",
	} {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

// A paste is named by the local time; a second in the same second, or a
// drop of a taken name, gets -2. A paste with no name is saved too.
func TestNames(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		name  string
		paste bool
		want  string
	}{
		{"image.png", true, "pasted-2026-12-09-143205.png"},
		{"", true, "pasted-2026-12-09-143205-2.png"},
		{"shot.png", false, "shot.png"},
		{"shot.png", false, "shot-2.png"},
		{"", false, "image.png"},
	} {
		if got, err := save(t, dir, pngBytes(t), c.name, c.paste); err != nil || got.Name != c.want {
			t.Errorf("%q (paste %v): %+v %v, want %s", c.name, c.paste, got, err, c.want)
		}
	}
}

// After -1000, the name gets 8 random hex characters.
func TestTheNameLoopEnds(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.png"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 2; i <= 1000; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("x-%d.png", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := save(t, dir, pngBytes(t), "x.png", false)
	if err != nil || len(got.Name) != len("x-01234567.png") || !strings.HasPrefix(got.Name, "x-") {
		t.Errorf("%+v %v", got, err)
	}
}

// Two uploads of the same name at once take different names: neither
// overwrites the other.
func TestUploadsAtOnceNeverShareAName(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	names := make([]string, 8)
	for i := range names {
		wg.Go(func() {
			got, err := save(t, dir, pngBytes(t), "same.png", false)
			if err != nil {
				t.Error(err)
			}
			names[i] = got.Name
		})
	}
	wg.Wait()
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			t.Errorf("%s saved twice", n)
		}
		seen[n] = true
	}
}

// An upload removes the temporary files a crash left over an hour ago, and
// keeps a newer one, which may be an upload under way.
func TestLeftoversAreSwept(t *testing.T) {
	dir := t.TempDir()
	old, recent := filepath.Join(dir, ".upload-old"), filepath.Join(dir, ".upload-recent")
	for _, p := range []string{old, recent} {
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(old, time.Now(), time.Now().Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := save(t, dir, pngBytes(t), "a.png", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the old leftover stayed: %v", err)
	}
	if _, err := os.Stat(recent); err != nil {
		t.Errorf("the recent one went: %v", err)
	}
}

// Saved files are 0644, whatever the umask.
func TestSavedFilesAreReadable(t *testing.T) {
	dir := t.TempDir()
	got, err := save(t, dir, pngBytes(t), "a.png", false)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(got.Path); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("%v %v", info.Mode(), err)
	}
}

// pngChunk is one PNG chunk with its CRC.
func pngChunk(kind, data string) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.BigEndian, uint32(len(data)))
	b.WriteString(kind + data)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE([]byte(kind+data)))
	return b.Bytes()
}

const gps = "GPS 41.38N 2.17E"

// Metadata goes, the pixels stay byte for byte: a JPEG's EXIF (APP1), a
// PNG's eXIf and tEXt, a WebP's EXIF and XMP (with their VP8X flags). A GIF
// and an SVG are saved as sent.
func TestMetadataIsStripped(t *testing.T) {
	dir := t.TempDir()
	read := func(img Image) []byte {
		data, err := os.ReadFile(img.Path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	j := jpegBytes(t)
	exif := append([]byte{0xFF, 0xE1, 0, byte(2 + len("Exif\x00\x00"+gps))}, "Exif\x00\x00"+gps...)
	withExif := append(append(append([]byte{}, j[:2]...), exif...), j[2:]...)
	got, err := save(t, dir, withExif, "photo.jpg", false)
	if err != nil {
		t.Fatal(err)
	}
	if data := read(got); bytes.Contains(data, []byte(gps)) || !bytes.Equal(data, j) {
		t.Errorf("JPEG: kept the EXIF, or changed other bytes")
	}

	p := pngBytes(t)
	withText := append(append(append(append([]byte{}, p[:33]...), pngChunk("eXIf", gps)...), pngChunk("tEXt", "Comment\x00"+gps)...), p[33:]...)
	if got, err = save(t, dir, withText, "shot.png", false); err != nil {
		t.Fatal(err)
	}
	if data := read(got); bytes.Contains(data, []byte(gps)) || !bytes.Equal(data, p) {
		t.Errorf("PNG: kept the metadata, or changed other bytes")
	}

	vp8x := string([]byte{0x2C, 0, 0, 0, 15, 0, 0, 15, 0, 0}) // flags: ICC, EXIF, XMP; 16×16
	webp := webpBytes([2]string{"VP8X", vp8x}, [2]string{"VP8L", "pixels!"}, [2]string{"EXIF", gps}, [2]string{"XMP ", "<x:xmpmeta>" + gps + "</x:xmpmeta>"})
	if got, err = save(t, dir, webp, "photo.webp", false); err != nil {
		t.Fatal(err)
	}
	want := webpBytes([2]string{"VP8X", string([]byte{0x20, 0, 0, 0, 15, 0, 0, 15, 0, 0})}, [2]string{"VP8L", "pixels!"})
	if data := read(got); !bytes.Equal(data, want) {
		t.Errorf("WebP:\n%q\nwant\n%q", data, want)
	}

	for name, data := range map[string][]byte{"anim.gif": gifBytes(t), "drawing.svg": []byte(svg)} {
		if got, err = save(t, dir, data, name, false); err != nil || !bytes.Equal(read(got), data) {
			t.Errorf("%s: changed, %v", name, err)
		}
	}
}

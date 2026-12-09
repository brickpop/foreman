package inbox

import (
	"bytes"
	"os"
	"testing"
)

// Whatever follows a JPEG's image data goes (Audy). A Motion Photo
// (Pixel PXL_*.MP.jpg, Samsung) appends an MP4, with its own location and
// sound, after the JPEG's EOI; MPF photos append a second JPEG with its own
// APP1. Neither may reach the agents.
func TestJPEGDropsWhatFollowsTheImage(t *testing.T) {
	secret := []byte("\xa9xyz+41.3851+002.1734/")
	trailer := append([]byte("\xff\xd8\xff\xe1\x00\x1eExif\x00\x00GPSLatitude 41.3851N\xff\xd9"), secret...)
	dir := t.TempDir()
	saved, err := save(t, dir, append(jpegBytes(t), trailer...), "photo.jpg", false)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(saved.Path)
	if bytes.Contains(got, secret) || bytes.Contains(got, []byte("GPSLatitude")) {
		t.Fatalf("metadata after the image data survived: %q", got[len(jpegBytes(t)):])
	}
}

// APP13 (Photoshop IPTC: creator, city, caption) and COM segments go too
// (Audy): a JPEG keeps only what decoding and colour need.
func TestJPEGDropsIPTCAndComments(t *testing.T) {
	j := jpegBytes(t)
	app13 := []byte("\xff\xed\x00\x1ePhotoshop 3.0\x00City Barcelona")
	com := []byte("\xff\xfe\x00\x10Some's iPhone!")
	in := append(append(append([]byte{}, j[:2]...), append(app13, com...)...), j[2:]...)
	dir := t.TempDir()
	saved, err := save(t, dir, in, "photo.jpg", false)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(saved.Path)
	if bytes.Contains(got, []byte("Barcelona")) || bytes.Contains(got, []byte("iPhone")) {
		t.Fatal("APP13 or COM metadata survived")
	}
}

// What decoding and colour need stays byte for byte: every scan of a
// progressive JPEG, with its restart markers and stuffed bytes, and an ICC
// profile in APP2. An MPF index in APP2 goes, and so do fill bytes, which
// are only padding.
func TestJPEGKeepsEveryScanAndItsColour(t *testing.T) {
	j := jpegBytes(t)
	body := j[2 : len(j)-2] // between SOI and EOI
	icc := []byte("\xff\xe2\x00\x13ICC_PROFILE\x00\x01\x01rgb")
	mpf := []byte("\xff\xe2\x00\x0aMPF\x00II*\x00")
	scan := []byte("\xff\xda\x00\x08\x01\x01\x00\x00\x3f\x00" + "\x12\xff\x00\x34\xff\xd3\x56\xff\xff\xff\xd4\x78")
	in := bytes.Join([][]byte{j[:2], icc, mpf, body, scan, []byte("\xff\xd9")}, nil)
	want := bytes.Join([][]byte{j[:2], icc, body, scan[:len(scan)-5], []byte("\xff\xd4\x78\xff\xd9")}, nil)
	saved, err := save(t, t.TempDir(), in, "progressive.jpg", false)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(saved.Path); !bytes.Equal(got, want) {
		t.Errorf("got\n%q\nwant\n%q", got[len(got)-40:], want[len(want)-40:])
	}
}

// A PNG keeps its colour and size chunks, and loses its time and its
// content credentials (caBX, the creator's identity).
func TestPNGKeepsOnlyWhatShowsIt(t *testing.T) {
	p := pngBytes(t)
	head, rest := p[:33], p[33:]
	kept := append(pngChunk("iCCP", "sRGB\x00\x00x"), pngChunk("pHYs", "\x00\x00\x0b\x13\x00\x00\x0b\x13\x01")...)
	gone := append(pngChunk("tIME", "\x07\xea\x0c\x09\x0e\x20\x05"), pngChunk("caBX", "creator: "+gps)...)
	saved, err := save(t, t.TempDir(), bytes.Join([][]byte{head, kept, gone, rest}, nil), "shot.png", false)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(saved.Path); !bytes.Equal(got, bytes.Join([][]byte{head, kept, rest}, nil)) {
		t.Errorf("kept or dropped the wrong chunks: %q", got)
	}
}

// A WebP keeps its image, alpha and colour profile, and loses any chunk it
// doesn't need to show it.
func TestWebPKeepsOnlyWhatShowsIt(t *testing.T) {
	vp8x := string([]byte{0x30, 0, 0, 0, 15, 0, 0, 15, 0, 0}) // ICC, alpha
	in := webpBytes([2]string{"VP8X", vp8x}, [2]string{"ICCP", "profile"}, [2]string{"ALPH", "a"}, [2]string{"VP8L", "pixels"}, [2]string{"XYZW", gps})
	want := webpBytes([2]string{"VP8X", vp8x}, [2]string{"ICCP", "profile"}, [2]string{"ALPH", "a"}, [2]string{"VP8L", "pixels"})
	saved, err := save(t, t.TempDir(), in, "photo.webp", false)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(saved.Path); !bytes.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

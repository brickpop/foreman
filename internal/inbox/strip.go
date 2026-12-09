package inbox

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"slices"
)

// A stripper copies an image of size bytes from src to dst with only the
// blocks it needs to show it (its pixels, colour, transparency, animation),
// each as it was: no decoding, no re-encoding. Every other block goes: a
// photo's location, its device, its time, its author, a comment.
// An image whose blocks don't add up is ErrNotAnImage.
type stripper func(src io.ReaderAt, size int64, dst io.Writer) error

var strippers = map[string]stripper{"jpg": stripJPEG, "png": stripPNG, "webp": stripWebP}

// broken is the refusal of an image whose blocks don't add up.
func broken(what string) error { return fmt.Errorf("%w: %s", ErrNotAnImage, what) }

// stripJPEG keeps only the segments decoding and colour need (jpegKept),
// every scan's image data included, and stops at EOI: what follows it, such
// as a Motion Photo's video or an MPF photo's second JPEG, goes too.
func stripJPEG(src io.ReaderAt, size int64, dst io.Writer) error {
	in := bufio.NewReader(io.NewSectionReader(src, 0, size))
	out := bufio.NewWriter(dst)
	var soi [2]byte
	if _, err := io.ReadFull(in, soi[:]); err != nil || soi != [2]byte{0xFF, 0xD8} {
		return broken("no start of image")
	}
	out.Write(soi[:])
	marker, err := jpegMarker(in)
	for err == nil {
		if marker == 0xD9 { // EOI: nothing after it is kept
			out.Write([]byte{0xFF, 0xD9})
			return out.Flush()
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) { // TEM, RSTn: no length
			out.Write([]byte{0xFF, marker})
			marker, err = jpegMarker(in)
			continue
		}
		var length [2]byte
		if _, err := io.ReadFull(in, length[:]); err != nil {
			return broken("a segment cut short")
		}
		n := int(binary.BigEndian.Uint16(length[:]))
		if n < 2 {
			return broken("a segment's length")
		}
		data := make([]byte, n-2)
		if _, err := io.ReadFull(in, data); err != nil {
			return broken("a segment cut short")
		}
		if jpegKept(marker, data) {
			out.Write([]byte{0xFF, marker})
			out.Write(length[:])
			out.Write(data)
		}
		if marker == 0xDA { // SOS: its image data runs to the next marker
			marker, err = jpegScan(in, out)
		} else {
			marker, err = jpegMarker(in)
		}
	}
	return err
}

// jpegKept says whether a segment stays: APP0 (JFIF), APP2 when it is an
// ICC colour profile, APP14 (Adobe's colour transform), and those that
// decode the image (SOFn, DHT, DAC, DQT, DRI, DNL, SOS). Everything else
// goes: EXIF and XMP (APP1), IPTC (APP13), MPF, comments.
func jpegKept(marker byte, data []byte) bool {
	switch {
	case marker == 0xE0, marker == 0xEE:
		return true
	case marker == 0xE2:
		return bytes.HasPrefix(data, []byte("ICC_PROFILE\x00"))
	case marker >= 0xC0 && marker <= 0xCF, marker >= 0xDA && marker <= 0xDD:
		return true
	}
	return false
}

// jpegMarker reads the next marker: 0xFF, any fill bytes, then its code.
func jpegMarker(in *bufio.Reader) (byte, error) {
	b, err := in.ReadByte()
	if err != nil || b != 0xFF {
		return 0, broken("a marker expected")
	}
	for {
		if b, err = in.ReadByte(); err != nil {
			return 0, broken("a marker cut short")
		}
		if b != 0xFF {
			return b, nil
		}
	}
}

// jpegScan copies a scan's image data up to the next marker, which it
// returns: a stuffed FF 00 and the restart markers (RSTn) are data.
func jpegScan(in *bufio.Reader, out *bufio.Writer) (byte, error) {
	for {
		b, err := in.ReadByte()
		if err != nil {
			return 0, broken("image data cut short")
		}
		if b != 0xFF {
			out.WriteByte(b)
			continue
		}
		next, err := in.ReadByte()
		for err == nil && next == 0xFF { // fill bytes before a marker
			next, err = in.ReadByte()
		}
		if err != nil {
			return 0, broken("image data cut short")
		}
		if next != 0x00 && (next < 0xD0 || next > 0xD7) {
			return next, nil
		}
		out.Write([]byte{0xFF, next})
	}
}

// pngKept are the PNG chunks that stay: the critical ones, and those that
// colour, transparency or animation need. The rest goes: text (tEXt, iTXt,
// zTXt), EXIF (eXIf), time (tIME), content credentials (caBX).
var pngKept = []string{"IHDR", "PLTE", "IDAT", "IEND", "tRNS", "gAMA", "cHRM", "sRGB", "iCCP", "cICP", "mDCV", "cLLI", "sBIT", "pHYs", "bKGD", "acTL", "fcTL", "fdAT"}

// stripPNG keeps only pngKept's chunks, and nothing after IEND.
func stripPNG(src io.ReaderAt, size int64, dst io.Writer) error {
	out := bufio.NewWriter(dst)
	const sig = 8
	if _, err := io.Copy(out, io.NewSectionReader(src, 0, sig)); err != nil {
		return err
	}
	for at := int64(sig); ; {
		var head [8]byte
		if _, err := src.ReadAt(head[:], at); err != nil {
			return broken("a chunk cut short")
		}
		n := int64(binary.BigEndian.Uint32(head[:4]))
		kind := string(head[4:])
		whole := 8 + n + 4 // length and type, data, CRC
		if at+whole > size {
			return broken("a chunk cut short")
		}
		if slices.Contains(pngKept, kind) {
			if _, err := io.Copy(out, io.NewSectionReader(src, at, whole)); err != nil {
				return err
			}
		}
		at += whole
		if kind == "IEND" {
			return out.Flush()
		}
	}
}

// webpKept are the WebP chunks that stay: the image, its alpha, its
// animation and its colour profile. The rest goes: EXIF, XMP and any other.
var webpKept = []string{"VP8 ", "VP8L", "VP8X", "ALPH", "ANIM", "ANMF", "ICCP"}

// webpMetaFlags are the VP8X flags that announce EXIF and XMP chunks.
const webpMetaFlags = 0x08 | 0x04 // EXIF, XMP

// stripWebP keeps only webpKept's chunks, clears the VP8X flags of EXIF
// and XMP, and writes the RIFF size the file has after.
func stripWebP(src io.ReaderAt, size int64, dst io.Writer) error {
	type chunk struct {
		at, whole int64
		kind      string
	}
	var kept []chunk
	riff := int64(4) // "WEBP"
	for at := int64(12); at < size; {
		var head [8]byte
		if _, err := src.ReadAt(head[:], at); err != nil {
			return broken("a chunk cut short")
		}
		n := int64(binary.LittleEndian.Uint32(head[4:]))
		whole := 8 + n + n%2 // header, data, padding to an even size
		if at+whole > size {
			return broken("a chunk cut short")
		}
		if kind := string(head[:4]); slices.Contains(webpKept, kind) {
			kept = append(kept, chunk{at, whole, kind})
			riff += whole
		}
		at += whole
	}
	out := bufio.NewWriter(dst)
	header := []byte("RIFF\x00\x00\x00\x00WEBP")
	binary.LittleEndian.PutUint32(header[4:], uint32(riff))
	out.Write(header)
	for _, c := range kept {
		if c.kind == "VP8X" && c.whole > 8 {
			var flags [9]byte // its header, then its flags
			if _, err := src.ReadAt(flags[:], c.at); err != nil {
				return err
			}
			flags[8] &^= webpMetaFlags
			out.Write(flags[:])
			if _, err := io.Copy(out, io.NewSectionReader(src, c.at+9, c.whole-9)); err != nil {
				return err
			}
			continue
		}
		if _, err := io.Copy(out, io.NewSectionReader(src, c.at, c.whole)); err != nil {
			return err
		}
	}
	return out.Flush()
}

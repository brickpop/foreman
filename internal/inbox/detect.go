package inbox

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
)

// detect is the image's extension, by its content alone: png, jpg, gif,
// webp or svg; else ErrNotAnImage. size is how many bytes r holds.
func detect(r io.ReaderAt, size int64) (string, error) {
	head := make([]byte, 12)
	n, _ := r.ReadAt(head, 0)
	head = head[:n]
	switch {
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return "png", nil
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return "jpg", nil
	case bytes.HasPrefix(head, []byte("GIF87a")), bytes.HasPrefix(head, []byte("GIF89a")):
		return "gif", nil
	case len(head) == 12 && string(head[:4]) == "RIFF" && string(head[8:]) == "WEBP":
		return "webp", nil
	case isSVG(io.NewSectionReader(r, 0, size)):
		return "svg", nil
	}
	return "", ErrNotAnImage
}

// isSVG says whether r is well-formed UTF-8 XML whose first element is svg.
// encoding/xml resolves no external entity, and refuses another encoding.
func isSVG(r io.Reader) bool {
	d := xml.NewDecoder(bufio.NewReader(r))
	first := ""
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return first == "svg"
		}
		if err != nil {
			return false
		}
		if start, ok := tok.(xml.StartElement); ok && first == "" {
			if first = start.Name.Local; first != "svg" {
				return false
			}
		}
	}
}

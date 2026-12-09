package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/access"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/inbox"
)

// part is one part of an upload's form: a field (no file name) or a file.
type part struct {
	field, file, body string
	isFile            bool
}

func field(name, value string) part { return part{field: name, body: value} }
func file(name, body string) part   { return part{field: "file", file: name, body: body, isFile: true} }

// upload is a multipart request to the inbox route of project.
func upload(project string, parts ...part) *http.Request {
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	for _, p := range parts {
		var w io.Writer
		if p.isFile {
			w, _ = m.CreateFormFile(p.field, p.file)
		} else {
			w, _ = m.CreateFormField(p.field)
		}
		io.WriteString(w, p.body)
	}
	m.Close()
	r := httptest.NewRequest("POST", "/api/projects/"+project+"/inbox", &b)
	r.Header.Set("Content-Type", m.FormDataContentType())
	return r
}

func pngImage(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func inboxServer(t *testing.T) (http.Handler, string) {
	files := t.TempDir()
	mux := http.NewServeMux()
	inboxRoutes(mux, fakeConfig{projects: []home.Project{{ID: "ledger", Files: files}}})
	return mux, filepath.Join(files, home.FilesInbox)
}

// A drop is saved under its cleaned name, a paste under the time; the answer
// names the file and its path, the one agents see.
func TestUploadSavesOneImage(t *testing.T) {
	h, dir := inboxServer(t)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, upload("ledger", field("source", "drop"), file("My Shot.png", pngImage(t))))
	var got struct{ Files []inbox.Image }
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusCreated || len(got.Files) != 1 ||
		got.Files[0] != (inbox.Image{Name: "My-Shot.png", Path: filepath.Join(dir, "My-Shot.png")}) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, upload("ledger", field("source", "paste"), file("", pngImage(t))))
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"name":"pasted-`) {
		t.Errorf("a paste with no name: %d %s", w.Code, w.Body)
	}
}

// Each refusal is the contract's code and sentence, and saves nothing.
func TestUploadRefusals(t *testing.T) {
	h, dir := inboxServer(t)
	img := pngImage(t)
	big := img + strings.Repeat("x", inbox.MaxImage-len(img)+1)
	plain := func(body, contentType string) *http.Request {
		r := httptest.NewRequest("POST", "/api/projects/ledger/inbox", strings.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		return r
	}
	for _, c := range []struct {
		name   string
		r      *http.Request
		status int
		code   string
		text   string
	}{
		{"not an image", upload("ledger", field("source", "drop"), file("notes.png", "just text")), 400, "NOT_AN_IMAGE", "notes.png isn't a PNG, JPEG, GIF, WebP or SVG image."},
		{"a nameless dropped non-image", upload("ledger", field("source", "drop"), file("", "%PDF-1.7")), 400, "NOT_AN_IMAGE", "The dropped file isn't a PNG, JPEG, GIF, WebP or SVG image."},
		{"a pasted non-image", upload("ledger", field("source", "paste"), file("image.png", "%PDF-1.7")), 400, "NOT_AN_IMAGE", "The pasted file isn't a PNG, JPEG, GIF, WebP or SVG image."},
		{"one byte over", upload("ledger", field("source", "drop"), file("big.png", big[:inbox.MaxImage+1])), 413, "TOO_LARGE", "big.png is too big: the limit is 5 MB per image."},
		{"a body over the cap", upload("ledger", field("source", "drop"), file("huge.png", big+strings.Repeat("x", 70<<10))), 413, "TOO_LARGE", "The image is too big: the limit is 5 MB per image."},
		{"two images", upload("ledger", field("source", "drop"), file("a.png", img), file("b.png", img)), 400, "TOO_MANY", "You can add one image at a time."},
		{"no source", upload("ledger", file("a.png", img)), 400, "INVALID", "Send the image as a drop or a paste."},
		{"a wrong source", upload("ledger", field("source", "upload"), file("a.png", img)), 400, "INVALID", "Send the image as a drop or a paste."},
		{"no file", upload("ledger", field("source", "drop")), 400, "INVALID", "Send the image as a drop or a paste."},
		{"another part after", upload("ledger", field("source", "drop"), file("a.png", img), field("x", "y")), 400, "INVALID", "Send the image as a drop or a paste."},
		{"not multipart", plain(`{"file":"x"}`, "application/json"), 400, "INVALID", "Send the image as a drop or a paste."},
		{"a broken form", plain("--b\r\nContent-Disposition: form-data; name=\"source\"\r\n\r\ndrop\r\n--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.png\"\r\n\r\n"+img, "multipart/form-data; boundary=b"), 400, "INVALID", "Send the image as a drop or a paste."},
		{"no such project", upload("nope", field("source", "drop"), file("a.png", img)), 404, "NOT_FOUND", ""},
		{"no length, over the cap before a name", unsized(upload("ledger", field("source", "drop"), file(strings.Repeat("a", inbox.MaxImage+70<<10)+".png", img))), 413, "TOO_LARGE", "The image is too big: the limit is 5 MB per image."},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, c.r)
		var got struct{ Code, Error string }
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		if w.Code != c.status || got.Code != c.code || (c.text != "" && got.Error != c.text) {
			t.Errorf("%s: %d %s", c.name, w.Code, w.Body)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("a refusal left files: %v", entries)
	}
}

// The route sits behind the access guard: a page on another site can't post
// an image, even with the cookie.
func TestUploadNeedsTheAccessGuard(t *testing.T) {
	files := t.TempDir()
	guard := access.NewTokenGuard("s3cret", access.LocalHosts("8888"), "8888")
	h := New(Options{Guard: guard, Home: fakeHome("/home/ceo/.foreman"), Config: fakeConfig{projects: []home.Project{{ID: "ledger", Files: files}}}, UI: builtUI})
	for origin, want := range map[string]int{"https://evil.example": http.StatusForbidden, "http://localhost:8888": http.StatusCreated} {
		r := upload("ledger", field("source", "drop"), file("a.png", pngImage(t)))
		r.Host = "localhost:8888"
		r.Header.Set("Origin", origin)
		r.Header.Set("Authorization", "Bearer s3cret")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("from %s: %d %s, want %d", origin, w.Code, w.Body, want)
		}
	}
}

// unsized is r sent with no length, as a chunked body is.
func unsized(r *http.Request) *http.Request {
	r.ContentLength = -1
	r.Body = io.NopCloser(io.MultiReader(r.Body))
	return r
}

package server

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"time"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/inbox"
)

// maxUploadBody caps an upload's whole body: one image and the form around it.
const maxUploadBody = inbox.MaxImage + 64<<10

// The upload's refusals, as the UI shows them (the contract's error table).
const (
	notSent    = "Send the image as a drop or a paste."
	tooMany    = "You can add one image at a time."
	notSaved   = "The image wasn't added: Foreman couldn't save it. Try again."
	notAnImage = "%s isn't a PNG, JPEG, GIF, WebP or SVG image."
)

// The refusals of an image too big, the limit taken from inbox.MaxImage.
var (
	imageLimit    = fmt.Sprintf("the limit is %d MB per image.", inbox.MaxImage>>20)
	tooLargeBody  = "The image is too big: " + imageLimit
	tooLargeImage = "%s is too big: " + imageLimit
)

// inboxRoutes serves POST /api/projects/{id}/inbox: one image the CEO drops
// or pastes, saved in the project's inbox, which its agents mount read-only.
// The form is a field source (drop or paste), then one part file. Nothing is
// saved on a refusal.
func inboxRoutes(mux *http.ServeMux, c Config) {
	mux.HandleFunc("POST /api/projects/{id}/inbox", func(w http.ResponseWriter, r *http.Request) {
		p, err := c.Project(r.PathValue("id"))
		if err != nil {
			writeProject(w, nil, err)
			return
		}
		// Over the cap by its length: refused before a byte is read. One
		// without a length is cut at the cap as it is read.
		if r.ContentLength > maxUploadBody {
			writeError(w, http.StatusRequestEntityTooLarge, "TOO_LARGE", tooLargeBody)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxUploadBody)
		form, err := r.MultipartReader()
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID", notSent)
			return
		}
		paste, ok := source(w, p.ID, form)
		if !ok {
			return
		}
		part, err := form.NextPart()
		if err != nil || part.FormName() != "file" {
			refuseRead(w, p.ID, err, notSent)
			return
		}
		shown := part.FileName()
		switch {
		case paste:
			shown = "The pasted file"
		case shown == "":
			shown = "The dropped file"
		}
		if err := p.MakeFiles(); err != nil {
			slog.Error("upload: making the inbox", "project", p.ID, "err", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL", notSaved)
			return
		}
		body := &reading{r: part}
		received, err := inbox.Receive(filepath.Join(p.Files, home.FilesInbox), body)
		switch {
		case errors.Is(err, inbox.ErrTooLarge):
			writeError(w, http.StatusRequestEntityTooLarge, "TOO_LARGE", fmt.Sprintf(tooLargeImage, shown))
			return
		case errors.Is(err, inbox.ErrNotAnImage):
			writeError(w, http.StatusBadRequest, "NOT_AN_IMAGE", fmt.Sprintf(notAnImage, shown))
			return
		case err != nil && body.err != nil: // the client's side
			refuseRead(w, p.ID, body.err, notSent)
			return
		case err != nil:
			refuseRead(w, p.ID, err, notSaved)
			return
		}
		defer received.Discard()
		switch next, err := form.NextPart(); {
		case err == nil && next.FormName() == "file":
			writeError(w, http.StatusBadRequest, "TOO_MANY", tooMany)
			return
		case err == nil:
			writeError(w, http.StatusBadRequest, "INVALID", notSent)
			return
		case !errors.Is(err, io.EOF):
			refuseRead(w, p.ID, err, notSent)
			return
		}
		saved, err := received.Save(part.FileName(), paste, time.Now())
		if err != nil {
			slog.Error("upload: saving", "project", p.ID, "err", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL", notSaved)
			return
		}
		writeJSON(w, http.StatusCreated, map[string][]inbox.Image{"files": {saved}})
	})
}

// source reads the form's first part, the field source: whether the image
// is a paste (else a drop). It answers the refusal itself.
func source(w http.ResponseWriter, project string, form *multipart.Reader) (paste, ok bool) {
	part, err := form.NextPart()
	if err != nil || part.FormName() != "source" {
		refuseRead(w, project, err, notSent)
		return false, false
	}
	value, err := io.ReadAll(io.LimitReader(part, 16))
	if err != nil {
		refuseRead(w, project, err, notSent)
		return false, false
	}
	switch string(value) {
	case "drop":
		return false, true
	case "paste":
		return true, true
	}
	writeError(w, http.StatusBadRequest, "INVALID", notSent)
	return false, false
}

// refuseRead answers a failure to read the form: a body over the cap is
// TOO_LARGE, with no file name to give; anything else is why, a client bug
// (INVALID) or Foreman's (INTERNAL).
func refuseRead(w http.ResponseWriter, project string, err error, why string) {
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "TOO_LARGE", tooLargeBody)
	case why == notSaved:
		slog.Error("upload: receiving", "project", project, "err", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL", notSaved)
	default:
		writeError(w, http.StatusBadRequest, "INVALID", why)
	}
}

// reading keeps the error reading r gave, other than io.EOF: it tells a
// client that sent a broken form from a disk that failed.
type reading struct {
	r   io.Reader
	err error
}

func (rd *reading) Read(p []byte) (int, error) {
	n, err := rd.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		rd.err = err
	}
	return n, err
}

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/brickpop/foreman/internal/messaging"
	"github.com/brickpop/foreman/internal/store"
)

// Topics is what the Topics page needs of Messaging (implemented by
// messaging.Messenger). A topic of another project is store.ErrNotFound; a
// refusal is home's (home.ErrInvalid, ErrExists, with home.FieldError).
type Topics interface {
	ListTopics(ctx context.Context, project, deployment string) ([]messaging.Topic, error)
	TopicPosts(ctx context.Context, project string, topic int64, after *int64, before int64) (messaging.PostsPage, error)
	OpenTopic(ctx context.Context, project string, n messaging.NewTopic) (messaging.Topic, error)
	PostIn(ctx context.Context, project string, topic int64, n messaging.NewPost) (messaging.Post, error)
	MarkRead(ctx context.Context, project string, topic, upTo int64) error
	StopWaiting(ctx context.Context, project string, topic, post int64, instance string) (messaging.Post, error)
	DeleteTopic(ctx context.Context, project string, topic int64) error
}

// topicRoutes serve the Topics page: a project's topics, their posts, and
// the CEO's topics, posts, read position and tags it stops waiting on, and
// deleting a topic.
func topicRoutes(mux *http.ServeMux, t Topics) {
	mux.HandleFunc("GET /api/projects/{p}/topics", func(w http.ResponseWriter, r *http.Request) {
		list, err := t.ListTopics(r.Context(), r.PathValue("p"), r.URL.Query().Get("deployment"))
		writeTopics(w, http.StatusOK, list, err)
	})
	mux.HandleFunc("DELETE /api/projects/{p}/topics/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := topicID(w, r)
		if !ok {
			return
		}
		if err := t.DeleteTopic(r.Context(), r.PathValue("p"), id); err != nil {
			writeTopics(w, 0, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/projects/{p}/topics/{id}/posts", func(w http.ResponseWriter, r *http.Request) {
		id, ok := topicID(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		after, err1 := postID(q, "after", 0)
		before, err2 := postID(q, "before", 1)
		if err1 != nil || err2 != nil {
			writeError(w, http.StatusBadRequest, "INVALID", "After and before are the ids of posts.")
			return
		}
		var beforeID int64 // 0: left out
		if before != nil {
			beforeID = *before
		}
		page, err := t.TopicPosts(r.Context(), r.PathValue("p"), id, after, beforeID)
		writeTopics(w, http.StatusOK, page, err)
	})
	mux.HandleFunc("POST /api/projects/{p}/topics", func(w http.ResponseWriter, r *http.Request) {
		var n messaging.NewTopic
		if !readBody(w, r, &n, "expected {title or card}") {
			return
		}
		topic, err := t.OpenTopic(r.Context(), r.PathValue("p"), n)
		writeTopics(w, http.StatusCreated, topic, err)
	})
	mux.HandleFunc("POST /api/projects/{p}/topics/{id}/posts", func(w http.ResponseWriter, r *http.Request) {
		id, ok := topicID(w, r)
		var n messaging.NewPost
		if !ok || !readBody(w, r, &n, "expected {text, tags, back?}") {
			return
		}
		post, err := t.PostIn(r.Context(), r.PathValue("p"), id, n)
		writeTopics(w, http.StatusCreated, post, err)
	})
	mux.HandleFunc("POST /api/projects/{p}/topics/{id}/read", func(w http.ResponseWriter, r *http.Request) {
		id, ok := topicID(w, r)
		var n messaging.ReadUpTo
		if !ok || !readBody(w, r, &n, "expected {upTo}") {
			return
		}
		if err := t.MarkRead(r.Context(), r.PathValue("p"), id, n.UpTo); err != nil {
			writeTopics(w, 0, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/projects/{p}/topics/{id}/posts/{post}/stop-waiting", func(w http.ResponseWriter, r *http.Request) {
		id, ok := topicID(w, r)
		if !ok {
			return
		}
		post, err := strconv.ParseInt(r.PathValue("post"), 10, 64)
		if err != nil || post <= 0 {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "No such post")
			return
		}
		var n stopWaiting
		if !readBody(w, r, &n, "expected {instance}") {
			return
		}
		p, err := t.StopWaiting(r.Context(), r.PathValue("p"), id, post, n.Instance)
		writeTopics(w, http.StatusOK, p, err)
	})
}

// stopWaiting is the body of a stop-waiting request: the tag's agent.
type stopWaiting struct {
	Instance string `json:"instance"`
}

// topicID is the {id} of a topic route; a malformed one is a topic not
// found.
func topicID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No such topic")
		return 0, false
	}
	return id, true
}

// postID is the post id a query names as key: nil when it is left out, an
// error when it is empty, not a number or below least (after may be 0, before
// the first post; before is never 0).
func postID(q url.Values, key string, least int64) (*int64, error) {
	if !q.Has(key) {
		return nil, nil
	}
	id, err := strconv.ParseInt(q.Get(key), 10, 64)
	if err != nil {
		return nil, err
	}
	if id < least {
		return nil, fmt.Errorf("%s %d is below %d", key, id, least)
	}
	return &id, nil
}

// readBody decodes a request's JSON body into v: at most 64 KiB, enough for
// a post of 4,000 characters, each escaped in JSON as up to 12 bytes, and its tags.
func readBody(w http.ResponseWriter, r *http.Request, v any, expected string) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", expected)
		return false
	}
	return true
}

// writeTopics answers a topics request with v, or its refusal
// (writeRefused); 404 for a topic or project not found.
func writeTopics(w http.ResponseWriter, status int, v any, err error) {
	switch {
	case writeRefused(w, err):
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No such project or topic")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
	default:
		writeJSON(w, status, v)
	}
}

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/messaging"
	"github.com/brickpop/foreman/internal/store"
)

// fakeTopics records what each route asked for, and refuses with refuse.
type fakeTopics struct {
	asked  []string
	refuse error
}

func (f *fakeTopics) ask(s string) error {
	f.asked = append(f.asked, s)
	return f.refuse
}

func (f *fakeTopics) ListTopics(_ context.Context, project, deployment string) ([]messaging.Topic, error) {
	return []messaging.Topic{{ID: 1, Name: "led-44"}}, f.ask("list " + project + " " + deployment)
}

func (f *fakeTopics) TopicPosts(_ context.Context, project string, topic int64, after *int64, before int64) (messaging.PostsPage, error) {
	a := "-"
	if after != nil {
		a = itoa(*after)
	}
	return messaging.PostsPage{Posts: []messaging.Post{}}, f.ask(strings.Join([]string{"posts", project, itoa(topic), a, itoa(before)}, " "))
}

func (f *fakeTopics) OpenTopic(_ context.Context, project string, n messaging.NewTopic) (messaging.Topic, error) {
	return messaging.Topic{ID: 2, Name: "ceo:plan"}, f.ask("open " + project + " " + n.Title + n.Card)
}

func (f *fakeTopics) PostIn(_ context.Context, project string, topic int64, n messaging.NewPost) (messaging.Post, error) {
	return messaging.Post{ID: 9}, f.ask("post " + project + " " + itoa(topic) + " " + n.Text + " " + itoa(int64(n.Back)))
}

func (f *fakeTopics) MarkRead(_ context.Context, project string, topic, upTo int64) error {
	return f.ask("read " + project + " " + itoa(topic) + " " + itoa(upTo))
}

func (f *fakeTopics) StopWaiting(_ context.Context, project string, topic, post int64, instance string) (messaging.Post, error) {
	return messaging.Post{ID: post}, f.ask("stop " + project + " " + itoa(topic) + " " + itoa(post) + " " + instance)
}

func (f *fakeTopics) DeleteTopic(_ context.Context, project string, topic int64) error {
	return f.ask("delete " + project + " " + itoa(topic))
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func withTopics(t Topics) http.Handler {
	return New(Options{Guard: openGuard{}, Home: fakeHome("/home/ceo/.foreman"), Agents: &fakeAgents{}, Topics: t, UI: builtUI})
}

func TestTopicRoutes(t *testing.T) {
	f := &fakeTopics{}
	h := withTopics(f)
	for _, c := range []struct {
		method, path, body string
		status             int
		asked              string
	}{
		{"GET", "/api/projects/ledger/topics", "", http.StatusOK, "list ledger "},
		{"GET", "/api/projects/ledger/topics?deployment=orion@ledger", "", http.StatusOK, "list ledger orion@ledger"},
		{"GET", "/api/projects/ledger/topics/4/posts", "", http.StatusOK, "posts ledger 4 - 0"},
		{"GET", "/api/projects/ledger/topics/4/posts?after=7", "", http.StatusOK, "posts ledger 4 7 0"},
		{"GET", "/api/projects/ledger/topics/4/posts?after=0", "", http.StatusOK, "posts ledger 4 0 0"},
		{"GET", "/api/projects/ledger/topics/4/posts?before=7", "", http.StatusOK, "posts ledger 4 - 7"},
		{"POST", "/api/projects/ledger/topics", `{"title":"Plan"}`, http.StatusCreated, "open ledger Plan"},
		{"POST", "/api/projects/ledger/topics", `{"card":"cal"}`, http.StatusCreated, "open ledger cal"},
		{"POST", "/api/projects/ledger/topics/4/posts", `{"text":"Go","tags":["tove@ledger"],"back":2}`, http.StatusCreated, "post ledger 4 Go 2"},
		// The longest post, each character escaped as JSON's longest form.
		{"POST", "/api/projects/ledger/topics/4/posts", `{"text":"` + strings.Repeat(`\ud83d\ude00`, 4000) + `","tags":["tove@ledger"]}`, http.StatusCreated, "post ledger 4 " + strings.Repeat("😀", 4000) + " 0"},
		{"POST", "/api/projects/ledger/topics/4/read", `{"upTo":8}`, http.StatusNoContent, "read ledger 4 8"},
		{"POST", "/api/projects/ledger/topics/4/posts/9/stop-waiting", `{"instance":"tove@ledger"}`, http.StatusOK, "stop ledger 4 9 tove@ledger"},
		{"DELETE", "/api/projects/ledger/topics/4", "", http.StatusNoContent, "delete ledger 4"},
	} {
		f.asked = nil
		w := send(h, c.method, c.path, c.body)
		if w.Code != c.status || len(f.asked) != 1 || f.asked[0] != c.asked {
			t.Errorf("%s %s: %d %s, asked %q, want %d %q", c.method, c.path, w.Code, w.Body, f.asked, c.status, c.asked)
		}
	}
}

// What the routes refuse before asking Messaging: a topic id that is none,
// a page both after and before a post, a body that isn't JSON.
func TestTopicRoutesRefuseBadRequests(t *testing.T) {
	f := &fakeTopics{}
	h := withTopics(f)
	for _, c := range []struct {
		method, path, body string
		status             int
		code               string
	}{
		{"GET", "/api/projects/ledger/topics/x/posts", "", http.StatusNotFound, "NOT_FOUND"},
		{"GET", "/api/projects/ledger/topics/0/posts", "", http.StatusNotFound, "NOT_FOUND"},
		{"GET", "/api/projects/ledger/topics/4/posts?after=x", "", http.StatusBadRequest, "INVALID"},
		{"GET", "/api/projects/ledger/topics/4/posts?before=-3", "", http.StatusBadRequest, "INVALID"},
		{"GET", "/api/projects/ledger/topics/4/posts?before=0", "", http.StatusBadRequest, "INVALID"},
		{"GET", "/api/projects/ledger/topics/4/posts?after=-1", "", http.StatusBadRequest, "INVALID"},
		{"GET", "/api/projects/ledger/topics/4/posts?after=", "", http.StatusBadRequest, "INVALID"},
		{"GET", "/api/projects/ledger/topics/4/posts?before=", "", http.StatusBadRequest, "INVALID"},
		{"GET", "/api/projects/ledger/topics/4/posts?before=x", "", http.StatusBadRequest, "INVALID"},
		{"POST", "/api/projects/ledger/topics", `{"title":`, http.StatusBadRequest, "BAD_REQUEST"},
		{"POST", "/api/projects/ledger/topics/-1/posts", `{"text":"Go"}`, http.StatusNotFound, "NOT_FOUND"},
		{"POST", "/api/projects/ledger/topics/4/read", `nope`, http.StatusBadRequest, "BAD_REQUEST"},
		{"POST", "/api/projects/ledger/topics/4/posts/x/stop-waiting", `{"instance":"tove@ledger"}`, http.StatusNotFound, "NOT_FOUND"},
		{"POST", "/api/projects/ledger/topics/4/posts/0/stop-waiting", `{"instance":"tove@ledger"}`, http.StatusNotFound, "NOT_FOUND"},
		{"POST", "/api/projects/ledger/topics/x/posts/9/stop-waiting", `{"instance":"tove@ledger"}`, http.StatusNotFound, "NOT_FOUND"},
		{"POST", "/api/projects/ledger/topics/4/posts/9/stop-waiting", `nope`, http.StatusBadRequest, "BAD_REQUEST"},
		{"POST", "/api/projects/ledger/topics/4/posts", `{"text":"` + strings.Repeat("x", 1<<16) + `"}`, http.StatusBadRequest, "BAD_REQUEST"},
		{"GET", "/api/activity?deployment=atlas@ledger", "", http.StatusNotFound, "NOT_FOUND"},
		{"DELETE", "/api/projects/ledger/topics/x", "", http.StatusNotFound, "NOT_FOUND"},
	} {
		f.asked = nil
		w := send(h, c.method, c.path, c.body)
		var body map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != c.status || body["code"] != c.code || len(f.asked) != 0 {
			t.Errorf("%s %s: %d %v, asked %q", c.method, c.path, w.Code, body, f.asked)
		}
	}
}

// Messaging's refusals reach the UI as the API's errors, with the field at
// fault in details.
func TestTopicRefusals(t *testing.T) {
	for _, c := range []struct {
		refuse error
		status int
		code   string
		field  any
	}{
		{home.OnField("tags", home.Refuse(home.ErrInvalid, "Tag at least one agent.")), http.StatusBadRequest, "INVALID", "tags"},
		{home.OnField("title", home.Refuse(home.ErrExists, "A topic named ceo:plan exists already.")), http.StatusConflict, "EXISTS", "title"},
		{home.Refuse(home.ErrInvalid, "Give after or before, not both."), http.StatusBadRequest, "INVALID", nil},
		{store.ErrNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	} {
		h := withTopics(&fakeTopics{refuse: c.refuse})
		w := send(h, "POST", "/api/projects/ledger/topics/4/posts", `{"text":"Go","tags":["tove@ledger"]}`)
		var body struct {
			Error   string         `json:"error"`
			Code    string         `json:"code"`
			Details map[string]any `json:"details"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != c.status || body.Code != c.code || body.Details["field"] != c.field || body.Error == "" || strings.HasPrefix(body.Error, "invalid") || strings.HasPrefix(body.Error, "exists") {
			t.Errorf("%v: %d %+v", c.refuse, w.Code, body)
		}
		if c.field == nil && body.Details != nil {
			t.Errorf("%v: details %v, want none", c.refuse, body.Details)
		}
	}
}

// Deleting a topic that isn't the project's is a 404.
func TestDeletingAnUnknownTopic(t *testing.T) {
	w := send(withTopics(&fakeTopics{refuse: store.ErrNotFound}), "DELETE", "/api/projects/ledger/topics/4", "")
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "NOT_FOUND") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

// A topic's name taken: the 409 names the topic that has it, so the UI can
// offer to open it.
func TestATakenTopicNamesItsTopic(t *testing.T) {
	refuse := &messaging.TakenError{Err: home.OnField("card", home.Refuse(home.ErrExists, "The card cal has a topic already: write in it.")), Topic: 7}
	w := send(withTopics(&fakeTopics{refuse: refuse}), "POST", "/api/projects/ledger/topics", `{"card":"cal"}`)
	var body struct {
		Code    string         `json:"code"`
		Details map[string]any `json:"details"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != http.StatusConflict || body.Code != "EXISTS" || body.Details["field"] != "card" || body.Details["topic"] != float64(7) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	// Its topic gone meanwhile: the field alone.
	refuse.Topic = 0
	w = send(withTopics(&fakeTopics{refuse: refuse}), "POST", "/api/projects/ledger/topics", `{"card":"cal"}`)
	body.Details = nil
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if _, has := body.Details["topic"]; w.Code != http.StatusConflict || has || body.Details["field"] != "card" {
		t.Errorf("no topic: %d %s", w.Code, w.Body)
	}
}

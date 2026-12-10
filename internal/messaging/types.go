package messaging

// Draft is the instance.draft event's data: what the pane shows while
// messages wait on the CEO's draft in an agent's terminal, and then, once the
// line went out, until they are delivered.
type Draft struct {
	ID       string `json:"id"`
	Waiting  int    `json:"waiting"`  // 0: nothing waits (the notice goes away)
	OnDraft  bool   `json:"onDraft"`  // false: the draft went out, they wait for the agent's turn to end
	LeftMs   int64  `json:"leftMs"`   // the countdown
	Counting bool   `json:"counting"` // false while the CEO types, or paused
	Paused   bool   `json:"paused"`
}

// The topics API's shapes (wiki/product/models/team-message.md), which
// tygo turns into the UI's types. Times are RFC 3339 strings. Every text in
// them comes stripped of bidi and zero-width characters.

// Topic is one topic as GET /api/projects/{p}/topics lists it, and as
// creating one answers.
type Topic struct {
	ID           int64          `json:"id"`
	Name         string         `json:"name"`
	Kind         string         `json:"kind"`                   // card, free, dm, foreman
	Title        string         `json:"title,omitempty"`        // a free topic's
	CardPath     string         `json:"cardPath,omitempty"`     // a card topic's card, backlog/<slug>.md or backlog/archive/<slug>.md, looked up when read
	DeploymentID string         `json:"deploymentId,omitempty"` // a DM's
	Members      []string       `json:"members"`                // a DM's two instances; empty for the others
	Last         *TopicLast     `json:"last,omitempty"`         // its newest post; none while it has none
	ActiveAt     string         `json:"activeAt"`               // its newest post's time, else its creation: the list's order
	Unread       bool           `json:"unread"`                 // the CEO hasn't read its newest post
	ReadID       int64          `json:"readId"`                 // the newest post the CEO has read in it
	Posts        int            `json:"posts"`                  // how many posts it holds
	UnreadForCEO int            `json:"unreadForCeo"`           // its posts after readId that answer a tag the CEO wrote
	Waiting      []TopicWaiting `json:"waiting"`
}

// TopicLast is a topic's newest post, in short.
type TopicLast struct {
	Author string `json:"author"` // an instance, ceo or foreman
	Text   string `json:"text"`   // its first 120 characters, on one line
	At     string `json:"at"`
}

// TopicWaiting is a tag that waits for its agent's answer in the topic.
type TopicWaiting struct {
	Instance  string `json:"instance"`
	Since     string `json:"since"`
	MessageID int64  `json:"messageId"` // the post that tagged it
}

// Post is one post of a topic, as GET …/posts returns it, posting answers it,
// and topic.post carries it.
type Post struct {
	ID           int64     `json:"id"`
	TopicID      int64     `json:"topicId"`
	Author       string    `json:"author"`       // an instance, ceo or foreman
	AuthorKind   string    `json:"authorKind"`   // ceo, foreman, lead (of the author's own team) or member
	DeploymentID string    `json:"deploymentId"` // its author's team
	Kind         string    `json:"kind"`         // post, handoff, contribute, notice
	Text         string    `json:"text"`
	Back         int       `json:"back"` // how many earlier posts its readers need
	Branch       string    `json:"branch,omitempty"`
	WikiPath     string    `json:"wikiPath,omitempty"`
	RequestID    string    `json:"requestId,omitempty"` // the Inbox request it is about
	At           string    `json:"at"`
	Tags         []PostTag `json:"tags"`
	ForCEO       bool      `json:"forCeo"` // it answers a tag the CEO wrote
}

// PostTag is one agent a post reaches.
type PostTag struct {
	Instance   string `json:"instance"`
	Waits      bool   `json:"waits"` // waits for an answer; else it only delivers
	State      string `json:"state"` // queued, delivered, expired, failed, stopped (the CEO stopped waiting on it, or a newer post of its author waits instead)
	Reason     string `json:"reason,omitempty"`
	AnsweredBy int64  `json:"answeredBy,omitempty"` // the post that answered it
}

// PostsPage is at most 50 posts of a topic, oldest first: the newest, those
// after an id, or those just before one.
type PostsPage struct {
	Posts []Post `json:"posts"`
	Older bool   `json:"older"` // posts exist before the first one
	Newer bool   `json:"newer"` // posts exist after the last one
}

// NewTopic is the CEO opening a topic, with no post: exactly one of Title
// (a free topic, ceo:<slug of the title>) and Card (a card's slug). Its
// posts, the first one included, go through NewPost.
type NewTopic struct {
	Title string `json:"title,omitempty"`
	Card  string `json:"card,omitempty"`
}

// NewPost is the CEO's post in a topic.
type NewPost struct {
	Text string   `json:"text"`
	Tags []string `json:"tags"`
	Back int      `json:"back,omitempty"`
}

// ReadUpTo moves the CEO's read position in a topic forward.
type ReadUpTo struct {
	UpTo int64 `json:"upTo"`
}

// TopicPostEvent is the topic.post event's data: a post, as GET …/posts
// returns it, so the UI adds it without a fetch.
type TopicPostEvent struct {
	ProjectID string `json:"projectId"`
	TopicID   int64  `json:"topicId"`
	Post      Post   `json:"post"`
}

// TopicOpenedEvent is the topic.opened event's data: a topic the CEO opened,
// with no post yet (one opened by a post sends topic.post).
type TopicOpenedEvent struct {
	ProjectID string `json:"projectId"`
	TopicID   int64  `json:"topicId"`
}

// TopicDeletedEvent is the topic.deleted event's data: a topic gone, deleted
// by the CEO or on its own after 30 days with no post.
type TopicDeletedEvent struct {
	ProjectID string `json:"projectId"`
	TopicID   int64  `json:"topicId"`
}

// TopicReadEvent is the topic.read event's data.
type TopicReadEvent struct {
	ProjectID string `json:"projectId"`
	TopicID   int64  `json:"topicId"`
	ReadID    int64  `json:"readId"`
}

package messaging

// The limits of posts and reads (wiki/product/models/team-message.md#lengths).
// Nothing else defines them.
const (
	// MaxPost caps a post's text, an agent's or the CEO's, and a handoff's
	// summary, in characters: a post is a short outcome or proposal, and the
	// rest is linked (a wiki entry, a branch).
	MaxPost = 1000
	// MaxBack caps how many earlier posts a post's readers may need.
	MaxBack = 10
	// PagePosts and PageChars bound what one read returns; it always holds
	// at least one post.
	PagePosts = 20
	PageChars = 16000
	// PostsPerPage is how many posts a page of the Topics page's API holds.
	PostsPerPage = 50
	// MaxTopicTitle caps the title of a topic the CEO opens.
	MaxTopicTitle = 80
	// previewLength is how much of a post its delivery line quotes.
	previewLength = 120
	// maxTopics is how many topics topics() lists.
	maxTopics = 30
)

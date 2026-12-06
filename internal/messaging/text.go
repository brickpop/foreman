package messaging

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/brickpop/foreman/internal/home"
)

// clean is text as an agent sees it: every line break made \n, every other
// control character dropped (Ctrl-U, Esc and its sequences, C1 controls,
// DEL), and every format character (bidi controls, zero-width characters,
// the soft hyphen). A post is then never typed into a session as keys, and
// none of its lines reads as a line of the server's.
func clean(text string) string {
	var b strings.Builder
	text = strings.ReplaceAll(text, "\r\n", "\n")
	for _, r := range text {
		switch {
		case lineBreak(r):
			b.WriteRune('\n')
		case r == '\t':
			b.WriteRune(r)
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r):
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// lineBreak says whether r breaks a line, for some reader.
func lineBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', '\u0085', '\u2028', '\u2029':
		return true
	}
	return false
}

// HasControl says whether text holds a control character other than a line
// break (\n, \r, which clean makes \n) or a tab: refused when a post (or a
// summary, a title) is written.
func HasControl(text string) bool {
	for _, r := range text {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return true
		}
	}
	return false
}

// flat is text on one line, its runs of space made one.
func flat(text string) string { return strings.Join(strings.Fields(text), " ") }

// preview is how a delivery line quotes a post: clean, on one line, cut at
// previewLength characters, its double quotes made single so the quote can't
// end early. whole says the preview is exactly the post's text.
func preview(text string) (quote string, whole bool) {
	c := flat(clean(text))
	whole = c == text && utf8.RuneCountInString(c) <= previewLength && !strings.Contains(c, `"`)
	if utf8.RuneCountInString(c) > previewLength {
		c = string([]rune(c)[:previewLength]) + "..."
	}
	return strings.ReplaceAll(c, `"`, "'"), whole
}

// slugPattern is a card's or a free topic's slug: lowercase letters and
// digits, single hyphens between them.
var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// maxSlug caps a slug.
const maxSlug = 60

// validSlug says whether s is a slug.
func validSlug(s string) bool { return len(s) <= maxSlug && slugPattern.MatchString(s) }

// freeName is the name of the free topic opener opens with title: the
// opener's id (an agent's, or ceo), a colon, and the title as a slug.
// testdata/topic-names.json holds its cases, the UI's twin is tested against
// them too.
func freeName(opener, title string) string { return opener + ":" + SlugOf(title) }

// SlugOf is a title as a slug: Foreman's one slug rule (home.Slug), cut
// between words to fit maxSlug (inside a word only when it is the first);
// "note" when no letter or digit is left. A free topic's name and a
// contribution's draft file are named with it.
func SlugOf(title string) string {
	s := home.Slug(title)
	if len(s) > maxSlug {
		// home.Slug is ASCII alone: bytes are characters.
		s = s[:maxSlug+1]
		if i := strings.LastIndex(s, "-"); i > 0 {
			s = s[:i]
		} else {
			s = s[:maxSlug]
		}
	}
	return cmp.Or(s, "note")
}

// thousands is n as people read it, its thousands grouped: 1,000.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

package mdeditor

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/egoist/mygo/legacy/ui/markdown"
)

// followAnchor goes to the heading a link within the document names, as an
// item of a hand-written table of contents does: by the heading's ID, else by
// its slug as GitHub makes it, numbered where headings share one.
func followAnchor(doc *Document, state *editorState, link string) {
	name := strings.TrimPrefix(link, "#")
	if decoded, err := url.PathUnescape(name); err == nil {
		name = decoded
	}
	if name == "" {
		return
	}
	headings := state.objects.headings.Update(doc.Rich())
	found := -1
	text := doc.Text()
	i := 0
	for start := range text.Paragraphs() {
		if text.ParagraphStyleAt(start).ID == name {
			found = i
			break
		}
		i++
	}
	if found < 0 {
		seen := map[string]int{}
		for _, h := range headings {
			slug := markdown.Slug(h.Title)
			if n := seen[slug]; n > 0 {
				seen[slug]++
				slug += "-" + strconv.Itoa(n)
			} else {
				seen[slug] = 1
			}
			if slug == strings.ToLower(name) {
				found = h.Paragraph
				break
			}
		}
	}
	if found >= 0 {
		goToParagraph(doc, found)
		state.services.Invalidate()
	}
}

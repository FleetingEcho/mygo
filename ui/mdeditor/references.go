package mdeditor

import (
	"html"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/richtext"
)

// Reference is a file or a page a document names: an image, a video or a sound
// it shows, or a link.
type Reference struct {
	// URL is the address as the document gives it, "assets/a%20b.png", with
	// richtext.WikiLink's for one between double brackets.
	URL string
	// Shown says the document shows it, rather than links to it.
	Shown bool
}

var htmlSource = regexp.MustCompile(`(?i)(\s(src|href|poster)\s*=\s*)("[^"]*"|'[^']*')`)

// rewriteHTML gives the addresses in tags of HTML to fn, and returns the tags
// with what it returned.
func rewriteHTML(tags string, fn func(Reference) string) string {
	return htmlSource.ReplaceAllStringFunc(tags, func(attr string) string {
		m := htmlSource.FindStringSubmatch(attr)
		url := html.UnescapeString(m[3][1 : len(m[3])-1])
		now := fn(Reference{URL: url, Shown: !strings.EqualFold(m[2], "href")})
		if now == url {
			return attr
		}
		return m[1] + `"` + html.EscapeString(now) + `"`
	})
}

// RewriteReferences gives fn each reference of the document, in order, and
// puts what it returns in its place, in one step of undo. It reports whether
// anything changed: returning Reference.URL only reads them. A document saved
// in another folder with its files names them where they are now.
func (d *Document) RewriteReferences(fn func(Reference) string) bool {
	text := d.Text()
	type edit struct {
		start, end int
		text       string
		attributes richtext.Attributes
	}
	var edits []edit
	visit := func(at int, run richtext.Run, st richtext.ParagraphStyle) {
		attributes := run.Attributes
		content := run.Text
		if st.CodeBlock {
			// HTML shown as its source; code is no reference.
			if st.Verbatim == richtext.RawHTML {
				content = rewriteHTML(content, fn)
			}
		} else {
			if attributes.Link != "" {
				attributes.Link = fn(Reference{URL: attributes.Link})
			}
			if a := attributes.Attachment; a != nil {
				now := *a
				switch {
				case a.Kind == richtext.HTMLObject:
					now.Source = rewriteHTML(a.Source, fn)
				case a.Kind == richtext.ImageObject:
					if a.URL != "" {
						now.URL = fn(Reference{URL: a.URL, Shown: true})
					}
					if a.HTML != "" {
						now.HTML = rewriteHTML(a.HTML, fn)
					}
				}
				if now.URL != a.URL || now.HTML != a.HTML || now.Source != a.Source {
					attributes.Attachment = &now
				}
			}
		}
		if attributes != run.Attributes || content != run.Text {
			edits = append(edits, edit{at, at + utf8.RuneCountInString(run.Text), content, attributes})
		}
	}
	for at, p := range text.Paragraphs() {
		for _, run := range p.Runs {
			visit(at, run, p.Style)
			at += utf8.RuneCountInString(run.Text)
		}
	}
	if len(edits) == 0 {
		return false
	}
	anchor, caret := d.Selection()
	d.Edit(func(e *richtext.Edit) {
		moved := 0
		for _, c := range edits {
			before := e.Text().Len()
			e.ReplaceString(c.start+moved, c.end+moved, c.text, c.attributes)
			moved += e.Text().Len() - before
		}
		if moved == 0 {
			e.Select(anchor, caret)
		}
	})
	return true
}

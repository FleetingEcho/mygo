package richtext

import (
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/internal/rope"
)

// Heading is a heading's paragraph index, outline level and plain title. Anchor
// is what a link to it is made of: the title, with the names of the emoji that
// Markdown writes as shortcodes in their place.
type Heading struct {
	Paragraph, Level int
	Title, Anchor    string
}

// HeadingIndex maintains a document outline. Its zero value is ready to use.
// Use one index per outline, from a single goroutine.
type HeadingIndex struct {
	doc     *Document
	text    Text
	version uint64
	items   []Heading
}

// Update returns the current headings in document order. The slice is read-only
// and valid until the next Update. Once indexed, only changed paragraphs are read.
func (idx *HeadingIndex) Update(doc *Document) []Heading {
	doc.lock()
	text, version := doc.text, doc.version
	if idx.doc == doc && idx.version == version {
		doc.unlock()
		return idx.items
	}
	change, _, incremental := doc.since(idx.version)
	doc.unlock()
	if idx.doc != doc || !incremental {
		idx.items = readHeadings(text, 0, text.ParagraphCount()-1)
	} else {
		first := text.paraAt(change.start)
		oldEnd, newEnd := idx.text.paraAt(change.oldEnd), text.paraAt(change.newEnd)
		lo := sort.Search(len(idx.items), func(i int) bool { return idx.items[i].Paragraph >= first })
		hi := sort.Search(len(idx.items), func(i int) bool { return idx.items[i].Paragraph > oldEnd })
		added := readHeadings(text, first, newEnd)
		idx.items = slices.Replace(idx.items, lo, hi, added...)
		if delta := newEnd - oldEnd; delta != 0 {
			for i := lo + len(added); i < len(idx.items); i++ {
				idx.items[i].Paragraph += delta
			}
		}
	}
	idx.doc, idx.text, idx.version = doc, text, version
	return idx.items
}

func readHeadings(text Text, first, last int) []Heading {
	var items []Heading
	lines := rope.TextOf(text.text)
	seqEach(text.seq(), first, func(i int, p *richPara) bool {
		if p.style.Heading > 0 {
			title, anchor := titleOf(lines.Line(i), p)
			items = append(items, Heading{Paragraph: i, Level: p.style.Heading, Title: title, Anchor: anchor})
		}
		return i < last
	})
	return items
}

// titleOf returns the title of the heading p, of text line, and its Anchor: its
// objects are left out, but for emoji.
func titleOf(line string, p *richPara) (title, anchor string) {
	plain := func(s string) string {
		return strings.TrimSpace(strings.ReplaceAll(s, string(ObjectReplacement), ""))
	}
	if !strings.ContainsRune(line, ObjectReplacement) {
		title = plain(line)
		return title, title
	}
	var shown, named strings.Builder
	for r := range eachRun(p.runs) {
		part := line
		if end := runeOffset(line, r.n); end < len(line) {
			part = line[:end]
		}
		line = line[len(part):]
		if a := r.a.Attachment; a != nil && a.Kind == EmojiObject {
			shown.WriteString(strings.ReplaceAll(part, string(ObjectReplacement), a.Name))
			named.WriteString(strings.ReplaceAll(part, string(ObjectReplacement), a.Source))
			continue
		}
		shown.WriteString(part)
		named.WriteString(part)
	}
	return plain(shown.String()), plain(named.String())
}

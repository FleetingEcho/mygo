package richtext

import (
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/internal/rope"
)

// Heading is a heading's paragraph index, outline level and plain title.
type Heading struct {
	Paragraph, Level int
	Title            string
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
		doc.mu.Unlock()
		return idx.items
	}
	change, _, incremental := doc.since(idx.version)
	doc.mu.Unlock()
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
			title := strings.TrimSpace(strings.ReplaceAll(lines.Line(i), string(ObjectReplacement), ""))
			items = append(items, Heading{Paragraph: i, Level: p.style.Heading, Title: title})
		}
		return i < last
	})
	return items
}

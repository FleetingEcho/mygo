package mdeditor

import (
	"github.com/egoist/mygo/ui/richtext"
)

// paras reads a text by its paragraphs, each found by its index: an operation
// on a block reads the paragraphs around it, not the document.
type paras struct{ text richtext.Text }

// paragraphsRead counts the paragraphs read, for tests to see that. It is the
// UI thread's, as the editors are.
var paragraphsRead int

func (p *paras) count() int { return p.text.ParagraphCount() }

// at returns the paragraph holding rune i, start and end the runes paragraph i
// starts at and ends before its newline.
func (p *paras) at(i int) int    { return p.text.ParagraphAt(i) }
func (p *paras) start(i int) int { return p.text.ParagraphStart(i) }

func (p *paras) end(i int) int {
	_, end := p.text.ParagraphRange(p.start(i))
	return end
}

func (p *paras) line(i int) string {
	return p.text.Slice(p.text.ParagraphRange(p.start(i))).String()
}

func (p *paras) style(i int) richtext.ParagraphStyle {
	paragraphsRead++
	return p.text.ParagraphStyleAt(p.start(i))
}

// Paragraphs nest in a list's items: an item holds the paragraphs right after
// it that are indented deeper, items, text, code, tables and quotations alike,
// up to one that is not or that is outside its quotation. A footnote holds
// those under it the same way. Everything that acts on a block acts on what
// it holds too.

// maxNesting is the deepest a paragraph nests.
const maxNesting = 8

func quoteDepth(st richtext.ParagraphStyle) int {
	if !st.Quote {
		return 0
	}
	return max(1, st.QuoteDepth)
}

// owner reports whether paragraph i, of style st, holds those nested under it.
func (p *paras) owner(i int, st richtext.ParagraphStyle) bool {
	return st.List != richtext.NoList || p.isNote(i, st)
}

func (p *paras) isNote(i int, st richtext.ParagraphStyle) bool {
	if st.List != richtext.NoList || st.CodeBlock || st.Row != richtext.NoRow {
		return false
	}
	a := p.text.AttributesAt(p.start(i)).Attachment
	return a != nil && a.Kind == richtext.FootnoteDefinition
}

func under(owner, st richtext.ParagraphStyle) bool {
	return st.Indent > owner.Indent && quoteDepth(st) >= quoteDepth(owner)
}

// branchEnd returns where the paragraphs from from on that paragraph i holds
// end: from itself when it holds none.
func (p *paras) branchEnd(i, from int) int {
	if from >= p.count() {
		return from
	}
	st, next := p.style(i), p.style(from)
	if !under(st, next) || !p.owner(i, st) {
		return from
	}
	for from++; from < p.count() && under(st, p.style(from)); from++ {
	}
	return from
}

// deepest returns how deep a paragraph of style st may nest right before
// paragraph gap, the paragraphs of skip not counted: one below the item above,
// where Markdown keeps it. Levels are what richtext.ParagraphStyle.Indent is.
func (p *paras) deepest(gap int, st richtext.ParagraphStyle, skip paraSpan) int {
	depth, list := quoteDepth(st), st.List != richtext.NoList
	limit := maxNesting
	if !nests(st) {
		return 0
	}
	for i := gap - 1; i >= 0 && limit > 0; i-- {
		if i <= skip.last && i >= skip.first {
			i = skip.first
			continue
		}
		above := p.style(i)
		d := quoteDepth(above)
		switch {
		case d <= depth && above.List != richtext.NoList:
			if d < depth && list {
				return 0 // a list of its own, in a quotation
			}
			return min(limit, above.Indent+1)
		case d == depth && !list && p.isNote(i, above):
			return min(limit, above.Indent+1)
		}
		limit = min(limit, above.Indent)
	}
	return 0
}

// nests reports whether Markdown keeps a paragraph of style st under an item:
// not an alert of GitHub's, the document's metadata, nor what is written as
// HTML for its alignment.
func nests(st richtext.ParagraphStyle) bool {
	return st.Callout == "" && st.Verbatim != richtext.YAMLFrontMatter && st.Verbatim != richtext.TOMLFrontMatter &&
		(st.List != richtext.NoList || st.Row != richtext.NoRow || st.CodeBlock || st.Align == richtext.AlignStart && !st.Justify)
}

// loneTable reports whether st is of a table under no item, which cannot go
// under the item right above by its level alone: the Markdown source keeps the
// rows as they were written, at the margin, and would lose the level.
func loneTable(st richtext.ParagraphStyle) bool {
	return st.Row != richtext.NoRow && st.Indent == 0
}

// level returns the level nearest to want that a block of style st may have
// before paragraph gap, whose paragraphs nest height levels below it: from that
// of the paragraph after it, which it would take from its item otherwise, to
// one below the item above. The paragraphs of skip are not counted.
func (p *paras) level(gap int, st richtext.ParagraphStyle, skip paraSpan, want, height int) int {
	most := min(p.deepest(gap, st, skip), max(0, maxNesting-height))
	least := 0
	if gap >= skip.first && gap <= skip.last {
		gap = skip.last + 1
	}
	if gap < p.count() {
		if after := p.style(gap); after.Indent > 0 && after.Indent <= p.deepest(gap, after, skip) {
			least = after.Indent
		}
	}
	return max(min(least, most), min(want, most))
}

// noSpan skips no paragraph.
var noSpan = paraSpan{0, -1}

// branches returns the levels of the paragraphs first to end: least is that of
// the outermost, and height how much deeper the deepest are.
func (p *paras) branches(first, end int) (least, height int) {
	least, most := maxNesting, 0
	for i := first; i < end; i++ {
		n := p.style(i).Indent
		least, most = min(least, n), max(most, n)
	}
	return least, most - least
}

// indent indents the paragraphs first to end of e by levels.
func indent(e *richtext.Edit, first, end, by int) {
	if by == 0 {
		return
	}
	// The one before counts as changed too, for the Markdown source to write
	// both: what goes under an item is written with the item.
	i := max(0, first-1)
	e.FormatParagraphRange(i, end, func(st *richtext.ParagraphStyle) {
		if i >= first {
			st.Indent += by
		}
		i++
	})
}

// fit outdents what of paragraphs first to end of e is deeper than it may be,
// each block with what it holds.
func fit(e *richtext.Edit, first, end int) {
	p := paras{text: e.Text()}
	for i := first; i < end; {
		st := p.style(i)
		next := min(p.branchEnd(i, i+1), end)
		if next == i+1 && st.List == richtext.NoList {
			// Text and lines of code next to each other are at one level.
			for ; next < end; next++ {
				if s := p.style(next); s.List != richtext.NoList || !sameDepth(s, st) || nests(s) != nests(st) {
					break
				}
			}
		}
		if by := p.deepest(i, st, noSpan) - st.Indent; by < 0 {
			indent(e, i, next, by)
			p.text = e.Text()
		}
		i = next
	}
}

// fits reports whether paragraph i is no deeper than it may be.
func (p *paras) fits(i int) bool {
	if i >= p.count() {
		return true
	}
	st := p.style(i)
	return st.Indent == 0 || st.Indent <= p.deepest(i, st, noSpan)
}

// fitAfter outdents the paragraphs from i on that a change above left deeper
// than they may be, as those an item held that is one no more.
func fitAfter(e *richtext.Edit, i int) {
	for {
		p := paras{text: e.Text()}
		if p.fits(i) {
			return
		}
		end := p.branchEnd(i, i+1)
		fit(e, i, end)
		i = end
	}
}

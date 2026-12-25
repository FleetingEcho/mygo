package mdeditor

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// block is a run of consecutive table/code/quote paragraphs, or one item or
// ordinary paragraph; or several blocks an operation acts on as one, with what
// they hold. Top and Height are of one in view.
type block struct {
	Index, End   int // paragraph indices, End exclusive
	Start, EndAt int // rune offsets, EndAt before the optional newline
	Top, Height  float32
	Style        richtext.ParagraphStyle
}

type blockDrag struct {
	Block block
	// Level is that of its outermost paragraphs, and Height how much deeper
	// its deepest are.
	Level, Height int
}

// sameBlock reports whether paragraphs of styles a and b, next to each other,
// are of one block.
func sameBlock(a, b richtext.ParagraphStyle) bool {
	if sameCodeBlock(a, b) {
		return true
	}
	if a.Row != richtext.NoRow && b.Row == richtext.BodyRow && a.Indent == b.Indent && a.Columns == b.Columns && a.QuoteDepth == b.QuoteDepth {
		return true
	}
	if a.Callout != "" && a.Callout == b.Callout && a.Indent == b.Indent && a.QuoteDepth == b.QuoteDepth {
		return true
	}
	if a.List == richtext.NoList && b.List == richtext.NoList && a.Quote && b.Quote && a.CodeBlock == b.CodeBlock && a.Indent == b.Indent && a.QuoteDepth == b.QuoteDepth {
		return true
	}
	return false
}

func blockAt(blocks []block, index int) (block, bool) {
	for _, b := range blocks {
		if index >= b.Index && index < b.End {
			return b, true
		}
	}
	return block{}, false
}

func blockGap(blocks []block, y float32) int {
	for _, b := range blocks {
		if y < b.Top+b.Height/2 {
			return b.Index
		}
	}
	if len(blocks) > 0 {
		return blocks[len(blocks)-1].End
	}
	return 0
}

// moveBlockTo moves source before paragraph target, its outermost paragraphs
// at level or the nearest they may have there, as one step of undo. Within
// itself it does nothing, and at its ends it only takes the level. It returns
// where the block then starts.
func moveBlockTo(doc *Document, source block, target, level int) int {
	p := paras{text: ui.Untrack(doc.Text)}
	if source.Index < 0 || source.Index >= source.End || source.End > p.count() || target < 0 || target > p.count() ||
		target > source.Index && target < source.End {
		return source.Index
	}
	n := source.End - source.Index
	least, height := p.branches(source.Index, source.End)
	by := 0
	fits := p.fits(source.Index)
	if fits {
		// One indented where Markdown has no level is as the reader put it.
		by = p.level(target, p.style(source.Index), paraSpan{source.Index, source.End - 1}, level, height) - least
	}
	at := target
	if (target == source.Index || target == source.End) && loneTable(p.style(source.Index)) {
		by = 0
	}
	if target >= source.End {
		at = target - n
	}
	stays := at == source.Index
	if stays && by == 0 {
		return at
	}
	left, after := p.fits(source.End), p.fits(target)
	doc.Edit(func(e *richtext.Edit) {
		if !stays {
			e.MoveParagraphs(source.Index, source.End, target)
		}
		indent(e, at, at+n, by)
		if fits {
			fit(e, at, at+n)
		}
		if after {
			fitAfter(e, at+n)
		}
		if left && !stays {
			// Those after where it was, which it may have held.
			if at < source.Index {
				fitAfter(e, source.End)
			} else {
				fitAfter(e, source.Index)
			}
		}
		// Where the blocks now meet others.
		switch {
		case stays:
			keepCodeApart(e, at, at+n)
		case target < source.Index:
			keepCodeApart(e, at, at+n, source.End)
		default:
			keepCodeApart(e, source.Index, at, target)
		}
	})
	return at
}

// keepCodeApart marks the blocks of code that whole blocks, rearranged, brought
// next to each other at the paragraphs seams, ascending, so that they don't run
// into one (see richtext.ParagraphStyle.CodeAlternate).
func keepCodeApart(e *richtext.Edit, seams ...int) {
	fenced := func(st richtext.ParagraphStyle) bool {
		return st.CodeBlock && st.Verbatim == richtext.NoVerbatim
	}
	for _, seam := range seams {
		p := paras{text: e.Text()}
		if seam <= 0 || seam >= p.count() {
			continue
		}
		above, st := p.style(seam-1), p.style(seam)
		if !fenced(above) || !fenced(st) || above.CodeAlternate != st.CodeAlternate || !sameDepth(above, st) {
			continue
		}
		end := seam + 1
		for end < p.count() {
			if next := p.style(end); !fenced(next) || !sameDepth(next, st) {
				break
			}
			end++
		}
		e.FormatParagraphRange(seam, end, func(st *richtext.ParagraphStyle) { st.CodeAlternate = !st.CodeAlternate })
	}
}

func deleteBlock(doc *Document, source block) {
	replaceBlock(doc, source, richtext.Text{})
}

// replaceBlock puts the paragraphs of with, whole, in place of source, or takes
// source away for the zero Text, as one step of undo. It returns how many
// there are.
func replaceBlock(doc *Document, source block, with richtext.Text) int {
	p := paras{text: ui.Untrack(doc.Text)}
	if source.Index < 0 || source.End > p.count() || source.Index > source.End {
		return 0
	}
	n := 0
	if !with.Same(richtext.Text{}) {
		n = with.ParagraphCount()
	}
	at := source.Index
	after := p.fits(source.End)
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceParagraphs(at, source.End, with)
		if n > 0 {
			fit(e, at, at+n)
		}
		if after {
			fitAfter(e, at+n)
		}
		keepCodeApart(e, at)
		if n > 0 {
			keepCodeApart(e, at+n)
		}
		now := paras{text: e.Text()}
		caret := now.start(min(at, now.count()-1))
		e.Select(caret, caret)
	})
	return n
}

// duplicateBlock puts a copy of source after it, and returns where the copy
// starts.
func duplicateBlock(doc *Document, source block) int {
	p := paras{text: ui.Untrack(doc.Text)}
	if source.Index < 0 || source.End > p.count() || source.Index >= source.End {
		return source.Index
	}
	copied := p.text.SliceParagraphs(source.Index, source.End)
	at := source.End
	// A quotation or a callout runs on into a like one right after it, as
	// front matter does: an empty paragraph keeps the copy a block of its own.
	a, b := p.style(source.End-1), p.style(source.Index)
	apart := a.CodeBlock && b.CodeBlock && a.Verbatim != richtext.NoVerbatim || a.Callout != "" && a.Callout == b.Callout ||
		a.Quote && b.Quote && a.List == richtext.NoList && b.List == richtext.NoList
	fits := p.fits(source.Index)
	doc.Edit(func(e *richtext.Edit) {
		if apart {
			// In one piece, for what is after it to stay as it was written.
			paragraphs := []richtext.Paragraph{{Style: contextOf(b)}}
			for _, p := range copied.Paragraphs() {
				paragraphs = append(paragraphs, p)
			}
			e.ReplaceParagraphs(at, at, richtext.TextOf(paragraphs...))
			at++
		} else {
			e.ReplaceParagraphs(at, at, copied)
		}
		end := at + source.End - source.Index
		if fits {
			fit(e, at, end)
		}
		keepCodeApart(e, source.End, end)
		now := paras{text: e.Text()}
		e.Select(now.start(at), now.start(at))
	})
	return at
}

func insertBlockBelow(doc *Document, source block, item SlashItem, snapshot richtext.Text) bool {
	inserted := false
	doc.Edit(func(e *richtext.Edit) {
		if !e.Text().Same(snapshot) {
			return
		}
		at := insertBlankAfter(e, source)
		applySlashEdit(e, item, at, at, richtext.Attributes{})
		inserted = true
	})
	return inserted
}

// insertBlankAfter puts an empty paragraph after source, in the item and the
// quotation source is in, and returns where it is.
func insertBlankAfter(e *richtext.Edit, source block) int {
	p := paras{text: e.Text()}
	blank := richtext.TextOf(richtext.Paragraph{Style: contextOf(p.style(source.Index))})
	e.ReplaceParagraphs(source.End, source.End, blank)
	return e.Text().ParagraphStart(source.End)
}

// contextOf returns the style of plain text where a paragraph of style st is:
// under the same item and in the same quotation, but for the quotation that st
// itself is.
func contextOf(st richtext.ParagraphStyle) richtext.ParagraphStyle {
	out := richtext.ParagraphStyle{Indent: st.Indent, Quote: st.Quote, QuoteDepth: st.QuoteDepth, Callout: st.Callout}
	if st.Quote && st.List == richtext.NoList && st.Heading == 0 && !st.CodeBlock && !st.Rule && st.Row == richtext.NoRow {
		depth := quoteDepth(st) - 1
		out.Quote, out.QuoteDepth, out.Callout = depth > 0, 0, ""
		if depth > 1 {
			out.QuoteDepth = depth
		}
	}
	return out
}

// turnInto makes paragraphs first to end of e blocks of item's kind, where they
// are: under the same item and in the same quotation, where Markdown keeps the
// kind there. What they hold stays as it is, but for the level of what an item
// held that is one no more.
func turnInto(e *richtext.Edit, first, end int, item SlashItem) {
	p := paras{text: e.Text()}
	after := p.fits(end)
	for i := end - 1; i >= first; i-- {
		if p.style(i).Row != richtext.NoRow {
			unrow(e, p.start(i), []rune(p.line(i)), item.Kind == SlashCode)
			p.text = e.Text()
		}
	}
	e.FormatParagraphRange(first, end, func(st *richtext.ParagraphStyle) { setSlashStyle(item, st) })
	fit(e, first, end)
	if after {
		fitAfter(e, end)
	}
	keepCodeApart(e, first, end)
}

// cellGap is what is between the cells of a row that is one no more.
const cellGap = " | "

// unrow makes the text of a table's row, which starts at rune start, a line to
// read: its cells apart by cellGap, the empty ones left out. Code keeps the
// tabs, on one line.
func unrow(e *richtext.Edit, start int, line []rune, code bool) {
	if code {
		for i, r := range line {
			if r == richtext.CellLineBreak {
				e.ReplaceString(start+i, start+i+1, " ", richtext.Attributes{})
			}
		}
		return
	}
	// Backwards, for the runes before to stay where they are.
	filled := false // the cell after the tab
	for i := len(line) - 1; i >= 0; i-- {
		if line[i] != richtext.CellSeparator {
			filled = filled || !unicode.IsSpace(line[i])
			continue
		}
		gap := ""
		if filled && strings.TrimSpace(string(line[:i])) != "" {
			gap = cellGap
		}
		e.ReplaceString(start+i, start+i+1, gap, richtext.Attributes{})
		filled = false
	}
}

func blockTitle(text richtext.Text, start int) string {
	_, end := text.ParagraphRange(start)
	return strings.TrimSpace(text.Slice(start, end).PlainText())
}

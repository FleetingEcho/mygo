package mdeditor

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/richtext"
)

// block is a run of consecutive table/code/quote paragraphs, or one item or
// ordinary paragraph. Only visible boxes enter grouping; handles never scan
// hidden paragraphs to lay themselves out.
type block struct {
	Index, End   int // paragraph indices, End exclusive
	Start, EndAt int // rune offsets, EndAt before the optional newline
	Top, Height  float32
	Style        richtext.ParagraphStyle
}

type blockDrag struct {
	Block block
}

func visibleBlocks(boxes []richtext.ParagraphBox, text richtext.Text) []block {
	out := make([]block, 0, len(boxes))
	for _, box := range boxes {
		_, end := text.ParagraphRange(box.Start)
		style := text.ParagraphStyleAt(box.Start)
		item := block{Index: box.Index, End: box.Index + 1, Start: box.Start, EndAt: end, Top: box.Top, Height: box.Height, Style: style}
		if len(out) > 0 && sameBlock(out[len(out)-1], item, text) {
			previous := &out[len(out)-1]
			previous.End = item.End
			previous.EndAt = item.EndAt
			previous.Height = item.Top + item.Height - previous.Top
			continue
		}
		out = append(out, item)
	}
	return out
}

func sameBlock(previous, next block, text richtext.Text) bool {
	a, b := previous.Style, next.Style
	if a.CodeBlock && b.CodeBlock && a.CodeInfo == b.CodeInfo && a.Verbatim == b.Verbatim {
		return true
	}
	if a.Row != richtext.NoRow && b.Row != richtext.NoRow && a.Indent == b.Indent && a.Columns == b.Columns && a.QuoteDepth == b.QuoteDepth {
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

func paragraphList(text richtext.Text) []richtext.Paragraph {
	var out []richtext.Paragraph
	for _, p := range text.Paragraphs() {
		out = append(out, p)
	}
	return out
}

func paragraphPlainLen(p richtext.Paragraph) int {
	n := 0
	for _, r := range p.Runs {
		n += utf8.RuneCountInString(r.Text)
	}
	return n
}

func paragraphStart(text richtext.Text, index int) int {
	i := 0
	for start := range text.Paragraphs() {
		if i == index {
			return start
		}
		i++
	}
	return max(0, text.Len())
}

// rewriteParagraphs applies a structural block operation as one undo step.
// richtext.Replace deliberately strips inserted IDs to prevent collisions;
// restoring the IDs of existing blocks is part of this operation's contract.
func rewriteParagraphs(doc *Document, paragraphs []richtext.Paragraph, selected int) {
	updated := richtext.TextOf(paragraphs...)
	oldLen := doc.Text().Len()
	caret := paragraphStart(updated, max(0, min(selected, len(paragraphs)-1)))
	doc.Edit(func(e *richtext.Edit) {
		e.Replace(0, oldLen, updated)
		for start, p := range updated.Paragraphs() {
			style := p.Style
			e.FormatParagraphs(start, start, func(current *richtext.ParagraphStyle) { *current = style })
		}
		e.Select(caret, caret)
	})
}

func moveBlock(doc *Document, source block, target int) {
	doc.Edit(func(e *richtext.Edit) { e.MoveParagraphs(source.Index, source.End, target) })
}

func deleteBlock(doc *Document, source block) {
	paragraphs := paragraphList(doc.Text())
	if source.Index < 0 || source.End > len(paragraphs) || source.Index >= source.End {
		return
	}
	paragraphs = append(paragraphs[:source.Index], paragraphs[source.End:]...)
	if len(paragraphs) == 0 {
		paragraphs = []richtext.Paragraph{{}}
	}
	rewriteParagraphs(doc, paragraphs, min(source.Index, len(paragraphs)-1))
}

func duplicateBlock(doc *Document, source block) {
	paragraphs := paragraphList(doc.Text())
	if source.Index < 0 || source.End > len(paragraphs) || source.Index >= source.End {
		return
	}
	duplicates := append([]richtext.Paragraph(nil), paragraphs[source.Index:source.End]...)
	for i := range duplicates {
		duplicates[i].Style.ID = ""
	}
	// Code, a quotation or a callout runs on into a like one right after it:
	// an empty paragraph keeps the copy a block of its own.
	if style := duplicates[0].Style; style.CodeBlock || style.Callout != "" || style.Quote && style.List == richtext.NoList {
		duplicates = append([]richtext.Paragraph{{}}, duplicates...)
	}
	paragraphs = append(paragraphs, duplicates...)
	copy(paragraphs[source.End+len(duplicates):], paragraphs[source.End:])
	copy(paragraphs[source.End:], duplicates)
	rewriteParagraphs(doc, paragraphs, source.End)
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

func insertBlankAfter(e *richtext.Edit, source block) int {
	snapshot := e.Text()
	at := source.EndAt + 1
	if source.EndAt < snapshot.Len() {
		// Split at the next paragraph's start so its ID stays with it.
		e.ReplaceString(at, at, "\n", richtext.Attributes{})
	} else {
		start, _ := snapshot.ParagraphRange(source.EndAt)
		previous := snapshot.ParagraphStyleAt(start)
		e.ReplaceString(source.EndAt, source.EndAt, "\n", richtext.Attributes{})
		if start == source.EndAt {
			// Splitting an empty last paragraph moves its ID to the new
			// line. Keep the original ID on the existing line.
			freshID := e.Text().ParagraphStyleAt(start).ID
			e.FormatParagraphs(at, at, func(p *richtext.ParagraphStyle) { p.ID = freshID })
			e.FormatParagraphs(start, start, func(p *richtext.ParagraphStyle) { *p = previous })
		}
	}
	return at
}

func blockTitle(text richtext.Text, start int) string {
	_, end := text.ParagraphRange(start)
	return strings.TrimSpace(text.Slice(start, end).PlainText())
}

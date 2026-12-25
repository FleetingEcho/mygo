package mdeditor

import "github.com/egoist/mygo/ui/richtext"

// The blocks that follow each other with no room of the theme's between them.
const (
	otherBlock = iota // a heading, code, a table or a rule, which has its own
	textBlock
	listBlock
	quoteBlock
	calloutBlock
)

func blockKind(st richtext.ParagraphStyle) int {
	switch {
	case st.Heading > 0, st.CodeBlock, st.Rule, st.Row != 0:
		return otherBlock
	case st.Callout != "":
		return calloutBlock
	case st.Quote:
		return quoteBlock
	case st.List != richtext.NoList:
		return listBlock
	}
	return textBlock
}

// embeddedSpace is the EditorOptions.Space of an embedded editor (Embedded),
// whose text is size DIPs: it sets lists and quotations apart from what comes
// before them, and that from them.
func embeddedSpace(doc *richtext.Document, size float32) func(int) float32 {
	return func(p int) float32 {
		if p == 0 {
			return 0
		}
		text := doc.Text()
		start := text.ParagraphStart(p)
		before, kind := blockKind(text.ParagraphStyleAt(start-1)), blockKind(text.ParagraphStyleAt(start))
		if before == kind || before == otherBlock || kind == otherBlock || text.ParagraphStyleAt(start).Indent > 0 {
			return 0
		}
		return size * embeddedSpacing
	}
}

// embeddedSpacing is that room in ems.
const embeddedSpacing = 0.5

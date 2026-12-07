package mdeditor

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
	"github.com/egoist/mygo/legacy/ui/tex"
)

// markdownOptions are how the editor reads Markdown: with math, footnotes and
// tables of contents.
var markdownOptions = richtext.MarkdownOptions{Extensions: true, PreserveSoftBreaks: true}

// objectState is what the editor keeps of math, footnotes and the contents.
type objectState struct {
	headings richtext.HeadingIndex

	// The formula being edited in the panel under it.
	editing *richtext.Attachment
	at      int
	draft   string
	focus   bool
	closed  *richtext.Attachment // its panel was dismissed
}

// objectRenderer draws the objects of the document: formulas, footnote marks
// and tables of contents.
func objectRenderer(c *ui.Context, doc *Document, state *editorState) func(*richtext.Attachment, richtext.ObjectContext) (richtext.ObjectBox, bool) {
	t := c.Theme()
	msg := state.m()
	muted, accent, danger := t.TextMuted, t.Accent, t.Danger
	var headings []richtext.Heading
	headingsRead := false
	return func(at *richtext.Attachment, ctx richtext.ObjectContext) (richtext.ObjectBox, bool) {
		switch at.Kind {
		case richtext.MathObject, richtext.DisplayMathObject:
			display := at.Kind == richtext.DisplayMathObject
			size := ctx.Size
			if display {
				size *= 1.1
			}
			if strings.TrimSpace(at.Source) == "" {
				return textBox(msg.EmptyFormula, ui.Font{Size: ctx.Size * 0.9, Italic: true}, muted, 6), true
			}
			l := tex.Compile(at.Source, size, display)
			ascent, descent := max(l.Ascent, ctx.Size*0.8)+1, max(l.Descent, ctx.Size*0.2)+1
			if display {
				ascent, descent = ascent+ctx.Size*0.35, descent+ctx.Size*0.35
			}
			return richtext.ObjectBox{Width: l.Width + 2, Ascent: ascent, Descent: descent, Draw: func(p *ui.Painter, x, y float32, color ui.Color) {
				if l.Err != nil {
					color = danger
				}
				l.Draw(p, x+1, y, color)
			}}, true
		case richtext.FootnoteReference:
			layout := ui.ShapeText(at.Source, ui.Font{Size: ctx.Size * 0.7, Weight: 600}, 0)
			w, h := layout.Size()
			return richtext.ObjectBox{Width: w + 2, Ascent: ctx.Size, Descent: 0, Draw: func(p *ui.Painter, x, y float32, _ ui.Color) {
				p.TextLayout(layout, x+1, y-ctx.Size*0.38-h*0.8, accent)
			}}, true
		case richtext.FootnoteDefinition:
			return textBox(at.Source+".", ui.Font{Size: ctx.Size * 0.85, Weight: 700}, accent, 8), true
		case richtext.ContentsObject:
			if !headingsRead {
				headings, headingsRead = state.objects.headings.Update(doc.Rich()), true
			}
			return contentsBox(headings, ctx, msg, t.Text, muted), true
		}
		return richtext.ObjectBox{}, false
	}
}

// textBox is a box of a line of text, with room after it.
func textBox(s string, font ui.Font, color ui.Color, after float32) richtext.ObjectBox {
	l := ui.ShapeText(s, font, 0)
	w, h := l.Size()
	return richtext.ObjectBox{Width: w + after, Ascent: h * 0.78, Descent: h * 0.22, Draw: func(p *ui.Painter, x, y float32, _ ui.Color) {
		p.TextLayout(l, x, y-h*0.78, color)
	}}
}

// maxContents is how many headings a table of contents lists.
const maxContents = 500

// contentsRow is the height of a line of a table of contents.
func contentsRow(size float32) float32 { return size * 1.7 }

// contentsIndent is how far a heading goes in, by its level and the highest
// level there is.
func contentsIndent(level, top int, size float32) float32 {
	return float32(max(level-top, 0)) * size * 1.4
}

func topLevel(headings []richtext.Heading) int {
	top := 6
	for _, h := range headings {
		top = min(top, h.Level)
	}
	return top
}

func contentsBox(headings []richtext.Heading, ctx richtext.ObjectContext, msg *Messages, ink, muted ui.Color) richtext.ObjectBox {
	width := ctx.Width
	if width <= 0 {
		width = 400
	}
	headings = headings[:min(len(headings), maxContents)]
	if len(headings) == 0 {
		return textBox(msg.NoHeadings, ui.Font{Size: ctx.Size * 0.9, Italic: true}, muted, 6)
	}
	row := contentsRow(ctx.Size)
	height := row * float32(len(headings))
	top := topLevel(headings)
	items := append([]richtext.Heading(nil), headings...)
	return richtext.ObjectBox{Width: width, Ascent: row * 0.72, Descent: height - row*0.72, Draw: func(p *ui.Painter, x, y float32, _ ui.Color) {
		for i, h := range items {
			indent := contentsIndent(h.Level, top, ctx.Size)
			font := ui.Font{Size: ctx.Size * 0.95}
			if h.Level == top {
				font.Weight = 600
			}
			l := ui.ShapeText(contentsTitle(h, msg), font, 0)
			base := y + row*float32(i)
			_, lh := l.Size()
			p.Clip(ui.Rect{X: x + indent, Y: base - row*0.72, W: width - indent, H: row}, 0, func() {
				p.TextLayout(l, x+indent, base-lh*0.78, ink)
			})
		}
	}}
}

func contentsTitle(h richtext.Heading, msg *Messages) string {
	if strings.TrimSpace(h.Title) == "" {
		return fmt.Sprintf(msg.Heading, h.Level)
	}
	return h.Title
}

// buildContentsLinks lays a button over each line of the tables of contents in
// view, which goes to its heading.
func buildContentsLinks(c *ui.Context, doc *Document, state *editorState, text ui.Element) {
	snapshot := doc.Text()
	var headings []richtext.Heading
	for _, box := range doc.VisibleParagraphs() {
		if box.Start >= snapshot.Len() {
			continue
		}
		at := snapshot.AttributesAt(box.Start).Attachment
		if at == nil || at.Kind != richtext.ContentsObject {
			continue
		}
		rect, ok := doc.AttachmentRect(box.Start)
		if !ok {
			continue
		}
		if headings == nil {
			headings = state.objects.headings.Update(doc.Rich())
			headings = headings[:min(len(headings), maxContents)]
		}
		if len(headings) == 0 {
			continue
		}
		row := rect.H / float32(len(headings))
		top := topLevel(headings)
		size := state.fontSize(c, doc)
		for i, h := range headings {
			y := rect.Y + row*float32(i)
			if y+row < 0 {
				continue
			}
			indent := contentsIndent(h.Level, top, size)
			link := ui.ButtonBase(c).Key("contents-" + strconv.Itoa(box.Start) + "-" + strconv.Itoa(i)).Absolute().Left(rect.X + indent).Top(y).
				Width(max(rect.W-indent, 20)).Height(row).Radius(4).KeepFocus().Cursor(ui.CursorPointer).
				Label(contentsTitle(h, state.m()))
			if link.Hovered() {
				link.Background(c.Theme().Accent.Alpha(0.1))
			}
			if link.Clicked() {
				goToParagraph(doc, h.Paragraph)
				text.Focus(ui.FocusOptions{PreventScroll: true})
				state.services.Invalidate()
			}
		}
	}
}

// goToParagraph puts the caret at the end of paragraph p and scrolls it to the
// top.
func goToParagraph(doc *Document, p int) {
	i := 0
	for start := range doc.Text().Paragraphs() {
		if i == p {
			_, end := doc.Text().ParagraphRange(start)
			doc.SetSelection(end, end)
			doc.GlideToParagraph(p, ui.ScrollStart)
			return
		}
		i++
	}
}

// findObject returns where the first object of kind with source is.
func findObject(text richtext.Text, kind richtext.ObjectKind, source string) (int, bool) {
	at := 0
	for _, r := range text.String() {
		if r == richtext.ObjectReplacement {
			if a := text.AttributesAt(at).Attachment; a != nil && a.Kind == kind && a.Source == source {
				return at, true
			}
		}
		at++
	}
	return 0, false
}

// currentObject returns the formula or footnote mark selected or beside the
// caret, and where it is. Empty display math just made, in the paragraph
// before an empty one holding the caret, counts as beside it.
func currentObject(doc *Document) (int, *richtext.Attachment) {
	anchor, caret := doc.Selection()
	anchor, caret = min(anchor, caret), max(anchor, caret)
	text := doc.Text()
	object := func(i int) *richtext.Attachment {
		if i < 0 || i >= text.Len() {
			return nil
		}
		if a := text.AttributesAt(i).Attachment; a != nil && a.Kind != richtext.ImageObject && a.Kind != richtext.ContentsObject && a.Kind != richtext.HTMLObject {
			return a
		}
		return nil
	}
	switch {
	case caret == anchor+1:
		if a := object(anchor); a != nil {
			return anchor, a
		}
	case anchor == caret:
		if a := object(caret); a != nil {
			return caret, a
		}
		if a := object(caret - 1); a != nil {
			return caret - 1, a
		}
		if start, end := text.ParagraphRange(caret); start == end && start == caret {
			if a := object(caret - 2); a != nil && a.Kind == richtext.DisplayMathObject && a.Source == "" {
				return caret - 2, a
			}
		}
	}
	return 0, nil
}

// replaceObject gives the formula at at a new source, keeping the selection.
func replaceObject(doc *Document, at int, old *richtext.Attachment, source string) bool {
	text := doc.Text()
	if at >= text.Len() || text.AttributesAt(at).Attachment != old {
		return false
	}
	anchor, caret := doc.Selection()
	attrs := text.AttributesAt(at)
	attrs.Attachment = richtext.NewObject(old.Kind, source)
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(at, at+1, string(richtext.ObjectReplacement), attrs)
		e.Select(anchor, caret)
	})
	return true
}

// buildObjectPanel shows, under the formula beside the caret, a field with its
// TeX and the formula it makes, and under a footnote's mark a button to the
// other end of the footnote.
func buildObjectPanel(c *ui.Context, doc *Document, state *editorState, text ui.Element, readOnly bool) {
	o := &state.objects
	at, object := currentObject(doc)
	math := object != nil && (object.Kind == richtext.MathObject || object.Kind == richtext.DisplayMathObject)
	if o.editing != nil && (object != o.editing || readOnly) {
		// The caret left the formula: what was typed for it is kept.
		if !readOnly && o.draft != o.editing.Source {
			replaceObject(doc, o.at, o.editing, strings.TrimSpace(o.draft))
			state.services.Invalidate()
		}
		o.editing = nil
	}
	if object != o.closed {
		o.closed = nil
	}
	if object == nil || object == o.closed || math && readOnly {
		return
	}
	rect, ok := doc.AttachmentRect(at)
	if !ok {
		return
	}
	m := state.m()
	if math && o.editing == nil && !text.Focused() {
		// The caret came beside the formula while the keyboard was elsewhere,
		// as when the editor is opened: the field waits for the editor.
		return
	}
	if math && o.editing == nil {
		o.editing, o.at, o.draft, o.focus = object, at, object.Source, object.Source == ""
	}
	anchor := ui.Box(c).Absolute().Left(rect.X).Top(rect.Y+rect.H+4).Size(1, 1).PassThrough()
	ui.Overlay(c, func() {
		panel := ui.Column(c).AttachTo(anchor, ui.AnchorBottomLeft, ui.AnchorTopLeft).Gap(6).Padding(8).
			Background(c.Theme().Surface).Border(1, c.Theme().Border).Radius(c.Theme().Radius)
		panel.Children(func() {
			if !math {
				label, kind := m.GoToFootnote, richtext.FootnoteDefinition
				if object.Kind == richtext.FootnoteDefinition {
					label, kind = m.GoToReference, richtext.FootnoteReference
				}
				to, found := findObject(doc.Text(), kind, object.Source)
				if ui.Button(c, label).KeepFocus().Disabled(!found).Clicked() {
					doc.SetSelection(to+1, to+1)
					o.closed = nil
					state.services.Invalidate()
				}
				return
			}
			var input ui.Element
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				input = ui.TextInput(c, &o.draft).Width(320).Font("monospace").Label(m.Formula).Placeholder(`E = mc^2`)
				if o.focus {
					o.focus = false
					input.Focus(ui.FocusOptions{PreventScroll: true})
				}
				apply := ui.PrimaryButton(c, m.Apply).KeepFocus().Clicked()
				if input.Submitted() || apply {
					source := strings.TrimSpace(o.draft)
					o.closed = object
					if source != object.Source && replaceObject(doc, at, object, source) {
						// The formula is a new object now: it stays closed,
						// as the one it replaces would have.
						o.closed = doc.Text().AttributesAt(at).Attachment
					}
					o.editing = nil
					text.Focus(ui.FocusOptions{PreventScroll: true})
					state.services.Invalidate()
				}
			})
			if draft := strings.TrimSpace(o.draft); draft != "" {
				l := tex.Compile(draft, c.Theme().FontSize*1.2, object.Kind == richtext.DisplayMathObject)
				ink, danger := c.Theme().Text, c.Theme().Danger
				if l.Err != nil {
					ui.Text(c, l.Err.Error()).FontSize(12).TextColor(danger).MaxWidth(380)
				} else {
					ui.Box(c).Size(min(l.Width+4, 380), l.Ascent+l.Descent+8).Clip().Label(m.FormulaPreview).Draw(func(p *ui.Painter, r ui.Rect) {
						l.Draw(p, r.X+2, r.Y+4+l.Ascent, ink)
					})
				}
			}
		})
		if o.editing != nil && c.Shortcut(0, ui.KeyEscape) {
			o.closed, o.editing = o.editing, nil
			text.Focus(ui.FocusOptions{PreventScroll: true})
			state.services.Invalidate()
		}
	})
}

// nextFootnote returns the first number no footnote of text has.
func nextFootnote(text richtext.Text) string {
	used := map[string]bool{}
	at := 0
	for _, r := range text.String() {
		if r == richtext.ObjectReplacement {
			if a := text.AttributesAt(at).Attachment; a != nil && (a.Kind == richtext.FootnoteReference || a.Kind == richtext.FootnoteDefinition) {
				used[a.Source] = true
			}
		}
		at++
	}
	for n := 1; ; n++ {
		if s := strconv.Itoa(n); !used[s] {
			return s
		}
	}
}

// insertObjectEdit is what the slash menu's math, footnote and contents make
// at at, an empty place in a paragraph.
func insertObjectEdit(e *richtext.Edit, kind SlashKind, at int, attrs richtext.Attributes) {
	object := func(pos int, o *richtext.Attachment) {
		a := attrs
		a.Attachment = o
		e.ReplaceString(pos, pos, string(richtext.ObjectReplacement), a)
	}
	start, end := e.Text().ParagraphRange(at)
	alone := start == at && end == at
	switch kind {
	case SlashFootnote:
		label := nextFootnote(e.Text())
		object(at, richtext.NewObject(richtext.FootnoteReference, label))
		n := e.Text().Len()
		e.ReplaceString(n, n, "\n", richtext.Attributes{})
		e.FormatParagraphs(n+1, n+1, func(p *richtext.ParagraphStyle) { *p = richtext.ParagraphStyle{ID: p.ID} })
		a := richtext.Attributes{Attachment: richtext.NewObject(richtext.FootnoteDefinition, label)}
		e.ReplaceString(n+1, n+1, string(richtext.ObjectReplacement), a)
		e.Select(n+2, n+2)
	default:
		k := richtext.DisplayMathObject
		if kind == SlashContents {
			k = richtext.ContentsObject
		} else if !alone {
			k = richtext.MathObject
		}
		if alone {
			e.FormatParagraphs(at, at, func(p *richtext.ParagraphStyle) { *p = richtext.ParagraphStyle{ID: p.ID} })
		}
		object(at, richtext.NewObject(k, ""))
		e.Select(at+1, at+1)
	}
}

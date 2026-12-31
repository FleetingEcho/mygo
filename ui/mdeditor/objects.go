package mdeditor

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/egoist/mygo/ui/tex"
)

// markdownOptions are how the editor reads Markdown: with math, footnotes,
// tables of contents and the shortcodes of emoji.
var markdownOptions = richtext.MarkdownOptions{Extensions: true, PreserveSoftBreaks: true, Emoji: emojiNamed}

// objectState is what the editor keeps of math, footnotes and the contents.
type objectState struct {
	headings richtext.HeadingIndex
	// contentsShown says a table of contents was drawn, which follows the
	// headings of the whole document.
	contentsShown bool

	// The formula being edited in the panel under it.
	editing *richtext.Attachment
	at      int
	draft   *ui.Signal[string]
	focus   bool
	closed  *richtext.Attachment // its panel was dismissed
	// shown is the object whose panel shows.
	shown *ui.Signal[*richtext.Attachment]
}

// objectRenderer draws the objects of the document: formulas, footnote marks
// and tables of contents.
func objectRenderer(doc *Document, state *editorState) func(*richtext.Attachment, richtext.ObjectContext) (richtext.ObjectBox, bool) {
	msg := state.m()
	return func(at *richtext.Attachment, ctx richtext.ObjectContext) (richtext.ObjectBox, bool) {
		t := ui.Untrack(state.c.Theme)
		muted, accent, danger := t.TextMuted, t.Accent, t.Danger
		switch at.Kind {
		case richtext.MathObject, richtext.DisplayMathObject:
			display := at.Kind == richtext.DisplayMathObject
			size := ctx.Size
			if display {
				size *= 1.1
			}
			if strings.TrimSpace(at.Source) == "" {
				return textBox(msg.EmptyFormula, style.Of(style.FontSize(ctx.Size*0.9), style.Italic(true)), muted, 6), true
			}
			l := tex.Compile(at.Source, size, display)
			ascent, descent := max(l.Ascent, ctx.Size*0.8)+1, max(l.Descent, ctx.Size*0.2)+1
			if display {
				ascent, descent = ascent+ctx.Size*0.35, descent+ctx.Size*0.35
			}
			return richtext.ObjectBox{Width: l.Width + 2, Ascent: ascent, Descent: descent, Draw: func(p *ui.Painter, x, y float32, color style.Color) {
				if l.Err != nil {
					color = danger
				}
				l.Draw(p, x+1, y, color)
			}}, true
		case richtext.FootnoteReference:
			layout := ui.ShapeText(at.Source, style.Of(style.FontSize(ctx.Size*0.7), style.FontWeight(style.Weight(600))), 0)
			w, h := layout.Width, layout.Height
			return richtext.ObjectBox{Width: w + 2, Ascent: ctx.Size, Descent: 0, Draw: func(p *ui.Painter, x, y float32, _ style.Color) {
				p.Text(layout, x+1, y-ctx.Size*0.38-h*0.8, accent)
			}}, true
		case richtext.FootnoteDefinition:
			return textBox(at.Source+".", style.Of(style.FontSize(ctx.Size*0.85), style.FontWeight(style.Bold)), accent, 8), true
		case richtext.ContentsObject:
			state.objects.contentsShown = true
			headings := state.objects.headings.Update(doc.Rich())
			return contentsBox(headings, ctx, msg, t.Text, muted), true
		case richtext.EmojiObject:
			return textBox(at.Name, style.FontSize(ctx.Size), t.Text, 0), true
		case richtext.HTMLObject:
			if hiddenTag(at.Source) {
				return richtext.ObjectBox{Ascent: 1, Draw: func(*ui.Painter, float32, float32, style.Color) {}}, true
			}
		}
		return richtext.ObjectBox{}, false
	}
}

// textBox is a box of a line of text, with room after it.
func textBox(s string, font style.Attr, color style.Color, after float32) richtext.ObjectBox {
	l := ui.ShapeText(s, font, 0)
	w, h := l.Width, l.Height
	return richtext.ObjectBox{Width: w + after, Ascent: h * 0.78, Descent: h * 0.22, Draw: func(p *ui.Painter, x, y float32, _ style.Color) {
		p.Text(l, x, y-h*0.78, color)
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

func contentsBox(headings []richtext.Heading, ctx richtext.ObjectContext, msg *Messages, ink, muted style.Color) richtext.ObjectBox {
	width := ctx.Width
	if width <= 0 {
		width = 400
	}
	headings = headings[:min(len(headings), maxContents)]
	if len(headings) == 0 {
		return textBox(msg.NoHeadings, style.Of(style.FontSize(ctx.Size*0.9), style.Italic(true)), muted, 6)
	}
	row := contentsRow(ctx.Size)
	height := row * float32(len(headings))
	top := topLevel(headings)
	items := append([]richtext.Heading(nil), headings...)
	return richtext.ObjectBox{Width: width, Ascent: row * 0.72, Descent: height - row*0.72, Draw: func(p *ui.Painter, x, y float32, _ style.Color) {
		for i, h := range items {
			indent := contentsIndent(h.Level, top, ctx.Size)
			font := style.FontSize(ctx.Size * 0.95)
			if h.Level == top {
				font = style.Of(font, style.FontWeight(style.Weight(600)))
			}
			l := ui.ShapeText(contentsTitle(h, msg), font, 0)
			base := y + row*float32(i)
			lh := l.Height
			p.Clip(ui.Rect{X: x + indent, Y: base - row*0.72, W: width - indent, H: row}, 0, func() {
				p.Text(l, x+indent, base-lh*0.78, ink)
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

// contentsLink is a line of a table of contents in view.
type contentsLink struct {
	rect      ui.Rect
	title     string
	paragraph int
}

// contentsLinks are the lines of the tables of contents in view.
func contentsLinks(doc *Document, state *editorState) (links []contentsLink) {
	snapshot := doc.Text()
	var headings []richtext.Heading
	for _, box := range state.geometry.boxes.Get() {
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
		size := state.fontSize(doc)
		for i, h := range headings {
			y := rect.Y + row*float32(i)
			if y+row < 0 {
				continue
			}
			indent := contentsIndent(h.Level, top, size)
			links = append(links, contentsLink{ui.Rect{X: rect.X + indent, Y: y, W: max(rect.W-indent, 20), H: row}, contentsTitle(h, state.m()), h.Paragraph})
		}
	}
	return links
}

// buildContentsLinks lays a button over each line of the tables of contents in
// view, which goes to its heading.
func buildContentsLinks(doc *Document, state *editorState) {
	g := &state.geometry
	links := ui.NewMemoFunc(func() []contentsLink {
		g.follow()
		state.follow()
		return contentsLinks(doc, state)
	}, slices.Equal[[]contentsLink])
	ui.Show(func() bool { return len(links.Get()) > 0 }, func() {
		ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Overflow(style.Clip)).Children(func() {
			ui.Dynamic(func() {
				for _, l := range links.Get() {
					ui.ButtonBase().KeepFocus().Label(l.title).Style(style.Position(style.Absolute),
						style.Left(l.rect.X), style.Top(l.rect.Y), style.Width(l.rect.W), style.Height(l.rect.H),
						style.Radius(4), style.Cursor(style.CursorPointer), style.Hover(style.Background(style.Palette.Accent.Alpha(0.1)))).
						OnClick(func() {
							state.jumpTo(l.paragraph)
							state.focusText()
						})
				}
			})
		})
	})
}

// goToParagraph puts the caret at the end of paragraph p and scrolls it to the
// top.
func goToParagraph(doc *Document, p int) {
	i := 0
	for start := range doc.Text().Paragraphs() {
		if i == p {
			_, end := doc.Text().ParagraphRange(start)
			doc.SetSelection(end, end)
			doc.GlideToParagraph(p, style.Start)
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
		if a := text.AttributesAt(i).Attachment; a != nil && a.Kind != richtext.ImageObject && a.Kind != richtext.ContentsObject && a.Kind != richtext.HTMLObject && a.Kind != richtext.EmojiObject {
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

func isMath(a *richtext.Attachment) bool {
	return a != nil && (a.Kind == richtext.MathObject || a.Kind == richtext.DisplayMathObject)
}

// syncObject follows the caret to the formula or footnote beside it: the
// panel of one it left keeps what was typed for it.
func syncObject(doc *Document, state *editorState, focused, readOnly bool) {
	o := &state.objects
	at, object := currentObject(doc)
	math := isMath(object)
	if o.editing != nil && (object != o.editing || readOnly) {
		// The caret left the formula: what was typed for it is kept.
		editing, draft := o.editing, o.draft.Peek()
		o.editing = nil
		if !readOnly && draft != editing.Source {
			replaceObject(doc, o.at, editing, strings.TrimSpace(draft))
			return
		}
	}
	if object != o.closed {
		o.closed = nil
	}
	// A caret that came beside the formula while the keyboard was elsewhere,
	// as when the editor is opened, waits for the editor.
	if object == nil || object == o.closed || math && (readOnly || o.editing == nil && !focused) {
		o.shown.Set(nil)
		return
	}
	if math && o.editing == nil {
		o.editing, o.focus = object, object.Source == ""
		o.draft.Set(object.Source)
	}
	o.at = at
	o.shown.Set(object)
}

// closeObject dismisses the panel of the formula being edited, as Escape
// does, and reports whether there was one.
func closeObject(state *editorState) bool {
	o := &state.objects
	if o.editing == nil {
		return false
	}
	o.closed, o.editing = o.editing, nil
	o.shown.Set(nil)
	state.focusText()
	return true
}

// buildObjectPanel shows, under the formula beside the caret, a field with its
// TeX and the formula it makes, and under a footnote's mark a button to the
// other end of the footnote.
func buildObjectPanel(doc *Document, state *editorState, readOnly bool) {
	o := &state.objects
	o.editing, o.closed = nil, nil
	o.draft = ui.NewSignal("").OwnedWrite()
	o.shown = ui.NewSignal[*richtext.Attachment](nil).OwnedWrite()
	text := state.text
	type at struct {
		version      uint64
		anchor, head int
		focused      bool
	}
	ui.Watch(func() at {
		a, c := doc.Selection()
		return at{doc.Rich().Version(), a, c, text.Focused()}
	}, func(now, _ at) { syncObject(doc, state, now.focused, readOnly) })
	g := &state.geometry
	rect := ui.NewMemo(func() ui.Rect {
		g.follow()
		if o.shown.Get() == nil || state.dialogOpen() {
			return ui.Rect{}
		}
		r, ok := doc.AttachmentRect(o.at)
		if !ok {
			return ui.Rect{}
		}
		return r
	})
	anchor := anchorAt(rect.Get)
	ui.Show(func() bool { return rect.Get().H > 0 }, func() {
		ui.AttachTo(anchor, ui.Placement{Offset: 4}, func(panel ui.Element) {
			panel.Style(popupLook, style.Gap(6), style.Padding(8))
			ui.DynamicOn(o.shown.Get, func(object *richtext.Attachment) {
				if object != nil {
					objectPanel(doc, state, object)
				}
			})
		})
	})
}

func objectPanel(doc *Document, state *editorState, object *richtext.Attachment) {
	o := &state.objects
	m := state.m()
	if !isMath(object) {
		label, kind := m.GoToFootnote, richtext.FootnoteDefinition
		if object.Kind == richtext.FootnoteDefinition {
			label, kind = m.GoToReference, richtext.FootnoteReference
		}
		to, found := findObject(ui.Untrack(doc.Text), kind, object.Source)
		ui.Button(label).KeepFocus().Disabled(!found).OnClick(func() {
			o.closed = nil
			state.rememberJump()
			doc.SetSelection(to+1, to+1)
		})
		return
	}
	apply := func() {
		source := strings.TrimSpace(o.draft.Peek())
		at := o.at
		o.closed, o.editing = object, nil
		if source != object.Source && replaceObject(doc, at, object, source) {
			// The formula is a new object now: it stays closed, as the one
			// it replaces would have.
			o.closed = doc.Text().AttributesAt(at).Attachment
		}
		o.shown.Set(nil)
		state.focusText()
	}
	ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
		input := ui.TextInput(o.draft).Placeholder(`E = mc^2`).OnSubmit(apply)
		input.Style(style.Width(320), style.Font("monospace")).Label(m.Formula).OnShortcut(0, ui.KeyEscape, func() { closeObject(state) })
		if o.focus {
			o.focus = false
			input.AutoFocus(ui.FocusOptions{PreventScroll: true})
		}
		ui.PrimaryButton(m.Apply).KeepFocus().OnClick(apply)
	})
	ui.Dynamic(func() {
		draft := strings.TrimSpace(o.draft.Get())
		if draft == "" {
			return
		}
		t := state.c.Theme()
		l := tex.Compile(draft, t.FontSize*1.2, object.Kind == richtext.DisplayMathObject)
		if l.Err != nil {
			ui.Text(l.Err.Error()).Style(style.FontSize(12), style.TextColor(t.Danger), style.MaxWidth(380))
			return
		}
		ink := t.Text
		ui.Box().Label(m.FormulaPreview).Style(style.Width(min(l.Width+4, 380)), style.Height(l.Ascent+l.Descent+8), style.Overflow(style.Clip)).
			Draw(func(p *ui.Painter, r ui.Rect) { l.Draw(p, r.X+2, r.Y+4+l.Ascent, ink) })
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

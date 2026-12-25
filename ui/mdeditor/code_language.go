package mdeditor

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	codeeditor "github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

type codeLanguageDialog struct {
	open        *ui.Signal[bool]
	language    *ui.Signal[string]
	snapshot    richtext.Text
	first, last int
}

func (d *codeLanguageDialog) init() {
	d.open = ui.NewSignal(false).OwnedWrite()
	d.language = ui.NewSignal("").OwnedWrite()
}

func sameCodeBlock(a, b richtext.ParagraphStyle) bool {
	return a.CodeBlock && b.CodeBlock && a.CodeInfo == b.CodeInfo && a.Verbatim == b.Verbatim && a.CodeAlternate == b.CodeAlternate &&
		sameDepth(a, b)
}

// sameDepth reports whether paragraphs of styles a and b are at the same depth
// of quotation and indentation.
func sameDepth(a, b richtext.ParagraphStyle) bool {
	return a.Indent == b.Indent && a.Quote == b.Quote && a.QuoteDepth == b.QuoteDepth
}

// codeCaption is the control of the language of the code block the caret is
// in.
type codeCaption struct {
	shown    bool
	top      float32
	start    int
	language string
}

func buildCodeLanguageMenu(doc *Document, state *editorState, readOnly bool) {
	g := &state.geometry
	caption := ui.NewMemo(func() codeCaption {
		g.follow()
		state.follow()
		_, caret := doc.Selection()
		snapshot := doc.Text()
		st := snapshot.ParagraphStyleAt(caret)
		if !st.CodeBlock || st.Verbatim != richtext.NoVerbatim || state.codeLanguage.open.Get() {
			return codeCaption{}
		}
		start, _ := snapshot.ParagraphRange(caret)
		boxes := g.boxes.Get()
		for i, box := range boxes {
			if box.Start != start {
				continue
			}
			return codeCaption{true, codeBlockTop(snapshot, boxes, i), start, st.CodeLanguage()}
		}
		return codeCaption{}
	})
	label := func() string {
		if language := caption.Get().language; language != "" {
			return language
		}
		return state.m().PlainText
	}
	ui.Show(func() bool { return caption.Get().shown }, func() {
		// In the block's top corner, within its background, beside the copy
		// button.
		toolButton(func() string { return label() + " ▾" }, "", "").
			Style(style.Position(style.Absolute), style.Right(codeControlInset+codeCopyWidth+2), style.Top(func() float32 { return caption.Get().top }),
				style.Height(18), style.MaxWidth(96), style.Padding(0, 4), style.FontSize(11), style.Cursor(style.CursorPointer)).
			Disabled(readOnly).Label(func() string { return fmt.Sprintf(state.m().CodeLanguageOf, label()) }).
			Tooltip(state.m().ChangeCodeLanguage).
			PopoverMenuButton(func(m *ui.Menu) {
				snapshot := ui.Untrack(doc.Text)
				at := caption.Peek().start
				st := snapshot.ParagraphStyleAt(at)
				item := func(title, language string, on bool) {
					m.Item(title).Checked(on).OnClick(func() {
						first, last := codeBlockRange(snapshot, at, st)
						setCodeBlockLanguage(doc, snapshot, first, last, language)
						state.focusText()
					})
				}
				item(state.m().PlainText, "", st.CodeLanguage() == "")
				item("JSX", "jsx", strings.EqualFold(st.CodeLanguage(), "jsx"))
				item("TSX", "tsx", strings.EqualFold(st.CodeLanguage(), "tsx"))
				for _, language := range codeeditor.Languages() {
					name := strings.ToLower(language.Name)
					if len(language.Extensions) > 0 {
						name = strings.TrimPrefix(language.Extensions[0], ".")
					}
					item(language.Name, name, strings.EqualFold(st.CodeLanguage(), name))
				}
				m.Item(state.m().OtherLanguage).OnClick(func() {
					d := &state.codeLanguage
					d.snapshot = snapshot
					d.first, d.last = codeBlockRange(snapshot, at, st)
					d.language.Set(st.CodeLanguage())
					d.open.Set(true)
				})
			})
	})
}

func selectCodeBlock(doc *Document) bool {
	anchor, caret := doc.Selection()
	text := doc.Text()
	style := text.ParagraphStyleAt(caret)
	if !style.CodeBlock {
		return false
	}
	at, _ := text.ParagraphRange(caret)
	first, last := codeBlockRange(text, at, style)
	_, end := text.ParagraphRange(last)
	if anchor < first || anchor > end {
		return false
	}
	if anchor != first || caret != end {
		doc.SetSelection(first, end)
	}
	return true
}

func codeBlockRange(text richtext.Text, at int, style richtext.ParagraphStyle) (first, last int) {
	first, last = at, at
	for first > 0 && sameCodeBlock(style, text.ParagraphStyleAt(first-1)) {
		first, _ = text.ParagraphRange(first - 1)
	}
	for {
		_, end := text.ParagraphRange(last)
		if end >= text.Len() || !sameCodeBlock(style, text.ParagraphStyleAt(end+1)) {
			return first, last
		}
		last = end + 1
	}
}

func setCodeBlockLanguage(doc *Document, snapshot richtext.Text, first, last int, language string) {
	doc.Edit(func(e *richtext.Edit) {
		if !e.Text().Same(snapshot) {
			return
		}
		set := func(s *richtext.ParagraphStyle) { s.CodeInfo = language }
		e.FormatParagraphs(first, last, set)
		// FormatParagraphs generally excludes the start of a trailing paragraph.
		if last > first {
			e.FormatParagraphs(last, last, set)
		}
	})
}

func buildCodeLanguageDialog(doc *Document, state *editorState) {
	dialog := &state.codeLanguage
	ui.Dialog(dialog.open, func(panel ui.Element) {
		apply := func() {
			setCodeBlockLanguage(doc, dialog.snapshot, dialog.first, dialog.last, dialog.language.Peek())
			dialog.open.Set(false)
			state.focusText()
		}
		ui.Text(state.m().CodeLanguage).Style(style.FontSize(18), style.FontWeight(style.Bold))
		ui.TextInput(dialog.language).OnSubmit(apply).Label(state.m().Language).Style(style.Width(215)).AutoFocus()
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			ui.Button(state.m().Cancel).OnClick(func() { dialog.open.Set(false) })
			ui.PrimaryButton(state.m().Apply).OnClick(apply)
		})
	})
}

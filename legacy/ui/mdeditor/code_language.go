package mdeditor

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/legacy/ui"
	codeeditor "github.com/egoist/mygo/legacy/ui/editor"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

type codeLanguageDialog struct {
	open        bool
	language    string
	snapshot    richtext.Text
	first, last int
}

func sameCodeBlock(a, b richtext.ParagraphStyle) bool {
	return a.CodeBlock && b.CodeBlock && a.CodeLanguage == b.CodeLanguage && a.Verbatim == b.Verbatim &&
		a.Indent == b.Indent && a.Quote == b.Quote && a.QuoteDepth == b.QuoteDepth
}

func buildCodeLanguageMenu(c *ui.Context, doc *Document, state *editorState, editor ui.Element, readOnly bool) {
	if state.codeLanguage.open {
		return
	}
	_, caret := doc.Selection()
	snapshot := doc.Text()
	style := snapshot.ParagraphStyleAt(caret)
	if !style.CodeBlock || style.Verbatim != richtext.NoVerbatim {
		return
	}
	start, _ := snapshot.ParagraphRange(caret)
	boxes := doc.VisibleParagraphs()
	for i, box := range boxes {
		if box.Start != start {
			continue
		}
		for i > 0 && sameCodeBlock(style, snapshot.ParagraphStyleAt(boxes[i-1].Start)) {
			i--
		}
		box = boxes[i]
		label := state.m().PlainText
		if style.CodeLanguage != "" {
			label = style.CodeLanguage
		}
		// In the block's top corner, within its background, which starts a
		// little above its first line.
		ui.Button(c, label+" ▾").Absolute().Right(6).Top(max(0, box.Top-5)).Height(18).MaxWidth(96).Padding(0, 4).FontSize(11).KeepFocus().
			Disabled(readOnly).Label(fmt.Sprintf(state.m().CodeLanguageOf, label)).Tooltip(state.m().ChangeCodeLanguage).PopoverMenuButton(func(m *ui.Menu) {
			choose := func(language string) {
				first, last := codeBlockRange(snapshot, start, style)
				setCodeBlockLanguage(doc, snapshot, first, last, language)
				editor.Focus(ui.FocusOptions{PreventScroll: true})
			}
			if m.Item(state.m().PlainText).Checked(style.CodeLanguage == "").Chosen() {
				choose("")
			}
			if m.Item("JSX").Checked(strings.EqualFold(style.CodeLanguage, "jsx")).Chosen() {
				choose("jsx")
			}
			if m.Item("TSX").Checked(strings.EqualFold(style.CodeLanguage, "tsx")).Chosen() {
				choose("tsx")
			}
			for _, language := range codeeditor.Languages() {
				name := strings.ToLower(language.Name)
				if len(language.Extensions) > 0 {
					name = strings.TrimPrefix(language.Extensions[0], ".")
				}
				if m.Item(language.Name).Checked(strings.EqualFold(style.CodeLanguage, name)).Chosen() {
					choose(name)
				}
			}
			if m.Item(state.m().OtherLanguage).Chosen() {
				first, last := codeBlockRange(snapshot, start, style)
				state.codeLanguage = codeLanguageDialog{open: true, language: style.CodeLanguage,
					snapshot: snapshot, first: first, last: last}
			}
		})
		return
	}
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
		set := func(s *richtext.ParagraphStyle) { s.CodeLanguage = language }
		e.FormatParagraphs(first, last, set)
		// FormatParagraphs generally excludes the start of a trailing paragraph.
		if last > first {
			e.FormatParagraphs(last, last, set)
		}
	})
}

func buildCodeLanguageDialog(c *ui.Context, doc *Document, state *editorState, editor ui.Element) {
	dialog := &state.codeLanguage
	if !dialog.open {
		*dialog = codeLanguageDialog{}
		return
	}
	apply := func() {
		setCodeBlockLanguage(doc, dialog.snapshot, dialog.first, dialog.last, dialog.language)
		dialog.open = false
		editor.Focus(ui.FocusOptions{PreventScroll: true})
	}
	ui.Modal(c, &dialog.open, func() {
		ui.Text(c, state.m().CodeLanguage).FontSize(18).Bold()
		if ui.TextInput(c, &dialog.language).Label(state.m().Language).Width(215).AutoFocus().Submitted() {
			apply()
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, state.m().Cancel).Clicked() {
				dialog.open = false
			}
			if ui.PrimaryButton(c, state.m().Apply).Clicked() {
				apply()
			}
		})
	})
}

package mdeditor

import (
	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

// BubbleMenu builds the floating format controls for the current selection as
// a standalone row. Editor places this row with SelectionRects.
func BubbleMenu(c *ui.Context, doc *Document) ui.Element {
	if doc == nil {
		panic("mdeditor: BubbleMenu requires a non-nil Document")
	}
	box := ui.Box(c)
	state := ui.Local(box, "mdeditor-bubble", func() editorState { return editorState{} })
	box.Children(func() { bubbleButtons(c, doc, state) })
	return box
}

func bubbleButtons(c *ui.Context, doc *Document, state *editorState) {
	t := c.Theme()
	msg := state.m()
	formatting := doc.Formatting()
	button := func(label, name string, on bool, run func()) ui.Element {
		b := ui.Button(c, label).KeepFocus().Label(name).Padding(3, 6).Role(ui.RoleToggleButton).Checked(on)
		if on {
			b = b.Background(t.Accent.Alpha(0.18))
		}
		if b.Clicked() {
			run()
		}
		return b
	}
	ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
		ui.PopoverMenuButton(c, "T⌄", func(m *ui.Menu) {
			for _, item := range msg.Blocks[:9] {
				item := item
				if m.Item(item.Title).Chosen() {
					doc.FormatParagraphs(func(p *richtext.ParagraphStyle) { setSlashStyle(item, p) })
				}
			}
		}).KeepFocus().Label(msg.TurnInto)
		button("B", msg.Bold, formatting.Bold == richtext.FormatOn, doc.ToggleBold).Bold()
		button("I", msg.Italic, formatting.Italic == richtext.FormatOn, doc.ToggleItalic).Italic()
		button("S", msg.Strikethrough, formatting.Strikethrough == richtext.FormatOn, doc.ToggleStrikethrough).Strikethrough()
		button("</>", msg.CodeInline, formatting.Code == richtext.FormatOn, doc.ToggleCode)
		button("▧", msg.Highlight, formatting.Highlight == richtext.FormatOn, doc.ToggleHighlight)
		highlightColorMenu(c, doc, msg, false)
		ui.PopoverMenuButton(c, "A⌄", func(m *ui.Menu) {
			colorsMenu(m, msg, func(text bool, color ui.Color) { setSelectionColor(doc, text, color) })
		}).KeepFocus().Label(msg.TextAndHighlight)
		link := button("↗", msg.Link, formatting.Link != "", func() { openLink(doc, state) })
		buildLinkPopover(c, doc, state, link, false)
	})
}

func buildBubbleMenu(c *ui.Context, doc *Document, state *editorState, text ui.Element) {
	found := state.find.selected(doc)
	if text.Pressed() || found || state.find.open && !text.Focused() || doc.Formatting().Paragraph.CodeBlock {
		// While searching, the selection is the search's, or the keys are in
		// its bar.
		return
	}
	rects, ok := doc.SelectionRects()
	if !ok || len(rects) == 0 {
		caretLink(c, doc, state)
		return
	}
	top := rects[0]
	for _, rect := range rects[1:] {
		if rect.Y < top.Y || rect.Y == top.Y && rect.X < top.X {
			top = rect
		}
	}
	anchor := ui.Box(c).Absolute().Left(top.X).Top(top.Y-8).Size(top.W, 1).PassThrough()
	ui.Overlay(c, func() {
		panel := ui.Box(c).AttachTo(anchor, ui.AnchorTopLeft, ui.AnchorBottomLeft).KeepFocus().
			Background(c.Theme().Surface).Border(1, c.Theme().Border).Radius(c.Theme().Radius).Padding(3).
			Label(state.m().SelectionFormatting)
		panel.Children(func() { bubbleButtons(c, doc, state) })
	})
}

// caretLink shows the link field, which Mod-K opens, at the caret, when
// nothing selected and no toolbar holds it: in an editor without its
// toolbar, the caret in a link is how the link is edited, as SetLink edits
// the whole of it.
func caretLink(c *ui.Context, doc *Document, state *editorState) {
	if !state.linkOpen || state.linkAnchored {
		return
	}
	r, ok := doc.CaretRect()
	if !ok {
		return
	}
	anchor := ui.Box(c).Absolute().Left(r.X).Top(r.Y).Size(max(r.W, 1), r.H).PassThrough()
	buildLinkPopover(c, doc, state, anchor, false)
}

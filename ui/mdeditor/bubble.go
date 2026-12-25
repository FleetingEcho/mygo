package mdeditor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// BubbleMenu builds the floating format controls for the current selection as
// a standalone row. Editor places this row with SelectionRects.
func BubbleMenu(doc *Document) ui.Element {
	if doc == nil {
		panic("mdeditor: BubbleMenu requires a non-nil Document")
	}
	box := ui.Box()
	box.Children(func() {
		state := newState(doc, Options{})
		link := bubbleButtons(doc, state)
		buildLinkPopover(doc, state, link, false)
	})
	return box
}

// bubbleButtons builds the formats over a selection and returns the button of
// the link.
func bubbleButtons(doc *Document, state *editorState) (link ui.Element) {
	msg := state.m()
	on := func(get func(richtext.Formatting) richtext.FormatState) func() bool {
		return func() bool { return get(doc.Formatting()) == richtext.FormatOn }
	}
	ui.Row().Style(style.Gap(2), style.Align(style.Center)).Children(func() {
		toolButton("T⌄", msg.TurnInto, "").PopoverMenuButton(func(m *ui.Menu) {
			for _, item := range msg.Blocks[:min(len(msg.Blocks), 9)] {
				m.Item(item.Title).OnClick(func() {
					first, last := state.touched()
					doc.Edit(func(e *richtext.Edit) { turnInto(e, first, last+1, item) })
				})
			}
		})
		toggleButton("B", msg.Bold, "", on(func(f richtext.Formatting) richtext.FormatState { return f.Bold }), doc.ToggleBold).Style(style.FontWeight(style.Bold))
		toggleButton("I", msg.Italic, "", on(func(f richtext.Formatting) richtext.FormatState { return f.Italic }), doc.ToggleItalic).Style(style.Italic(true))
		toggleButton("S", msg.Strikethrough, "", on(func(f richtext.Formatting) richtext.FormatState { return f.Strikethrough }), doc.ToggleStrikethrough).Style(style.Strikethrough(true))
		toggleButton("</>", msg.CodeInline, "", on(func(f richtext.Formatting) richtext.FormatState { return f.Code }), doc.ToggleCode)
		toggleButton("▧", msg.Highlight, "", on(func(f richtext.Formatting) richtext.FormatState { return f.Highlight }), doc.ToggleHighlight)
		highlightColorMenu(doc, msg, false)
		toolButton("A⌄", msg.TextAndHighlight, "").PopoverMenuButton(func(m *ui.Menu) {
			colorsMenu(m, msg, func(text bool, color style.Color) { setSelectionColor(doc, text, color) })
		})
		link = toggleButton("↗", msg.Link, "", func() bool { return doc.Formatting().Link != "" }, func() { openLink(doc, state) })
	})
	return link
}

// popupLook is the look of what floats over the text.
var popupLook = style.Of(style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
	style.Radius(8), style.Padding(4))

// anchorAt is a box in the editor's host for what floats to attach to, at the
// rectangle r returns.
func anchorAt(r func() ui.Rect) ui.Element {
	return ui.Box().PassThrough(true).Style(style.Position(style.Absolute),
		style.Left(func() float32 { return r().X }), style.Top(func() float32 { return r().Y }),
		style.Width(func() float32 { return max(r().W, 1) }), style.Height(func() float32 { return max(r().H, 1) }))
}

func buildBubbleMenu(doc *Document, state *editorState) {
	g := &state.geometry
	text := state.text
	selection := func() ui.Rect {
		g.follow()
		return ui.Rect{X: g.sel.X, Y: g.sel.Y - 8, W: g.sel.W, H: 1}
	}
	anchor := anchorAt(selection)
	shown := ui.NewMemo(func() bool {
		g.follow()
		state.follow()
		// While searching, the selection is the search's, or the keys are in
		// its bar.
		if g.pressed.Get() || state.dialogOpen() || g.sel.W == 0 {
			return false
		}
		if a, c := doc.Selection(); a == c {
			return false
		}
		// Blocks selected whole are not formatted as text, and the
		// toolbar would cover the block above.
		if state.blocksSelected() {
			return false
		}
		if state.find.selected(doc) || state.find.open.Get() && !text.Focused() {
			return false
		}
		return !doc.Formatting().Paragraph.CodeBlock
	})
	ui.Show(shown, func() {
		ui.AttachTo(anchor, ui.Placement{Side: ui.SideTop}, func(panel ui.Element) {
			panel.KeepFocus().Style(popupLook, style.Padding(3)).Label(state.m().SelectionFormatting)
			bubbleButtons(doc, state)
		})
	})
}

// buildCaretLink shows the link field, which Mod-K opens, at the caret, when
// no toolbar holds it: in an editor without its toolbar, the caret in a link
// is how the link is edited, as SetLink edits the whole of it.
func buildCaretLink(doc *Document, state *editorState) {
	if state.linkAnchored {
		return
	}
	g := &state.geometry
	anchor := anchorAt(func() ui.Rect { g.follow(); return g.caret })
	buildLinkPopover(doc, state, anchor, false)
}

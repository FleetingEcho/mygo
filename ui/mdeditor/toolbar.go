package mdeditor

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Toolbar creates the Simple formatting toolbar as a standalone component.
// Pass no options for the standard controls. ToolbarOptions{Zoom:true} adds
// zoom controls.
func Toolbar(c *ui.Context, doc *Document, options ...ToolbarOptions) ui.Element {
	if doc == nil {
		panic("mdeditor: Toolbar requires a non-nil Document")
	}
	if len(options) > 1 {
		panic("mdeditor: Toolbar takes at most one ToolbarOptions")
	}
	var config ToolbarOptions
	if len(options) == 1 {
		config = options[0]
	}
	box := ui.Box(c)
	state := ui.Local(box, "mdeditor-toolbar", func() editorState {
		return editorState{zoom: 1, services: c.Services()}
	})
	state.services = c.Services()
	box.Children(func() {
		drainImageResults(doc, state)
		toolbarRow(c, doc, doc.Rich(), &config, state, false, nil)
	})
	return box
}

func toolbar(c *ui.Context, doc *Document, rich *richtext.Document, config *ToolbarOptions, state *editorState, readOnly bool, dark *bool) ui.Element {
	return ui.Column(c).MinWidth(0).Children(func() {
		toolbarRow(c, doc, rich, config, state, readOnly, dark)
		ui.Box(c).Height(1).FillWidth().Background(c.Theme().Border)
	})
}

func toolbarRow(c *ui.Context, doc *Document, rich *richtext.Document, config *ToolbarOptions, state *editorState, readOnly bool, dark *bool) {
	ui.Row(c).MinWidth(0).AlignItems(ui.Center).Padding(0, 4, 0, 0).Children(func() {
		ui.Toolbar(c, func() { toolbarItems(c, doc, rich, config, state, readOnly, dark) }).Label("Formatting").Grow(1)
		ink := c.Theme().Text
		ui.Button(c, "").Size(28, 24).KeepFocus().Label("More document actions").Tooltip("More document actions").
			Draw(func(p *ui.Painter, r ui.Rect) {
				x, y := r.X+r.W/2, r.Y+r.H/2
				for _, dx := range [...]float32{-5, 0, 5} {
					p.Fill(ui.Rect{X: x + dx - 1, Y: y - 1, W: 2, H: 2}, ink, 1)
				}
			}).PopoverMenuButton(func(m *ui.Menu) {
			if m.Item("Copy Markdown").Chosen() {
				c.WriteClipboard(doc.Markdown())
			}
			if m.Item("Download Markdown").Disabled(state.downloadMarkdown == nil).Chosen() {
				state.downloadMarkdown(doc.Markdown())
			}
		})
	})
}

func toolbarItems(c *ui.Context, doc *Document, rich *richtext.Document, config *ToolbarOptions, state *editorState, readOnly bool, dark *bool) {
	t := c.Theme()
	f := doc.Formatting()
	divider := func() { ui.Box(c).Width(1).Height(20).Background(t.Border) }
	button := func(text, label, tip string, on, toggle, disabled bool, run func()) ui.Element {
		b := ui.Button(c, text).KeepFocus().Label(label).Tooltip(tip).Padding(3, 7).MinWidth(28).Disabled(disabled)
		if toggle {
			b = b.Role(ui.RoleToggleButton).Checked(on)
		}
		if on {
			b = b.Background(t.Accent.Alpha(0.18))
		}
		if b.Clicked() {
			run()
		}
		return b
	}
	action := func(text, label, tip string, disabled bool, run func()) ui.Element {
		return button(text, label, tip, false, false, disabled, run)
	}
	format := func(text, label, tip string, on richtext.FormatState, run func()) ui.Element {
		return button(text, label, tip, on == richtext.FormatOn, true, readOnly, run)
	}

	action("↶", "Undo", "Undo", readOnly || !doc.CanUndo(), doc.Undo)
	action("↷", "Redo", "Redo", readOnly || !doc.CanRedo(), doc.Redo)
	if config.Minimal {
		if dark != nil {
			ui.Spacer(c)
			button("◐", "Toggle theme", "Toggle light and dark themes", *dark, false, false, func() { *dark = !*dark })
		}
		return
	}
	divider()

	heading := "H⌄"
	if !f.ParagraphsMixed && f.Paragraph.Heading > 0 {
		heading = fmt.Sprintf("H%d⌄", f.Paragraph.Heading)
	}
	ui.PopoverMenuButton(c, heading, func(m *ui.Menu) {
		for level := 0; level <= 4; level++ {
			level := level
			label := "Body"
			if level > 0 {
				label = fmt.Sprintf("Heading %d", level)
			}
			active := !f.ParagraphsMixed && f.Paragraph.Heading == level
			if m.Item(label).Checked(active).Chosen() {
				if active && level > 0 {
					doc.SetHeading(0)
				} else {
					doc.SetHeading(level)
				}
			}
		}
	}).KeepFocus().Label("Paragraph style")

	ui.PopoverMenuButton(c, "≡⌄", func(m *ui.Menu) {
		for _, item := range []struct {
			label string
			kind  richtext.ListKind
		}{{"Bullet list", richtext.Bullets}, {"Ordered list", richtext.Numbers}, {"Task list", richtext.Tasks}} {
			item := item
			active := !f.ParagraphsMixed && f.Paragraph.List == item.kind
			if m.Item(item.label).Checked(active).Chosen() {
				doc.ToggleList(item.kind)
			}
		}
	}).KeepFocus().Label("List")
	button("❝", "Blockquote", "Blockquote (Mod-Shift-B)", f.Paragraph.Quote, true, readOnly, doc.ToggleQuote)
	button("{}", "Code block", "Code block (Mod-Alt-C)", f.Paragraph.CodeBlock, true, readOnly, doc.ToggleCodeBlock)
	divider()

	format("B", "Bold", "Bold (Mod-B)", f.Bold, doc.ToggleBold).Bold()
	format("I", "Italic", "Italic (Mod-I)", f.Italic, doc.ToggleItalic).Italic()
	format("S", "Strikethrough", "Strikethrough (Mod-Shift-S)", f.Strikethrough, doc.ToggleStrikethrough).Strikethrough()
	format("</>", "Inline code", "Code (Mod-E)", f.Code, doc.ToggleCode)
	format("U", "Underline", "Underline (Mod-U)", f.Underline, doc.ToggleUnderline).Underline()
	format("▧", "Highlight", "Highlight (Mod-Shift-H)", f.Highlight, doc.ToggleHighlight)
	highlightColorMenu(c, doc, readOnly)
	link := button("↗", "Link", "Link (Mod-K)", f.Link != "", true, false, func() { openLink(doc, state) })
	buildLinkPopover(c, doc, state, link, readOnly)
	divider()

	button("x²", "Superscript", "Superscript (Mod-.)", f.Superscript == richtext.FormatOn, true, readOnly, doc.ToggleSuperscript)
	button("x₂", "Subscript", "Subscript (Mod-,)", f.Subscript == richtext.FormatOn, true, readOnly, doc.ToggleSubscript)
	divider()

	for _, alignment := range []struct {
		text, label, tip string
		align            ui.Align
		on               bool
		run              func()
	}{
		{"⇤", "Align left", "Align left (Mod-Shift-L)", ui.Start, !f.ParagraphsMixed && !f.Paragraph.Justify && f.Paragraph.Align == ui.Start, func() { doc.SetAlign(ui.Start) }},
		{"↔", "Align center", "Align center (Mod-Shift-E)", ui.Center, !f.ParagraphsMixed && !f.Paragraph.Justify && f.Paragraph.Align == ui.Center, func() { doc.SetAlign(ui.Center) }},
		{"⇥", "Align right", "Align right (Mod-Shift-R)", ui.End, !f.ParagraphsMixed && !f.Paragraph.Justify && f.Paragraph.Align == ui.End, func() { doc.SetAlign(ui.End) }},
		{"☰", "Justify", "Justify (Mod-Shift-J)", ui.Start, !f.ParagraphsMixed && f.Paragraph.Justify, func() { doc.SetJustify(true) }},
	} {
		alignment := alignment
		button(alignment.text, alignment.label, alignment.tip, alignment.on, true, readOnly, alignment.run)
	}
	divider()
	action("", "Add image", "Add image (Mod-Shift-I)", readOnly || state.imagePicker == nil || state.imageLoading, func() { startImagePicker(state) }).Children(func() {
		ui.Box(c).Size(14, 14).Draw(func(p *ui.Painter, r ui.Rect) {
			x, y := r.X, r.Y
			p.Stroke(ui.Rect{X: x + 1, Y: y + 1, W: 12, H: 12}, t.Text, 2, 1.2)
			p.Fill(ui.Rect{X: x + 4, Y: y + 4, W: 2, H: 2}, t.Text, 1)
			p.StrokePolyline([][2]float32{{x + 2, y + 11}, {x + 5, y + 8}, {x + 7, y + 10}, {x + 10, y + 7}, {x + 12, y + 9}}, 1.2, t.Text)
		})
		ui.Text(c, "Add").SingleLine()
	})

	if config.Zoom {
		divider()
		action("−", "Zoom out", "Zoom out", false, func() {
			state.zoom = max(0.5, state.zoom-0.1)
			c.SetZoom(state.zoom)
		})
		action(fmt.Sprintf("%.0f%%", state.zoom*100), "Zoom level", "Reset zoom", false, func() {
			state.zoom = 1
			c.SetZoom(1)
		})
		action("+", "Zoom in", "Zoom in", false, func() {
			state.zoom = min(2, state.zoom+0.1)
			c.SetZoom(state.zoom)
		})
	}
	if dark != nil {
		ui.Spacer(c)
		button("◐", "Toggle theme", "Toggle light and dark themes", *dark, false, false, func() { *dark = !*dark })
	}
}

func buildLinkPopover(c *ui.Context, doc *Document, state *editorState, anchor ui.Element, readOnly bool) {
	ui.Popover(c, anchor, &state.linkOpen, func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c, &state.linkURL).Placeholder("https://").Width(240).AutoFocus().Label("URL").Disabled(readOnly)
			apply := func() {
				if readOnly {
					return
				}
				doc.SetLink(strings.TrimSpace(state.linkURL))
				state.linkOpen = false
			}
			if input.Submitted() {
				apply()
			}
			if ui.PrimaryButton(c, "Apply").Disabled(readOnly).Clicked() {
				apply()
			}
			link := doc.Formatting().Link
			if ui.Button(c, "Open").Disabled(!ui.SafeToOpen(link)).Clicked() {
				c.Services().OpenURL(link)
				state.linkOpen = false
			}
			if ui.Button(c, "Remove").Disabled(readOnly || link == "").Clicked() {
				doc.SetLink("")
				state.linkOpen = false
			}
		})
	})
}

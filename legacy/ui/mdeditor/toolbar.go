package mdeditor

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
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
	state.msg = config.Messages.messages()
	box.Children(func() {
		drainImageResults(doc, state)
		toolbarRow(c, doc, doc.Rich(), &config, state, false)
	})
	return box
}

func toolbar(c *ui.Context, doc *Document, rich *richtext.Document, config *ToolbarOptions, state *editorState, readOnly bool) ui.Element {
	return ui.Column(c).MinWidth(0).Children(func() {
		toolbarRow(c, doc, rich, config, state, readOnly)
		ui.Box(c).Height(1).FillWidth().Background(c.Theme().Border)
	})
}

// toolbarRow is the formatting controls and, at their right, the buttons of the
// whole document: its source, copying it and downloading it.
func toolbarRow(c *ui.Context, doc *Document, rich *richtext.Document, config *ToolbarOptions, state *editorState, readOnly bool) {
	m := state.m()
	icons := toolbarIcons()
	ui.Row(c).MinWidth(0).AlignItems(ui.Center).Children(func() {
		ui.Toolbar(c, func() { toolbarItems(c, doc, rich, config, state, readOnly) }).Label(m.Formatting).Grow(1).Width(0).MinWidth(0)
		ui.Toolbar(c, func() {
			if state.sourceEnabled {
				label, tip, on := m.Source, m.SourceTip, state.inSource()
				if on {
					label, tip = m.EditorButton, m.EditorTip
				}
				b := iconButton(c, icons.code, label, false).Tooltip(tip).Role(ui.RoleToggleButton).Checked(on)
				if on {
					b = b.Background(c.Theme().Accent.Alpha(0.18))
				}
				if b.Clicked() {
					state.sourceToggle = true
					state.services.Invalidate()
				}
			}
			if iconButton(c, icons.copy, m.CopyMarkdown, false).Clicked() {
				c.WriteClipboard(doc.Markdown())
			}
			if iconButton(c, icons.download, m.DownloadMarkdown, state.downloadMarkdown == nil).Clicked() {
				state.downloadMarkdown(doc.Markdown())
			}
			if state.settingsEnabled && iconButton(c, icons.settings, m.Settings, false).Clicked() {
				openSettings(doc, state)
			}
		}).Label(m.DocumentActions).Gap(0).Padding(c.Theme().Space(1), c.Theme().Space(1), c.Theme().Space(1), 0).Shrink(0)
	})
}

func toolbarItems(c *ui.Context, doc *Document, rich *richtext.Document, config *ToolbarOptions, state *editorState, readOnly bool) {
	t := c.Theme()
	m := state.m()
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

	icons := toolbarIcons()
	history := func(icon *ui.SVG, label string, disabled bool, run func()) {
		if iconButton(c, icon, label, disabled).Clicked() {
			run()
		}
	}
	if state.inSource() {
		// The source is edited as text, which has its own undo.
		return
	}
	history(icons.undo, m.Undo, readOnly || !doc.CanUndo(), doc.Undo)
	history(icons.redo, m.Redo, readOnly || !doc.CanRedo(), doc.Redo)
	if config.Minimal {
		if config.FontSize {
			fontSizeControl(c, doc, state)
		}
		if config.LineHeight {
			lineHeightControl(c, doc, state)
		}
		return
	}
	divider()

	heading := "H⌄"
	if !f.ParagraphsMixed && f.Paragraph.Heading > 0 {
		heading = fmt.Sprintf("H%d⌄", f.Paragraph.Heading)
	}
	ui.PopoverMenuButton(c, heading, func(menu *ui.Menu) {
		for level := 0; level <= 4; level++ {
			level := level
			label := m.Body
			if level > 0 {
				label = fmt.Sprintf(m.Heading, level)
			}
			active := !f.ParagraphsMixed && f.Paragraph.Heading == level
			if menu.Item(label).Checked(active).Chosen() {
				if active && level > 0 {
					doc.SetHeading(0)
				} else {
					doc.SetHeading(level)
				}
			}
		}
	}).KeepFocus().Label(m.ParagraphStyle).Disabled(readOnly)

	ui.PopoverMenuButton(c, "≡⌄", func(menu *ui.Menu) {
		for _, item := range []struct {
			label string
			kind  richtext.ListKind
		}{{m.BulletList, richtext.Bullets}, {m.NumberedList, richtext.Numbers}, {m.TaskList, richtext.Tasks}} {
			item := item
			active := !f.ParagraphsMixed && f.Paragraph.List == item.kind
			if menu.Item(item.label).Checked(active).Chosen() {
				doc.ToggleList(item.kind)
			}
		}
	}).KeepFocus().Label(m.List).Disabled(readOnly)
	button("❝", m.Blockquote, m.Blockquote+" (Mod-Shift-B)", f.Paragraph.Quote, true, readOnly, doc.ToggleQuote)
	button("{}", m.CodeBlock, m.CodeBlock+" (Mod-Alt-C)", f.Paragraph.CodeBlock, true, readOnly, doc.ToggleCodeBlock)
	divider()

	format("B", m.Bold, m.Bold+" (Mod-B)", f.Bold, doc.ToggleBold).Bold()
	format("I", m.Italic, m.Italic+" (Mod-I)", f.Italic, doc.ToggleItalic).Italic()
	format("S", m.Strikethrough, m.Strikethrough+" (Mod-Shift-S)", f.Strikethrough, doc.ToggleStrikethrough).Strikethrough()
	format("</>", m.InlineCode, m.InlineCode+" (Mod-E)", f.Code, doc.ToggleCode)
	format("U", m.Underline, m.Underline+" (Mod-U)", f.Underline, doc.ToggleUnderline).Underline()
	format("▧", m.Highlight, m.Highlight+" (Mod-Shift-H)", f.Highlight, doc.ToggleHighlight)
	highlightColorMenu(c, doc, m, readOnly)
	link := button("↗", m.Link, m.Link+" (Mod-K)", f.Link != "", true, false, func() { openLink(doc, state) })
	buildLinkPopover(c, doc, state, link, readOnly)
	divider()

	button("x²", m.Superscript, m.Superscript+" (Mod-.)", f.Superscript == richtext.FormatOn, true, readOnly, doc.ToggleSuperscript)
	button("x₂", m.Subscript, m.Subscript+" (Mod-,)", f.Subscript == richtext.FormatOn, true, readOnly, doc.ToggleSubscript)
	divider()

	for _, alignment := range []struct {
		text, label, tip string
		align            ui.Align
		on               bool
		run              func()
	}{
		{"⇤", m.AlignLeft, m.AlignLeft + " (Mod-Shift-L)", ui.Start, !f.ParagraphsMixed && !f.Paragraph.Justify && f.Paragraph.Align == ui.Start, func() { doc.SetAlign(ui.Start) }},
		{"↔", m.AlignCenter, m.AlignCenter + " (Mod-Shift-E)", ui.Center, !f.ParagraphsMixed && !f.Paragraph.Justify && f.Paragraph.Align == ui.Center, func() { doc.SetAlign(ui.Center) }},
		{"⇥", m.AlignRight, m.AlignRight + " (Mod-Shift-R)", ui.End, !f.ParagraphsMixed && !f.Paragraph.Justify && f.Paragraph.Align == ui.End, func() { doc.SetAlign(ui.End) }},
		{"☰", m.Justify, m.Justify + " (Mod-Shift-J)", ui.Start, !f.ParagraphsMixed && f.Paragraph.Justify, func() { doc.SetJustify(true) }},
	} {
		alignment := alignment
		button(alignment.text, alignment.label, alignment.tip, alignment.on, true, readOnly, alignment.run)
	}
	divider()
	action("", m.AddImage, m.AddImage+" (Mod-Shift-I)", readOnly || state.imagePicker == nil || state.imageLoading, func() { startImagePicker(state) }).Children(func() {
		ui.Box(c).Size(14, 14).Draw(func(p *ui.Painter, r ui.Rect) {
			x, y := r.X, r.Y
			p.Stroke(ui.Rect{X: x + 1, Y: y + 1, W: 12, H: 12}, t.Text, 2, 1.2)
			p.Fill(ui.Rect{X: x + 4, Y: y + 4, W: 2, H: 2}, t.Text, 1)
			p.StrokePolyline([][2]float32{{x + 2, y + 11}, {x + 5, y + 8}, {x + 7, y + 10}, {x + 10, y + 7}, {x + 12, y + 9}}, 1.2, t.Text)
		})
		ui.Text(c, m.Add).SingleLine()
	})

	if config.FontSize {
		fontSizeControl(c, doc, state)
	}
	if config.LineHeight {
		lineHeightControl(c, doc, state)
	}
	if config.Zoom {
		divider()
		action("−", m.ZoomOut, m.ZoomOut, false, func() {
			state.zoom = max(0.5, state.zoom-0.1)
			c.SetZoom(state.zoom)
		})
		action(fmt.Sprintf("%.0f%%", state.zoom*100), m.ZoomLevel, m.ResetZoom, false, func() {
			state.zoom = 1
			c.SetZoom(1)
		})
		action("+", m.ZoomIn, m.ZoomIn, false, func() {
			state.zoom = min(2, state.zoom+0.1)
			c.SetZoom(state.zoom)
		})
	}
}

func buildLinkPopover(c *ui.Context, doc *Document, state *editorState, anchor ui.Element, readOnly bool) {
	state.linkAnchored = true
	m := state.m()
	ui.Popover(c, anchor, &state.linkOpen, func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c, &state.linkURL).Placeholder("https://").Width(240).AutoFocus().Label(m.LinkURL).Disabled(readOnly)
			apply := func() {
				if readOnly {
					return
				}
				doc.SetLink(normalizeLinkURL(state.linkURL))
				state.linkOpen = false
			}
			if input.Submitted() {
				apply()
			}
			if ui.PrimaryButton(c, m.Apply).Disabled(readOnly).Clicked() {
				apply()
			}
			link := doc.Formatting().Link
			if ui.Button(c, m.Open).Disabled(!ui.SafeToOpen(link) && !state.canOpenLocal(link)).Clicked() {
				if ui.SafeToOpen(link) {
					c.Services().OpenURL(link)
				} else {
					state.openLocal(link)
				}
				state.linkOpen = false
			}
			if ui.Button(c, m.Remove).Disabled(readOnly || link == "").Clicked() {
				doc.SetLink("")
				state.linkOpen = false
			}
		})
	})
}

// fileExtensions are the endings that make "name.ext" a file beside the
// document, not a web address, when a link is typed without a scheme.
var fileExtensions = map[string]bool{
	"md": true, "mdx": true, "markdown": true, "txt": true, "png": true, "jpg": true, "jpeg": true,
	"gif": true, "svg": true, "webp": true, "pdf": true, "go": true, "js": true, "ts": true,
	"json": true, "yml": true, "yaml": true, "html": true, "htm": true, "css": true, "csv": true,
	"zip": true, "py": true, "rs": true, "toml": true, "xml": true, "log": true, "sh": true,
}

// normalizeLinkURL is the link as the user meant it: what they typed, trimmed,
// with https:// before a web address written without a scheme and mailto:
// before an email address. Anchors, paths and files stay as typed.
func normalizeLinkURL(typed string) string {
	link := strings.TrimSpace(typed)
	if link == "" || strings.ContainsAny(link, " \t") {
		return link
	}
	switch link[0] {
	case '#', '/', '.', '?', '~':
		return link
	}
	if i := strings.IndexByte(link, ':'); i > 0 {
		scheme := link[:i]
		isScheme := true
		for j, r := range scheme {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || j > 0 && (r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.')) {
				isScheme = false
				break
			}
		}
		// "localhost:3000" and "example.com:8080" have a port, not a scheme.
		if isScheme && !strings.Contains(scheme, ".") && !(i+1 < len(link) && link[i+1] >= '0' && link[i+1] <= '9') {
			return link
		}
	}
	host := link
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if at := strings.IndexByte(host, '@'); at > 0 && !strings.Contains(link, "/") && strings.Contains(host[at:], ".") {
		return "mailto:" + link
	}
	if strings.HasPrefix(strings.ToLower(host), "www.") || host == "localhost" || strings.HasPrefix(host, "localhost:") {
		return "https://" + link
	}
	dot := strings.LastIndexByte(host, '.')
	if i := strings.IndexByte(host, ':'); i >= 0 {
		dot = strings.LastIndexByte(host[:i], '.')
		host = host[:i]
	}
	if dot <= 0 || dot == len(host)-1 {
		return link
	}
	tld := strings.ToLower(host[dot+1:])
	for _, r := range tld {
		if r < 'a' || r > 'z' {
			return link
		}
	}
	if len(tld) < 2 || fileExtensions[tld] && !strings.ContainsAny(link, "/?#") {
		return link
	}
	return "https://" + link
}

package mdeditor

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Toolbar creates the Simple formatting toolbar as a standalone component.
// Pass no options for the standard controls. ToolbarOptions{Zoom:true} adds
// zoom controls.
func Toolbar(doc *Document, options ...ToolbarOptions) ui.Element {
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
	box := ui.Column().Style(style.MinWidth(0), style.Align(style.Stretch))
	box.Children(func() {
		state := newState(doc, Options{Messages: config.Messages})
		toolbarRow(doc, &config, state, false)
	})
	return box
}

func toolbar(doc *Document, config *ToolbarOptions, state *editorState, readOnly bool) {
	ui.Column().Style(style.MinWidth(0), style.Align(style.Stretch)).Children(func() {
		toolbarRow(doc, config, state, readOnly)
		rule()
	})
}

// rule is a line across.
func rule() ui.Element {
	return ui.Box().Style(style.Height(1), style.NoShrink(true), style.Background(style.Palette.Border))
}

// pressed marks a button of a format or a mode that is on.
var pressedLook = style.Background(style.Palette.Accent.Alpha(0.18))

// toolButton is a button of the editor's bars: text on a small face, which
// leaves the keyboard where it is.
func toolButton[V ui.StringValue](text V, label, tip string) ui.Element {
	b := ui.Button("").KeepFocus().Style(style.Padding(3, 7), style.MinWidth(28))
	// The text is a child of its own: a changing one would otherwise name the
	// button again over label.
	b.Children(func() { ui.Text(text).Style(style.NoWrap(true), style.MaxLines(1)) })
	b.Label(label)
	if tip != "" {
		b.Tooltip(tip)
	}
	return b
}

// toggleButton is a toolButton that is on or off.
func toggleButton[V ui.StringValue](text V, label, tip string, on func() bool, run func()) ui.Element {
	return toolButton(text, label, tip).Role(ui.RoleToggleButton).Checked(on).Style(style.When(on, pressedLook)).OnClick(run)
}

// toolbarRow is the formatting controls and, at their right, the buttons of the
// whole document: its source, copying it and downloading it.
func toolbarRow(doc *Document, config *ToolbarOptions, state *editorState, readOnly bool) {
	m := state.m()
	icons := toolbarIcons()
	ui.Row().Style(style.MinWidth(0), style.Align(style.Center)).Children(func() {
		ui.Toolbar(func() {
			// The source is edited as text, which has its own undo.
			ui.Show(func() bool { state.follow(); return state.mode() == modeText }, func() {
				toolbarItems(doc, config, state, readOnly)
			})
		}).Label(m.Formatting).Style(style.Grow(1), style.Width(0), style.MinWidth(0))
		ui.Toolbar(func() {
			if state.settingsEnabled {
				ui.Show(func() bool { state.follow(); return state.mode() == modeText }, func() {
					toolButton("↗", m.GoToHeading, m.GoToHeading).OnClick(func() { state.jumpOpen.Set(true) })
					ui.Show(func() bool { state.follow(); return len(state.back) > 0 || len(state.forward) > 0 }, func() {
						toolButton("←", m.GoBack, m.GoBack).Disabled(func() bool { state.follow(); return len(state.back) == 0 }).OnClick(func() { state.navigate(false) })
						toolButton("→", m.GoForward, m.GoForward).Disabled(func() bool { state.follow(); return len(state.forward) == 0 }).OnClick(func() { state.navigate(true) })
					})
				})
			}
			if state.sourceEnabled {
				on := func() bool { state.follow(); return state.inSource() }
				iconButton(icons.code, m.Source).
					Label(func() string {
						if on() {
							return m.EditorButton
						}
						return m.Source
					}).
					Tooltip(func() string {
						if on() {
							return m.EditorTip
						}
						return m.SourceTip
					}).
					Role(ui.RoleToggleButton).Checked(on).Style(style.When(on, pressedLook)).
					OnClick(func() { toggleSource(doc, state) })
			}
			iconButton(icons.copy, m.CopyMarkdown).OnClick(func() { state.withMarkdown(state.c.WriteClipboard) })
			iconButton(icons.download, m.DownloadMarkdown).Disabled(state.downloadMarkdown == nil).
				OnClick(func() { state.withMarkdown(state.downloadMarkdown) })
			if state.settingsEnabled {
				iconButton(icons.settings, m.Settings).OnClick(func() { openSettings(doc, state) })
			}
		}).Label(m.DocumentActions).Style(style.Gap(0), style.Padding(4, 4, 4, 0), style.NoShrink(true))
	})
}

func toolbarDivider() {
	ui.Box().Style(style.Width(1), style.Height(20), style.Background(style.Palette.Border))
}

func toolbarItems(doc *Document, config *ToolbarOptions, state *editorState, readOnly bool) {
	m := state.m()
	icons := toolbarIcons()
	f := doc.Formatting
	format := func(text, label, tip string, on func(richtext.Formatting) bool, run func()) ui.Element {
		return toggleButton(text, label, tip, func() bool { return on(f()) }, run).Disabled(readOnly)
	}

	iconButton(icons.undo, m.Undo).Disabled(func() bool { return readOnly || !doc.CanUndo() }).OnClick(doc.Undo)
	iconButton(icons.redo, m.Redo).Disabled(func() bool { return readOnly || !doc.CanRedo() }).OnClick(doc.Redo)
	sizeControls := func() {
		if config.FontSize {
			fontSizeControl(doc, state)
		}
		if config.LineHeight {
			lineHeightControl(doc, state)
		}
	}
	if config.Minimal {
		sizeControls()
		return
	}
	toolbarDivider()

	heading := func() string {
		if v := f(); !v.ParagraphsMixed && v.Paragraph.Heading > 0 {
			return fmt.Sprintf("H%d⌄", v.Paragraph.Heading)
		}
		return "H⌄"
	}
	toolButton(heading, m.ParagraphStyle, "").Disabled(readOnly).PopoverMenuButton(func(menu *ui.Menu) {
		v := ui.Untrack(f)
		for level := 0; level <= 4; level++ {
			label := m.Body
			if level > 0 {
				label = fmt.Sprintf(m.Heading, level)
			}
			active := !v.ParagraphsMixed && v.Paragraph.Heading == level
			menu.Item(label).Checked(active).OnClick(func() {
				if active && level > 0 {
					doc.SetHeading(0)
				} else {
					doc.SetHeading(level)
				}
			})
		}
	})
	toolButton("≡⌄", m.List, "").Disabled(readOnly).PopoverMenuButton(func(menu *ui.Menu) {
		v := ui.Untrack(f)
		for _, item := range []struct {
			label string
			kind  richtext.ListKind
		}{{m.BulletList, richtext.Bullets}, {m.NumberedList, richtext.Numbers}, {m.TaskList, richtext.Tasks}} {
			active := !v.ParagraphsMixed && v.Paragraph.List == item.kind
			menu.Item(item.label).Checked(active).OnClick(func() { doc.ToggleList(item.kind) })
		}
	})
	format("❝", m.Blockquote, m.Blockquote+" (Mod-Shift-B)", func(v richtext.Formatting) bool { return v.Paragraph.Quote }, doc.ToggleQuote)
	format("{}", m.CodeBlock, m.CodeBlock+" (Mod-Alt-C)", func(v richtext.Formatting) bool { return v.Paragraph.CodeBlock }, doc.ToggleCodeBlock)
	toolbarDivider()

	on := func(s richtext.FormatState) bool { return s == richtext.FormatOn }
	format("B", m.Bold, m.Bold+" (Mod-B)", func(v richtext.Formatting) bool { return on(v.Bold) }, doc.ToggleBold).Style(style.FontWeight(style.Bold))
	format("I", m.Italic, m.Italic+" (Mod-I)", func(v richtext.Formatting) bool { return on(v.Italic) }, doc.ToggleItalic).Style(style.Italic(true))
	format("S", m.Strikethrough, m.Strikethrough+" (Mod-Shift-S)", func(v richtext.Formatting) bool { return on(v.Strikethrough) }, doc.ToggleStrikethrough).Style(style.Strikethrough(true))
	format("</>", m.InlineCode, m.InlineCode+" (Mod-E)", func(v richtext.Formatting) bool { return on(v.Code) }, doc.ToggleCode)
	format("U", m.Underline, m.Underline+" (Mod-U)", func(v richtext.Formatting) bool { return on(v.Underline) }, doc.ToggleUnderline).Style(style.Underline(true))
	format("▧", m.Highlight, m.Highlight+" (Mod-Shift-H)", func(v richtext.Formatting) bool { return on(v.Highlight) }, doc.ToggleHighlight)
	highlightColorMenu(doc, m, readOnly)
	state.linkAnchored = true
	link := toggleButton("↗", m.Link, m.Link+" (Mod-K)", func() bool { return f().Link != "" }, func() { openLink(doc, state) })
	buildLinkPopover(doc, state, link, readOnly)
	toolbarDivider()

	format("x²", m.Superscript, m.Superscript+" (Mod-.)", func(v richtext.Formatting) bool { return on(v.Superscript) }, doc.ToggleSuperscript)
	format("x₂", m.Subscript, m.Subscript+" (Mod-,)", func(v richtext.Formatting) bool { return on(v.Subscript) }, doc.ToggleSubscript)
	toolbarDivider()

	aligned := func(a richtext.Alignment) func(richtext.Formatting) bool {
		return func(v richtext.Formatting) bool {
			return !v.ParagraphsMixed && !v.Paragraph.Justify && max(v.Paragraph.Align, richtext.AlignStart) == a
		}
	}
	format("⇤", m.AlignLeft, m.AlignLeft+" (Mod-Shift-L)", aligned(richtext.AlignStart), func() { doc.SetAlign(richtext.AlignStart) })
	format("↔", m.AlignCenter, m.AlignCenter+" (Mod-Shift-E)", aligned(richtext.AlignCenter), func() { doc.SetAlign(richtext.AlignCenter) })
	format("⇥", m.AlignRight, m.AlignRight+" (Mod-Shift-R)", aligned(richtext.AlignEnd), func() { doc.SetAlign(richtext.AlignEnd) })
	format("☰", m.Justify, m.Justify+" (Mod-Shift-J)", func(v richtext.Formatting) bool { return !v.ParagraphsMixed && v.Paragraph.Justify }, func() { doc.SetJustify(true) })
	toolbarDivider()

	ui.ButtonBase().KeepFocus().Label(m.AddImage).Tooltip(m.AddImage+" (Mod-Shift-I)").
		Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(5), style.Padding(3, 7), style.Radius(6)).
		Disabled(func() bool { state.follow(); return readOnly || state.imagePicker == nil || state.imageLoading }).
		OnClick(func() { startImagePicker(state) }).
		Children(func() {
			ui.Icon(icons.image).Style(style.Width(14), style.Height(14))
			ui.Text(m.Add).Style(style.SingleLine(true))
		})

	sizeControls()
	if config.Zoom {
		toolbarDivider()
		zoom := ui.NewSignal(state.zoom)
		set := func(z float32) {
			state.zoom = z
			zoom.Set(z)
			state.c.SetZoom(z)
		}
		toolButton("−", m.ZoomOut, m.ZoomOut).OnClick(func() { set(max(0.5, state.zoom-0.1)) })
		toolButton(func() string { return fmt.Sprintf("%.0f%%", zoom.Get()*100) }, m.ZoomLevel, m.ResetZoom).OnClick(func() { set(1) })
		toolButton("+", m.ZoomIn, m.ZoomIn).OnClick(func() { set(min(2, state.zoom+0.1)) })
	}
}

// buildLinkPopover shows the field of the selection's link beside anchor
// while the state asks for it.
func buildLinkPopover(doc *Document, state *editorState, anchor ui.Element, readOnly bool) {
	m := state.m()
	ui.Popover(anchor, state.linkOpen, func(panel ui.Element) {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			apply := func() {
				if readOnly {
					return
				}
				doc.SetLink(normalizeLinkURL(state.linkURL.Peek()))
				state.linkOpen.Set(false)
			}
			ui.TextInput(state.linkURL).Placeholder("https://").OnSubmit(apply).
				Style(style.Width(240)).AutoFocus().Label(m.LinkURL).Disabled(readOnly)
			ui.PrimaryButton(m.Apply).Disabled(readOnly).OnClick(apply)
			link := func() string { return doc.Formatting().Link }
			ui.Button(m.Open).Disabled(func() bool { l := link(); return !ui.SafeToOpen(l) && !state.canOpenLocal(l) }).OnClick(func() {
				if l := doc.Formatting().Link; ui.SafeToOpen(l) {
					state.c.OpenURL(l)
				} else {
					state.openLocal(l)
				}
				state.linkOpen.Set(false)
			})
			ui.Button(m.Remove).Disabled(func() bool { return readOnly || link() == "" }).OnClick(func() {
				doc.SetLink("")
				state.linkOpen.Set(false)
			})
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

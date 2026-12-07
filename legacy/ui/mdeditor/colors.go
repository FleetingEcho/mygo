package mdeditor

import (
	"fmt"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

// paletteColor is a color of the text or background menu. Its name is the
// Messages' name of the color at index in colorNames' order, so that the menus
// follow the app's language.
type paletteColor struct {
	index int
	color ui.Color
}

var textPalette = []paletteColor{
	{0, ui.Color{}},
	{1, ui.RGB(120, 119, 116)},
	{2, ui.RGB(159, 107, 83)},
	{3, ui.RGB(217, 115, 13)},
	{4, ui.RGB(181, 137, 0)},
	{5, ui.RGB(15, 123, 15)},
	{6, ui.RGB(11, 107, 203)},
	{7, ui.RGB(105, 64, 165)},
	{8, ui.RGB(173, 26, 114)},
	{9, ui.RGB(224, 62, 62)},
}

var backgroundPalette = []paletteColor{
	{0, ui.Color{}},
	{1, ui.RGBA(120, 119, 116, 0.28)},
	{2, ui.RGBA(159, 107, 83, 0.28)},
	{3, ui.RGBA(217, 115, 13, 0.28)},
	{4, ui.RGBA(223, 171, 1, 0.32)},
	{5, ui.RGBA(15, 123, 15, 0.25)},
	{6, ui.RGBA(11, 107, 203, 0.24)},
	{7, ui.RGBA(105, 64, 165, 0.24)},
	{8, ui.RGBA(173, 26, 114, 0.25)},
	{9, ui.RGBA(224, 62, 62, 0.25)},
}

// colorName is the name of color i: Default for 0, then Colors' in order.
func (m *Messages) colorName(i int) string {
	names := [...]string{m.Default, m.Colors.Gray, m.Colors.Brown, m.Colors.Orange, m.Colors.Yellow,
		m.Colors.Green, m.Colors.Blue, m.Colors.Purple, m.Colors.Pink, m.Colors.Red}
	return names[i]
}

func highlightColorMenu(c *ui.Context, doc *Document, msg *Messages, readOnly bool) {
	current := doc.HighlightColor()
	ui.PopoverMenuButton(c, "▾", func(m *ui.Menu) {
		if m.Item(msg.DefaultYellow).Checked(current.A == 0).Chosen() {
			doc.ApplyHighlightColor(ui.Color{})
		}
		for _, entry := range backgroundPalette[1:] {
			if m.Item(msg.colorName(entry.index)).IconColor(entry.color).Checked(current == entry.color).Chosen() {
				doc.ApplyHighlightColor(entry.color)
			}
		}
	}).Label(msg.HighlightColor).Tooltip(msg.SetHighlightColor).KeepFocus().Padding(3, 4).Disabled(readOnly)
}

// colorsMenu fills a Color submenu in the order of the Notion reference:
// text colors, a separator, then background colors.
func colorsMenu(m *ui.Menu, msg *Messages, format func(text bool, color ui.Color)) {
	m.Item(msg.TextColor).Disabled(true)
	for _, entry := range textPalette {
		entry := entry
		if m.Item(fmt.Sprintf(msg.TextColorName, msg.colorName(entry.index))).IconColor(entry.color).Chosen() {
			format(true, entry.color)
		}
	}
	m.Separator()
	m.Item(msg.BackgroundColor).Disabled(true)
	for _, entry := range backgroundPalette {
		entry := entry
		if m.Item(fmt.Sprintf(msg.BackgroundColorName, msg.colorName(entry.index))).IconColor(entry.color).Chosen() {
			format(false, entry.color)
		}
	}
}

func setSelectionColor(doc *Document, text bool, color ui.Color) {
	doc.Format(func(a *richtext.Attributes) {
		if text {
			a.Color = color
		} else {
			a.Background = color
		}
	})
}

func setBlockColor(doc *Document, target block, text bool, color ui.Color) {
	doc.Edit(func(e *richtext.Edit) {
		e.Format(target.Start, target.EndAt, func(a *richtext.Attributes) {
			if text {
				a.Color = color
			} else {
				a.Background = color
			}
		})
		e.Select(target.Start, target.Start)
	})
}

func resetBlockFormatting(doc *Document, target block) {
	doc.Edit(func(e *richtext.Edit) {
		e.Format(target.Start, target.EndAt, func(a *richtext.Attributes) {
			a.Font, a.Size, a.Weight = "", 0, 0
			a.Italic, a.Underline, a.Strikethrough = false, false, false
			a.Code, a.Script, a.Link = false, richtext.ScriptNone, ""
			a.Color, a.Background = ui.Color{}, ui.Color{}
		})
		e.Select(target.Start, target.Start)
	})
}

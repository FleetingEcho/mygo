package mdeditor

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// paletteColor is a color of the text or background menu. Its name is the
// Messages' name of the color at index in colorNames' order, so that the menus
// follow the app's language.
type paletteColor struct {
	index int
	color style.Color
}

var textPalette = []paletteColor{
	{0, style.Color{}},
	{1, style.RGB(120, 119, 116)},
	{2, style.RGB(159, 107, 83)},
	{3, style.RGB(217, 115, 13)},
	{4, style.RGB(181, 137, 0)},
	{5, style.RGB(15, 123, 15)},
	{6, style.RGB(11, 107, 203)},
	{7, style.RGB(105, 64, 165)},
	{8, style.RGB(173, 26, 114)},
	{9, style.RGB(224, 62, 62)},
}

var backgroundPalette = []paletteColor{
	{0, style.Color{}},
	{1, style.RGBA(120, 119, 116, 0.28)},
	{2, style.RGBA(159, 107, 83, 0.28)},
	{3, style.RGBA(217, 115, 13, 0.28)},
	{4, style.RGBA(223, 171, 1, 0.32)},
	{5, style.RGBA(15, 123, 15, 0.25)},
	{6, style.RGBA(11, 107, 203, 0.24)},
	{7, style.RGBA(105, 64, 165, 0.24)},
	{8, style.RGBA(173, 26, 114, 0.25)},
	{9, style.RGBA(224, 62, 62, 0.25)},
}

// colorName is the name of color i: Default for 0, then Colors' in order.
func (m *Messages) colorName(i int) string {
	names := [...]string{m.Default, m.Colors.Gray, m.Colors.Brown, m.Colors.Orange, m.Colors.Yellow,
		m.Colors.Green, m.Colors.Blue, m.Colors.Purple, m.Colors.Pink, m.Colors.Red}
	return names[i]
}

func highlightColorMenu(doc *Document, msg *Messages, readOnly bool) {
	toolButton("▾", msg.HighlightColor, msg.SetHighlightColor).Style(style.Padding(3, 4)).Disabled(readOnly).
		PopoverMenuButton(func(m *ui.Menu) {
			current := ui.Untrack(doc.HighlightColor)
			m.Item(msg.DefaultYellow).Checked(current.A == 0).OnClick(func() { doc.ApplyHighlightColor(style.Color{}) })
			for _, entry := range backgroundPalette[1:] {
				m.Item(msg.colorName(entry.index)).IconColor(entry.color).Checked(current == entry.color).
					OnClick(func() { doc.ApplyHighlightColor(entry.color) })
			}
		})
}

// colorsMenu fills a Color submenu in the order of the Notion reference:
// text colors, a separator, then background colors.
func colorsMenu(m *ui.Menu, msg *Messages, format func(text bool, color style.Color)) {
	m.Item(msg.TextColor).Disabled(true)
	for _, entry := range textPalette {
		m.Item(fmt.Sprintf(msg.TextColorName, msg.colorName(entry.index))).IconColor(entry.color).
			OnClick(func() { format(true, entry.color) })
	}
	m.Separator()
	m.Item(msg.BackgroundColor).Disabled(true)
	for _, entry := range backgroundPalette {
		m.Item(fmt.Sprintf(msg.BackgroundColorName, msg.colorName(entry.index))).IconColor(entry.color).
			OnClick(func() { format(false, entry.color) })
	}
}

func setSelectionColor(doc *Document, text bool, color style.Color) {
	doc.Format(func(a *richtext.Attributes) {
		if text {
			a.Color = color
		} else {
			a.Background = color
		}
	})
}

func setBlockColor(doc *Document, target block, text bool, color style.Color) {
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
			a.Color, a.Background = style.Color{}, style.Color{}
		})
		e.Select(target.Start, target.Start)
	})
}

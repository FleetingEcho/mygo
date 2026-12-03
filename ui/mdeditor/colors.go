package mdeditor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

type paletteColor struct {
	name  string
	color ui.Color
}

var textPalette = []paletteColor{
	{"Default text", ui.Color{}},
	{"Gray text", ui.RGB(120, 119, 116)},
	{"Brown text", ui.RGB(159, 107, 83)},
	{"Orange text", ui.RGB(217, 115, 13)},
	{"Yellow text", ui.RGB(181, 137, 0)},
	{"Green text", ui.RGB(15, 123, 15)},
	{"Blue text", ui.RGB(11, 107, 203)},
	{"Purple text", ui.RGB(105, 64, 165)},
	{"Pink text", ui.RGB(173, 26, 114)},
	{"Red text", ui.RGB(224, 62, 62)},
}

var backgroundPalette = []paletteColor{
	{"Default background", ui.Color{}},
	{"Gray background", ui.RGBA(120, 119, 116, 0.28)},
	{"Brown background", ui.RGBA(159, 107, 83, 0.28)},
	{"Orange background", ui.RGBA(217, 115, 13, 0.28)},
	{"Yellow background", ui.RGBA(223, 171, 1, 0.32)},
	{"Green background", ui.RGBA(15, 123, 15, 0.25)},
	{"Blue background", ui.RGBA(11, 107, 203, 0.24)},
	{"Purple background", ui.RGBA(105, 64, 165, 0.24)},
	{"Pink background", ui.RGBA(173, 26, 114, 0.25)},
	{"Red background", ui.RGBA(224, 62, 62, 0.25)},
}

func highlightColorMenu(c *ui.Context, doc *Document, readOnly bool) {
	current := doc.HighlightColor()
	ui.PopoverMenuButton(c, "▾", func(m *ui.Menu) {
		if m.Item("Default yellow").Checked(current.A == 0).Chosen() {
			doc.ApplyHighlightColor(ui.Color{})
		}
		for _, entry := range backgroundPalette[1:] {
			name := strings.TrimSuffix(entry.name, " background")
			if m.Item(name).IconColor(entry.color).Checked(current == entry.color).Chosen() {
				doc.ApplyHighlightColor(entry.color)
			}
		}
	}).Label("Highlight color").Tooltip("Set highlight color").KeepFocus().Padding(3, 4).Disabled(readOnly)
}

// colorsMenu fills a Color submenu in the order of the Notion reference:
// text colors, a separator, then background colors.
func colorsMenu(m *ui.Menu, format func(text bool, color ui.Color)) {
	m.Item("Text color").Disabled(true)
	for _, entry := range textPalette {
		entry := entry
		if m.Item(entry.name).IconColor(entry.color).Chosen() {
			format(true, entry.color)
		}
	}
	m.Separator()
	m.Item("Background color").Disabled(true)
	for _, entry := range backgroundPalette {
		entry := entry
		if m.Item(entry.name).IconColor(entry.color).Chosen() {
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

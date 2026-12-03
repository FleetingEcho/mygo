package mdeditor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

type tableDialog struct {
	open          bool
	rows, columns float64
	snapshot      richtext.Text
	anchor, caret int
	below         *block
}

func newTableDialog(text richtext.Text, anchor, caret int, below *block) tableDialog {
	return tableDialog{open: true, rows: 2, columns: 3, snapshot: text, anchor: anchor, caret: caret, below: below}
}

func buildTableDialog(c *ui.Context, doc *Document, state *editorState, editor ui.Element) {
	dialog := &state.table
	if !dialog.open {
		*dialog = tableDialog{}
		return
	}
	ui.Modal(c, &dialog.open, func() {
		ui.Text(c, "Table size").FontSize(18).Bold()
		ui.Row(c).Gap(12).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, "Rows")
				ui.NumberInput(c, &dialog.rows, 1, 100, 1).Label("Number of rows").Width(112).AutoFocus()
			})
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, "Columns")
				ui.NumberInput(c, &dialog.columns, 1, 32, 1).Label("Number of columns").Width(112)
			})
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "Cancel").Clicked() {
				dialog.open = false
			}
			if ui.PrimaryButton(c, "Insert table").Clicked() {
				doc.Edit(func(e *richtext.Edit) {
					if !e.Text().Same(dialog.snapshot) {
						return
					}
					anchor, caret := dialog.anchor, dialog.caret
					if dialog.below != nil {
						anchor = insertBlankAfter(e, *dialog.below)
						caret = anchor
					}
					insertTable(e, anchor, caret, int(dialog.rows), int(dialog.columns))
				})
				dialog.open = false
				editor.Focus(ui.FocusOptions{PreventScroll: true})
			}
		})
	})
}

func insertTable(e *richtext.Edit, anchor, caret, rows, columns int) {
	row := strings.Repeat("\t", columns-1)
	text := strings.Repeat(row+"\n", rows-1) + row
	if text != "" || anchor != caret {
		e.ReplaceString(anchor, caret, text, richtext.Attributes{})
	}
	alignments := strings.Repeat("-", columns)
	for r := range rows {
		at := anchor + r*columns
		e.FormatParagraphs(at, at, func(p *richtext.ParagraphStyle) {
			kind := richtext.BodyRow
			if r == 0 {
				kind = richtext.HeaderRow
			}
			*p = richtext.ParagraphStyle{Row: kind, Columns: alignments, ID: p.ID}
		})
	}
	e.Select(anchor, anchor)
}

func buildTableActions(c *ui.Context, doc *Document, opts Options) {
	_, caret := doc.Selection()
	if doc.Text().ParagraphStyleAt(caret).Row == richtext.NoRow {
		return
	}
	start, _ := doc.Text().ParagraphRange(caret)
	for _, row := range doc.VisibleParagraphs() {
		if row.Start != start {
			continue
		}
		ink := c.Theme().Text
		button := ui.Button(c, "").Absolute().Top(max(0, row.Top)).Size(27, 24).KeepFocus().
			Draw(func(p *ui.Painter, r ui.Rect) {
				grid := ui.Rect{X: r.X + (r.W-13)/2, Y: r.Y + (r.H-11)/2, W: 13, H: 11}
				p.Stroke(grid, ink, 2, 1.25)
				p.Line(grid.X, grid.Y+4, grid.X+grid.W, grid.Y+4, 1.25, ink)
				p.Line(grid.X+5, grid.Y, grid.X+5, grid.Y+grid.H, 1.25, ink)
			})
		if opts.Preset == Notion {
			button.Right(-55)
		} else {
			button.Right(-27)
		}
		button.
			Label("Table actions").Tooltip("Table actions").PopoverMenuButton(func(m *ui.Menu) {
			if m.Item("Add row above").Chosen() {
				doc.AddTableRow(true)
			}
			if m.Item("Add row below").Chosen() {
				doc.AddTableRow(false)
			}
			if m.Item("Add column to the right").Chosen() {
				doc.AddTableColumnAfter()
			}
			m.Separator()
			if m.Item("Delete row").Chosen() {
				doc.DeleteTableRow()
			}
			if m.Item("Delete column").Chosen() {
				doc.DeleteTableColumn()
			}
			if m.Item("Delete table").Danger().Chosen() {
				doc.DeleteTable()
			}
		})
		return
	}
}

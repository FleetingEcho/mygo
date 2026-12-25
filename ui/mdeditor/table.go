package mdeditor

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

type tableDialog struct {
	open          *ui.Signal[bool]
	rows, columns *ui.Signal[float64]
	snapshot      richtext.Text
	anchor, caret int
	below         *block
}

func (d *tableDialog) init() {
	d.open = ui.NewSignal(false).OwnedWrite()
	d.rows = ui.NewSignal(2.0).OwnedWrite()
	d.columns = ui.NewSignal(3.0).OwnedWrite()
}

// show opens the dialog for a table at the selection of text, or below a
// block of it.
func (d *tableDialog) show(text richtext.Text, anchor, caret int, below *block) {
	d.snapshot, d.anchor, d.caret, d.below = text, anchor, caret, below
	d.rows.Set(2)
	d.columns.Set(3)
	d.open.Set(true)
}

func buildTableDialog(doc *Document, state *editorState) {
	dialog := &state.table
	ui.Dialog(dialog.open, func(panel ui.Element) {
		insert := func() {
			doc.Edit(func(e *richtext.Edit) {
				if !e.Text().Same(dialog.snapshot) {
					return
				}
				anchor, caret := dialog.anchor, dialog.caret
				if dialog.below != nil {
					anchor = insertBlankAfter(e, *dialog.below)
					caret = anchor
				}
				insertTable(e, anchor, caret, int(dialog.rows.Peek()), int(dialog.columns.Peek()))
			})
			dialog.open.Set(false)
			state.focusText()
		}
		m := state.m()
		ui.Text(m.TableSize).Style(style.FontSize(18), style.FontWeight(style.Bold))
		// Enter in either field inserts, as in any small form.
		fields := ui.Row().Style(style.Gap(12)).OnShortcut(0, ui.KeyEnter, insert)
		fields.Children(func() {
			ui.Column().Style(style.Gap(4)).Children(func() {
				ui.Text(m.Rows)
				ui.NumberInput(dialog.rows, 1, 100, 1).Label(m.NumberOfRows).Style(style.Width(112)).AutoFocus()
			})
			ui.Column().Style(style.Gap(4)).Children(func() {
				ui.Text(m.Columns)
				ui.NumberInput(dialog.columns, 1, 32, 1).Label(m.NumberOfColumns).Style(style.Width(112))
			})
		})
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			ui.Button(m.Cancel).OnClick(func() { dialog.open.Set(false) })
			ui.PrimaryButton(m.InsertTable).OnClick(insert)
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
			id := p.ID
			*p = contextOf(*p)
			p.Row, p.Columns, p.Callout, p.ID = kind, alignments, "", id
		})
	}
	e.Select(anchor, anchor)
}

func buildTableActions(doc *Document, state *editorState, opts Options) {
	msg := state.m()
	g := &state.geometry
	top := ui.NewMemo(func() float32 {
		g.follow()
		state.follow()
		_, caret := doc.Selection()
		text := doc.Text()
		if text.ParagraphStyleAt(caret).Row == richtext.NoRow || state.dialogOpen() {
			return -1
		}
		start, _ := text.ParagraphRange(caret)
		for _, row := range g.boxes.Get() {
			if row.Start == start {
				return max(0, row.Top)
			}
		}
		return -1
	})
	ui.Show(func() bool { return top.Get() >= 0 }, func() {
		right := float32(-27)
		if opts.Preset == Notion {
			right = -55
		}
		button := iconButton(toolbarIcons().table, msg.TableActions).Style(style.Position(style.Absolute),
			style.Top(func() float32 { return max(0, top.Get()) }), style.Right(right), style.Width(27), style.Height(24), style.Padding(0))
		button.PopoverMenuButton(func(m *ui.Menu) {
			m.Item(msg.AddRowAbove).OnClick(func() { doc.AddTableRow(true) })
			m.Item(msg.AddRowBelow).OnClick(func() { doc.AddTableRow(false) })
			m.Item(msg.AddColumnLeft).OnClick(doc.AddTableColumnBefore)
			m.Item(msg.AddColumnRight).OnClick(doc.AddTableColumnAfter)
			m.Separator()
			align := max(ui.Untrack(doc.Formatting).Paragraph.Align, richtext.AlignStart)
			for _, item := range []struct {
				label string
				align richtext.Alignment
			}{{msg.AlignColumnLeft, richtext.AlignStart}, {msg.AlignColumnCenter, richtext.AlignCenter}, {msg.AlignColumnRight, richtext.AlignEnd}} {
				m.Item(item.label).Checked(align == item.align).OnClick(func() { doc.SetAlign(item.align) })
			}
			m.Separator()
			fixed := !doc.CanSortTable()
			m.Item(msg.SortAscending).Disabled(fixed).OnClick(func() { doc.SortTable(false, opts.CompareText) })
			m.Item(msg.SortDescending).Disabled(fixed).OnClick(func() { doc.SortTable(true, opts.CompareText) })
			m.Separator()
			m.Item(msg.DeleteRow).OnClick(doc.DeleteTableRow)
			m.Item(msg.DeleteColumn).OnClick(doc.DeleteTableColumn)
			m.Item(msg.DeleteTable).Danger().OnClick(doc.DeleteTable)
		})
	})
}

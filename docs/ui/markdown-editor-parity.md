# Block Editor interaction checklist

Run `go run ./examples/block-editor` and use the included field notes. The
reference points are Typora for writing and reviewing a Markdown file and
Notion for manipulating blocks. These are acceptance criteria for MyGo.
A test name identifies automated coverage. Items marked **manual** or
**planned** still need verification or implementation.

## Writing and files

| Interaction | Check | Coverage |
| --- | --- | --- |
| Source and visual editing | Switch list markers in source, return to the editor, copy and reopen. Keep the new marker. | `TestSourceSpellingSurvivesModeSwitch` |
| Split editing | Edit on the left, then on the right. Both edits reach the file. | `TestBothPanesEditOneFile` |
| Minimal file changes | Edit the last paragraph of a file with a BOM and CRLF. Undo and compare bytes. | `TestVisualEditAndUndo` |
| Find and replace | Navigate matches and replace a selection. | `TestFindHighlightsAndNavigates`, `TestFindReplace` |
| Long documents | Jump between headings and scroll past an image with both panes open. | `TestOutlineFollowsScrollAndShowsAllHeadingsOnHover`, `TestBindingFollowsScrollInEitherPaneAcrossAnImage` |
| Input methods | Compose Chinese text in a narrow cell, cancel, then commit and undo. Check candidate placement after zooming. | **Manual** |
| External edits | Change a dirty file in another application, then save, cancel and close. Check both versions before overwriting. | **Manual** |
| Reading position | Reopen a file after changing the window size. Restore the visible paragraph and caret. | **Planned** |
| Heading folding | Collapse a section through the next heading of equal or higher rank. Keep its source untouched. | **Planned** |

## Blocks and tables

| Interaction | Check | Coverage |
| --- | --- | --- |
| Slash menu | Filter with the keyboard, insert a block and undo once. | `TestSlashKeyboardChoiceAndUndo` |
| Block handles | Drag a block up and down, retaining selection and viewport. | `TestGripDragMovesBlockDownAndUp`, `TestGripDragKeepsScrolledViewport` |
| Image handles | Resize and undo. Replace and delete through the inspector. | `TestImageResizeBySideHandleAndUndo`, `TestImageReplaceAndDelete` |
| Table editing | Insert a table and navigate cells. Delete a column and undo. | `TestTableDialogAndCellNavigation`, `TestTableDeletionFromActions` |
| Column widths | Drag a separator, resize the window, then double-click the separator. Preserve the document version. | `TestTableWidthFillAndDrag` |
| Overflow | Pan a wide table using a trackpad or Shift + wheel. Move to the last cell and back. | `TestTableHorizontalScroll` |
| Spreadsheet paste | Paste a tab-separated grid inside a table. Preserve empty cells, extend rows and columns, then undo once. | `TestSpreadsheetPaste`, `TestPasteCellsKeepsUnselectedColumns` |
| Row and column reordering | Drag rows or columns as units. Move alignment with each column and undo in one step. | `TestDragTableRowsAndColumns` |
| Multi-block selection | Select several adjacent blocks and duplicate, move or delete them together. | **Planned** |

## Table sizing

`mdeditor.Options.TableLayout` defaults to filling the reading column with
draggable dividers. The zero value of `richtext.EditorOptions.TableLayout`
keeps content sizing. To request fixed initial widths in DIPs, use

```go
mdeditor.Editor(doc, mdeditor.Options{
    TableLayout: &richtext.TableLayout{
        Mode: richtext.TableWidthFixed,
        Widths: []float32{90, 150, 380, 100},
        Resizable: true,
        Reorderable: true,
    },
})
```

Drag widths are local to the editor view. Recreating that view resets them.
Markdown files contain the cells and alignments, without presentation widths.

## Spreadsheet paste

Place the caret in the first destination cell of an existing table. Paste
two or more tab-separated columns with the same number of cells per row.
The editor uses the values from the clipboard, even when the spreadsheet
also provides HTML. It replaces the destination cells and leaves cells
outside the rectangle alone. Quoted line breaks stay inside their cells.

Single-column text follows ordinary paste rules. Use Paste and Match Style
to put tab-separated text into a single cell. Test with the desktop
spreadsheet and clipboard on each platform before release.

## Reordering tables

Drag the short horizontal mark at the top of a header cell to move a column.
Drag the vertical mark at the left of a body row to move that row.
The accent line shows where the item will land. Escape or dropping outside
the table cancels the move. The header stays first. Column alignment moves
with the cells. Manually set widths belong to positions in the view.

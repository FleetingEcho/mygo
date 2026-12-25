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
| Heading folding | Collapse a section through the next heading of equal or higher rank. Keep its source untouched. | `TestHeadingFolds`, `TestFoldedSectionIsOneBlock` |
| Details blocks | Open a `<details>` block, edit what it holds and fold it again. Keep its source untouched. | `TestDetailsOpen` |

## Blocks and tables

| Interaction | Check | Coverage |
| --- | --- | --- |
| Slash menu | Filter with the keyboard, insert a block and undo once. | `TestSlashKeyboardChoiceAndUndo` |
| Block handles | Drag a block up and down, retaining selection and viewport. | `TestGripDragMovesBlockDownAndUp`, `TestGripDragKeepsScrolledViewport` |
| Nesting by dragging | Drag an item sideways as well as down: the line's left end shows the level it takes. Drop it in itself: nothing changes. | `TestDragChoosesTheLevel`, `TestDragSelectedBlocksNests` |
| Items with children | Move, duplicate and delete an item that holds other items, text, code and a table: they go along. | `TestItemTakesWhatItHolds`, `TestMenuTakesChildren` |
| Turn into | Turn an item within an item, and a table, into other kinds. The level stays, the children too, and the cells are parted by a bar. | `TestTurnInto` |
| Image handles | Resize and undo. Replace and delete through the inspector. | `TestImageResizeBySideHandleAndUndo`, `TestImageReplaceAndDelete` |
| Table editing | Insert a table and navigate cells. Delete a column and undo. | `TestTableDialogAndCellNavigation`, `TestTableDeletionFromActions` |
| Column widths | Drag a separator, resize the window, then double-click the separator. Preserve the document version. | `TestTableWidthFillAndDrag` |
| Overflow | Pan a wide table using a trackpad or Shift + wheel. Move to the last cell and back. | `TestTableHorizontalScroll` |
| Spreadsheet paste | Paste a tab-separated grid inside a table. Preserve empty cells, extend rows and columns, then undo once. | `TestSpreadsheetPaste`, `TestPasteCellsKeepsUnselectedColumns` |
| Row and column reordering | Drag rows or columns as units. Move alignment with each column and undo in one step. | `TestDragTableRowsAndColumns` |
| Multi-block selection | Select several adjacent blocks and duplicate, move or delete them together. | `TestSelectBlocks`, `TestSelectingWithinItems` |
| Cut and paste of blocks | Cut a selected heading and paste it elsewhere: it stays a heading and leaves nothing behind. Each is one undo. | `TestCutCopyPasteBlocks`, `TestPasteAsText`, `TestTypingReplacesBlocks` |
| Long documents | Type, select and move blocks in 50,000 paragraphs. The work is that of a short document. | `TestBlockWorkIsLocal` |
| Diagrams | Edit a Mermaid diagram with its button, then Render it. | `TestDiagramStandsForItsSource` |
| Video and audio | Open a document with a local video. It stays paused until played. | `TestMediaPlayers`; decoding by the system **manual** |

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

## Cell ranges, writing modes and navigation

- Drag across cells in one table or Shift-click another cell. Copy and cut
  use tab-separated values. Delete clears the range, Escape cancels it,
  and pasting a single value fills it. A one-column paste into a selected
  column of the same height replaces the values row by row. See `TestCellRange`.
- In Settings, Focus mode dims paragraphs outside the selection. Typewriter
  mode keeps the insertion line near the middle, including on the first and
  last lines. Both switches belong to the open document and leave its source
  alone. See `TestWritingModes`.
- Use Go to heading (Cmd/Ctrl+Shift+O), type part of a heading and press
  Enter for the first match. Back and Forward restore the selection and
  scroll position in the current view. Use Cmd+[ and Cmd+] on macOS or
  Alt+Left and Alt+Right elsewhere. See `TestHeadingSearchAndHistory`.
- Double-click a decoded image or use Preview image. Zoom with the wheel,
  drag the enlarged picture, use Left and Right to browse, and Escape to
  close. The host supplies decoded images. The example opens PNG and JPEG,
  scales previews to at most 2048 pixels per side, and loads up to eight
  distinct relative images under the document folder on open. It never
  fetches remote URLs or automatically opens absolute paths. See
  `TestOpenPreviewByDoubleClick`, `TestPreviewImage` and `TestLocalPhoto`.

## Folding, diagrams and media

Folding and diagrams change what is shown, never the file.

A heading's triangle, or Mod+Enter on the heading, folds its section. A
`<details>` block folds the same way.

A code block in `mermaid` shows as a diagram. Its Edit button shows the
source, and the source's Render button the diagram; the caret moves past a
diagram and changes neither. A block still being written stays code until
rendered.
Flowcharts, sequence, state, class, entity relationship, pie, Gantt and mind
map diagrams draw. Other kinds stay code, as do sources `ui/mermaid` cannot
read. Set `Options.NoDiagrams` to always show code. Colors set in the source
(`style`, `classDef`) are not applied.

Pinch on a diagram, or scroll over it holding Mod or Ctrl, to zoom about the
pointer. Drag a diagram, or scroll over it sideways, to move it. Both buttons show while the pointer is
on the diagram; the one beside Edit puts it back in the middle at its first
size.

A video or sound shows with its controls when `Options.Media` opens it. The
editor opens nothing by itself, so an application decides which sources are
safe. A video's controls lie over its picture: play, position, speed, sound
and full screen, which `Options.FullScreen` lets the application follow with
its window. With the keyboard on a player, Space or K plays and pauses; Left
and Right step 5 seconds, J and L 10, and Right held plays at 3×; Up and Down
change the volume and M mutes; < and > change the speed; 0 to 9, Home and End
jump; F or a double click fills the window. Loop has a
button. With `Options.RemoteMedia`, one at an `http` or `https` address is a card
naming its host, fetched only once pressed. The block editor opens only files under the document's folder:

```go
// Open a sound with video.OpenAudio, as the block editor does by extension.
options.Media = func(src string) (*ui.VideoPlayer, error) {
    name := filepath.FromSlash(src)
    if !filepath.IsLocal(name) {
        return nil, nil
    }
    return video.Open(filepath.Join(folder, name))
}
```

## Selecting blocks

| Keys | With blocks selected |
| --- | --- |
| Escape | Select the caret's block; again to return to the text |
| Up, Down | Select the block above or below, an item's first child from the item; Shift selects more |
| Mod+Shift+Up, Down | Move them past the block above or below, with what it holds |
| Tab, Shift+Tab | Nest them a level deeper or less deep, at most one below the item above; with the caret in an item, that item |
| Mod+C, Mod+X, Mod+V | Copy, cut and paste them as blocks |
| Mod+D | Duplicate them |
| Backspace | Delete them |
| Any text | Replace them with a paragraph of it |

The block handle's menu and drag act on every block a selection is in.

An item holds the blocks right after it that are indented deeper: items, text,
code, tables and quotations. Everything above acts on them too, but Turn into,
which changes the item alone. A child moved past its item's edge goes into the
item before or after, or out of the list, at the deepest level it may have
there. A table right below an item doesn't go under it by Tab: drag it there
from elsewhere.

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
| Long documents | Jump between headings and scroll past an image with both panes open. | `TestOutlineFollowsScrollAndNamesTheTickUnderThePointer`, `TestBindingFollowsScrollInEitherPaneAcrossAnImage` |
| Saving | Edit at random, save after each edit and read the file back. Undo everything and compare bytes. | `TestRandomEditsSaveTheDocument`, `TestEmptyLastBlockIsSaved` |
| Input methods | Compose Chinese text in a narrow cell, cancel, then commit and undo. Check candidate placement after zooming. | **Manual** |
| External edits | Change a dirty file in another application, then save, cancel and close. Check both versions before overwriting. | **Manual** |
| Reading position | Reopen a file after changing the window size. Restore the visible paragraph and caret. | `TestPositionSurvivesSizeAndEdits`, `TestReopening` |
| Heading folding | Collapse a section through the next heading of equal or higher rank. Keep its source untouched. | `TestHeadingFolds`, `TestFoldedSectionIsOneBlock` |
| Details blocks | Open a `<details>` block, edit what it holds and fold it again. Keep its source untouched. | `TestDetailsOpen`, `TestDetailsBesideHTML` |
| GitHub READMEs | Open a README with alerts, badges, `:rocket:`, lists around code and tables of HTML. It shows as on GitHub, and saving leaves the file as it was. | `TestReadmeMarkdownRoundTrips`, `TestReadmeStructure`, `TestExportReadme` |

## Blocks and tables

| Interaction | Check | Coverage |
| --- | --- | --- |
| Slash menu | Filter with the keyboard, insert a block and undo once. | `TestSlashKeyboardChoiceAndUndo` |
| Slash menu in Chinese | Type `、标题` or `/bt`, press Enter. | `TestSlashInChinese`, `TestChineseBlocksKeepTheirKinds` |
| Completions | Type `[[` or `@` and part of a name, choose one, undo once. | `TestCompletions`, `TestCompletionIsOneUndoStep` |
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
| Sorting | Sort a column of prices from a cell's menu, then undo once. The header and empty cells keep their places. | `TestSortFromTableActions` |
| Export | Export a document with a picture, a diagram and footnotes as HTML and as PDF. Open both without a network. | `TestExportHTML`, `TestExportHostile`, `TestPrintPDF` (with `MYGO_E2E=1`); macOS and Linux **manual** |
| Multi-block selection | Select several adjacent blocks and duplicate, move or delete them together. | `TestSelectBlocks`, `TestSelectingWithinItems` |
| Cut and paste of blocks | Cut a selected heading and paste it elsewhere: it stays a heading and leaves nothing behind. Each is one undo. | `TestCutCopyPasteBlocks`, `TestPasteAsText`, `TestTypingReplacesBlocks` |
| Long documents | Type, select and move blocks in 50,000 paragraphs. The work is that of a short document. | `TestBlockWorkIsLocal` |
| Diagrams | Edit a Mermaid diagram with its button, then Render it. | `TestDiagramStandsForItsSource` |
| Video and audio | Open a document with a local video. It stays paused until played. | `TestMediaPlayers`; decoding by the system **manual** |

## Pictures and files

Files dropped go between the blocks where the line shows, and pasted ones at
the caret, all in one step of undo, in their order. In a list they become items
of it, and between an item and what it holds they go under the item. A heading,
a rule and code have them after; a cell of a table takes them in its line. They
follow the text being edited while they are copied, and more files dropped
meanwhile wait their turn.

| What comes | What is added |
| --- | --- |
| A picture, or one on the clipboard | An image |
| A video or a sound | Its player, alone in its paragraph |
| Another file | A link |
| A Markdown file dropped | Opened by `Options.OpenMarkdown`; pasted, a link |
| A folder | Nothing: the app's store says so |

The app stores files (`Options.ImageStore`, `Options.FileStore`) and reads the
pictures in view (`Options.LoadImage`), so it decides what a document may name.
An animated GIF read with `ui.DecodeAnimatedGIF` plays in the text, enlarged and
in the lists of pictures, and is resized and aligned like any picture. It rests
out of view, and stands still while the system asks for less motion.
The dialog asks whether to copy files into the document's folder or link them
where they are, and the settings remember it. Files in that folder already are
only named. A store returns what it stored along with the error of what it did
not; `FileError` tells a file's error from the folder's.

`Document.RewriteReferences` changes the addresses a document names, as when its
folder changes, and `View.Position` and `View.SetPosition` keep the reader's
place over sizes of the window. The block editor uses both: a document not saved
yet keeps its files among the app's data, and saving it takes them along. A file
of the same name with other contents is never overwritten: the new one is
`name-2.png`.

| Interaction | Check | Coverage |
| --- | --- | --- |
| Where files go | Drop files above and below each kind of block, and within an item. | `TestDropGoesBetweenBlocks`, `TestDropWithinAnItem`, `TestDropLine` |
| Pasting | Paste a screenshot, and files copied in the file manager, in text, lists, tables and code. | `TestPasteGoesToTheCaret`, `TestPastePicture`; each system's clipboard **manual** |
| While copying | Type, drop more files, then stop. | `TestFilesFollowEditsAndQueue`, `TestStoppingFiles` |
| Copy or link | Choose each, and not to be asked again. | `TestCopyOrLink`, `TestSettingsAreKept` |
| What fails | Drop a folder, a file that is gone and one that is fine. The last is added, and no part of a copy stays. | `TestSomeFilesFail`, `TestPartialCopiesGo` |
| Animated GIF | Open a document with one, scroll it out of view and back, enlarge it, and turn on less motion. | `TestAnimatedGIFPlays`, `TestDecodeAnimatedGIF` |
| Saving | Paste pictures in a new document and save it, in a folder that has the name too. | `TestSavingTakesFilesAlong` |

## Links to notes, mentions and commands

`[[Note]]` and `[[Note|text]]` are links to a page by its name, and keep their
brackets in the file. Clicking one calls `Options.OpenWikiLink`; `[[#Heading]]`
goes to a heading of the document. `Options.Completers` list names as they are
typed, and an item of the slash menu with an `Action` runs a command:

```go
options.Completers = []mdeditor.Completer{{
    Triggers: []string{"[[", "【【"}, Label: "Notes",
    Find: func(query string) []mdeditor.Completion {
        // Search what is in memory: this runs at every key.
        return []mdeditor.Completion{{Title: "Plan", Link: richtext.WikiLink("Plan")}}
    },
}}
options.Slash = append(mdeditor.DefaultSlashItems(), mdeditor.SlashItem{
    Title: "Today's date", Keywords: "date",
    Action: func(d *mdeditor.Document) { d.InsertText(time.Now().Format(time.DateOnly)) },
})
```

The slash menu also opens with `、` and `／`, which the slash key types in a
Chinese input method. Put readings in pinyin among an item's `Keywords`, as the
block editor does, to find it by them.

## Link previews

Resting the pointer on a link shows a card with its host and its whole address,
whatever the text of the link says. A host in other letters shows in its ASCII
form (`xn--…`). A link to a heading shows the start of its section, `[[Page]]`
the page's name, and a footnote its text. Nothing is fetched. Its buttons open,
copy, edit and remove the link; a read-only editor has the first two.
`Options.NoLinkPreview` turns the card off.

| Interaction | Check | Coverage |
| --- | --- | --- |
| Address | Rest on `[https://google.com](https://google.com@evil.example/)`. The card says `evil.example`. | `TestLinkCardShowsTheRealAddress`, `TestLinkHostIsNotDisguised` |
| Staying | Move from the link into the card, then away. | `TestLinkCardStaysForThePointerAndGoesWithIt` |
| Closing | Type, scroll, press Escape or open a dialog. | `TestLinkCardCloses` |
| Several links | Rest on each link of a paragraph, and on both lines of one that wraps. | `TestLinkCardOfSeveralLinks` |
| Buttons | Open, copy, edit and remove, then undo once. | `TestLinkCardButtons` |

## Spelling

`Options.Spelling` takes a checker, such as the system's of
[plugins/spellcheck](../plugins/spellcheck.md), and `Options.SpellingLanguages`
the languages of the document, if they are not the user's:

```go
if checker, err := spellcheck.New(); err == nil {
    options.Spelling = checker
}
```

The paragraphs in view are checked in the background once they rest. The word
being typed is marked after the caret leaves it. Code, addresses, file names,
math, HTML, front matter, `[[pages]]`, words with digits and Chinese, Japanese
and Korean text are not checked, nor is a paragraph over 20,000 characters.

Right-click a marked word, or put the caret in it and press the menu key or
Shift+F10, for up to five suggestions, Ignore and Add to dictionary. A
suggestion keeps the word's formatting and is one step of undo. Check spelling
in Settings turns it off for the open document.

An app that keeps the choice receives it in `Options.OnSpelling` and gives it
back with `Document.SetSpelling`, also to start with checking off.

| Interaction | Check | Coverage |
| --- | --- | --- |
| Marks | Misspell words in bold, a table and after an emoji. | `TestSpellingMarksWords`, `TestSpellingText` |
| Typing | Type a wrong word: it is marked after the space. | `TestSpellingLeavesTheWordBeingTyped` |
| Long documents | Type and scroll: only what is in view and new is checked. | `TestSpellingChecksWhatIsInView` |
| Suggestions | Choose one from the menu, undo once. | `TestSpellingMenuReplaces`, `TestReplaceWordKeepsFormats` |
| Ignoring and learning | Ignore a word, add another. | `TestSpellingIgnoreAndLearn` |
| The system's checker | Windows: `TestWindowsChecks`. macOS and Linux. | **Manual** |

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

## Sorting tables

Sort ascending and Sort descending, among a table's actions, order the body
rows by the caret's column. The header stays first, empty cells go last, and
equal rows keep their order. Columns of numbers sort by value, with signs,
separators, percents and currencies; other text sorts with the numbers in it by
value. A table of HTML with merged cells cannot be sorted.

Texts compare by code point, without data for languages in the application.
Set `Options.CompareText` to order them as a language does. The block editor
uses `golang.org/x/text/collate`, which sorts Chinese by pinyin:

```go
options.CompareText = collate.New(language.Make(locale), collate.IgnoreCase).CompareString
```

## Export

`Document.ExportHTML` returns the document as one page of HTML with its style
sheet, light or dark, and rules for paper. It has no scripts. Contents and
links go to headings, footnotes link both ways, code is colored, and Mermaid
diagrams are SVG. Math is its TeX source. Front matter is left out.

```go
page := doc.ExportHTML(mdeditor.ExportOptions{
    Name: "Notes", // the title when no heading gives one
    Image: func(name string) ([]byte, bool) {
        data, err := root.ReadFile(filepath.FromSlash(name)) // an *os.Root of the document's folder
        return data, err == nil
    },
})
```

HTML in the document is kept to an allow-list: no scripts, handlers, styles,
frames or forms, and no addresses but web, mail, phone and relative ones.
Pictures `Image` reads go into the page; others stay references. A `[[note]]`
is plain text unless `Page` gives its address. With a large document, take
`doc.Text()` on the main thread and call `mdeditor.ExportHTML` on another
goroutine.

`Print` makes a page that loads nothing, for a PDF. Videos then show
their names, and so do pictures of the web, but for those the app downloads and
gives it with `WebImage`. `mygo.HTMLToPDF` prints it, on Windows, macOS
and Linux, as the block editor's File > Export does:

```go
page := doc.ExportHTML(mdeditor.ExportOptions{Name: "Notes", Print: true})
pdf, err := mygo.HTMLToPDF(ctx, page, mygo.PDFOptions{PageSize: mygo.PageA4, Background: true})
```

Call it on another goroutine than the main one, with a context that ends as
the document closes.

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
  `TestOpenPreviewByDoubleClick`, `TestPreviewImage` and `TestPicturesOfTheFolder`.

## GitHub's Markdown

READMEs show as GitHub shows them, but for these:

- A line break in a paragraph stays one, as in Typora. Between pictures it is a
  space, so badges flow in a line.
- Markdown after a blank line within an HTML `<table>` shows below the table,
  not in its cell.
- References to issues and commits keep their full address.
- `<kbd>` has no key around it.

A picture for one color scheme, by `<picture>` or `#gh-dark-mode-only`, shows
in that scheme alone.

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
button. With `Options.RemoteMedia`, one at an `http` or `https` address loads as it
comes into view, and waits to be played; with `Options.AskRemoteMedia` too, it is
a card naming its host, fetched only once pressed. The address of a video attached on
GitHub, alone on its line, is one too. The block editor opens only files under the document's folder:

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

## HTML in a document

HTML shows as it would on GitHub. Comments, anchors and the tags of a container
take no room, and what a `<div align="center">` is around is centered, Markdown
included. A block of HTML the text cannot hold, as a row of linked pictures
with a comment in it, is drawn, with an Edit button to its source while the
pointer is on it; it is drawn again as the caret leaves. Forms, scripts, SVG and
the like stay source. The Markdown itself does not change, and the source mode
shows all of it. `Options.LoadImage` reads the pictures.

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

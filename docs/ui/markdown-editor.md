# Markdown editor

Package `ui/mdeditor` is a pure-Go Markdown editor for native UI. Two presets
share one [rich-text editor](rich-text-editor.md), rather than maintaining
two text implementations:

- **Simple:** a formatting toolbar above a centered reading column.
- **Notion:** block handles, slash commands, a selection bubble, a heading
  outline, alert callouts and syntax-colored code cards.

The package imports `ui/editor` only for its tokenizers. It has no
file-dialog, networking or backend dependency. Apps supply those capabilities
explicitly.

```go
import "github.com/egoist/mygo/ui/mdeditor"

doc := mdeditor.NewDocument("# Hello\n\nWrite **Markdown** here.")

// In the app's view:
view := mdeditor.Editor(c, doc, mdeditor.Options{
	Preset: mdeditor.Notion,
})
if view.Changed() {
	app.save(doc.Text()) // richtext.Text is persistent and JSON-marshalable
}
```

Try all three presets with `go run ./examples/markdown-editor`.

## Documents and persistence

`Document` embeds `*richtext.Document`, so its normal commands, selection,
formatting and undo APIs are available directly. Its additional methods are:

- `Markdown()` and `SetMarkdown(s)` for import/export;
- `NewMDXDocument(s)` for [MDX](#mdx);
- `Rich()` for the wrapped document;
- `NewRichDocument(text)` and `WrapDocument(doc)` for existing rich text.

### MDX

`NewMDXDocument` reads MDX. The editor shows its Markdown, between the tags
of components too, and keeps the rest of its source as blocks of code:
`import` and `export` statements, lines that are only tags of components
(capitalized or dotted names, and fragments), and expressions and comments in
braces on lines of their own. Components are not run or drawn. As in MDX,
indented lines are not code. A paragraph that holds a component or an
expression within its text stays a paragraph; its marks, as the `*` of an
inline comment, may be escaped if the paragraph is edited. A paragraph edited
in a bound source is written anew, without the indentation it had within a
component.

Use **`richtext.Text` JSON as the source of truth and persistence format**.
Markdown loses application paragraph IDs, fonts and colors, and the alignment
of list items. HTML,
Markdown, RTF and clipboard exchange remain available through `Rich().Text()`.

`View.Changed` reports direct user edits and every document-version change from
commands, slash items, images, undo/redo, the application. It does not depend only on the caret view's user-input flag. Read it
once per build, not from multiple independent save paths.

## Live Markdown source and preview

Use one `Binding` per raw/visual pair. It keeps ordinary controls and any
layout composable, so a split view needs no special editor widget:

```go
binding, err := mdeditor.NewBinding(doc)
if err != nil {
    // The initial structures do not match.
}

ui.Split(c, &app.sourceWidth, func() {
    raw = binding.RawEditor(c)
    raw.Fill() // Base control; add the layout and styling your app needs.
}, func() {
    visual = mdeditor.Editor(c, doc, options)
})
changes, err := binding.Synchronize(raw, visual)
_, _ = changes, err
if visual.Changed() {
    app.saveRichJSON(doc.Text()) // Synchronize does not consume View.Changed.
}
```

Call `Synchronize` once per build **after both controls are built**, on the UI
thread. It applies their queued input first. `RawEditor` returns a `RawView`,
which checks for accidental synchronization with another binding's document.
Programmatic raw replacements can also use `binding.Buffer().Replace`; `Set`
or snapshot restore is an explicit full import during synchronization.

Initial alignment is whole-document work. Later ordinary edits operate only on
affected top-level Markdown chunks instead of flattening the document per
keystroke. Raw typing preserves its exact spelling, including incomplete or
noncanonical Markdown. Visual changes export canonical Markdown only in
affected regions, and leave raw bytes alone when their canonical export is
unchanged. In this paired view, single line endings within Markdown paragraphs
remain visible as line breaks in the visual editor. Visual edits may export
those breaks as paragraph boundaries in the affected region.
Scrolling either pane follows the corresponding content in the other pane.
Each pane uses its own paragraph heights, including wrapped text and images.
While editing in source, the visual pane aligns the edited line with the
relative height of the source caret in the same frame. Both panes keep
their own line heights and scroll limits, and the keyboard focus stays in source.
Rich-origin updates retain JSON-only attributes and attachment
runtime data; a raw import can require the app to restore application-painted
attachment callbacks in the changed chunks, as the example's demo image does.

Snapshot resets, unavailable edit history and simultaneous independent edits
have explicit full-resynchronization fallbacks (raw wins conflicts).
Definition/reference changes may invalidate dependent blocks globally. The
sync result reports raw changes, rich changes and full resets. Continue to
persist rich-text JSON, not Markdown, when the alignment of list items, IDs, fonts, foreground
colors or attachment runtime state must be preserved.

**Make the visual pane a read-only preview beside the source.** The binding
supports editing in both panes, but Markdown cannot spell some states a visual
edit makes, such as an empty list or task item, or an empty paragraph with an
alignment. The source then waits until the state has text again, and a
randomized test of both panes still finds such cases. The example therefore
builds the visual editor with `Options.ReadOnly` while the source is open:
every visual command is off (typing, paste, cut, undo, the toolbar, the block
handles, the slash menu, the image controls, dropping files), selecting and
copying still work, and only the source is edited. Closing the source returns
the visual editor to normal; what was edited meanwhile is in the source when it
opens again. An app that wants two-way editing builds the editor without
`ReadOnly` and accepts that source updates for those states are deferred.

The example enables this paired view with **Source**:
`go run ./examples/markdown-editor`.

## Options

```go
view := mdeditor.Editor(c, doc, mdeditor.Options{
	Preset:      mdeditor.Simple, // zero value
	Width:       760,            // zero gives 720 DIPs
	Bubble:      true,
	ReadOnly:    false,
	Label:       "Article",
	Placeholder: "Start writing…",
})
```

`Preset` is `Simple` or `Notion`. Presets are option bundles, not separate
document engines.

- `Toolbar`: nil selects the preset's toolbar; `&ToolbarOptions{}` disables it;
  `ToolbarOptions{Zoom:true}` adds zoom controls. The configuration type is
  named `ToolbarOptions` so the standalone builder can be `Toolbar`.
- Line height: the presets' toolbars show it as a number between **−** and
  **+** buttons, which step it by 0.1 within 1 and 3; the number returns it to
  1.5. `LineHeight` sets the height the document starts with. The user's choice
  stays with the `Document`; to keep it longer, set `OnLineHeight`, save what
  it receives and give it back as `LineHeight`. A custom toolbar has the
  control with `ToolbarOptions{LineHeight: true}`. It changes only the view:
  Markdown has no line height.
- The **Copy Markdown** and **Download Markdown** buttons at the right of the
  toolbar copy or download the whole document as Markdown. Configure
  `Options.DownloadMarkdown` with the app's save action to enable downloads. The example offers `document.md`
  through the native save picker or the browser's download flow.
- Font size: likewise a number between **−** and **+**, in steps of 1 DIP
  within 10 and 32, with `FontSize`, `OnFontSize` and
  `ToolbarOptions{FontSize: true}`. Headings and code follow the text's size;
  the number returns it to the theme's.
- `Bubble`: shows formats above a non-empty selection.
- `Slash`: nil selects the preset's items; an empty non-nil slice disables the
  menu. `DefaultSlashItems` returns editable defaults.
- `Handles` and `Outline`: add block controls and the heading rail;
  Notion enables them.
- `Theme`: independently supplies a native `ui.Theme` and `richtext.Theme`.
  `Dark` optionally scopes the editor to light or dark.
- `ImagePicker`: an async app callback that chooses and decodes an image off
  the main thread, returning `Image{Source, Name, URL, Width, Height}`. `Draw`
  can instead supply an app-painted preview. Add inserts an attachment-only
  paragraph; Replace substitutes only the selected attachment. Both are one
  undo step.
- `ImageStore`, `ImageFolder`, `ImageBase`: dropping image files on the editor,
  pasting files copied in the file manager, and pasting a picture from the
  clipboard. `ImageStore(ctx, files, folder)` runs off the main thread and
  returns the `Image`s to insert, one block each.
  **Files stay where they are** unless the user turns on **Copy dropped files
  into the folder** in the settings (`ImageSettings.CopyDropped`): `folder` is
  then empty, nothing is asked, and the document names each file there,
  relative to its folder when under it.
  A pasted picture has no file, so a dialog asks which folder it goes in
  (`ImageFolder`, `assets` unless set; with `ImageBase`, the document's folder,
  the field holds the full path, caret after it, and links stay relative when
  it is under that folder), as for dropped files that are copied. Its **Don't
  ask again** switch, on, sends the document's later ones straight to that
  folder, until one cannot be stored there. Its **Name by content** switch,
  shown for pasted pictures and on, names each by what it shows
  (`image-1f3a9c0b5d2e4a76.png`), so that a picture pasted again is the same
  file; off, the name is the time of the paste.
  A file is an `ImageFile`: one on disk has a `Path`; a pasted picture has its
  PNG `Data` and a generated name. A paste takes the picture only when the
  clipboard names no files and has no text, as after a screenshot or "Copy
  Image" in a browser; cells copied from a spreadsheet, which also put their
  picture there, paste as text. The editor never touches the file system:
  copying, naming and decoding are the app's, as with `ImagePicker`. Escape or
  Cancel adds nothing. Nil `ImageStore` and `FileStore` leave drops to the
  window.
- `FileStore`: any other file, dropped or pasted the same way, becomes a link
  named after it, in a block of its own. `FileStore(ctx, paths, folder)` returns
  a `File{Name, URL}` for each, with `folder` as for `ImageStore`. Without it
  such files are reported to `OnError` and skipped.
- `OpenLocalLink`: a link clicked, or opened from the link popover, that is not
  a web or mail address, as one to a file. The editor opens none itself, since
  what a document names can run programs. A click on a linked picture selects
  it; ⌘-click (Ctrl) follows its link.
- The example's stores create the folder, never overwrite (an identical file, a
  screenshot pasted twice included, is reused; a different one with the same
  name gets `-1`, `-2`), make names safe for every file system, write escaped
  links, relative when under the document's folder, and take back what they
  wrote when one file of a drop fails. A link to a file is shown in its folder,
  not opened.
- `OpenMarkdown`: a Markdown file (`.md`, `.markdown`, `.mdown`, `.mkd`,
  or `.mdx`, which `NewMDXDocument` reads) dropped on the editor, its source included, read-only or not. The app gets
  its path, reads it off the main thread and shows it, usually in a new
  `Document` with an editor keyed by it. Nil takes no Markdown files. The
  example opens it in the editor in front, or when dropped anywhere else in
  the window: the file's folder becomes the document's, for its relative
  images, the images dropped on it and its settings. It asks before the file
  replaces the document, and saves nothing back.
- The **Settings** button, a gear at the right of the toolbar, opens a dialog of
  the editor's images. With an `ImageStore` or `FileStore` it holds the folder
  pasted pictures and copied files go to, whether dropped files are copied, and
  the dialog's two switches, as the document's. The app
  keeps them: `Options.OnImageSettings` receives an `ImageSettings` when the
  user changed them, and `Document.SetImageSettings` gives them back. The
  example saves them for each project, in `.markdown-editor.json` of the
  document's folder. Below, every image of the document, its buttons showing as the pointer or the keyboard is on its row: search them by name or
  address, go to one, change its name and address (one undo step; at another
  address the old picture is dropped, for the app to load the one there),
  replace it with `ImagePicker`, download it with `DownloadImage`, or delete it
  from the document (its file stays). A read-only editor offers no changing, and while
  the source shows there is nothing to go to or change; what cannot be done has
  no button. The standalone `Toolbar` has no Settings button.
- `SourceMode`: adds a Source button, a code icon, at the right of the
  toolbar, before the copy and download buttons. It shows the document's Markdown in the code editor of `ui/editor` (Markdown highlighted, a minimap, line numbers, folding, finding) in the editor's place
  (the formatting controls give way, and the same button, now the Editor button, returns), and what
  is typed reaches the document as it is typed, so nothing is applied when the
  source is left. It is built off the UI thread, as a large document takes seconds to write as Markdown and parse: the editor gives way to a note (`Messages.PreparingSource`) at once, and the source replaces it when ready; the Editor button leaves meanwhile and drops it. It is built with a `Binding` made when the source opens, from
  the document as it is then; a document the source cannot be built from stays
  in the editor and the error goes to `OnError`. Off in a read-only editor and
  without a toolbar. The example turns it on, besides its side-by-side
  comparison, which is a separate toggle in its header.
- `DownloadImage`: the app's save action for the image selected in the
  inspector, called on the UI thread with its `Image{Name, URL, Source}`. The
  inspector's Download button is off without it. The example reads the file or
  address the image names (a link relative to the document's folder, an
  absolute path, or `http(s)`), proposes its own file name, or the image's name
  with the extension its content has, and saves through the native save panel
  (a link that downloads in the browser).
- `Messages`: the texts the editor shows (see "Languages"). Nil is English.
- `OnError`: receives asynchronous picker and image errors.

Toolbar and command controls keep the text selection focused where the native
controls support it. Active toggle states come from `Document.Formatting`;
mixed marks show off. Undo/redo disable at history boundaries. Toolbars are
named native toolbars with overflow, accessible button labels and help text.

## Keyboard map

Mod is Command on macOS and Control elsewhere. The preset keymap supplements
richtext's selection, navigation, list indentation, history, clipboard and IME
behavior only where Tiptap differs.

On macOS, Ctrl+B/I/U, Ctrl+Z, Ctrl+Shift+Z, and Ctrl+Y also work in the Markdown editor.
Type a hyphen followed by a space at the start of a paragraph to begin a bullet list.

| Key | Action |
|---|---|
| Mod-B / I / U | Bold / italic / underline |
| Mod-Shift-S / E / H | Strike / inline code / highlight |
| Mod-. / Mod-, | Superscript / subscript |
| Mod-Shift-7 / 8 / 9 | Ordered / bullet / task list |
| Mod-Shift-B | Blockquote |
| Mod-Alt-0…6 | Body / heading level |
| Mod-Alt-C | Code block |
| Mod-Shift-L / E / R / J | Align left / center / right / justify |
| Mod-Shift-I | Choose an image through the app callback |
| Ctrl+A / Mod-A in a code block | Select the code block's contents |
| Mod-K | Open the link URL field; Enter applies, Open uses `ui.SafeToOpen`, Remove unsets |
| Mod-Z / Mod-Shift-Z / Mod-Y | Undo / redo / redo |
| Up, Down, Enter, Escape in a slash menu | Move, choose, dismiss without deleting `/query` |
| Stop | Cancel the request and discard its pending proposals |

## Slash and block controls

A `/` at a paragraph start or after whitespace opens a block menu. Filtering
keeps the typed `/query` in the document until a choice. Up/Down, Enter and
click choose; Escape dismisses without deleting text. The selected block
conversion and query removal are one undo step.

Items cover body, headings 1–3, lists, task, quote, code, table, divider, image
and callout. Choices are `SlashItem{Title, Description, Keywords, Kind, …}` and
apps may replace the list. The slash list is a listbox with named options,
position metadata and an active descendant.

The floating selection toolbar includes text/background palettes: Default,
Gray, Brown, Orange, Yellow, Green, Blue, Purple, Pink and Red. Color changes
are ordinary one-edit formatting commands.
The selector beside **Highlight** applies the chosen color to the selection
or to the highlight at the caret. It also sets the default for new highlights,
including the keyboard shortcut and typed highlight marks.
The editor uses a contrasting text color when the highlight needs it.

Handles offer insert-below, nested Color and Turn Into menus, Reset formatting,
duplicate, Copy to clipboard, Copy anchor link, Ask AI and Delete. The grip
opens its menu on completed click and begins dragging on movement, so opening
options never steals the drag. Plus and grip use identical 24×24 DIP buttons
centered in the block's first line, wholly in the left gutter. They slide
together when the pointer moves to another block and stay in place while a
popover menu is open. Reduced-motion settings make the move immediate.
Dragging shows a drop line without shifting the text
and scrolls near the editor edges. Dropping preserves the viewport and stable
IDs, and each move forms one undo step. Duplicated blocks receive fresh IDs.
The plus opens a menu of block types. Choosing a type inserts it below the
current block in one undo step. Dismissing the menu leaves the document as it was.

The heading rail stays vertically centered at the right edge as you scroll. It is a drum of ticks:
the bright one, of the current section, stays in its middle, the others grow closer, shorter and
fainter toward its ends, and it turns as you pass from section to section (at once when the system
asks for less motion). Hover over the rail to show all heading titles with their
nesting beside it (the wheel over the rail still scrolls the document, and the titles follow), then click a title, or a tick of the rail, to scroll there. Without a
pointer that hovers, a tap on the rail opens the titles. The rail indexes document edits
incrementally and builds only the visible rows of the expanded list.
The document scrollbar sits along the viewport edge, beside the heading rail.

## Tables

Choose **Table** from the + menu or type `/table` to open the size dialog.
Enter the number of rows (including the header) and columns, then confirm.
Tab and Shift-Tab move between cells. The **Table actions** button beside
the active row inserts a row above or below it, or a column to the right of
the active cell. The same menu can delete the active row, active column, or
entire table. Deleting the header promotes the next row. Each change is one undo step.

## Callouts, code and images

GitHub alerts are first-class paragraphs:

```markdown
> [!NOTE]
> An important callout, padded and painted as one card.
>
> A following paragraph in the same alert.
```

`ParagraphStyle.Callout` and `CodeLanguage` round-trip through JSON, HTML and
Markdown. Type a fence such as ` ```jsx ` and press Enter to start a code block
with that language. The language menu appears when the caret is inside a code
block. Its selection changes the whole block in one undo step and preserves
the code. The shared `ui/editor` tokenizers color supported languages, including
JSX and TSX. Unknown languages display as plain text.

Images returned by the app callback are block attachments with dimensions and
paragraph alignment. Place the caret beside an image (or select its rune) to
show its inspector: accent border, left/right resize handles, alignment,
Original size when intrinsic data exists, Replace and Delete. The image,
border and handles resize together while dragging, with the aspect ratio
preserved. Release commits one undoable edit, and cancellation restores the
original dimensions. `AttachmentRect` gives the inspector the painted image box.

Loading/decoding stays in app code, including caches and browser file-drop
policy (see `ImageStore` for files dropped on the editor). The example opens a native image chooser and decodes files in the
worker, and its Notion document includes an offline drawn preview. The
library never opens a picker or fetches an address itself. The example loads
the images a document names, off the UI thread: `http(s)` addresses, and files,
relative to the document's folder or absolute, never a path on another machine,
with a labeled placeholder of the declared size
until a picture arrives or if it cannot load.

## Writing

- **Find and replace** (off with `NoFind`): ⌘F (Ctrl+F) opens a bar that
  highlights the matches, with Match case, Whole word and Regular expression.
  Enter or ⌘G goes to the next, ⇧⌘G to the previous, Escape closes. ⌘⌥F (Ctrl+H)
  adds replacing; Replace all is one step of undo. The source of `SourceMode`
  has the code editor's own find.
- **Typing makes the block**: `# `, `- `, `1. `, `[ ] `, `> `, three backticks
  and Enter, `---`, `**bold**`, `*italic*`, `` `code` ``, `~~struck~~`,
  `==highlighted==`, `[text](url)`, `$x^2$`, `$$` and Enter, `[^1]`, and
  `[toc]` and Enter.
- **Inline code** shows in its own color on a pill (unless `Theme.RichText`
  is given). A backtick typed before or after the other one makes it, ⌘E
  types it, and over a selection a backtick wraps it. At its edges ← and →
  step into and out of it. Three backticks and Enter, with a language or not,
  make a block of code.
- **Shift-Enter** starts a line within the paragraph; Enter starts a paragraph.
- **Pasting Markdown** (off with `NoMarkdownPaste`): plain text that holds
  Markdown's marks arrives formatted. Paste and match style, and pasting into
  code, leave it as it is.
- **Table columns** align from the toolbar's alignment buttons and the table
  menu, and are written in the table's delimiter row.
- **Pairs** (off with `NoAutoPair`): an opening bracket or quote adds its closing
  one, typing the closing one goes over it, and Backspace between an empty pair
  takes both.
- **Emoji** (off with `NoEmoji`): `:roc` lists the emoji of that name under the
  caret (arrows, Enter or Tab), and `:rocket:` typed whole becomes one.
- **Counts**: `StatusBar` shows words and characters at the foot, of the
  selection too. Each ideograph, kana and hangul syllable is a word. A document
  over 200,000 characters is counted off the UI thread.
- **Width of the text**: the status bar has a slider of the text's width, in
  percent of the editor's room, within 40% and 100% in steps of 5, never
  narrower than 480 DIPs where the room allows. **Auto**, beside it, is the
  default width (`Width`, 720 when zero); the percent returns to it.
  `ContentWidth` sets the percent the document starts with; to keep the
  user's choice longer than the `Document`, set `OnContentWidth` and give
  back what it receives, as for the line height.

## What it keeps

`NewDocument`, `SetMarkdown` and `Binding` read a document to be written back
(`richtext.MarkdownOptions.Extensions`), so what the editor cannot show is not
lost:

- **Front matter**, `---` (YAML) or `+++` (TOML) at the very start, is a block
  of its source, edited as text and written back between its fences.
- **HTML comments** and blocks with elements the text cannot show, such as
  `<details>` or `<video>`, are blocks of their source. Such tags and comments
  within a line stand in it as written. Blocks of the tags the editor shows
  (`<p>`, `<img>`, headings, lists, tables and the like) still read as text;
  once written from the text they are Markdown, but for those aligned.
- **Alignment and justification** of paragraphs and headings, which Markdown
  cannot spell, are written as HTML, `<p align="center">` or
  `<h2 align="right">` with the formatting within as HTML too, and read back.
  Those of list items, and of a
  paragraph with math or another object, are left out. Line breaks within an
  aligned paragraph are written `<br>`, which reads back as paragraphs.
- **Pictures** keep their title, their link and the size the document gives
  them. One resized, or read from an `<img>` with a width, height or
  `style="zoom:50%"`, is written as `<img>`; others as `![alt](address)`. An
  `<img>` within a line with other attributes stays as written.
- **Lines within a paragraph** stay lines, shown as such: a soft break is
  written as the line ending it was, with no space put between Chinese or
  Japanese lines, and a hard break (`\` or two spaces at the end) with the
  backslash. Both are a line separator (U+2028) in the text, the soft one
  marked `richtext.Attributes.SoftBreak`.
- `H~2~O` and `snake_case` are written without escapes.

Markdown's other spellings are normalized when written from the text: `*` lists
become `-`, Setext headings `#`, `~~~` fences backticks, and reference links
inline ones. `Binding` keeps the source of what was not edited as it was.

## Math, footnotes and contents

`NewDocument`, `SetMarkdown` and `Binding` read math between dollar signs,
footnotes and `[TOC]` as objects (`richtext.Attachment.Kind`), written back as
they were. `\[ \]` and `\( \)` are not math here: they escape brackets, as in
CommonMark. A document made with `NewRichDocument` of `richtext.ParseMarkdown`
keeps them as text; read it with `richtext.ParseMarkdownWith`.

- **Math** is laid out by `ui/tex`, a subset of TeX drawn with the system's
  fonts: scripts, fractions, roots, sums and integrals with limits, Greek and the
  usual symbols, growing delimiters, accents, `\text`, `\mathbb`, matrices,
  `cases` and `aligned`. It is not a full TeX: macros, colors and most packages'
  commands are errors, and a formula that does not parse shows its source in the
  danger color. The caret beside a formula opens a field with its TeX and a
  preview; Enter applies, Escape closes.
- **Footnotes**: `[^label]` and `[^label]: text`. The mark and the definition
  each offer a button to the other.
- **Contents**: `[TOC]` alone in a paragraph lists the headings, each a link.
- **Diagrams** are not drawn: a `mermaid` block is a block of code like any
  other, shown as its text.

The insert menus offer Math, Footnote and Table of contents. An app with its own
`Messages.Blocks` adds `SlashMath`, `SlashFootnote` and `SlashContents` to it.

## Languages

The editor has no text of its own beyond English defaults: every label,
tooltip, menu item, dialog and accessible name is a field of `Messages`.
Translate by starting from `DefaultMessages()`, replacing what the app shows
another way, and passing it in `Options.Messages` (`ToolbarOptions.Messages`
for the standalone `Toolbar`, an optional argument of `Binding.RawEditor`):

```go
m := mdeditor.DefaultMessages()
m.Undo, m.Redo = "撤销", "重做"
mdeditor.Editor(c, doc, mdeditor.Options{Messages: &m})
```

Build it in the view from `c.Locale()` and the app's own catalog, and the
editor follows `App.SetLocale` without a restart; `examples/markdown-editor`
does so with a Simplified Chinese catalog. A field left empty is English, so
a partial translation never shows a blank. Fields with a verb (`Heading`'s
`%d`, `NotAnImage`'s `%s`) name it in their comment. Shortcuts are not part of
the texts: a tooltip is its label and the key. `Blocks` holds the block kinds
of the slash menu, "Turn into" and the plus button, with their titles,
descriptions and search keywords. The standalone `BubbleMenu`, `SlashMenu`,
`Handles` and `Outline` have no options and show English.

## Composition

The preset pieces also work independently:

- `Toolbar(c, doc)`;
- `BubbleMenu(c, doc)`;
- `SlashMenu(c, doc)` or `SlashMenu(c, doc, items)`;
- `Outline(c, doc)`;
- `Handles(c, doc, richEditorElement)`, including the drop indicator;

Use stable `c.Key` values for documents when switching them
in the same layout, so per-window state has intentional identity.

## Accessibility, security and platforms

Toolbars, toggles, lists/options, insertion panels, prompt status and navigation
use native accessibility roles. Handles remain keyboard-reachable even when a
hover treatment hides their visual decoration. Native UI under WebAssembly does
not currently expose an accessibility tree. Touch uses focused-block handles
rather than requiring hover.

Model output always goes through `richtext.ParseMarkdown`, whose raw-tag policy
already rejects script-capable HTML. Link opening is gated by `ui.SafeToOpen`.
URLs never open merely because a proposal arrived. No callback runs per purego
signature, and no cgo or new platform backend methods are involved.

API keys and HTTP responses stay in adapter-owned memory; adapter errors do not
include the key. As with any AI feature, prompts and scoped document contents
leave the device once an application chooses a remote backend.

## Parity and known gaps

The evidence matrix and status tracker is
[Markdown editor parity](markdown-editor-parity.md).

- Exact pixel parity is not claimed: fonts rasterize natively and the public
  Simple/Notion interactions still include unverified rows.
- Simple's Search and Replace panel and all Typography input rules are not
  implemented yet. Immediate Backspace after a Markdown rule currently
  unstyles it; it does not restore every input-rule source as ProseMirror's
  `undoInputRule` does.
- The current Simple source's bare Image has `resize:false`; the supplied
  Notion-like inspector is implemented separately with native resize handles
  and Replace/Delete actions.
- Collaboration/carets, Tiptap Cloud features and hosted sharing are out of
  scope. Browser-native dialogs and accessibility have the platform
  limitations above.
- Structural block operations can touch large parts of a document. Ordinary
  typing updates the outline index for the changed paragraphs. The editor lays
  out visible paragraphs and the expanded outline lays out visible titles.

Tests use `ui.Tester` pointer gestures for drag/resize, menu paths, codec round trips and `internal/wait`; no wall-clock sleeps
decide behavior.

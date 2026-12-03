# Markdown editor

Package `ui/mdeditor` is a pure-Go Markdown editor for native UI. Three presets
share one [rich-text editor](rich-text-editor.md), rather than maintaining
three text implementations:

- **Simple:** a formatting toolbar above a centered reading column.
- **Notion:** block handles, slash commands, a selection bubble, a heading
  outline, alert callouts and syntax-colored code cards.
- **Agent:** Simple's editing surface, zoom controls and a model-agnostic
  prompt/review bar.

The package imports `ui/editor` only for its tokenizers. It has no model SDK,
file-dialog, networking or backend dependency. Apps and adapter plugins supply
those capabilities explicitly.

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
- `Rich()` for the wrapped document;
- `NewRichDocument(text)` and `WrapDocument(doc)` for existing rich text.

Use **`richtext.Text` JSON as the source of truth and persistence format**.
Markdown intentionally loses alignment and application paragraph IDs. HTML,
Markdown, RTF and clipboard exchange remain available through `Rich().Text()`.

`View.Changed` reports direct user edits and every document-version change from
commands, slash items, images, undo/redo, the application or accepted agent
changes. It does not depend only on the caret view's user-input flag. Read it
once per build, not from multiple independent save paths.

`View.AgentSession()` exposes the current review session when an agent exists.
Call review commands on the UI thread.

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
persist rich-text JSON, not Markdown, when alignment, IDs, fonts, foreground
colors or attachment runtime state must be preserved.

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

`Preset` is `Simple`, `Notion` or `AgentPreset` (the interface is named
`Agent`). Presets are option bundles, not separate document engines.

- `Toolbar`: nil selects the preset's toolbar; `&ToolbarOptions{}` disables it;
  `ToolbarOptions{Zoom:true}` adds zoom controls. The configuration type is
  named `ToolbarOptions` so the standalone builder can be `Toolbar`.
- The toolbar's **More document actions** menu copies or downloads the whole
  document as Markdown. Configure `Options.DownloadMarkdown` with the
  app's save action to enable downloads. The example offers `document.md`
  through the native save picker or the browser's download flow.
- `Bubble`: shows formats above a non-empty selection.
- `Slash`: nil selects the preset's items; an empty non-nil slice disables the
  menu. `DefaultSlashItems` returns editable defaults.
- `Handles` and `Outline`: add block controls and the heading rail;
  Notion enables them.
- `Agent`: supplies an `Agent` backend and enables the prompt/review bar.
- `Theme`: independently supplies a native `ui.Theme` and `richtext.Theme`.
  `Dark` optionally scopes the editor and adds a theme toggle.
- `ImagePicker`: an async app callback that chooses and decodes an image off
  the main thread, returning `Image{Source, Name, URL, Width, Height}`. `Draw`
  can instead supply an app-painted preview. Add inserts an attachment-only
  paragraph; Replace substitutes only the selected attachment. Both are one
  undo step.
- `OnError`: receives asynchronous picker, agent and review errors.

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
| Enter / Shift-Enter in the agent prompt | Send or stop / insert a newline |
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

The heading rail stays vertically centered at the right edge as you scroll. Its bright tick marks
the current section. Hover over the rail to show all heading titles with their
nesting, then click a title to jump there. The rail indexes document edits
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
policy. The example opens a native image chooser and decodes files in the
worker, and its Notion document includes an offline drawn preview. No OS picker
or network fetch happens implicitly.

## Agents and review

An adapter implements one interface, called off the main thread:

```go
type Agent interface {
	Edit(ctx context.Context, req mdeditor.Request, out chan<- mdeditor.Proposal) error
}
```

`AgentFunc` adapts a function. The session owns channel closure. Backends send
`Proposal{ChangeID, ParagraphID, NewMarkdown}` values; `Done:true` finishes.
`Request` includes an immutable whole-document snapshot, scoped stable IDs and
`Paragraphs []ParagraphRequest`, a structured **ID → Markdown** mapping.
Adapters must use this mapping, not positions inferred from exported Markdown.

The optional real adapter [`plugins/mdeditor-claude`](../plugins/mdeditor-claude.md)
uses Claude Messages with the standard library alone:

```go
claudeAgent, err := claude.New(claude.Options{
	APIKey: os.Getenv("ANTHROPIC_API_KEY"),
	Model:  appConfiguredModel,
})
if err != nil { /* configuration error */ }

view := mdeditor.Editor(c, doc, mdeditor.Options{
	Preset: mdeditor.AgentPreset,
	Agent:  claudeAgent,
	OnError: func(err error) { app.report(err) },
})
```

No live network call is part of tests or examples. The example uses a local,
deterministic backend.

A caret means the whole document; a non-empty selection scopes the request to
its paragraph IDs. Proposals do not change text or undo history. Review shows a
struck, tinted original and an inserted replacement below it, each with
accessible Accept/Reject actions. The prompt also provides current-change,
accept/reject-all, previous/next and close-suggestions commands.

- Accept locates the paragraph by ID and applies exactly one `Document.Edit`.
- Accept All is one combined edit.
- Reject and Close do not add undo history.
- Stop cancels the context and clears this request's pending review. Escape
  does not cancel a running request, matching the public AI page.
- Editing another paragraph is allowed and does not invalidate the proposal.
  Editing/deleting its target marks it conflicted instead of overwriting it.
- Invalid, out-of-scope, multi-paragraph and stale-generation proposals are not
  applied. Empty `NewMarkdown` requests a paragraph deletion.

A `NewAgentSession` allows apps to drive this state without the prompt UI.
Ask/Drain/review commands run on the UI thread; workers only enqueue deliveries
and invalidate the weak window service. `Window.Update` or `Services.Invalidate`
must schedule the build that drains them.

## Composition

The preset pieces also work independently:

- `Toolbar(c, doc)`;
- `BubbleMenu(c, doc)`;
- `SlashMenu(c, doc)` or `SlashMenu(c, doc, items)`;
- `Outline(c, doc)`;
- `Handles(c, doc, richEditorElement)`, including the drop indicator;
- `AgentBar(c, doc, session)`.

Use stable `c.Key` values for documents and agent backends when switching them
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

Tests use `ui.Tester` pointer gestures for drag/resize, deterministic fake
agents, menu paths, codec round trips and `internal/wait`; no wall-clock sleeps
decide behavior.

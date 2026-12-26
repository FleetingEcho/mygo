package mdeditor

import (
	"context"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Preset selects an option bundle, not a different document engine.
type Preset uint8

const (
	// Simple is a toolbar above a centered reading column (the zero preset).
	Simple Preset = iota
	// Notion adds block handles, a slash menu and an outline rail.
	Notion
)

// Theme wraps the native controls' theme and richtext's theme. Nil fields
// follow the window (and Options.Dark when set).
type Theme struct {
	Chrome   *ui.Theme
	RichText *richtext.Theme
}

// ToolbarOptions configures the shared toolbar. In Options, nil selects the
// preset's toolbar and a non-nil zero value selects no toolbar. Zoom adds
// zoom-out, zoom-level and zoom-in controls.
type ToolbarOptions struct {
	Zoom bool
	// LineHeight adds a drop-down that sets the height of the lines (see
	// Options.LineHeight). The presets' toolbars have it.
	LineHeight bool
	// FontSize adds the like for the size of the text (see Options.FontSize);
	// choosing the theme's size follows it again. The presets' toolbars have
	// it.
	FontSize bool
	// Minimal selects only undo and redo, besides the buttons of the whole
	// document: the Notion preset's top bar.
	Minimal bool
	// Messages are the texts of the standalone Toolbar; Editor uses
	// Options.Messages. Nil is English.
	Messages *Messages
}

// SlashKind identifies a slash-menu block command.
type SlashKind uint8

const (
	SlashText SlashKind = iota
	SlashHeading
	SlashBullet
	SlashNumbered
	SlashTask
	SlashQuote
	SlashCode
	SlashTable
	SlashRule
	SlashImage
	SlashCallout
	SlashMath     // a formula
	SlashFootnote // a footnote: its mark, and its text at the end
	SlashContents // a table of contents
)

// SlashItem is one block offered by the slash menu. Keywords is an optional
// space-separated list of additional fuzzy-search terms.
type SlashItem struct {
	Title, Description, Keywords string
	Kind                         SlashKind
	Level                        int
	Language, Callout            string
	// Action is a command of the app instead of a block: it runs on the UI
	// thread once what was typed to find it is gone, with the caret there.
	Action func(*Document)
}

// Image is an image chosen and decoded by the application.
type Image struct {
	Name, URL     string
	Source        ui.ImageSource
	Width, Height float32
	// Draw optionally paints instead of Source, for app-generated previews.
	Draw func(*ui.Painter, ui.Rect)
	// link marks a File among the images to insert.
	link bool
}

// ImagePicker chooses and decodes an image off the main thread. The editor
// inserts its result as one undo step on the main thread. Returning
// context.Canceled or an empty Image inserts nothing.
type ImagePicker func(ctx context.Context) (Image, error)

// ImageFile is an image the user brought into the editor: a file dropped on
// it, which has a Path, or a picture pasted from the clipboard, which has Data
// (PNG) and a generated Name: of its content, as "image-1f3a9c0b5d2e4a76.png",
// or of the time, as "image-20261203-153012.png", when the user turned naming
// by content off in the dialog.
type ImageFile struct {
	Name string
	Path string
	Data []byte
}

// ImageStore takes the images dropped on or pasted into the editor and returns
// each as an Image to insert, in the order of files. It runs off the main
// thread. An empty folder, as for dropped files that are in the document's
// folder already (Options.ImageBase) or that the user chose to link
// (ImageSettings.CopyDropped), leaves each file where it is: the Image names it
// there, relative to the document's folder when under it. Otherwise the images
// go in folder, which the user chose in the editor's dialog (once for a
// document, unless the user asks to be asked each time), as pasted pictures
// always do. folder is what the user typed, relative to the document's folder
// unless absolute: the store resolves it, creates it, and says why it cannot.
//
// An error is reported to OnError. What was stored is still inserted: leave an
// empty Image in the place of a file that was not. An error of a file rather
// than of the folder is a FileError. Once ctx is done, as the user stopped it or
// the window closed, nothing is inserted, and the store removes what it began.
// The editor only reads the files' names; copying, naming and decoding are the
// app's, as with ImagePicker. With Options.LoadImage leave Source nil.
type ImageStore func(ctx context.Context, files []ImageFile, folder string) ([]Image, error)

// File is a file other than an image, as the editor links to it: Name is the
// link's text, URL its address.
type File struct {
	Name, URL string
}

// FileStore takes the files other than images dropped on or pasted into the
// editor, and returns a link to each, in the order of paths. folder says where
// they go, as for ImageStore, and when empty they stay where they are. It runs
// off the main thread. A video or a sound becomes its player, where Media gives
// one, and an error is as for ImageStore.
type FileStore func(ctx context.Context, paths []string, folder string) ([]File, error)

// Options configure Editor. Zero values choose a Simple editor with its
// standard toolbar and a 720-DIP maximum reading column.
type Options struct {
	// TableLayout controls the width and resizing of tables. Nil fills
	// the reading column and enables resizing and reordering.
	TableLayout *richtext.TableLayout
	// CompareText orders two texts, as a collator of the reader's language
	// does, when a table is sorted. Nil compares code points.
	CompareText func(a, b string) int
	Preset      Preset
	Toolbar     *ToolbarOptions
	Bubble      bool
	// Slash uses the default block items when nil and disables the menu when
	// non-nil and empty. Notion enables it by default.
	Slash   []SlashItem
	Handles bool
	Outline bool
	Theme   *Theme
	Width   float32
	// LineHeight is the height of the document's lines in ems, 1.5 when
	// zero, within 1 and 3 and to a tenth.
	LineHeight float32
	// OnLineHeight receives, on the UI thread, the height the user chose with
	// the toolbar: the app keeps it, and gives it back as LineHeight. Nil
	// keeps it with the Document.
	OnLineHeight func(lineHeight float32)
	// FontSize is the size of the document's text in DIPs, the theme's plus
	// one when zero, within 10 and 32 and whole. Headings and code follow it.
	FontSize float32
	// OnFontSize receives, on the UI thread, the size the user chose with the
	// toolbar, as OnLineHeight does the height of lines.
	OnFontSize func(size float32)
	// ContentWidth is the width of the text in percent of the editor's room,
	// within 40 and 100 and whole, never narrower than 480 DIPs where the
	// room allows; zero keeps it at Width. The status bar (StatusBar) has a
	// slider for it.
	ContentWidth float32
	// OnContentWidth receives, on the UI thread, the width the user chose with
	// the slider, zero for the default, as OnLineHeight does the height of
	// lines.
	OnContentWidth func(percent float32)
	// Dark optionally scopes the editor to light or dark. Nil follows the
	// window theme.
	Dark               *bool
	ReadOnly           bool
	Label, Placeholder string
	// Embedded has the document stand within a page of the app's, as a comment
	// in a discussion does: with no room around its text, which is as wide as
	// the editor whatever Width says, and no scrollbar. Lists and quotations
	// stand apart from the text around them, and tables are as wide as their
	// cells unless TableLayout says otherwise. Without a height of its own such
	// an editor is as tall as its text, and the page scrolls.
	Embedded bool
	// OnTask receives, on the UI thread, a click on the check box of a task in
	// a read-only editor: its number among the tasks of the document, from 0,
	// and the state asked for. The app changes its Markdown, and shows the new
	// one. Nil has the boxes only show whether their tasks are done.
	OnTask      func(task int, checked bool)
	ImagePicker ImagePicker
	// StatusBar shows the number of words and characters of the document at its
	// foot, and of the selection when there is one. A document of more than
	// 200,000 characters is counted off the UI thread, and shows the counts of
	// the version before until it is done.
	StatusBar bool
	// NoFind turns off finding and replacing: ⌘F opening a bar under the toolbar
	// that highlights what it finds, with ⌘G and ⇧⌘G going from one match to
	// the next, and ⌘⌥F (Ctrl+H) adding replacing, one match or all of them as
	// one step of undo. The source of SourceMode has the code editor's own.
	NoFind bool
	// Spelling marks misspelled words with a wave, but for the one being
	// typed, and puts what they may mean above the context menu, with ignoring
	// them and adding them to the dictionary: spellcheck.New of
	// plugins/spellcheck is the system's checker. Code, addresses, math, HTML
	// and Chinese, Japanese and Korean text are not checked. The settings turn
	// it off for the document, as Document.SetSpelling does. Nil, and a
	// read-only editor, check nothing.
	Spelling Spelling
	// OnSpelling receives, on the UI thread, whether the spelling is checked
	// when the user turned it on or off in the settings: the app keeps it, and
	// gives it back with Document.SetSpelling.
	OnSpelling func(on bool)
	// SpellingLanguages are the languages of the document, as "en-US": a word
	// right in one of them is right. Empty is the user's own.
	SpellingLanguages []string
	// NoLinkPreview turns off the card a link shows once the pointer rests on
	// it: its address and host, the start of the section a "#link" leads to,
	// or a footnote's text, with buttons to open, copy, edit and remove it.
	// Nothing is fetched for it.
	NoLinkPreview bool
	// NoEmoji turns off the completion of emoji: ":smi" listing the emoji
	// named so under the caret, and ":smile:" typed whole becoming one.
	NoEmoji bool
	// NoAutoPair stops the editor from adding the closing mark of a bracket or
	// quote as the opening one is typed.
	NoAutoPair bool
	// NoMarkdownPaste pastes plain text as it is, rather than reading it as
	// Markdown when it looks like some.
	NoMarkdownPaste bool
	// SourceMode adds a Source button at the right of the toolbar that shows the
	// document's raw Markdown in the editor's place, edited as text, and an
	// Editor button that returns to it. Edits in the source reach the document
	// as they are typed. Not in a read-only editor, nor without a toolbar.
	SourceMode bool
	// Binding supplies the original Markdown for source mode, copy and
	// download. It must belong to the document passed to Editor. Save
	// Binding.Snapshot from OnChange to keep source-only edits as well.
	Binding *Binding
	// Messages are the texts the editor shows, for the language the app shows
	// (ui.Context.Locale). Nil is English, and a field left empty is too. Make the
	// editor anew for others, as the language changes.
	Messages *Messages
	// LoadImage reads the picture of an image the document names, as it comes
	// into view: src is its address, as "assets/a%20b.png", or
	// richtext.WikiLink's of ![[a.png]]. It runs off the UI thread, for a few
	// pictures at a time, and the app decides what it reads: an address from a
	// document can name any file or server. The pictures are not part of the
	// document, which showing them does not edit; those out of view are let go
	// of past a number of bytes, and read again. One that cannot be read shows
	// its name. An animated GIF plays when it is read with
	// ui.DecodeAnimatedGIF. Nil shows only images with an Image.Source.
	LoadImage func(src string) (ui.ImageSource, error)
	// ImageStore enables dropping image files on the editor and pasting
	// pictures from the clipboard: a dialog asks where to put them, and
	// ImageStore puts them there. Nil leaves drops to the window and a paste of
	// a picture does nothing.
	ImageStore ImageStore
	// FileStore enables dropping files other than images on the editor, and
	// pasting files copied in the file manager: each becomes a link. Nil takes
	// no such files.
	FileStore FileStore
	// OnLink is asked, on the UI thread, about each link clicked, before the
	// editor opens it: true says the app did. Nil opens all as the editor does.
	OnLink func(link string) bool
	// OpenLocalLink receives, on the UI thread, a link clicked that is not a web
	// or mail address, as one to a file beside the document. The editor opens
	// no such link itself: what a document names can run programs, so the app
	// decides, by showing the file in its folder for instance. Nil leaves them.
	OpenLocalLink func(link string)
	// OpenWikiLink receives, on the UI thread, the name in a [[name]] link
	// clicked, as "Note" or "Note#Heading".
	OpenWikiLink func(name string)
	// Completers list what the app knows as it is typed, as notes after "[["
	// and people after "@".
	Completers []Completer
	// Media opens the player of a video or a sound the document names, as
	// ![a clip](clip.mp4) or <video src="clip.mp4">: the editor shows it
	// with its controls, and closes it. Resolve src against the document's
	// folder and open it with ui/video (video.Open, video.OpenAudio for a sound), which
	// only an app that imports it links. Nil shows no players.
	Media func(src string) (*ui.VideoPlayer, error)
	// RemoteMedia shows the videos and sounds at http or https addresses too.
	// Media is asked for one as it comes into view, and it waits, paused, to be
	// played. Without RemoteMedia, Media is not asked for such an address.
	RemoteMedia bool
	// AskRemoteMedia has a card naming its host stand for each of them, and
	// asks Media for it once the card is pressed: opening a document then
	// connects to no server for its media.
	AskRemoteMedia bool
	// FullScreen, when set, is told as a video takes the whole window and as
	// it gives it back, for the app to put the window in full screen.
	FullScreen func(on bool)
	// NoDiagrams shows the source of a Mermaid flowchart or sequence diagram
	// as code, instead of drawing it while the caret is elsewhere.
	NoDiagrams bool
	// OnImageSettings receives, on the UI thread, the document's settings of
	// images when the user changed them: the app keeps them, and gives them
	// back with Document.SetImageSettings.
	OnImageSettings func(ImageSettings)
	// OpenMarkdown receives the path of each Markdown file (.md, .markdown,
	// .mdown, .mkd or .mdx, which NewMDXDocument reads) dropped on the editor,
	// on the UI thread: the app reads it, off that thread, and shows it, as in
	// a new window. Other files dropped with them are added to the document
	// where it takes them. It is called in a read-only editor too. A Markdown
	// file copied and pasted is linked instead, with FileStore. Nil takes no
	// Markdown files but those FileStore links.
	OpenMarkdown func(path string)
	// ImageFolder is the folder the dialog proposes, "assets" when empty.
	ImageFolder string
	// ImageBase is the folder of the saved document, which the dialog shows
	// the folder relative to. Empty when the document is not saved.
	ImageBase string
	// DownloadImage receives the selected image when its inspector's Download
	// button is pressed, on the UI thread: the app saves a copy where the user
	// chooses, as with DownloadMarkdown. Name, URL and Source are the image's.
	// A nil callback disables the button.
	DownloadImage func(image Image)
	// DownloadMarkdown receives the whole document as Markdown on the UI
	// thread. A nil callback disables the toolbar's Download Markdown action.
	DownloadMarkdown func(markdown string)
	// OnChange runs, on the UI thread, after each change of the document, by
	// the user, a command or the application: the time to save it.
	OnChange func()
	// OnError reports image and Markdown synchronization failures. Nil ignores them;
	// synchronous command errors remain the caller's responsibility.
	OnError func(error)
}

func (o Options) width() float32 {
	if o.Width > 0 {
		return o.Width
	}
	return 720
}

func (o Options) toolbar() (*ToolbarOptions, bool) {
	if o.Toolbar != nil {
		// A non-nil zero config suppresses the toolbar; otherwise it augments
		// the preset's controls.
		return o.Toolbar, *o.Toolbar != (ToolbarOptions{})
	}
	switch o.Preset {
	case Notion:
		return &ToolbarOptions{Minimal: true, FontSize: true, LineHeight: true}, true
	default:
		return &ToolbarOptions{FontSize: true, LineHeight: true}, true
	}
}

func (o Options) slash(msg *Messages) ([]SlashItem, bool) {
	if o.Slash != nil {
		return o.Slash, len(o.Slash) > 0
	}
	if o.Preset == Notion {
		return slices.Clone(msg.Blocks), true
	}
	return nil, false
}

// DefaultSlashItems returns a fresh copy of the standard block menu.
func DefaultSlashItems() []SlashItem {
	return []SlashItem{
		{Title: "Text", Description: "Plain paragraph", Keywords: "plain body", Kind: SlashText},
		{Title: "Heading 1", Description: "Large section heading", Keywords: "h1 title", Kind: SlashHeading, Level: 1},
		{Title: "Heading 2", Description: "Medium section heading", Keywords: "h2", Kind: SlashHeading, Level: 2},
		{Title: "Heading 3", Description: "Small section heading", Keywords: "h3", Kind: SlashHeading, Level: 3},
		{Title: "Bulleted list", Description: "Unordered list item", Keywords: "unordered bullet", Kind: SlashBullet},
		{Title: "Numbered list", Description: "Ordered list item", Keywords: "ordered number", Kind: SlashNumbered},
		{Title: "Task", Description: "Checklist item", Keywords: "todo check", Kind: SlashTask},
		{Title: "Quote", Description: "Quotation block", Kind: SlashQuote},
		{Title: "Code", Description: "Fenced code block", Keywords: "pre monospace", Kind: SlashCode},
		{Title: "Table", Description: "Choose the number of rows and columns", Kind: SlashTable},
		{Title: "Divider", Description: "Horizontal rule", Keywords: "rule hr separator", Kind: SlashRule},
		{Title: "Image", Description: "Choose an image", Keywords: "picture photo upload", Kind: SlashImage},
		{Title: "Callout", Description: "Highlighted note", Keywords: "note alert info", Kind: SlashCallout, Callout: "NOTE"},
		{Title: "Math", Description: "A formula in TeX", Keywords: "equation latex tex formula", Kind: SlashMath},
		{Title: "Footnote", Description: "A note at the end of the document", Keywords: "reference note", Kind: SlashFootnote},
		{Title: "Table of contents", Description: "Links to the headings", Keywords: "toc outline index", Kind: SlashContents},
	}
}

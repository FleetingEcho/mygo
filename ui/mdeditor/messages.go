package mdeditor

import "reflect"

// Messages are the texts the editor shows and names its controls with: labels,
// tooltips, menu items, dialogs and the names assistive technology reads. The
// editor has none of its own beyond DefaultMessages' English, so an app
// translates by starting from it and replacing what it shows another way:
//
//	m := mdeditor.DefaultMessages()
//	m.Undo, m.Redo = "撤销", "重做"
//	mdeditor.Editor(doc, mdeditor.Options{Messages: &m})
//
// Build it for the language the app shows (ui.Context.Locale), from the app's
// own catalog, and make the editor anew as the language changes. A field left
// empty is English, so a partial translation never shows blanks.
//
// Fields with a verb of fmt, such as "Heading %d", say which one they take.
// Shortcuts are not part of the texts: a tooltip is its label and the key,
// "Bold (Mod-B)".
type Messages struct {
	// The document.
	FocusMode, TypewriterMode                            string
	NoMatchingHeadings                                   string
	GoToHeading, SearchHeadings, GoBack, GoForward       string
	PreviewImage, PreviousImage, NextImage, ClosePreview string
	Document                                             string // the name of the editor, "Markdown document"
	Placeholder                                          string // of an empty Notion document, "Start writing…"
	RawMarkdown                                          string // the name of the source editor of a Binding
	Source                                               string // the toolbar button that shows the Markdown source
	SourceTip                                            string
	EditorButton                                         string // the button that returns to the editor
	EditorTip                                            string
	PreparingSource                                      string // shown while a large document is written as Markdown
	// Find and replace.
	Find, FindPlaceholder, ReplacePlaceholder string
	ReplaceOne, ReplaceAll                    string
	MatchCase, WholeWord, UseRegex            string
	PreviousMatch, NextMatch, CloseFind       string
	ToggleReplace, NoMatches, InvalidRegex    string
	MatchCount, MatchCountMore                string // "%d of %d", "%d of %d+"
	// Math, footnotes and tables of contents.
	Formula, FormulaPreview, EmptyFormula   string
	GoToFootnote, GoToReference, NoHeadings string
	EmojiList                               string // names the list of emoji shown under the caret
	// The titles of alerts, > [!NOTE].
	CalloutNote, CalloutTip, CalloutImportant, CalloutWarning, CalloutCaution string
	// The status bar's counts: %d are numbers, the second of a pair the document's.
	Words, Characters     string // "%d words", "%d characters"
	WordsOf, CharactersOf string // "%d of %d words", "%d of %d characters", of a selection

	// The toolbar.
	Formatting       string // the name of the toolbar
	DocumentActions  string // the name of the buttons of the whole document
	CopyMarkdown     string
	DownloadMarkdown string
	Undo, Redo       string
	ParagraphStyle   string
	Body             string
	Heading          string // %d is the level, "Heading %d"
	List             string
	BulletList       string
	NumberedList     string
	TaskList         string
	Blockquote       string
	CodeBlock        string
	Bold, Italic     string
	Strikethrough    string
	InlineCode       string
	Underline        string
	Highlight        string
	Link             string
	Superscript      string
	Subscript        string
	AlignLeft        string
	AlignCenter      string
	AlignRight       string
	Justify          string
	AddImage         string
	Add              string // the short name of AddImage on the toolbar's button
	ZoomOut          string
	ZoomLevel        string
	ResetZoom        string
	ZoomIn           string
	// The toolbar's height of lines.
	LineHeight string
	// The toolbar's size of text.
	FontSize string
	// ContentWidth names the handle at the text's left edge that drags its
	// width. ContentWidthDefault and ResetContentWidth are no longer shown:
	// a double click of the handle returns to the default width.
	ContentWidth, ContentWidthDefault, ResetContentWidth string

	// The link popover.
	LinkURL string
	// LinkPreview names the card of the link under the pointer, and
	// NoSuchHeading is what it says of a "#link" that leads nowhere.
	LinkPreview, CopyLink, EditLink, RemoveLink, NoSuchHeading string
	Apply                                                      string
	Open                                                       string
	Remove                                                     string
	Cancel                                                     string

	// Spelling, in the settings and above the context menu.
	CheckSpelling, IgnoreWord, LearnWord, NoSuggestions string

	// The bubble menu and the color menus.
	TurnInto            string
	CodeInline          string
	TextAndHighlight    string
	SelectionFormatting string
	HighlightColor      string
	SetHighlightColor   string
	DefaultYellow       string
	TextColor           string
	BackgroundColor     string
	TextColorName       string // %s is a color's name, "%s text"
	BackgroundColorName string // %s is a color's name, "%s background"
	Default             string // the color that is no color
	Colors              ColorNames

	// Code blocks.
	PlainText          string
	CodeLanguageOf     string // %s is the language, "Code language: %s"
	ChangeCodeLanguage string
	OtherLanguage      string
	CodeLanguage       string
	Language           string

	// The copy button of a code block, and what it says once pressed.
	CopyCode, CodeCopied string
	// FoldSection and UnfoldSection are of a heading's triangle; PlayMedia,
	// PauseMedia and SeekMedia of the controls of a video or a sound.
	FoldSection, UnfoldSection       string
	PlayMedia, PauseMedia, SeekMedia string
	// The rest of a player's controls.
	PlaybackSpeed, MuteMedia, UnmuteMedia, VolumeMedia, FullScreenMedia, ExitFullScreen, LoopMedia, PlayRemoteMedia string
	// EditDiagram shows a diagram's source and RenderDiagram the diagram.
	EditDiagram, RenderDiagram string

	// The block handle, the slash menu and the outline.
	BlockMenu        string
	BlockMenuTip     string
	BlockColor       string
	BlockTurnInto    string
	ResetFormatting  string
	DuplicateNode    string
	CopyToClipboard  string
	CopyAnchorLink   string
	Delete           string
	InsertBlockBelow string
	SlashStyle       string
	SlashFilterHint  string
	SlashFilter      string
	TableOfContents  string
	DocumentOutline  string
	InsertBlock      string // the name of the slash menu
	// Blocks are the kinds of blocks the slash menu, "Turn into" and the plus
	// button offer, in DefaultSlashItems' order. Options.Slash replaces them
	// for the slash menu alone.
	Blocks []SlashItem

	// Tables.
	TableSize         string
	Rows              string
	Columns           string
	NumberOfRows      string
	NumberOfColumns   string
	InsertTable       string
	TableActions      string
	AddRowAbove       string
	AddRowBelow       string
	AddColumnLeft     string
	AddColumnRight    string
	DeleteRow         string
	AlignColumnLeft   string
	AlignColumnCenter string
	AlignColumnRight  string
	DeleteColumn      string
	DeleteTable       string
	SortAscending     string
	SortDescending    string

	// Images.
	AlignImageLeft   string
	AlignImageCenter string
	AlignImageRight  string
	OriginalSize     string
	ReplaceImage     string
	DownloadImage    string
	DeleteImage      string
	ResizeImageLeft  string
	ResizeImageRight string

	// The dialog for dropped images, and what goes wrong with them.
	AddFileDialog  string
	AddFilesDialog string // %d is the number of files
	// CopyFiles and LinkFiles are the choice for files from elsewhere, and
	// what each means.
	CopyFiles, CopyFilesHint, LinkFiles, LinkFilesHint string
	AddingFiles                                        string // while it takes a while
	ReadOnlyFiles, FilesInSource                       string // why files dropped are not taken
	CopyDropped                                        string
	AddImageDialog                                     string
	AddImagesDialog                                    string // %d is how many
	AndMore                                            string // %d is how many
	CopyIntoFolder                                     string
	ImageFolder                                        string
	FolderHint                                         string
	FolderCreated                                      string
	NameByContent                                      string // the dialog's switch for pasted pictures
	DontAskAgain                                       string

	// The settings dialog and its list of the document's images.
	Settings         string // also the name of the button that opens it
	Done, Save       string
	FolderNote       string
	AddWithoutAsking string
	DocumentImages   string // %d is how many
	SearchImages     string
	NoImages         string
	UnnamedImage     string
	ShowInDocument   string
	EditImage        string
	ImageName        string
	ImageAddress     string
	NotAnImage       string // %s is the file's name
	NotMarkdown      string // %s is the file's name
	ImagesBusy       string
	ImageTooLarge    string
	FilesSkipped     string // %d is how many
}

// ColorNames name the colors of the text and background menus.
type ColorNames struct {
	Gray, Brown, Orange, Yellow, Green, Blue, Purple, Pink, Red string
}

// DefaultMessages returns the English texts, as a copy to translate.
func DefaultMessages() Messages {
	return Messages{
		Document: "Markdown document", Placeholder: "Start writing…", RawMarkdown: "Raw Markdown",
		Source: "Source", SourceTip: "Show the Markdown source", EditorButton: "Editor", EditorTip: "Back to the editor", PreparingSource: "Preparing the Markdown source…",
		EmojiList:   "Emoji",
		CalloutNote: "Note", CalloutTip: "Tip", CalloutImportant: "Important", CalloutWarning: "Warning", CalloutCaution: "Caution",
		Formula: "Formula", FormulaPreview: "Formula preview", EmptyFormula: "Empty formula",
		GoToFootnote: "Go to footnote", GoToReference: "Back to reference", NoHeadings: "Table of contents: no headings yet",
		Find: "Find", FindPlaceholder: "Find", ReplacePlaceholder: "Replace with", ReplaceOne: "Replace", ReplaceAll: "Replace all",
		MatchCase: "Match case", WholeWord: "Whole word", UseRegex: "Regular expression",
		PreviousMatch: "Previous match", NextMatch: "Next match", CloseFind: "Close find",
		ToggleReplace: "Show replace", NoMatches: "No results", InvalidRegex: "Invalid expression",
		MatchCount: "%d of %d", MatchCountMore: "%d of %d+", Words: "%d words", Characters: "%d characters", WordsOf: "%d of %d words", CharactersOf: "%d of %d characters",

		Formatting: "Formatting", DocumentActions: "Document actions",
		CopyMarkdown: "Copy Markdown", DownloadMarkdown: "Download Markdown",
		Undo: "Undo", Redo: "Redo", ParagraphStyle: "Paragraph style", Body: "Body", Heading: "Heading %d",
		List: "List", BulletList: "Bullet list", NumberedList: "Ordered list", TaskList: "Task list",
		Blockquote: "Blockquote", CodeBlock: "Code block",
		Bold: "Bold", Italic: "Italic", Strikethrough: "Strikethrough", InlineCode: "Inline code",
		Underline: "Underline", Highlight: "Highlight", Link: "Link",
		Superscript: "Superscript", Subscript: "Subscript",
		AlignLeft: "Align left", AlignCenter: "Align center", AlignRight: "Align right", Justify: "Justify",
		AddImage: "Add image", Add: "Add",
		ZoomOut: "Zoom out", ZoomLevel: "Zoom level", ResetZoom: "Reset zoom", ZoomIn: "Zoom in",
		LineHeight:   "Line height",
		FontSize:     "Font size",
		ContentWidth: "Text width", ContentWidthDefault: "Auto", ResetContentWidth: "Default text width",

		LinkURL: "URL", Apply: "Apply", Open: "Open", Remove: "Remove", Cancel: "Cancel",
		LinkPreview: "Link preview", CopyLink: "Copy link", EditLink: "Edit link", RemoveLink: "Remove link", NoSuchHeading: "No heading has this address",
		CheckSpelling: "Check spelling", IgnoreWord: "Ignore", LearnWord: "Add to dictionary", NoSuggestions: "No suggestions",

		TurnInto: "Turn into", CodeInline: "Code", TextAndHighlight: "Text and highlight color",
		SelectionFormatting: "Selection formatting",
		HighlightColor:      "Highlight color", SetHighlightColor: "Set highlight color", DefaultYellow: "Default yellow",
		TextColor: "Text color", BackgroundColor: "Background color",
		TextColorName: "%s text", BackgroundColorName: "%s background", Default: "Default",
		Colors: ColorNames{Gray: "Gray", Brown: "Brown", Orange: "Orange", Yellow: "Yellow", Green: "Green",
			Blue: "Blue", Purple: "Purple", Pink: "Pink", Red: "Red"},

		PlainText: "Plain text", CodeLanguageOf: "Code language: %s", ChangeCodeLanguage: "Change code language",
		OtherLanguage: "Other language…", CodeLanguage: "Code language", Language: "Language",

		CopyCode: "Copy code", CodeCopied: "Copied",
		FoldSection: "Fold section", UnfoldSection: "Unfold section",
		PlayMedia: "Play", PauseMedia: "Pause", SeekMedia: "Position",
		PlaybackSpeed: "Playback speed", MuteMedia: "Mute", UnmuteMedia: "Unmute", VolumeMedia: "Volume", FullScreenMedia: "Full screen", ExitFullScreen: "Exit full screen", LoopMedia: "Loop", PlayRemoteMedia: "Play from %s",
		EditDiagram: "Edit", RenderDiagram: "Render",

		BlockMenu: "Block menu and drag", BlockMenuTip: "Click for options. Hold for drag.",
		BlockColor: "Color", BlockTurnInto: "Turn Into", ResetFormatting: "Reset formatting",
		DuplicateNode: "Duplicate node", CopyToClipboard: "Copy to clipboard", CopyAnchorLink: "Copy anchor link",
		Delete: "Delete", InsertBlockBelow: "Insert block below",
		SlashStyle: "Style", SlashFilterHint: "Filter…", SlashFilter: "Filter",
		TableOfContents: "Table of contents", DocumentOutline: "Document outline", InsertBlock: "Insert block", Blocks: DefaultSlashItems(),

		TableSize: "Table size", Rows: "Rows", Columns: "Columns",
		NumberOfRows: "Number of rows", NumberOfColumns: "Number of columns", InsertTable: "Insert table",
		TableActions: "Table actions", AddRowAbove: "Add row above", AddRowBelow: "Add row below",
		AddColumnLeft: "Add column to the left", AddColumnRight: "Add column to the right", AlignColumnLeft: "Align column left", AlignColumnCenter: "Center column", AlignColumnRight: "Align column right", DeleteRow: "Delete row", DeleteColumn: "Delete column",
		DeleteTable: "Delete table", SortAscending: "Sort ascending", SortDescending: "Sort descending",

		AlignImageLeft: "Align image left", AlignImageCenter: "Align image center", AlignImageRight: "Align image right",
		OriginalSize: "Original size", ReplaceImage: "Replace image", DownloadImage: "Download image", DeleteImage: "Delete image",
		ResizeImageLeft: "Resize image left", ResizeImageRight: "Resize image right",

		CopyFiles: "Copy", CopyFilesHint: "A copy goes with the document, which can be moved or sent with it.",
		LinkFiles: "Link", LinkFilesHint: "The document points to the files. They must stay where they are.",
		AddingFiles: "Adding files…", ReadOnlyFiles: "This document is read-only, so files cannot be added", FilesInSource: "Go back to the editor to add files",
		AddFileDialog: "Add file", AddFilesDialog: "Add %d files", CopyDropped: "Copy dropped files into the folder", AddImageDialog: "Add image", AddImagesDialog: "Add %d images", AndMore: "and %d more",
		CopyIntoFolder: "Copy into folder", ImageFolder: "Image folder",
		FolderHint: "Relative to the document's folder. Created when missing.", FolderCreated: "Created when missing. Links in the document stay relative.",
		NameByContent: "Name by content, one file per picture", DontAskAgain: "Don't ask again",
		FocusMode: "Focus mode", TypewriterMode: "Typewriter mode",
		NoMatchingHeadings: "No matching headings", GoToHeading: "Go to heading", SearchHeadings: "Search headings", GoBack: "Go back", GoForward: "Go forward",
		PreviewImage: "Preview image", PreviousImage: "Previous image", NextImage: "Next image", ClosePreview: "Close preview",
		Settings: "Settings", Done: "Done", Save: "Save", AddWithoutAsking: "Add without asking",
		FolderNote:     "For pictures pasted, and files copied, from now on. Those already added stay where they are.",
		DocumentImages: "Images in this document (%d)", SearchImages: "Search images", NoImages: "No images yet",
		UnnamedImage: "Unnamed image", ShowInDocument: "Show in document", EditImage: "Edit name and address",
		ImageName: "Name", ImageAddress: "Address",
		NotAnImage: "%s is not an image", NotMarkdown: "%s is not a Markdown file", ImagesBusy: "Images are still being added", ImageTooLarge: "The picture on the clipboard is too large",
		FilesSkipped: "%d dropped files are not images and were skipped",
	}
}

var englishMessages = DefaultMessages()

// messages returns m with the English text in every field it leaves empty.
func (m *Messages) messages() *Messages {
	if m == nil {
		return &englishMessages
	}
	out := *m
	fill(reflect.ValueOf(&out).Elem(), reflect.ValueOf(&englishMessages).Elem())
	return &out
}

// fill sets the strings of dst that are empty to those of src, in structs, and
// the slices that are nil.
func fill(dst, src reflect.Value) {
	for i := range dst.NumField() {
		switch f := dst.Field(i); f.Kind() {
		case reflect.String:
			if f.String() == "" {
				f.SetString(src.Field(i).String())
			}
		case reflect.Struct:
			fill(f, src.Field(i))
		case reflect.Slice:
			if f.IsNil() {
				f.Set(src.Field(i))
			}
		}
	}
}

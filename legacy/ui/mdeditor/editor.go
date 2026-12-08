package mdeditor

import (
	"context"
	"strings"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

// View is an Editor's query handle. Element is the rich text control. The
// surrounding preset has already been laid out by the time Editor returns.
type View struct {
	ui.Element
	Root  ui.Element
	doc   *Document
	state *editorState
}

// Changed reports user edits in the text control and every document-version
// change made by toolbars, menus, undo/redo, the application since
// the previous call. Saving on Changed therefore does not lose command edits.
func (v View) Changed() bool {
	changed := v.Element.Changed()
	if v.doc == nil || v.state == nil {
		return changed
	}
	version := v.doc.Rich().Version()
	if version != v.state.savedVersion {
		v.state.savedVersion = version
		return true
	}
	return changed
}

type editorState struct {
	linkOpen bool
	linkURL  string
	// linkAnchored says a link field was built in this frame, by the toolbar
	// or the formats over the selection; else the caret holds it.
	linkAnchored bool
	savedVersion uint64
	zoom         float32
	// optionLineHeight and onLineHeight are the options of the same names.
	optionLineHeight float32
	onLineHeight     func(float32)
	optionFontSize   float32
	onFontSize       func(float32)
	// optionContentWidth and onContentWidth are Options.ContentWidth and
	// OnContentWidth; room is the width the text's column had to grow in on
	// the last frame.
	optionContentWidth float32
	onContentWidth     func(float32)
	room               float32

	slashOpen       bool
	slashAnchor     int
	slashSuppressed int
	slashSelected   int
	slashQuery      string
	slashVisible    []SlashItem
	hoveredBlock    int
	handleMotion    handleMotion
	blockMenuOpen   bool
	insertMenuOpen  bool
	insertMenuText  richtext.Text
	table           tableDialog
	codeLanguage    codeLanguageDialog
	menuBlock       block
	menuBlockSet    bool
	outlineExpanded bool
	outlinePinned   bool
	outlineCurrent  int
	outlineHeadings richtext.HeadingIndex
	outlineList     ui.ListState

	services             ui.Services
	syntax               *syntaxState
	imagePicker          ImagePicker
	imageStore           ImageStore
	fileStore            FileStore
	filesPasted          []string
	openLocal            func(string)
	msg                  *Messages
	imageDrop            imageDropDialog
	settings             settingsDialog
	settingsEnabled      bool
	onImageSettings      func(ImageSettings)
	imageFailed          func() // run when the load under way fails
	imagePasted          []ImageFile
	source               *Binding // the source shown in the editor's place
	sourceEditor         *sourceEditor
	stats                statsState
	emoji                emojiState
	find                 findState
	objects              objectState
	sourceLoading        bool // the source is being built off the UI thread
	sourceGeneration     int
	sourceResults        chan sourceResult
	sourceEnabled        bool
	sourceToggle         bool
	sourceFresh          bool
	downloadMarkdown     func(string)
	downloadImage        func(Image)
	imageCancel          context.CancelFunc
	imageResults         chan imageResult
	imageGeneration      int
	imageReplaceAt       int
	imageReplaceOriginal *richtext.Attachment
	imageLoading         bool
	imageResize          *imageResizeState
	imageLayoutVersion   int
	onError              func(error)
	readOnly             bool
}

type imageResult struct {
	generation int
	image      Image
	images     []Image // what a drop stored, in place of image
	err        error
}

// Editor builds a Markdown editor. An optional Options argument overrides the
// Simple preset's defaults. All presets use the same richtext.Document.
func Editor(c *ui.Context, doc *Document, options ...Options) View {
	if doc == nil {
		panic("mdeditor: Editor requires a non-nil Document")
	}
	var opts Options
	if len(options) > 1 {
		panic("mdeditor: Editor takes at most one Options")
	}
	if len(options) == 1 {
		opts = options[0]
	}
	rich := doc.Rich()
	root := ui.Themed(c, chromeTheme(c, opts)).Fill()
	state := ui.Local(root, "mdeditor", func() editorState {
		return editorState{savedVersion: rich.Version(), zoom: 1, slashSuppressed: -1, slashAnchor: -1, emoji: emojiState{suppressed: -1, anchor: -1}, services: c.Services()}
	})
	state.services = c.Services()
	state.imagePicker = opts.ImagePicker
	state.imageStore = opts.ImageStore
	state.fileStore = opts.FileStore
	state.openLocal = opts.OpenLocalLink
	state.msg = opts.Messages.messages()
	state.downloadMarkdown = opts.DownloadMarkdown
	state.downloadImage = opts.DownloadImage
	state.optionLineHeight, state.onLineHeight = opts.LineHeight, opts.OnLineHeight
	state.optionFontSize, state.onFontSize = opts.FontSize, opts.OnFontSize
	state.optionContentWidth, state.onContentWidth = opts.ContentWidth, opts.OnContentWidth
	state.linkAnchored = false
	state.onError = opts.OnError
	state.readOnly = opts.ReadOnly
	state.settingsEnabled = true
	state.onImageSettings = opts.OnImageSettings
	if doc.settingsAsked {
		doc.settingsAsked = false
		if !state.settings.open {
			openSettings(doc, state)
		}
	}
	drainImageResults(doc, state)
	drainSourceResult(doc, state)
	state.sourceEnabled = opts.SourceMode && !opts.ReadOnly
	if state.sourceToggle || !state.sourceEnabled && state.inSource() {
		state.sourceToggle = false
		toggleSource(doc, state)
	}

	findEnabled := !opts.NoFind && state.source == nil && !state.sourceLoading
	if !findEnabled {
		state.find.open = false
	}
	if findEnabled && root.FocusWithin() {
		findShortcuts(c, doc, state, opts.ReadOnly)
	}

	var text ui.Element
	root.Children(func() {
		// Whatever the editor shows, the source included, files drop on it.
		defer func() { buildImageDrop(c, doc, state, root, text, opts) }()
		if tb, show := opts.toolbar(); show {
			toolbar(c, doc, rich, tb, state, opts.ReadOnly)
		}
		buildSettings(c, doc, state, opts)
		if findEnabled {
			buildFindBar(c, doc, state, opts.ReadOnly)
		}
		if opts.StatusBar {
			defer func() {
				updateStats(rich, state)
				buildStatusBar(c, doc, state, opts)
			}()
		}
		if state.source != nil {
			text = buildSourceMode(c, state, opts)
			return
		}
		if state.sourceLoading {
			text = buildSourceLoading(c, state)
			return
		}
		outline := opts.Outline || opts.Preset == Notion
		viewport := ui.Box(c).Grow(1).MinWidth(0)
		viewport.Children(func() {
			var outlineBoxes []richtext.ParagraphBox
			room := ui.Row(c).Fill().MinWidth(0).AlignItems(ui.Stretch).Justify(ui.Center).HandleInput(documentScroll(doc))
			state.room = room.LayoutBounds().W
			room.Children(func() {
				width := state.columnWidth(doc, opts, state.room)
				column := ui.Column(c).Width(width).MaxWidth(width).Grow(1).MinWidth(0)
				if opts.Preset == Notion {
					column = column.Padding(32, 56, 24, 64)
				} else {
					column = column.Padding(32, 28)
				}
				column.Children(func() {
					placeholder := opts.Placeholder
					if placeholder == "" && opts.Preset == Notion {
						placeholder = state.m().Placeholder
					}
					label := opts.Label
					if label == "" {
						label = state.m().Document
					}
					handles := opts.Handles || opts.Preset == Notion
					bubble := opts.Bubble || opts.Preset == Notion
					readOnly := opts.ReadOnly
					richOptions := richtext.EditorOptions{
						Label:                   label,
						Placeholder:             placeholder,
						Font:                    ui.Font{Size: state.fontSize(c, doc), LineHeight: state.lineHeight(doc)},
						ReadOnly:                readOnly,
						HideCodeLanguageLabel:   true,
						NoScrollbar:             true,
						OnLinkCommand:           func() { openLink(doc, state) },
						OnKey:                   editorKeymap(doc, state, readOnly),
						OnCommand:               func(name string) bool { return name == "selectAll" && selectCodeBlock(doc) },
						OnPaste:                 func() bool { return pasteImage(state, readOnly) },
						OnLink:                  func(link string) { openClicked(doc, state, link) },
						PictureLinksNeedCommand: true,
						ParseText:               pasteParser(doc, opts),
						AutoPair:                !opts.NoAutoPair,
						Object:                  objectRenderer(c, doc, state),
					}
					if opts.Theme != nil {
						richOptions.Theme = opts.Theme.RichText
					}
					if richOptions.Theme == nil {
						richOptions.Theme = defaultTextTheme(c.Theme())
					}
					codeSpans := codeSpanHook(c, doc, state)
					findHighlight := findSpans(state)
					richOptions.Spans = func(p int, style richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
						spans = codeSpans(p, style, spans)
						spans = findHighlight(p, style, spans)
						state.previewImageSpans(p, spans)
						return spans
					}
					richOptions.SpansVersion = int(rich.Version()) + state.imageLayoutVersion + state.find.rev
					ui.Box(c).Grow(1).MinWidth(0).Children(func() {
						// The caret shows where the keyboard is: a ring around
						// the whole document, as after a key, would only frame it.
						text = richtext.EditorBase(c, rich, richOptions).Grow(1).FocusRing(false)
						// What floats over the text would float over a dialog too.
						covered := state.dialogOpen()
						if items, enabled := opts.slash(state.m()); enabled && !richOptions.ReadOnly && !covered {
							updateSlash(doc, state, items)
							buildSlashMenu(c, doc, state, text)
						} else {
							closeSlash(state)
						}
						if !opts.NoEmoji && !richOptions.ReadOnly && !state.slashOpen && !covered {
							updateEmoji(doc, state)
							buildEmojiMenu(c, doc, state, text)
						} else {
							closeEmoji(state)
						}
						if bubble && !opts.ReadOnly && !covered {
							buildBubbleMenu(c, doc, state, text)
						}
						buildImageInspector(c, doc, state, text)
						ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Clip().PassThrough().Children(func() {
							buildContentsLinks(c, doc, state, text)
						})
						if !covered {
							buildObjectPanel(c, doc, state, text, richOptions.ReadOnly)
						}
						if !richOptions.ReadOnly && !covered {
							buildTableActions(c, doc, state, opts)
						}
						buildCodeLanguageMenu(c, doc, state, text, readOnly)
						if handles || outline {
							boxes := doc.VisibleParagraphs()
							if outline {
								outlineBoxes = boxes
							}
							if handles && !covered {
								buildHandles(c, doc, state, opts, text, boxes)
							}
						}
					})
				})
			})
			if outline {
				buildOutlineRail(c, doc, state, text, outlineBoxes)
			}
			richtext.Scrollbar(c, rich, viewport.Hovered()).Absolute().Top(0).Bottom(0).Right(0).ZIndex(3)
		})
		if opts.ReadOnly {
			state.table, state.codeLanguage = tableDialog{}, codeLanguageDialog{}
		} else {
			buildTableDialog(c, doc, state, text)
			buildCodeLanguageDialog(c, doc, state, text)
		}
	})
	return View{Element: text, Root: root, doc: doc, state: state}
}

// dialogOpen reports whether a dialog of the editor covers it, or is about to.
func (state *editorState) dialogOpen() bool {
	return state.settings.open || state.imageDrop.open || state.imagePasted != nil || state.table.open || state.codeLanguage.open
}

func documentScroll(doc *Document) func(ui.InputEvent) bool {
	return func(event ui.InputEvent) bool {
		return event.Kind == ui.InputScroll && event.DY != 0 && doc.ScrollBy(event.DY)
	}
}

func chromeTheme(c *ui.Context, opts Options) *ui.Theme {
	if opts.Theme != nil && opts.Theme.Chrome != nil {
		return opts.Theme.Chrome
	}
	if opts.Dark != nil {
		if *opts.Dark {
			return ui.DarkTheme()
		}
		return ui.LightTheme()
	}
	return nil
}

func openLink(doc *Document, state *editorState) {
	state.linkURL = doc.Formatting().Link
	state.linkOpen = true
}

// defaultTextTheme is the text's theme unless Options.Theme gives one: code
// within a line stands out, in its own color on a pill with room beside it.
func defaultTextTheme(t *ui.Theme) *richtext.Theme {
	// Light text is a dark window's.
	code := ui.Hex("#a3123f")
	if int(t.Text.R)+int(t.Text.G)+int(t.Text.B) > 384 {
		code = ui.Hex("#ff8c82")
	}
	return &richtext.Theme{ParagraphSpacing: 0.65, InlineCode: code, CodeBackground: t.Text.Alpha(0.09), CodePadding: 3}
}

// openClicked opens a link of the document: an anchor goes to its heading,
// web and mail addresses open with the system, others as the app does.
func openClicked(doc *Document, state *editorState, link string) {
	switch {
	case strings.HasPrefix(link, "#"):
		followAnchor(doc, state, link)
	case ui.SafeToOpen(link):
		state.services.OpenURL(link)
	case state.canOpenLocal(link):
		state.openLocal(link)
	}
}

// canOpenLocal reports whether link is one for the app to open: not an
// anchor within the document.
func (state *editorState) canOpenLocal(link string) bool {
	return state.openLocal != nil && link != "" && !strings.HasPrefix(link, "#") && !ui.SafeToOpen(link)
}

// m returns the texts of the editor: English for a component built apart from
// Editor, which has no options.
func (state *editorState) m() *Messages {
	if state.msg == nil {
		return &englishMessages
	}
	return state.msg
}

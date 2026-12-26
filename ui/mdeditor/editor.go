package mdeditor

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// View is an Editor's handle. Element is the editor's body, which holds the
// text (or the source) and stays as long as the editor does; Root is the
// whole editor, toolbar and status bar with it, to size and place.
type View struct {
	ui.Element
	Root  ui.Element
	doc   *Document
	state *editorState
}

// Changed reports whether the document changed since the previous call, by
// the user, a toolbar, a menu, undo or the application. Options.OnChange says
// so as it happens.
func (v View) Changed() bool {
	if v.doc == nil || v.state == nil {
		return false
	}
	version := ui.Untrack(v.doc.Rich().Version)
	if version == v.state.savedVersion && !v.state.sourceChanged {
		return false
	}
	v.state.sourceChanged = false
	v.state.savedVersion = version
	return true
}

// Text returns the element of the rich text control, which a change of the
// size of text or of the height of lines makes anew: ask again after one. It
// is the zero Element while the source shows.
func (v View) Text() ui.Element {
	if v.state == nil {
		return ui.Element{}
	}
	return v.state.text
}

// SetFontSize gives the editor another Options.FontSize, as an app whose
// toolbar is its own does.
func (v View) SetFontSize(size float32) {
	if s := v.state; s != nil && s.optionFontSize != size {
		s.relayoutText(func() { s.optionFontSize = size })
	}
}

// SetLineHeight gives the editor another Options.LineHeight.
func (v View) SetLineHeight(h float32) {
	if s := v.state; s != nil && s.optionLineHeight != h {
		s.relayoutText(func() { s.optionLineHeight = h })
	}
}

// SetContentWidth gives the editor another Options.ContentWidth.
func (v View) SetContentWidth(percent float32) {
	if s := v.state; s != nil && s.optionContentWidth != percent {
		s.optionContentWidth = percent
		s.invalidate()
	}
}

const (
	modeText = iota
	modeLoading
	modeSource
)

// textKey is what the rich text control is made of: one of another is made
// anew.
type textKey struct {
	mode             int
	size, lineHeight float32
}

type editorState struct {
	c    *ui.Context
	doc  *Document
	opts Options
	// rev counts the changes of the fields here that elements follow.
	rev *ui.Signal[int]
	// spansRev has the paragraphs laid out again.
	spansRev *ui.Signal[int]

	text ui.Element

	// stands is what shows in place of paragraphs' text (stands.go).
	stands standsState
	// blockSel is the blocks selected whole (blockselect.go).
	blockSel *blockSelection
	handles  *handleState // the controls beside the blocks, nil for a reader

	linkOpen *ui.Signal[bool]
	linkURL  *ui.Signal[string]
	// linkAnchored says the toolbar holds the link field; else the caret or
	// the formats over the selection do.
	linkAnchored  bool
	linkCard      linkCard
	spelling      spellingState
	savedVersion  uint64
	sourceChanged bool
	zoom          float32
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
	// restore puts the view back where it was once a control made anew has
	// been laid out.
	restore      *ui.TextScrollViewport
	restoreFocus bool
	goTo         *Position // what SetPosition is to go to

	slashOpen       bool
	slashAnchor     int
	slashSuppressed int
	slashSelected   int
	slashQuery      string
	slashVisible    []SlashItem
	table           tableDialog
	codeLanguage    codeLanguageDialog

	jumpOpen, previewOpen *ui.Signal[bool]
	// fullOpen shows fullPlayer's video over the window.
	fullOpen        *ui.Signal[bool]
	fullPlayer      *ui.VideoPlayer
	back, forward   []jumpPosition
	previewAt       int
	outlinePinned   *ui.Signal[bool]
	outlineCurrent  *ui.Memo[int] // the heading the rail faces
	outlineHeadings richtext.HeadingIndex

	syntax               *syntaxState
	imagePicker          ImagePicker
	imageStore           ImageStore
	fileStore            FileStore
	openLocal            func(string)
	msg                  *Messages
	imageDrop            imageDropDialog
	loader               imageLoader
	settings             settingsDialog
	settingsEnabled      bool
	onImageSettings      func(ImageSettings)
	imageFailed          func() // run when the load under way fails
	source               *Binding
	sourceEditor         *sourceEditor
	stats                statsState
	emoji                emojiState
	completion           completionState
	find                 findState
	objects              objectState
	geometry             geometry
	sourceLoading        bool // the source is being built off the UI thread
	sourceGeneration     int
	sourceEnabled        bool
	downloadMarkdown     func(string)
	downloadImage        func(Image)
	imageCancel          context.CancelFunc
	imageGeneration      int
	imageReplaceAt       int
	imageReplaceOriginal *richtext.Attachment
	imageLoading         bool
	imageResize          *imageResizeState
	onError              func(error)
	readOnly             bool
}

// newState makes the state of a component of doc: an Editor, or a part of one
// used apart.
func newState(doc *Document, opts Options) *editorState {
	s := &editorState{
		c: ui.Current(), doc: doc, opts: opts,
		rev:      ui.NewSignal(0).OwnedWrite(),
		spansRev: ui.NewSignal(0).OwnedWrite(),
		linkOpen: ui.NewSignal(false).OwnedWrite(),
		linkURL:  ui.NewSignal("").OwnedWrite(),
		zoom:     1, slashSuppressed: -1, slashAnchor: -1,
		emoji:       emojiState{suppressed: -1, anchor: -1},
		completion:  completionState{suppressed: -1, anchor: -1},
		imagePicker: opts.ImagePicker, imageStore: opts.ImageStore, fileStore: opts.FileStore,
		openLocal: opts.OpenLocalLink, msg: opts.Messages.messages(),
		downloadMarkdown: opts.DownloadMarkdown, downloadImage: opts.DownloadImage,
		optionLineHeight: opts.LineHeight, onLineHeight: opts.OnLineHeight,
		optionFontSize: opts.FontSize, onFontSize: opts.OnFontSize,
		optionContentWidth: opts.ContentWidth, onContentWidth: opts.OnContentWidth,
		onError: opts.OnError, readOnly: opts.ReadOnly, onImageSettings: opts.OnImageSettings,
	}
	s.spelling.init(opts)
	s.jumpOpen = ui.NewSignal(false).OwnedWrite()
	s.previewOpen = ui.NewSignal(false).OwnedWrite()
	s.fullOpen = ui.NewSignal(false).OwnedWrite()
	s.outlinePinned = ui.NewSignal(false).OwnedWrite()
	s.table.init()
	s.codeLanguage.init()
	s.settings.init()
	s.imageDrop.init()
	s.loader.init()
	s.find.init()
	s.geometry.init()
	if doc != nil {
		s.savedVersion = ui.Untrack(doc.Rich().Version)
	}
	return s
}

// invalidate has what follows the state read it again.
func (state *editorState) invalidate() {
	if state.rev != nil {
		state.rev.Set(state.rev.Peek() + 1)
	}
}

// follow has the binding running run again as the state changes.
func (state *editorState) follow() {
	if state.rev != nil {
		state.rev.Get()
	}
}

// respan has the editor lay its paragraphs out again.
func (state *editorState) respan() {
	if state.spansRev != nil {
		state.spansRev.Set(state.spansRev.Peek() + 1)
	}
}

// post runs fn on the UI thread, from another.
func (state *editorState) post(fn func()) {
	if state.c != nil {
		state.c.Post(fn)
	}
}

// relayoutText runs change, which gives the text another size or height of
// lines, and keeps the view where it was in the control made anew.
func (state *editorState) relayoutText(change func()) {
	if state.text.Valid() {
		if viewport, ok := state.doc.ScrollViewport(); ok {
			state.restore = &viewport
		}
		state.restoreFocus = state.text.FocusWithin()
	}
	change()
	state.invalidate()
}

// Editor builds a Markdown editor of doc. An optional Options argument
// overrides the Simple preset's defaults; the options are read as the editor
// is made, so make it anew (ui.DynamicOn) for others. All presets use the
// same richtext.Document.
func Editor(doc *Document, options ...Options) View {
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
	if opts.Binding != nil && opts.Binding.doc != doc {
		panic("mdeditor: Binding belongs to a different Document")
	}
	rich := doc.Rich()
	root := ui.Themed(chromeTheme(opts)).Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Width(style.Fill), style.Height(style.Fill))
	if (opts.Theme == nil || opts.Theme.Chrome == nil) && opts.Dark == nil {
		root.Style(style.Background(style.Transparent))
	}
	var state *editorState
	var body ui.Element
	root.Children(func() {
		if doc.focusMode == nil {
			doc.focusMode = ui.NewSignal(false)
			doc.typewriterMode = ui.NewSignal(false)
		}
		if doc.spelling == nil {
			doc.spelling = ui.NewSignal(true)
		}
		state = newState(doc, opts)
		state.settingsEnabled = true
		state.sourceEnabled = opts.SourceMode && !opts.ReadOnly

		if tb, show := opts.toolbar(); show {
			toolbar(doc, tb, state, opts.ReadOnly)
		}
		if !opts.NoFind {
			buildFindBar(state, opts.ReadOnly)
			findShortcuts(root, state, opts.ReadOnly)
		}
		body = ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Align(style.Stretch))
		body.Children(func() {
			ui.DynamicOn(func() textKey {
				state.follow()
				key := textKey{mode: state.mode()}
				if key.mode == modeText {
					key.size, key.lineHeight = state.fontSize(doc), state.lineHeight(doc)
				}
				return key
			}, func(key textKey) {
				state.text = ui.Element{}
				switch key.mode {
				case modeSource:
					buildSourceMode(state)
				case modeLoading:
					buildSourceLoading(state)
				default:
					buildText(state, key)
				}
			})
		})
		if opts.StatusBar {
			buildStatusBar(doc, state, opts)
		}
		buildHeadingSearch(state)
		buildLightbox(state)
		buildFullScreen(state)
		buildSettings(doc, state, opts)
		buildImageDrop(doc, state, root, opts)
		if !opts.ReadOnly {
			buildTableDialog(doc, state)
			buildCodeLanguageDialog(doc, state)
		}
		doc.followAsked(func() {
			if !state.settings.open.Peek() {
				openSettings(doc, state)
			}
		})
		ui.Watch(rich.Version, func(version, before uint64) {
			state.documentChanged()
			if before != 0 && opts.OnChange != nil {
				opts.OnChange()
			}
		})
		ui.Watch(func() [2]int {
			a, c := rich.Selection()
			return [2]int{a, c}
		}, func([2]int, [2]int) { state.selectionChanged() })
		ui.AfterFrame(state.measure)
		ui.OnCleanup(func() {
			state.closePlayers()
			if state.imageCancel != nil {
				state.imageCancel()
			}
		})
	})
	return View{Element: body, Root: root, doc: doc, state: state}
}

func (state *editorState) mode() int {
	switch {
	case state.source != nil:
		return modeSource
	case state.sourceLoading:
		return modeLoading
	}
	return modeText
}

// documentChanged follows an edit: what was found, the completions, and the
// paragraphs that show more than their own text.
func (state *editorState) documentChanged() {
	doc := state.doc
	if state.find.open.Peek() {
		state.find.find(doc)
	}
	state.updateCompletions()
	text := doc.Text()
	state.imageDrop.follow(text)
	_, caret := doc.Selection()
	if state.find.open.Peek() || text.ParagraphStyleAt(caret).CodeBlock || state.objects.contentsShown {
		state.respan()
	}
	state.invalidate()
}

func (state *editorState) selectionChanged() {
	if state.mode() == modeText {
		state.unfoldAt()
	}
	if !state.blocksSelected() {
		state.blockSel = nil
	}
	state.updateCompletions()
	state.invalidate()
}

// updateCompletions opens, filters or closes the lists of blocks and emoji.
func (state *editorState) updateCompletions() {
	if state.mode() != modeText {
		closeSlash(state)
		closeEmoji(state)
		closeCompletion(state)
		return
	}
	doc := state.doc
	if items, enabled := state.opts.slash(state.m()); enabled && !state.readOnly {
		updateSlash(doc, state, items)
	} else {
		closeSlash(state)
	}
	if len(state.opts.Completers) > 0 && !state.readOnly && !state.slashOpen {
		updateCompletion(doc, state)
	} else {
		closeCompletion(state)
	}
	if !state.opts.NoEmoji && !state.readOnly && !state.slashOpen && !state.completion.open {
		updateEmoji(doc, state)
	} else {
		closeEmoji(state)
	}
}

// buildText builds the rich text control, in its column, with what floats over
// it.
func buildText(state *editorState, key textKey) {
	doc, opts := state.doc, state.opts
	rich := doc.Rich()
	outline := opts.Outline || opts.Preset == Notion
	handles := (opts.Handles || opts.Preset == Notion) && !opts.ReadOnly
	bubble := (opts.Bubble || opts.Preset == Notion) && !opts.ReadOnly
	viewport := ui.Box().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Direction(style.Vertical), style.Align(style.Stretch))
	viewport.Children(func() {
		room := ui.Row().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Align(style.Stretch), style.Justify(style.Center)).
			OnScroll(documentScroll(doc))
		state.geometry.room = room
		room.Children(func() {
			if !opts.Embedded {
				defer buildScrollbar(doc, state, room)
			}
			// Over the column once it is built, to take its press.
			if opts.StatusBar || opts.OnContentWidth != nil {
				defer buildContentWidthHandle(doc, state, opts)
			}
			width := func() style.Attr {
				state.follow()
				state.geometry.roomWidth.Get()
				return state.columnStyle(doc, opts, state.room)
			}
			pad := textPadding(opts)
			padding := style.Padding(pad.Top, pad.Right, pad.Bottom, pad.Left)
			ui.Column().Style(style.Dynamic(width), style.Grow(1), style.MinWidth(0), style.Align(style.Stretch), padding).Children(func() {
				placeholder := opts.Placeholder
				if placeholder == "" && opts.Preset == Notion {
					placeholder = state.m().Placeholder
				}
				label := opts.Label
				if label == "" {
					label = state.m().Document
				}
				codeSpans := codeSpanHook(doc, state)
				findHighlight := findSpans(state)
				richOptions := richtext.EditorOptions{
					Label:                   label,
					FocusMode:               doc.focusMode.Get,
					TypewriterMode:          doc.typewriterMode.Get,
					Placeholder:             placeholder,
					FontSize:                key.size,
					LineHeight:              key.lineHeight,
					ReadOnly:                opts.ReadOnly,
					OnTask:                  opts.OnTask,
					HideCodeLanguageLabel:   true,
					OnLinkCommand:           func() { openLink(doc, state) },
					OnKey:                   editorKeymap(doc, state, opts.ReadOnly),
					OnCommand:               func(name string) bool { return name == "selectAll" && selectCodeBlock(doc) || state.blockCommand(name) },
					OnPaste:                 func() bool { return pasteImage(state, opts.ReadOnly) },
					OnLink:                  func(link string) { openClicked(doc, state, link) },
					PictureLinksNeedCommand: true,
					ParseText:               pasteParser(doc, opts),
					ParseCells:              spreadsheetCells,
					OnImageDoubleClick:      state.openPreview,
					AutoPair:                !opts.NoAutoPair,
					Object:                  objectRenderer(doc, state),
					Spans: func(p int, st richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
						spans = codeSpans(p, st, spans)
						spans = findHighlight(p, st, spans)
						state.previewImageSpans(p, spans)
						return spans
					},
					SpansVersion: state.spansRev.Get,
					Marks:        state.spellingMarks,
					MarksVersion: state.spelling.rev.Get,
					MenuItems:    state.spellingMenu,
					Stand:        state.stand,
					Align:        state.align,
					Picture:      state.picture, PictureVersion: state.loader.version.Get,
					NoScrollbar: true,
				}
				richOptions.TableLayout = richtext.TableLayout{Mode: richtext.TableWidthFill, Resizable: true, Reorderable: true, Selectable: true}
				if opts.Embedded {
					richOptions.TableLayout.Mode = richtext.TableWidthAuto
					richOptions.Space = embeddedSpace(rich, key.size)
				}
				if opts.TableLayout != nil {
					richOptions.TableLayout = *opts.TableLayout
				}
				if opts.Theme != nil {
					richOptions.Theme = opts.Theme.RichText
				}
				if richOptions.Theme == nil {
					richOptions.Theme = defaultTextTheme(ui.Untrack(state.c.Theme))
				}
				host := ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Align(style.Stretch))
				host.Children(func() {
					// The caret shows where the keyboard is: a ring around the
					// whole document, as after a key, would only frame it.
					state.text = richtext.EditorBase(rich, richOptions).Style(style.Grow(1)).FocusRing(false)
					text := state.text
					text.ObserveInput(func(ev ui.InputEvent) {
						if b := state.blockSel; b != nil && b.from == b.to && ev.Kind == ui.InputPointerDown {
							// A press on an empty block selected leaves the
							// selection where it is, but as a caret.
							state.blockSel = nil
							doc.SetSelection(b.to, b.to)
						}
						if ev.Kind == ui.InputPointerDown || ev.Kind == ui.InputPointerUp {
							state.geometry.pressed.Set(ev.Kind == ui.InputPointerDown)
							state.invalidate()
						}
					})
					if !opts.ReadOnly {
						buildSlashMenu(doc, state)
						if len(opts.Completers) > 0 {
							buildCompletionMenu(doc, state)
						}
						buildEmojiMenu(doc, state)
						buildTableActions(doc, state, opts)
						buildCaretLink(doc, state)
					}
					if bubble {
						buildBubbleMenu(doc, state)
					}
					buildCodeLanguageMenu(doc, state, opts.ReadOnly)
					copyMove := buildCodeCopy(doc, state)
					buildFileDropLine(state, host)
					buildContentsLinks(doc, state)
					buildImageInspector(doc, state)
					buildObjectPanel(doc, state, opts.ReadOnly)
					buildSpelling(doc, state)
					if !opts.NoLinkPreview {
						buildLinkCard(doc, state)
					}
					var handlesMove func(x, y float32)
					if handles {
						handlesMove = buildHandles(doc, state, opts, host)
					}
					// Over the handles' gutter, to take its press.
					foldMove := buildFoldButtons(doc, state)
					// An element has one handler of the pointer's moves, and
					// one of its leaving, so what follows them over the text
					// shares them.
					host.OnHover(func(in bool) {
						if !in {
							copyMove(-1)
							foldMove(-1)
							state.linkCard.leave(state.c)
						}
					})
					host.OnPointerMove(func(x, y float32) {
						copyMove(y)
						foldMove(y)
						state.linkCardMove(x, y)
						if handlesMove != nil {
							handlesMove(x, y)
						}
					})
				})
			})
		})
		if outline {
			buildOutlineRail(doc, state)
		}
	})
	if state.imageDrop.held != nil {
		state.post(state.addHeld)
	}
	if state.restore != nil || state.restoreFocus {
		restore, focus := state.restore, state.restoreFocus
		state.restore, state.restoreFocus = nil, false
		text := state.text
		state.post(func() {
			if focus {
				text.Focus(ui.FocusOptions{PreventScroll: true})
			}
			if restore != nil {
				doc.SetScrollAnchor(restore.Anchor)
			}
		})
	}
}

// dialogOpen reports whether a dialog of the editor covers it.
func (state *editorState) dialogOpen() bool {
	return state.jumpOpen.Get() || state.previewOpen.Get() || state.fullOpen.Get() || state.settings.open.Get() || state.imageDrop.open.Get() || state.table.open.Get() || state.codeLanguage.open.Get()
}

// focusText gives the keyboard back to the text.
func (state *editorState) focusText() {
	if state.text.Valid() {
		state.text.Focus(ui.FocusOptions{PreventScroll: true})
	}
}

func documentScroll(doc *Document) func(ui.ScrollEvent) bool {
	return func(event ui.ScrollEvent) bool {
		_, dy := event.Distance()
		return dy != 0 && doc.ScrollBy(dy)
	}
}

func chromeTheme(opts Options) *ui.Theme {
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
	state.linkURL.Set(doc.Formatting().Link)
	state.linkOpen.Set(true)
}

// defaultTextTheme is the text's theme unless Options.Theme gives one: code
// within a line stands out, in its own color on a pill with room beside it.
func defaultTextTheme(t *ui.Theme) *richtext.Theme {
	code := style.LightDark(style.Hex("#a3123f"), style.Hex("#ff8c82"))
	return &richtext.Theme{ParagraphSpacing: 0.65, InlineCode: code, CodeBackground: t.Text.Alpha(0.09), CodePadding: 3}
}

// openClicked opens a link of the document: an anchor goes to its heading,
// web and mail addresses open with the system, others as the app does.
func openClicked(doc *Document, state *editorState, link string) {
	switch {
	case state.opts.OnLink != nil && state.opts.OnLink(link):
	case openPage(doc, state, link):
	case strings.HasPrefix(link, "#"):
		followAnchor(doc, state, link)
	case ui.SafeToOpen(link):
		state.c.OpenURL(link)
	case state.canOpenLocal(link):
		state.openLocal(link)
	}
}

// canOpenLocal reports whether link is one for the app to open: not an
// anchor within the document.
func (state *editorState) canOpenLocal(link string) bool {
	return state.openLocal != nil && link != "" && !strings.HasPrefix(link, "#") && !ui.SafeToOpen(link)
}

// m returns the texts of the editor.
func (state *editorState) m() *Messages {
	if state.msg == nil {
		return &englishMessages
	}
	return state.msg
}

// The delay between the steps of a drag past the top or the bottom.
const dragScrollEvery = 16 * time.Millisecond

// geometry is where the text is, as the last frame laid it out, which what
// floats over it follows.
type geometry struct {
	room      ui.Element
	roomWidth *ui.Signal[float32]
	// boxes are the paragraphs in view, and view the size of the control.
	boxes *ui.Signal[[]richtext.ParagraphBox]
	view  *ui.Signal[ui.Size]
	// moved counts the frames that moved the caret or the selection.
	moved *ui.Signal[int]
	caret ui.Rect
	sel   ui.Rect
	// pressed says the pointer is down on the text, as while it selects.
	pressed *ui.Signal[bool]
}

func (g *geometry) init() {
	g.roomWidth = ui.NewSignal(float32(0)).OwnedWrite()
	g.boxes = ui.NewSignalFunc([]richtext.ParagraphBox(nil), slices.Equal[[]richtext.ParagraphBox]).OwnedWrite()
	g.view = ui.NewSignal(ui.Size{}).OwnedWrite()
	g.moved = ui.NewSignal(0).OwnedWrite()
	g.pressed = ui.NewSignal(false).OwnedWrite()
}

// measure reads where the frame put the text.
func (state *editorState) measure() {
	g := &state.geometry
	if g.room.Valid() {
		state.room = g.room.Bounds().W
		g.roomWidth.Set(state.room)
	}
	if !state.text.Valid() {
		g.boxes.Set(nil)
		return
	}
	b := state.text.Bounds()
	g.view.Set(ui.Size{Width: b.W, Height: b.H})
	state.goToPosition()
	boxes := state.doc.VisibleParagraphs()
	g.boxes.Set(boxes)
	state.imagesShown(boxes)
	caret, ok := state.doc.CaretRect()
	if !ok {
		caret = ui.Rect{}
	}
	var top ui.Rect
	if rects, ok := state.doc.SelectionRects(); ok {
		top = rects[0]
		for _, r := range rects[1:] {
			if r.Y < top.Y || r.Y == top.Y && r.X < top.X {
				top = r
			}
		}
	}
	if caret != g.caret || top != g.sel {
		g.caret, g.sel = caret, top
		g.moved.Set(g.moved.Peek() + 1)
	}
}

// follow has the binding running run again as the text moves.
func (g *geometry) follow() {
	g.moved.Get()
	g.boxes.Get()
	g.view.Get()
}

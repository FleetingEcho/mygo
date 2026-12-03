package mdeditor

import (
	"context"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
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
// change made by toolbars, menus, undo/redo, the application or an agent since
// the previous call. Saving on Changed therefore does not lose command edits.
// AgentSession returns the preset's review session, or nil without an Agent.
// Review commands are main-thread UI commands; the backend runs off it.
func (v View) AgentSession() *AgentSession {
	if v.state == nil {
		return nil
	}
	return v.state.agentSession
}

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
	linkOpen     bool
	linkURL      string
	savedVersion uint64
	zoom         float32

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

	agentSession    *AgentSession
	agentPrompt     string
	agentFocus      bool
	agentSelected   int
	agentErr        error
	reviewAnnounced int

	services             ui.Services
	syntax               *syntaxState
	imagePicker          ImagePicker
	downloadMarkdown     func(string)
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
		return editorState{savedVersion: rich.Version(), zoom: 1, slashSuppressed: -1, slashAnchor: -1, services: c.Services()}
	})
	state.services = c.Services()
	state.imagePicker = opts.ImagePicker
	state.downloadMarkdown = opts.DownloadMarkdown
	state.onError = opts.OnError
	state.readOnly = opts.ReadOnly
	drainImageResults(doc, state)
	session := configureAgent(c, doc, state, opts)
	var changes []Change
	if session != nil {
		changes = session.Changes()
	}
	review := newReviewModel(doc, changes)
	root.OnUnmount(func() {
		if state.agentSession != nil {
			state.agentSession.Cancel()
		}
	})

	var text ui.Element
	root.Children(func() {
		if tb, show := opts.toolbar(); show {
			toolbar(c, doc, rich, tb, state, opts.ReadOnly, opts.Dark)
		}
		outline := opts.Outline || opts.Preset == Notion
		viewport := ui.Box(c).Grow(1).MinWidth(0)
		viewport.Children(func() {
			var outlineBoxes []richtext.ParagraphBox
			ui.Row(c).Fill().MinWidth(0).AlignItems(ui.Stretch).Justify(ui.Center).HandleInput(documentScroll(doc)).Children(func() {
				column := ui.Column(c).Width(opts.width()).MaxWidth(opts.width()).Grow(1).MinWidth(0)
				if opts.Preset == Notion {
					column = column.Padding(32, 56, 24, 64)
				} else {
					column = column.Padding(32, 28)
				}
				column.Children(func() {
					placeholder := opts.Placeholder
					if placeholder == "" && opts.Preset == Notion {
						placeholder = "Start writing…"
					}
					label := opts.Label
					if label == "" {
						label = "Markdown document"
					}
					handles := opts.Handles || opts.Preset == Notion
					bubble := opts.Bubble || opts.Preset == Notion
					readOnly := opts.ReadOnly || review.locked(doc)
					richOptions := richtext.EditorOptions{
						Label:                 label,
						Placeholder:           placeholder,
						Font:                  ui.Font{Size: c.Theme().FontSize + 1, LineHeight: 1.5},
						ReadOnly:              readOnly,
						HideCodeLanguageLabel: true,
						NoScrollbar:           true,
						OnLinkCommand:         func() { openLink(doc, state) },
						OnKey:                 editorKeymap(doc, state, readOnly),
						OnCommand:             func(name string) bool { return name == "selectAll" && selectCodeBlock(doc) },
					}
					if opts.Theme != nil {
						richOptions.Theme = opts.Theme.RichText
					}
					if richOptions.Theme == nil {
						richOptions.Theme = &richtext.Theme{ParagraphSpacing: 0.65}
					}
					if len(changes) > 0 {
						richOptions.Space = func(p int) float32 {
							return review.space[p]
						}
					}
					codeSpans := codeSpanHook(c, doc, state)
					richOptions.Spans = func(p int, style richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
						spans = codeSpans(p, style, spans)
						state.previewImageSpans(p, spans)
						return review.spans(style.ID, spans)
					}
					richOptions.SpansVersion = int(rich.Version()) + state.reviewAnnounced + state.imageLayoutVersion
					ui.Box(c).Grow(1).MinWidth(0).Children(func() {
						text = richtext.EditorBase(c, rich, richOptions).Grow(1)
						if items, enabled := opts.slash(); enabled && !richOptions.ReadOnly {
							updateSlash(doc, state, items)
							buildSlashMenu(c, doc, state, text)
						} else {
							closeSlash(state)
						}
						if bubble && !opts.ReadOnly {
							buildBubbleMenu(c, doc, state, text)
						}
						buildImageInspector(c, doc, state, text)
						if !richOptions.ReadOnly {
							buildTableActions(c, doc, opts)
						}
						buildCodeLanguageMenu(c, doc, state, text, readOnly)
						if handles || outline || len(changes) > 0 {
							boxes := doc.VisibleParagraphs()
							if outline {
								outlineBoxes = boxes
							}
							if handles {
								buildHandles(c, doc, state, opts, text, boxes)
							}
							buildReviewOverlays(c, doc, state, text, review, boxes)
						}
					})
				})
			})
			if outline {
				buildOutlineRail(c, doc, state, text, outlineBoxes)
			}
			richtext.Scrollbar(c, rich, viewport.Hovered()).Absolute().Top(0).Bottom(0).Right(0).ZIndex(3)
		})
		if session != nil {
			buildAgentBar(c, doc, state)
		}
		if opts.ReadOnly {
			state.table, state.codeLanguage = tableDialog{}, codeLanguageDialog{}
		} else {
			buildTableDialog(c, doc, state, text)
			buildCodeLanguageDialog(c, doc, state, text)
		}
	})
	return View{Element: text, Root: root, doc: doc, state: state}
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

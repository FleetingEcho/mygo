package mdeditor

import (
	"errors"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

// Binding pairs one raw Markdown buffer with one visual Document. Create it
// once, retain it across frames, and use RawEditor and Synchronize on the UI
// thread. Rich-text JSON remains the lossless persistence format.
type Binding struct {
	doc    *Document
	source *richtext.MarkdownSource
}

// RawView is a raw Markdown control returned by Binding.RawEditor. Chain
// layout and styling through Element, but retain the RawView for Synchronize,
// which checks that raw and visual controls belong to the same document.
type RawView struct {
	ui.Element
	binding  *Binding
	services ui.Services
	scroll   *bindingScroll
}

type bindingScroll struct {
	binding                   *Binding
	rawLeads                  bool
	followCaret               bool
	rawScroll, visualScroll   uint64
	sourceCaret               int
	applied                   bool
	target                    ui.TextScrollAnchor
	rawVersion, visualVersion uint64
}

// NewBinding initializes a raw/visual pair. Ordinary edits afterward update
// incrementally. Initial alignment is a whole-document operation and reports
// ErrMarkdownSourceMismatch if the rich structure cannot match its Markdown.
func NewBinding(doc *Document) (*Binding, error) {
	if doc == nil {
		return nil, errors.New("mdeditor: Binding requires a non-nil Document")
	}
	source, err := richtext.NewMarkdownSourceWithOptions(doc.Rich(), nil, richtext.MarkdownSourceOptions{PreserveSoftBreaks: true, Extensions: true, MDX: doc.mdx})
	if err != nil {
		return nil, err
	}
	return &Binding{doc: doc, source: source}, nil
}

// Buffer returns the binding's versioned raw Markdown buffer. Programmatic
// edits may use localized Replace or Set (a full import on the next Synchronize).
func (b *Binding) Buffer() *ui.TextBuffer { return b.source.Raw() }

// RawEditor builds an unstyled, accessible, monospace raw Markdown editor.
// Give it layout and styling with Element's options; RawEditor has no split or
// layout opinions of its own. A newly mounted editor starts at the top. The
// optional Messages name it in the app's language.
func (b *Binding) RawEditor(c *ui.Context, messages ...*Messages) RawView {
	var texts *Messages
	if len(messages) > 0 {
		texts = messages[0]
	}
	input := ui.TextAreaBufferBase(c, b.Buffer()).Label(texts.messages().RawMarkdown).Font("monospace")
	scroll := ui.Local(input, "mdeditor.rawBinding", func() bindingScroll { return bindingScroll{} })
	if scroll.binding != b {
		*scroll = bindingScroll{binding: b}
		input.SetTextSelection(0, 0)
	}
	return RawView{
		Element:  input,
		binding:  b,
		services: c.Services(),
		scroll:   scroll,
	}
}

// Synchronize applies queued raw and visual input, then updates the other side
// incrementally. Call it once per build after both controls are built. It calls
// Element.Changed but deliberately does not consume View.Changed, which remains
// available to save rich JSON. Direct raw edits stay exact unless a visual edit
// changes their canonical Markdown; simultaneous independent changes use the
// documented full-resync fallback with raw winning. The panes follow each
// other's viewport using corresponding source and visual paragraphs.
func (b *Binding) Synchronize(raw RawView, rich View) (richtext.MarkdownSync, error) {
	if raw.binding != b {
		return richtext.MarkdownSync{}, errors.New("mdeditor: RawView belongs to a different Binding")
	}
	if rich.doc != b.doc {
		return richtext.MarkdownSync{}, errors.New("mdeditor: visual View belongs to a different Document")
	}
	rawEdited := raw.Element.Changed()
	visualEdited := rich.Element.Changed()
	changes, err := b.source.Sync()
	if err != nil {
		return richtext.MarkdownSync{}, err
	}
	b.followViewport(raw, rawEdited && raw.Focused(), visualEdited && rich.Focused())
	if changes.RawChanged || changes.RichChanged || changes.Reset {
		raw.services.Invalidate()
	}
	return changes, nil
}

// syncRaw applies the input of the raw editor to the document, for a view that
// shows the source alone, where no visual editor is there to pair it with.
func (b *Binding) syncRaw() error {
	_, err := b.source.Sync()
	return err
}

func (b *Binding) followViewport(raw RawView, rawEdited, visualEdited bool) {
	source, sourceReady := raw.TextScrollViewport()
	visual, visualReady := b.doc.ScrollViewport()
	state := raw.scroll
	rawLeads := state.rawLeads
	_, caret := raw.TextAnchorCaret()
	focused := raw.Focused()
	caretMoved := focused && caret != state.sourceCaret
	state.sourceCaret = caret
	// A pane takes over when the user moves it. Linked moves and layout
	// clamping keep the same leader, even when the follower cannot match.
	switch {
	case rawEdited:
		rawLeads, state.followCaret = true, true
	case source.ScrollVersion != state.rawScroll:
		rawLeads = true
		state.followCaret = source.CaretReveal
	case visualEdited || visual.ScrollVersion != state.visualScroll:
		rawLeads, state.followCaret = false, false
	case caretMoved:
		rawLeads, state.followCaret = true, true
	}
	if rawLeads != state.rawLeads {
		state.rawLeads, state.applied = rawLeads, false
	}
	state.rawScroll, state.visualScroll = source.ScrollVersion, visual.ScrollVersion
	if !sourceReady || !visualReady || source.TextVersion != b.Buffer().Version() {
		return
	}
	if rawLeads && state.followCaret && focused {
		if at, ok := b.source.TextPositionAtSource(caret); ok {
			state.applied = false
			// Text areas are laid out before painting. Read the source
			// caret then, after this input's wrapping and scroll changes.
			b.doc.RevealTextPosition(at, func() (float64, bool) {
				if !raw.Valid() || !raw.Focused() {
					return 0, false
				}
				viewport, ok := raw.TextScrollViewport()
				return viewport.CaretFraction, ok && viewport.CaretVisible
			})
			return
		}
	}
	if rawLeads && state.followCaret {
		// The visual pane stands where the source caret put it. Once the source
		// loses focus its viewport's top is no longer what placed the pane: do
		// not move it there, which is the top of a source that did not scroll.
		// Scrolling either pane ends this.
		return
	}
	var target ui.TextScrollAnchor
	var ok bool
	if rawLeads {
		target, ok = b.source.VisualScrollAnchor(source.Anchor)
	} else {
		target, ok = b.source.SourceScrollAnchor(visual.Anchor)
	}
	if !ok || state.applied && target == state.target &&
		source.TextVersion == state.rawVersion && visual.TextVersion == state.visualVersion {
		return
	}
	state.target, state.applied = target, true
	state.rawVersion, state.visualVersion = source.TextVersion, visual.TextVersion
	if rawLeads {
		b.doc.SetScrollAnchor(target)
	} else {
		raw.SetTextScrollAnchor(target)
	}
}

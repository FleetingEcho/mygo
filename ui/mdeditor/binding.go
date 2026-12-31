package mdeditor

import (
	"errors"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Binding pairs one raw Markdown buffer with one visual Document. Create it
// once, and use RawEditor and Synchronize on the UI thread. Rich-text JSON remains the lossless persistence format.
type Binding struct {
	doc    *Document
	source *richtext.MarkdownSource
}

// RawView is a raw Markdown control returned by Binding.RawEditor.
type RawView struct {
	ui.Element
	binding *Binding
	area    *ui.TextAreaElement
	scroll  *bindingScroll
}

// bindingScroll is what the linked scrolling of a raw and a visual view keeps.
type bindingScroll struct {
	rich                      *Document
	text                      func() ui.Element // the visual view's
	rawLeads                  bool
	followCaret               bool
	rawScroll, visualScroll   uint64
	sourceCaret               int
	rawSeen, richSeen         uint64
	applied                   bool
	target                    ui.TextScrollAnchor
	rawVersion, visualVersion uint64
}

// NewBinding initializes a raw/visual pair. Ordinary edits afterward update
// incrementally. Initial alignment is a whole-document operation and reports
// ErrMarkdownSourceMismatch if the rich structure cannot match its Markdown.
func NewBinding(doc *Document) (*Binding, error) {
	return NewBindingWithSource(doc, nil)
}

// NewBindingWithSource binds doc to its original Markdown instead of
// exporting it first. Pass the buffer whose contents were parsed into doc.
// The binding retains the buffer. A nil buffer works as in NewBinding.
func NewBindingWithSource(doc *Document, raw *ui.TextBuffer) (*Binding, error) {
	if doc == nil {
		return nil, errors.New("mdeditor: Binding requires a non-nil Document")
	}
	source, err := richtext.NewMarkdownSourceWithOptions(doc.Rich(), raw, richtext.MarkdownSourceOptions{PreserveSoftBreaks: true, Extensions: true, MDX: doc.mdx, Emoji: emojiNamed})
	if err != nil {
		return nil, err
	}
	return &Binding{doc: doc, source: source}, nil
}

// Snapshot synchronizes pending edits for saving, retaining the spelling
// of unchanged blocks. Call it on the UI thread. The result is immutable.
func (b *Binding) Snapshot() (ui.TextSnapshot, error) { return b.source.Snapshot() }

// Buffer returns the binding's versioned raw Markdown buffer. Programmatic
// edits may use localized Replace or Set (a full import on the next Synchronize).
func (b *Binding) Buffer() *ui.TextBuffer { return b.source.Raw() }

// RawEditor builds an unstyled, accessible, monospace raw Markdown editor.
// Give it layout and styling with Element's methods; RawEditor has no split or
// layout opinions of its own. A newly made editor starts at the top. The
// optional Messages name it in the app's language.
func (b *Binding) RawEditor(messages ...*Messages) RawView {
	var texts *Messages
	if len(messages) > 0 {
		texts = messages[0]
	}
	input := ui.TextAreaBufferBase(b.Buffer())
	input.SetTextSelection(0, 0)
	input.Style(style.Font("monospace")).Label(texts.messages().RawMarkdown)
	raw := RawView{Element: input.Element, binding: b, area: input, scroll: &bindingScroll{}}
	viewport := input.TrackScrollViewport()
	ui.AfterFrame(func() { ui.Untrack(func() struct{} { b.followViewport(raw, viewport); return struct{}{} }) })
	return raw
}

// Synchronize applies the edits of the raw and the visual side to the other
// one, incrementally, and has the two views, from then on, follow each other's
// viewport using corresponding source and visual paragraphs. Call it as the
// views are made and after either changed, as from Options.OnChange and from
// the raw editor's OnChange. It does not consume View.Changed, which remains
// available to save rich JSON. Direct raw edits stay exact unless a visual
// edit changes their canonical Markdown; simultaneous independent changes use
// the documented full-resync fallback with raw winning.
func (b *Binding) Synchronize(raw RawView, rich View) (richtext.MarkdownSync, error) {
	if raw.binding != b {
		return richtext.MarkdownSync{}, errors.New("mdeditor: RawView belongs to a different Binding")
	}
	if rich.doc != b.doc {
		return richtext.MarkdownSync{}, errors.New("mdeditor: visual View belongs to a different Document")
	}
	if raw.scroll.rich == nil {
		raw.scroll.rich, raw.scroll.text = rich.doc, rich.Text
		raw.scroll.rawSeen, raw.scroll.richSeen = b.Buffer().Version(), ui.Untrack(b.doc.Rich().Version)
	}
	return b.source.Sync()
}

// followViewport scrolls the view that follows to where the one that leads
// is, after a frame.
func (b *Binding) followViewport(raw RawView, viewport ui.Reader[ui.TextScrollViewport]) {
	state := raw.scroll
	if state.rich == nil || !raw.Valid() {
		return
	}
	source := viewport.Get()
	visual, visualReady := b.doc.ScrollViewport()
	rawLeads := state.rawLeads
	_, caret := raw.area.TextSelection()
	focused := raw.Focused()
	caretMoved := focused && caret != state.sourceCaret
	state.sourceCaret = caret
	rawVersion, richVersion := b.Buffer().Version(), b.doc.Rich().Version()
	rawEdited := focused && rawVersion != state.rawSeen
	visualEdited := false
	if text := state.text(); text.Valid() {
		visualEdited = text.FocusWithin() && richVersion != state.richSeen
	}
	state.rawSeen, state.richSeen = rawVersion, richVersion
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
	if !source.Ready || !visualReady || source.TextVersion != rawVersion {
		return
	}
	if rawLeads && state.followCaret && focused {
		if at, ok := b.source.TextPositionAtSource(caret); ok {
			// Once for each place of the caret and of its line.
			if rawEdited || caretMoved || !state.applied {
				state.applied = true
				state.target = ui.TextScrollAnchor{Start: -1}
				b.doc.RevealTextPosition(at, func() (float64, bool) {
					return source.CaretFraction, source.CaretVisible
				})
			}
			return
		}
	}
	if rawLeads && state.followCaret {
		// The visual pane stands where the source caret put it. Once the
		// source loses focus its viewport's top is no longer what placed the
		// pane: do not move it there. Scrolling either pane ends this.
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
		raw.area.SetTextScrollAnchor(target)
	}
}

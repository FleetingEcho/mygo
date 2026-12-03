package mdeditor

import (
	"errors"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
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
}

// NewBinding initializes a raw/visual pair. Ordinary edits afterward update
// incrementally. Initial alignment is a whole-document operation and reports
// ErrMarkdownSourceMismatch if the rich structure cannot match its Markdown.
func NewBinding(doc *Document) (*Binding, error) {
	if doc == nil {
		return nil, errors.New("mdeditor: Binding requires a non-nil Document")
	}
	source, err := richtext.NewMarkdownSource(doc.Rich(), nil)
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
// layout opinions of its own.
func (b *Binding) RawEditor(c *ui.Context) RawView {
	return RawView{
		Element:  ui.TextAreaBufferBase(c, b.Buffer()).Label("Raw Markdown").Font("monospace"),
		binding:  b,
		services: c.Services(),
	}
}

// Synchronize applies queued raw and visual input, then updates the other side
// incrementally. Call it once per build after both controls are built. It calls
// Element.Changed but deliberately does not consume View.Changed, which remains
// available to save rich JSON. Direct raw edits stay exact unless a visual edit
// changes their canonical Markdown; simultaneous independent changes use the
// documented full-resync fallback with raw winning.
func (b *Binding) Synchronize(raw RawView, rich View) (richtext.MarkdownSync, error) {
	if raw.binding != b {
		return richtext.MarkdownSync{}, errors.New("mdeditor: RawView belongs to a different Binding")
	}
	if rich.doc != b.doc {
		return richtext.MarkdownSync{}, errors.New("mdeditor: visual View belongs to a different Document")
	}
	raw.Element.Changed()
	rich.Element.Changed()
	changes, err := b.source.Sync()
	if err != nil {
		return richtext.MarkdownSync{}, err
	}
	if changes.RawChanged || changes.RichChanged || changes.Reset {
		raw.services.Invalidate()
	}
	return changes, nil
}

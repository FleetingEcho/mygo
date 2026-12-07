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
// Give it layout and styling with Element's methods; RawEditor has no split or
// layout opinions of its own. The optional Messages name it in the app's
// language.
func (b *Binding) RawEditor(messages ...*Messages) RawView {
	var texts *Messages
	if len(messages) > 0 {
		texts = messages[0]
	}
	input := ui.TextAreaBufferBase(b.Buffer())
	input.SetTextSelection(0, 0)
	return RawView{Element: input.Style(style.Font("monospace")).Label(texts.messages().RawMarkdown), binding: b}
}

// Synchronize applies the edits of the raw and the visual side to the other
// one, incrementally. Call it after either changed, as from Options.OnChange
// and from the raw editor's OnChange. It does not consume View.Changed, which
// remains available to save rich JSON. Direct raw edits stay exact unless a
// visual edit changes their canonical Markdown; simultaneous independent
// changes use the documented full-resync fallback with raw winning.
func (b *Binding) Synchronize(raw RawView, rich View) (richtext.MarkdownSync, error) {
	if raw.binding != b {
		return richtext.MarkdownSync{}, errors.New("mdeditor: RawView belongs to a different Binding")
	}
	if rich.doc != b.doc {
		return richtext.MarkdownSync{}, errors.New("mdeditor: visual View belongs to a different Document")
	}
	return b.source.Sync()
}

// syncRaw applies the input of the raw editor to the document, for a view that
// shows the source alone, where no visual editor is there to pair it with.
func (b *Binding) syncRaw() error {
	_, err := b.source.Sync()
	return err
}

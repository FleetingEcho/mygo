// Package mdeditor provides Markdown document editors built on ui/richtext.
// Its Simple and Notion presets share one document, commands and
// rendering engine; the package adds only their editing chrome.
package mdeditor

import (
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Document is a Markdown document edited as attributed rich text. The rich
// document is the source of truth: Markdown is its import/export format and
// can lose alignment, colors and application paragraph IDs, as richtext
// documents. Use richtext.Text JSON for lossless persistence.
//
// It is used on the main thread, as the embedded richtext.Document is
// (Context.Post from other goroutines).
type Document struct {
	*richtext.Document
	once sync.Once
	// images is what the user last answered about where images go, kept with
	// the document however its editor is rebuilt. The UI thread's.
	images                    imageChoice
	focusMode, typewriterMode *ui.Signal[bool]
	// spelling is whether the spelling is checked (Options.Spelling).
	spelling *ui.Signal[bool]
	// lineHeight is what the user chose in the toolbar, zero for none. The
	// UI thread's.
	lineHeight float32
	// fontSize is likewise the size of text the user chose.
	fontSize float32
	// contentWidth is likewise the width of the text the user chose, in
	// percent of the editor's room.
	contentWidth float32
	// mdx tells that the document's Markdown is MDX.
	mdx bool
	// settingsAsked is a request, from outside the editor, to open its
	// settings, which asked tells the editor of.
	settingsAsked bool
	asked         *ui.Signal[int]
}

// NewDocument parses markdown and returns a document with no undo history.
// Math between dollar signs, footnotes and [TOC] are read as objects
// (richtext.Attachment.Kind), which the editor draws.
func NewDocument(markdown string) *Document {
	return &Document{Document: richtext.NewDocument(richtext.ParseMarkdownWith(markdown, markdownOptions))}
}

// NewMDXDocument is NewDocument for MDX. Its statements, the tags of
// components and expressions are shown as blocks of their source, and the
// Markdown between the tags as text: components are not run.
func NewMDXDocument(mdx string) *Document {
	d := &Document{mdx: true}
	d.Document = richtext.NewDocument(richtext.ParseMarkdownWith(mdx, d.options()))
	return d
}

func (d *Document) options() richtext.MarkdownOptions {
	o := markdownOptions
	o.MDX = d.mdx
	return o
}

// NewRichDocument returns a document of an existing immutable richtext value.
func NewRichDocument(text richtext.Text) *Document {
	return &Document{Document: richtext.NewDocument(text)}
}

// WrapDocument returns an existing rich document as a Markdown document.
func WrapDocument(doc *richtext.Document) *Document {
	if doc == nil {
		doc = richtext.NewDocument(richtext.Text{})
	}
	return &Document{Document: doc}
}

// Markdown exports the current text as CommonMark with GitHub extensions.
func (d *Document) Markdown() string {
	if d == nil || d.Document == nil {
		return ""
	}
	return d.ensure().Text().Markdown()
}

// SetMarkdown replaces the document with parsed markdown and clears undo.
func (d *Document) SetMarkdown(markdown string) {
	d.ensure().SetText(richtext.ParseMarkdownWith(markdown, d.options()))
}

// Rich returns the underlying rich document, for formats and commands that
// mdeditor does not forward. It initializes a zero Document to an empty one.
func (d *Document) Rich() *richtext.Document { return d.ensure() }

func (d *Document) ensure() *richtext.Document {
	d.once.Do(func() {
		if d.Document == nil {
			d.Document = richtext.NewDocument(richtext.Text{})
		}
	})
	return d.Document
}

package richtext

import (
	"github.com/egoist/mygo/style"
	"html"
	"strings"

	"github.com/egoist/mygo/internal/text"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// ObjectKind says what an Attachment is.
type ObjectKind uint8

const (
	// ImageObject is a picture or a file, as Attachment's fields describe it.
	ImageObject ObjectKind = iota
	// MathObject is TeX within a line, written $x^2$.
	MathObject
	// DisplayMathObject is TeX on lines of its own, written between $$ and $$.
	DisplayMathObject
	// FootnoteReference refers to the footnote of its label, written [^1].
	FootnoteReference
	// FootnoteDefinition starts the paragraph that defines the footnote of
	// its label, written [^1]: at the start of a line. The paragraphs
	// indented under it belong to the footnote.
	FootnoteDefinition
	// ContentsObject is a table of contents, written [TOC] alone in a
	// paragraph.
	ContentsObject
	// HTMLObject is a tag or a comment of HTML within a line that the
	// editor cannot show, written as it is.
	HTMLObject
	// EmojiObject is an emoji written as its shortcode, :rocket:, whose name
	// is the Source and whose Name the emoji. See MarkdownOptions.Emoji.
	EmojiObject
)

// NewObject returns the attachment of an object of Markdown's extensions:
// source is the TeX of math, the label of a footnote, and unused for a table
// of contents. Its Name is how Markdown writes it, which is what plain text
// copies.
func NewObject(kind ObjectKind, source string) *Attachment {
	a := &Attachment{Kind: kind, Source: source}
	a.Name = a.markdown()
	return a
}

// markdown is how Markdown writes an object that is no image.
func (a *Attachment) markdown() string {
	switch a.Kind {
	case MathObject:
		if s := a.Source; s == "" || strings.ContainsAny(s[:1], " \t\n0123456789") || strings.ContainsAny(s[len(s)-1:], " \t\n") || strings.Contains(s, "$") {
			// Between single dollars this would read as money.
			return "$$" + s + "$$"
		}
		return "$" + a.Source + "$"
	case DisplayMathObject:
		return "$$\n" + a.Source + "\n$$"
	case FootnoteReference:
		return "[^" + a.Source + "]"
	case FootnoteDefinition:
		return "[^" + a.Source + "]: "
	case ContentsObject:
		return "[TOC]"
	case HTMLObject:
		return a.Source
	case EmojiObject:
		return ":" + a.Source + ":"
	}
	return ""
}

// ObjectBox is how an object that is no image shows: its size and drawing.
type ObjectBox struct {
	// Width is the width of its box, Ascent how far it reaches above the
	// baseline of its line and Descent below it.
	Width, Ascent, Descent float32
	// Draw draws it with its left edge at x and its baseline at y.
	Draw func(p *ui.Painter, x, y float32, color style.Color)
}

// ObjectContext is where an object is laid out.
type ObjectContext struct {
	// Size is the size of the font around it, and Width the room of a line.
	Size, Width float32
}

// objectBox returns the box of an object that is no image: the app's, or, when
// it gives none, a box of how Markdown writes it.
func (ed *editor) objectBox(at *Attachment, size, width float32) ObjectBox {
	if ed.opts.Object != nil {
		if box, ok := ed.opts.Object(at, ObjectContext{Size: size, Width: width}); ok {
			return box
		}
	}
	name := strings.ReplaceAll(at.Name, "\n", " ")
	l := ed.ts.Layout(text.Params{Text: name, Style: text.Style{Family: ed.look.CodeFont, Size: size * 0.9}})
	w, h := l.Width, l.Height
	muted := ed.look.Muted
	return ObjectBox{Width: w, Ascent: h * 0.78, Descent: h * 0.22, Draw: func(p *ui.Painter, x, y float32, _ style.Color) {
		p.Text(l, x, y-h*0.78, muted)
	}}
}

// displayAlone reports whether a paragraph holds display math or a table of
// contents and nothing else, which is centered or fills the line.
func displayAlone(para *richPara) (ObjectKind, bool) {
	if para.n != 1 || seqLen(para.runs) == 0 || seqAt(para.runs, 0).a.Attachment == nil {
		return 0, false
	}
	k := seqAt(para.runs, 0).a.Attachment.Kind
	return k, k == DisplayMathObject || k == ContentsObject
}

// MarkdownOptions control how Markdown is read.
type MarkdownOptions struct {
	// PreserveSoftBreaks keeps the line breaks within paragraphs, which
	// Markdown otherwise reads as spaces.
	PreserveSoftBreaks bool
	// Extensions reads a document to be edited and written back. Math between
	// dollar signs, footnotes and [TOC] are objects (Attachment.Kind), which
	// an editor draws with EditorOptions.Object. [[Page]] is a link to the
	// page of that name (WikiLink). Front matter and HTML that
	// the text cannot show are kept as their source (ParagraphStyle.Verbatim,
	// HTMLObject), and a hard line break stays in its paragraph, as a line
	// separator (U+2028). Without it, math and [TOC] stay as written, a
	// footnote's marks are text, a hard break starts a paragraph and tags
	// that style nothing are left out.
	Extensions bool
	// MDX reads MDX, with all Extensions reads: statements, the tags of
	// components and expressions are kept as their source (MDXSource), and
	// what is between the tags is Markdown. Components are not shown.
	MDX bool
	// Emoji returns the emoji a shortcode names, as 🚀 for "rocket", or "".
	// With it, :rocket: is an object (EmojiObject), but in code, which is
	// written back as it was. Without it, it is text.
	Emoji func(name string) string
}

// ParseMarkdownWith is ParseMarkdown with options.
func ParseMarkdownWith(s string, o MarkdownOptions) Text {
	return readMarkdown(s, o)
}

const extendedExtensions = markdownExtensions | parser.ExtMath | parser.ExtDollarMath | parser.ExtDollarsOnly | parser.ExtLooseFootnotes | parser.ExtFrontmatter | parser.ExtWikiLinks

func (o MarkdownOptions) extensions() parser.Extensions {
	if o.MDX {
		return extendedExtensions | parser.ExtMDX
	}
	if o.Extensions {
		return extendedExtensions
	}
	return markdownExtensions
}

// mathDollars reports whether the text of runs, written as Markdown, would
// read as math, so that its dollar signs have to be escaped.
func mathDollars(runs []Run) bool {
	var b strings.Builder
	n := 0
	for _, r := range runs {
		if r.Attributes.Attachment != nil || r.Attributes.Code {
			b.WriteString("x")
			continue
		}
		n += strings.Count(r.Text, "$")
		b.WriteString(escapeMarkdown(r.Text))
	}
	if n < 2 {
		return false
	}
	for _, p := range paragraphsOf(readMarkdown(b.String(), MarkdownOptions{Extensions: true})) {
		for _, r := range p.Runs {
			if a := r.Attributes.Attachment; a != nil && (a.Kind == MathObject || a.Kind == DisplayMathObject) {
				return true
			}
		}
	}
	return false
}

func paragraphsOf(t Text) []Paragraph {
	var out []Paragraph
	for _, p := range t.Paragraphs() {
		out = append(out, p)
	}
	return out
}

// hasObjects reports whether runs hold objects of Markdown's extensions.
func hasObjects(runs []Run) bool {
	for _, r := range runs {
		if a := r.Attributes.Attachment; a != nil && a.Kind == EmojiObject {
			continue // HTML has its shortcode too
		} else if a != nil && a.Kind != ImageObject {
			return true
		} else if _, wiki := WikiTarget(r.Attributes.Link); wiki {
			return true
		} else if a != nil {
			if _, wiki = WikiTarget(a.URL); wiki {
				return true
			}
		}
	}
	return false
}

// displacedTag and standingTag mark, while Markdown is written, a table of
// contents or a footnote's definition that is not where Markdown has them, and
// one that is. They are written as HTML in the first case, which reads back.
const (
	displacedTag = "\x00displaced"
	standingTag  = "\x00placed"
)

// standing marks the object of a plain paragraph's runs that stands where
// Markdown writes it: a table of contents alone, a definition at the start.
func standing(runs []Run) []Run {
	if len(runs) == 0 {
		return runs
	}
	a := runs[0].Attributes.Attachment
	if a == nil || a.Kind != FootnoteDefinition && (a.Kind != ContentsObject && a.Kind != DisplayMathObject || len(runs) > 1) {
		return runs
	}
	out := append([]Run(nil), runs...)
	out[0].Attributes.Tag = standingTag
	return out
}

// displaced marks the tables of contents and definitions not placed.
func displaced(runs []Run) []Run {
	var out []Run
	for i, r := range runs {
		a := r.Attributes.Attachment
		if a == nil || a.Kind != ContentsObject && a.Kind != FootnoteDefinition || r.Attributes.Tag == standingTag {
			continue
		}
		if out == nil {
			out = append([]Run(nil), runs...)
		}
		out[i].Attributes.Tag = displacedTag
	}
	if out == nil {
		return runs
	}
	return out
}

// inlineHTML writes a table of contents or a definition within a line.
func (a *Attachment) inlineHTML() string {
	if a.Kind == ContentsObject {
		return `<span data-md="toc"></span>`
	}
	return `<span data-md="def" data-label="` + html.EscapeString(a.Source) + `"></span>`
}

// spanObject returns the object an opening <span> tag writes, as inlineHTML.
func spanObject(tag string) *Attachment {
	switch {
	case strings.Contains(tag, `data-md="toc"`):
		return NewObject(ContentsObject, "")
	case strings.Contains(tag, `data-md="def"`):
		_, rest, ok := strings.Cut(tag, `data-label="`)
		label, _, closed := strings.Cut(rest, `"`)
		if ok && closed {
			return NewObject(FootnoteDefinition, html.UnescapeString(label))
		}
	}
	return nil
}

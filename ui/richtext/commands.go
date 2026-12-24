package richtext

import (
	"github.com/egoist/mygo/style"
	"strings"
)

// FormatState is whether a format holds for a selection: all of it, none,
// or some of it, as a toolbar's button shows it.
type FormatState uint8

const (
	FormatOff FormatState = iota
	FormatOn
	FormatMixed
)

// Formatting describes the formats of a document's selection, as
// a toolbar and a Format menu show them: of the runes selected, or of the
// typing attributes at a caret.
type Formatting struct {
	// Attributes are those of the first rune selected, or the typing
	// attributes at a caret.
	Attributes                                              Attributes
	Bold, Italic, Underline, Strikethrough, Code, Highlight FormatState
	Superscript, Subscript                                  FormatState
	// Link is the link all of the selection is in, "" when none is.
	Link string
	// Paragraph is the style of the first paragraph selected, and
	// ParagraphsMixed whether others differ from it.
	Paragraph       ParagraphStyle
	ParagraphsMixed bool
}

// Formatting returns the formats of the selection.
func (d *Document) Formatting() Formatting {
	d.lock()
	d.track()
	defer d.unlock()
	return d.formatting()
}

func (d *Document) formatting() Formatting {
	a, z := d.span()
	f := Formatting{Attributes: d.typingAttributes()}
	if a < z {
		// From the first rune that takes a format, not a newline.
		for _, r := range d.text.Runs(a, z) {
			if r.Text != "\n" {
				f.Attributes = r.Attributes
				f.Attributes.Attachment = nil
				break
			}
		}
	}
	state := func(on bool) FormatState {
		if on {
			return FormatOn
		}
		return FormatOff
	}
	at := f.Attributes
	f.Bold, f.Italic, f.Underline, f.Strikethrough, f.Code = state(at.Bold()), state(at.Italic), state(at.Underline), state(at.Strikethrough), state(at.Code)
	f.Highlight = state(at.Background.A > 0)
	f.Superscript, f.Subscript = state(at.Script == ScriptSuper), state(at.Script == ScriptSub)
	f.Link = at.Link
	if a < z {
		mix := func(s *FormatState, on bool) {
			if (*s == FormatOn) != on {
				*s = FormatMixed
			}
		}
		for _, r := range d.text.Runs(a, z) {
			if r.Text == "\n" {
				continue // a newline selected takes no format
			}
			x := r.Attributes
			mix(&f.Bold, x.Bold())
			mix(&f.Italic, x.Italic)
			mix(&f.Underline, x.Underline)
			mix(&f.Strikethrough, x.Strikethrough)
			mix(&f.Code, x.Code)
			mix(&f.Highlight, x.Background.A > 0)
			mix(&f.Superscript, x.Script == ScriptSuper)
			mix(&f.Subscript, x.Script == ScriptSub)
			if x.Link != f.Link {
				f.Link = ""
			}
		}
	}
	pa, pz := d.text.paragraphSpan(a, z)
	seqEach(d.text.seq(), pa, func(i int, p *richPara) bool {
		st := p.style
		if st.Row != NoRow {
			// A cell aligns as its column does.
			_, caret := d.span()
			st.Align = columnAlign(st.Columns, d.text.columnAt(caret))
		}
		if i == pa {
			f.Paragraph = st
		} else if st.ID = f.Paragraph.ID; st != f.Paragraph {
			// Paragraphs of other IDs look the same.
			f.ParagraphsMixed = true
		}
		return i < pz
	})
	return f
}

// Format changes the attributes of the selection with fn, as one step of
// undo, or the typing attributes at a caret.
func (d *Document) Format(fn func(a *Attributes)) {
	d.lock()
	defer d.unlock()
	d.format(fn)
}

func (d *Document) format(fn func(a *Attributes)) {
	a, z := d.span()
	if a == z {
		t := d.typingAttributes()
		fn(&t)
		t.Attachment = nil
		d.typing = &t
		return
	}
	anchor, caret := d.anchor, d.caret
	defer d.naming("format")()
	d.edit(false, func(e *Edit) { e.Format(a, z, fn) })
	d.anchor, d.caret = anchor, caret
}

// toggle turns a format on for the selection unless all of it has it, then
// off.
func (d *Document) toggle(state func(f Formatting) FormatState, set func(a *Attributes, on bool)) {
	d.lock()
	defer d.unlock()
	on := state(d.formatting()) != FormatOn
	d.format(func(a *Attributes) { set(a, on) })
}

// ToggleBold makes the selection bold, or not when all of it is, as ⌘B
// does.
func (d *Document) ToggleBold() {
	d.toggle(func(f Formatting) FormatState { return f.Bold }, func(a *Attributes, on bool) {
		if on {
			a.Weight = 700
		} else {
			a.Weight = 0
		}
	})
}

// ToggleItalic, ToggleUnderline, ToggleStrikethrough and ToggleCode turn
// those formats on for the selection, or off when all of it has them.
func (d *Document) ToggleItalic() {
	d.toggle(func(f Formatting) FormatState { return f.Italic }, func(a *Attributes, on bool) { a.Italic = on })
}

func (d *Document) ToggleUnderline() {
	d.toggle(func(f Formatting) FormatState { return f.Underline }, func(a *Attributes, on bool) { a.Underline = on })
}

func (d *Document) ToggleStrikethrough() {
	d.toggle(func(f Formatting) FormatState { return f.Strikethrough }, func(a *Attributes, on bool) { a.Strikethrough = on })
}

func (d *Document) ToggleCode() {
	d.toggle(func(f Formatting) FormatState { return f.Code }, func(a *Attributes, on bool) { a.Code = on })
}

// highlightColor is the canonical color of a semantic highlight. Custom
// Background colors remain highlights too and are preserved by the codecs.
var highlightColor = style.RGB(254, 231, 117)

// HighlightColor returns the document's highlight color override. A zero
// alpha means highlights use the standard yellow.
func (d *Document) HighlightColor() style.Color {
	d.lock()
	defer d.unlock()
	return d.highlightOverride
}

// SetHighlightColor sets the default for new highlights. A transparent color
// restores the standard yellow. Existing highlights retain their colors.
func (d *Document) SetHighlightColor(color style.Color) {
	d.lock()
	defer d.unlock()
	d.highlightOverride = color
}

// ApplyHighlightColor sets the default for new highlights and applies it to
// the selection, or to the highlighted span at the caret. Formatting the
// text is one undo step. A transparent color chooses the standard yellow.
func (d *Document) ApplyHighlightColor(color style.Color) {
	d.lock()
	defer d.unlock()
	d.highlightOverride = color
	a, z := d.span()
	if a == z {
		a, z = d.text.highlightRange(a)
	}
	if a < z {
		color := d.defaultHighlightColor()
		d.edit(false, func(e *Edit) { e.Format(a, z, func(attrs *Attributes) { attrs.Background = color }) })
	}
}

// highlightRange returns the same-color span containing the caret or ending
// there. Each paragraph is separate, and runs can split for other formats.
func (t Text) highlightRange(caret int) (int, int) {
	index := t.paraAt(caret)
	start := t.paraStart(index)
	p := seqAt(t.seq(), index)
	at := caret - start
	var color style.Color
	if at < p.n {
		color = p.attributesAt(at).Background
	}
	if color.A == 0 && at > 0 {
		at--
		color = p.attributesAt(at).Background
	}
	if color.A == 0 {
		return caret, caret
	}
	var a, z, offset int
	for run := range eachRun(p.runs) {
		end := min(offset+run.n, p.n)
		if run.a.Background == color {
			if z != offset {
				a = offset
			}
			z = end
		} else if offset > at {
			break
		}
		if end == p.n {
			break
		}
		offset = end
	}
	return start + a, start + z
}

func (d *Document) defaultHighlightColor() style.Color {
	if d.highlightOverride.A > 0 {
		return d.highlightOverride
	}
	return highlightColor
}

// ToggleHighlight highlights the selection, or removes its background when
// all of it is highlighted.
func (d *Document) ToggleHighlight() {
	d.toggle(func(f Formatting) FormatState { return f.Highlight }, func(a *Attributes, on bool) {
		if on {
			a.Background = d.defaultHighlightColor()
		} else {
			a.Background = style.Color{}
		}
	})
}

// ToggleSuperscript and ToggleSubscript turn those script formats on, or
// off when all of the selection has them. Turning one on turns the other off.
func (d *Document) ToggleSuperscript() {
	d.toggle(func(f Formatting) FormatState { return f.Superscript }, func(a *Attributes, on bool) {
		a.Script = ScriptNone
		if on {
			a.Script = ScriptSuper
		}
	})
}

func (d *Document) ToggleSubscript() {
	d.toggle(func(f Formatting) FormatState { return f.Subscript }, func(a *Attributes, on bool) {
		a.Script = ScriptNone
		if on {
			a.Script = ScriptSub
		}
	})
}

// linkRange returns the runes around i that link to the same URL as the
// rune at i, or i, i.
func (t Text) linkRange(i int) (int, int) {
	url := t.AttributesAt(i).Link
	if url == "" || i >= t.Len() {
		return i, i
	}
	ps, pe := t.ParagraphRange(i)
	a, z := i, i
	for a > ps && t.AttributesAt(a-1).Link == url {
		a--
	}
	for z < pe && t.AttributesAt(z).Link == url {
		z++
	}
	return a, z
}

// SetLink links the selection to url, or takes its link away for "". At a
// caret inside a link, it changes or takes away that link; elsewhere it
// inserts url, linked to itself.
func (d *Document) SetLink(url string) {
	d.lock()
	defer d.unlock()
	defer d.naming("link")()
	a, z := d.span()
	if a == z {
		la, lz := d.text.linkRange(a)
		if la == lz && a > 0 {
			la, lz = d.text.linkRange(a - 1)
			if lz != a {
				la, lz = a, a
			}
		}
		if la == lz {
			if url != "" {
				attrs := d.typingAttributes()
				attrs.Link = url
				d.edit(false, func(e *Edit) { e.ReplaceString(a, a, url, attrs) })
			}
			return
		}
		a, z = la, lz
	}
	anchor, caret := d.anchor, d.caret
	d.edit(false, func(e *Edit) { e.Format(a, z, func(x *Attributes) { x.Link = url }) })
	d.anchor, d.caret = anchor, caret
}

// FormatParagraphs changes the styles of the paragraphs selected with fn,
// as one step of undo.
func (d *Document) FormatParagraphs(fn func(p *ParagraphStyle)) {
	d.lock()
	defer d.unlock()
	d.formatParagraphs(fn)
}

func (d *Document) formatParagraphs(fn func(p *ParagraphStyle)) {
	a, z := d.span()
	anchor, caret, typing := d.anchor, d.caret, d.typing
	defer d.naming("format")()
	d.edit(false, func(e *Edit) { e.FormatParagraphs(a, z, fn) })
	d.anchor, d.caret, d.typing = anchor, caret, typing
}

// paragraphsAll reports whether every paragraph selected satisfies fn.
func (d *Document) paragraphsAll(fn func(p ParagraphStyle) bool) bool {
	a, z := d.span()
	pa, pz := d.text.paragraphSpan(a, z)
	all := true
	seqEach(d.text.seq(), pa, func(i int, p *richPara) bool {
		all = fn(p.style)
		return all && i < pz
	})
	return all
}

// SetHeading makes the paragraphs selected headings of level, from 1, or
// body paragraphs for 0.
func (d *Document) SetHeading(level int) {
	d.FormatParagraphs(func(p *ParagraphStyle) {
		p.Rule = false
		p.Heading = max(0, min(level, 6))
		if p.Heading > 0 {
			p.List, p.Checked, p.CodeBlock = NoList, false, false
		}
	})
}

// ToggleList makes the paragraphs selected items of a list of kind, or
// takes them out of it when all of them are.
func (d *Document) ToggleList(kind ListKind) {
	d.lock()
	defer d.unlock()
	off := d.paragraphsAll(func(p ParagraphStyle) bool { return p.List == kind })
	d.formatParagraphs(func(p *ParagraphStyle) {
		p.Rule = false
		if off {
			p.List, p.Checked = NoList, false
			return
		}
		p.List, p.Heading, p.CodeBlock = kind, 0, false
		if kind != Tasks {
			p.Checked = false
		}
	})
}

// ToggleQuote and ToggleCodeBlock make the paragraphs selected a quotation
// or a block of code, or not when all of them are.
func (d *Document) ToggleQuote() {
	d.lock()
	defer d.unlock()
	off := d.paragraphsAll(func(p ParagraphStyle) bool { return p.Quote })
	d.formatParagraphs(func(p *ParagraphStyle) {
		if off || !p.Quote {
			p.QuoteDepth = 0
		}
		p.Quote = !off
	})
}

func (d *Document) ToggleCodeBlock() {
	d.lock()
	defer d.unlock()
	off := d.paragraphsAll(func(p ParagraphStyle) bool { return p.CodeBlock })
	d.formatParagraphs(func(p *ParagraphStyle) {
		p.Rule = false
		p.CodeBlock = !off
		if p.CodeBlock {
			p.Heading, p.List, p.Checked = 0, NoList, false
		}
	})
}

// SetCodeLanguage makes the selected paragraphs a code block with language,
// the first word of its fenced Markdown info string.
func (d *Document) SetCodeLanguage(language string) {
	d.FormatParagraphs(func(p *ParagraphStyle) {
		p.Rule = false
		p.CodeBlock, p.CodeInfo = true, language
		p.Heading, p.List, p.Checked = 0, NoList, false
	})
}

// SetCallout makes the selected paragraphs an alert quotation of kind, such
// as NOTE, TIP, IMPORTANT, WARNING or CAUTION. An empty kind removes the
// callout but leaves an ordinary quotation.
func (d *Document) SetCallout(kind string) {
	d.FormatParagraphs(func(p *ParagraphStyle) {
		p.Rule = false
		p.Callout = kind
		if kind != "" {
			p.Quote = true
		}
	})
}

// maxIndent is the deepest a paragraph indents.
const maxIndent = 8

// Indent indents the paragraphs selected by levels, or outdents them for
// a negative count, as Tab and Shift-Tab do in a list.
func (d *Document) Indent(levels int) {
	d.FormatParagraphs(func(p *ParagraphStyle) { p.Indent = max(0, min(p.Indent+levels, maxIndent)) })
}

// SetAlign aligns the lines of the paragraphs selected and turns
// justification off.
func (d *Document) SetAlign(a Alignment) {
	d.lock()
	defer d.unlock()
	if d.alignColumns(a) {
		return
	}
	d.formatParagraphs(func(p *ParagraphStyle) {
		p.Align = a
		p.Justify = false
	})
}

// SetJustify justifies the wrapped lines of the paragraphs selected. Align
// continues to set their last lines, as in word processors.
func (d *Document) SetJustify(on bool) {
	d.FormatParagraphs(func(p *ParagraphStyle) { p.Justify = on })
}

// ToggleChecked checks the task holding rune i, or unchecks it.
func (d *Document) ToggleChecked(i int) {
	d.lock()
	defer d.unlock()
	defer d.naming("format")()
	anchor, caret, typing := d.anchor, d.caret, d.typing
	d.edit(false, func(e *Edit) {
		e.FormatParagraphs(i, i, func(p *ParagraphStyle) {
			if p.List == Tasks {
				p.Checked = !p.Checked
			}
		})
	})
	d.anchor, d.caret, d.typing = anchor, caret, typing
}

// InsertRule replaces the selection with a horizontal rule between two
// paragraphs, as one step of undo, and leaves the caret after it.
func (d *Document) InsertRule() {
	d.lock()
	defer d.unlock()
	a, z := d.span()
	attrs := d.typingAttributes()
	d.edit(false, func(e *Edit) {
		e.ReplaceString(a, z, "\n\n", attrs)
		e.FormatParagraphs(a+1, a+1, func(p *ParagraphStyle) {
			indent, quote, depth := p.Indent, p.Quote, p.QuoteDepth
			*p = ParagraphStyle{Rule: true, Indent: indent, Quote: quote, QuoteDepth: depth}
		})
		e.Select(a+2, a+2)
	})
}

// InsertText replaces the selection with s, in the typing attributes, as
// typing does but as a step of undo of its own.
func (d *Document) InsertText(s string) {
	s = normalizeNewlines(s)
	d.lock()
	defer d.unlock()
	a, z := d.span()
	attrs := d.typingAttributes()
	d.edit(false, func(e *Edit) {
		n := e.Text().Len()
		e.ReplaceString(a, z, s, attrs)
		end := z + e.Text().Len() - n
		e.Select(end, end)
	})
}

// Insert replaces the selection with text, as a paste does.
func (d *Document) Insert(text Text) {
	d.lock()
	defer d.unlock()
	a, z := d.span()
	d.edit(false, func(e *Edit) {
		e.Replace(a, z, text)
		e.Select(a+text.Len(), a+text.Len())
	})
}

// InsertAttachment replaces the selection with an attachment.
func (d *Document) InsertAttachment(a *Attachment) {
	d.lock()
	defer d.unlock()
	s, z := d.span()
	attrs := d.typingAttributes().extending()
	attrs.Attachment = a
	d.edit(false, func(e *Edit) {
		e.ReplaceString(s, z, string(ObjectReplacement), attrs)
		e.Select(s+1, s+1)
	})
}

var normalizeNewlinesReplacer = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2029", "\n")

// normalizeNewlines turns the newlines of other systems into "\n".
func normalizeNewlines(s string) string {
	if !strings.ContainsAny(s, "\r\u2029") {
		return s
	}
	return normalizeNewlinesReplacer.Replace(s)
}

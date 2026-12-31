package richtext

import (
	"github.com/egoist/mygo/style"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/ui/markdown/parser"
	xhtml "golang.org/x/net/html"
)

// ParseMarkdown returns the attributed text of Markdown, CommonMark with
// GitHub's extensions and footnotes, as Markdown writes it: headings,
// lists and task lists, quotations, blocks of code, bold, italic,
// strikethrough, code, links, images, and the HTML tags of these marks
// and of underlines, <u>. A list item's paragraphs after its first are
// indented under it; a table's rows are rows (ParagraphStyle.Row), their
// cells apart by tabs. Math, which the editor does not show, stays
// as written: \[ is an escaped bracket, as everywhere but in math.
func ParseMarkdown(s string) Text {
	return parseMarkdown(s, false)
}

func parseMarkdown(s string, preserveSoftBreaks bool) Text {
	return readMarkdown(s, MarkdownOptions{PreserveSoftBreaks: preserveSoftBreaks})
}

func readMarkdown(s string, o MarkdownOptions) Text {
	// Invalid UTF-8 becomes U+FFFD: the halves of a broken sequence,
	// apart in the source, would meet in the text as one rune, which the
	// runs count as two.
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	// The parser's buffers are reused: a document's export parses every
	// paragraph again to see that it reads back, and a new parser is a large
	// allocation. The Text built from it shares nothing with it.
	pool := &parserPool
	if o.Extensions {
		pool = &extendedParserPool
	}
	if o.MDX {
		pool = &mdxParserPool
	}
	d, _ := pool.Get().(*parser.Document)
	if d == nil {
		d = parser.New(o.extensions())
	}
	d.Set(s)
	text := parseMarkdownDocument(d, o, nil)
	d.Set("")
	pool.Put(d)
	return text
}

const markdownExtensions = parser.GFM | parser.ExtFootnotes | parser.ExtAlerts

var parserPool, extendedParserPool, mdxParserPool sync.Pool

// parseMarkdownDocument projects an already parsed chunk, retaining the
// parser's shared cross-chunk reference scope.
func parseMarkdownDocument(d *parser.Document, o MarkdownOptions, paragraphStarts *[]int) Text {
	m := mdReader{d: d, preserveSoftBreaks: o.PreserveSoftBreaks, emoji: o.Emoji, paragraphStarts: paragraphStarts,
		extended: d.Extensions()&parser.ExtDollarsOnly != 0}
	m.b.buf.Grow(d.SourceLen())
	if blocks := d.Len(); blocks > 1 {
		m.b.paras = make([]richPara, 0, blocks)
	}
	m.blocks(0, ParagraphStyle{}, -1)
	return m.b.text()
}

// mdReader projects the blocks and inlines of a Markdown document
// directly into the text buffer and run slab of a Text.
type mdReader struct {
	d                  *parser.Document
	b                  textBuilder
	preserveSoftBreaks bool
	extended           bool                // read math, footnotes and [TOC] as objects
	emoji              func(string) string // MarkdownOptions.Emoji
	paragraphStarts    *[]int
	inlineEnd          int
	lineBreak          string // what a hard line break adds, "\n" if empty
	closing            int    // the </span>s left of objects written as spans
	// html counts the inline HTML tags open, by the attribute they turn
	// on: <u>, <s>, <b>, <i>, <sup> and <sub> and their synonyms.
	html  [6]int
	marks []style.Color // the background colors of open <mark> tags
	// spans are the <span>s open: the color of one with a style's color,
	// none for another, which is kept as its source.
	spans []spanColor
	// links are the addresses of the <a>s open, empty for one kept as its
	// source.
	links []string
}

// spanColor is an open <span>: its text color, when it has one.
type spanColor struct {
	color style.Color
	ok    bool
}

func (m *mdReader) start(st ParagraphStyle, sourceOffset int) {
	if m.paragraphStarts != nil {
		*m.paragraphStarts = append(*m.paragraphStarts, sourceOffset)
	}
	m.b.start(st)
}

// object adds a paragraph that is one object.
func (m *mdReader) object(st ParagraphStyle, kind ObjectKind, source string, sourceOffset int) {
	m.start(st, sourceOffset)
	m.b.add(string(ObjectReplacement), Attributes{Attachment: NewObject(kind, source)})
}

// textBuilder builds the paragraphs of a Text in one byte buffer and
// fixed-size slabs of attrRuns, avoiding intermediate []Paragraph and
// []Run copies.
type textBuilder struct {
	buf      strings.Builder
	paras    []richPara
	slab     []attrRun
	runNodes runLeafSlab
	from     int // where the open paragraph's runs start in slab
	open     bool
	style    ParagraphStyle
	n        int        // runes of the open paragraph
	last     Attributes // attributes of its last text, which its end takes
	// label is a footnote's prefix, prepended to the first paragraph of
	// its definition.
	label string
	// note is the mark of a footnote's definition, which starts its first
	// paragraph.
	note *Attachment
}

// slabRuns caps a run slab's size: each paragraph's runs are a bounded
// subslice of a slab, which is replaced rather than grown so earlier
// paragraphs' runs are never copied.
const slabRuns = 4096

// start opens a paragraph of style st.
func (b *textBuilder) start(st ParagraphStyle) {
	if b.open {
		b.end()
	}
	if len(b.paras) > 0 {
		b.buf.WriteByte('\n')
	}
	b.open, b.style, b.n, b.last = true, st, 0, Attributes{}
	b.from = len(b.slab)
	if b.label != "" {
		b.addLine(b.label, Attributes{})
		b.label = ""
	}
	if b.note != nil {
		b.addLine(string(ObjectReplacement), Attributes{Attachment: b.note})
		b.last = Attributes{}
		b.note = nil
	}
}

// end closes the open paragraph, its end taking the attributes of its
// last run, extending.
func (b *textBuilder) end() {
	b.endWith(b.last.extending())
}

func (b *textBuilder) endWith(a Attributes) {
	b.appendRun(attrRun{1, a})
	runs := b.slab[b.from:len(b.slab):len(b.slab)]
	st := b.style
	if st != (ParagraphStyle{}) {
		st = st.normalized()
	}
	b.paras = append(b.paras, richPara{style: st, n: b.n, runs: b.runNodes.make(runs, b.n+1, 0)})
	b.open = false
}

// appendRun appends r to the open paragraph's runs, merging into the previous
// run before checking slab capacity so a merged newline never triggers a slab
// allocation.
func (b *textBuilder) appendRun(r attrRun) {
	if r.n <= 0 {
		return
	}
	if k := len(b.slab) - 1; k >= b.from && b.slab[k].a == r.a && r.a.Attachment == nil {
		b.slab[k].n += r.n
		return
	}
	b.room(1)
	b.slab = append(b.slab, r)
}

// add appends s with attributes a to the open paragraph: a newline in s
// starts another paragraph of the same style, matching TextOf.
func (b *textBuilder) add(s string, a Attributes) {
	b.last = a
	for {
		line, rest, br := strings.Cut(s, "\n")
		b.addLine(line, a)
		if !br {
			return
		}
		b.endWith(a.extending())
		st := b.style
		st.ID = ""
		b.start(st)
		b.last = a
		s = rest
	}
}

// addLine appends line (without newlines) with attributes a to the open
// paragraph.
func (b *textBuilder) addLine(s string, a Attributes) {
	if s == "" {
		return
	}
	b.style.Rule = false
	b.buf.WriteString(s)
	b.last = a
	if a.Attachment == nil {
		n := rope.CountRunes(s)
		b.n += n
		b.appendRun(attrRun{n, a})
		return
	}
	plain := a
	plain.Attachment = nil
	for _, r := range s {
		b.n++
		if r == ObjectReplacement {
			b.appendRun(attrRun{1, a})
		} else {
			b.appendRun(attrRun{1, plain})
		}
	}
}

// room ensures space for k more runs in the current slab, moving only
// the open paragraph's runs to a fresh slab when full.
func (b *textBuilder) room(k int) {
	if len(b.slab)+k <= cap(b.slab) {
		return
	}
	open := b.slab[b.from:]
	next := min(max(cap(b.slab)*2, 16), slabRuns)
	slab := make([]attrRun, 0, max(next, 2*(len(open)+k)))
	b.slab = append(slab, open...)
	b.from = 0
}

func (b *textBuilder) text() Text {
	if b.open {
		b.end()
	}
	if len(b.paras) == 0 {
		return Text{}
	}
	base := paraIDs.Add(uint64(len(b.paras))) - uint64(len(b.paras))
	for i := range b.paras {
		b.paras[i].id = base + uint64(i+1)
	}
	return Text{text: rope.Build(b.buf.String()), paras: seqBuild(b.paras)}
}

// blocks adds the children of block i in style st; depth is the level of
// the list they are in, -1 outside lists.
func (m *mdReader) blocks(i int, st ParagraphStyle, depth int) {
	for k := range m.d.Children(i) {
		m.block(k, st, depth)
	}
}

func (m *mdReader) block(i int, st ParagraphStyle, depth int) {
	b := m.d.Block(i)
	switch b.Kind {
	case parser.Paragraph:
		if m.extended && st.List == NoList && strings.EqualFold(strings.TrimSpace(m.d.Lines(i)), "[toc]") {
			m.object(st, ContentsObject, "", b.Start)
			return
		}
		m.inlinePara(st, m.d.Inlines(i), b.Start)
	case parser.MathBlock:
		st.Heading = 0
		m.object(st, DisplayMathObject, strings.TrimSpace(m.d.Lines(i)), b.Start)
	case parser.Heading:
		// The first of an item stays one: "- ### Title".
		st.Heading = b.Level
		m.inlinePara(st, m.d.Inlines(i), b.Start)
	case parser.ThematicBreak:
		st.Rule, st.Heading, st.List, st.Checked, st.CodeBlock = true, 0, NoList, false, false
		m.start(st, b.Start)
	case parser.CodeBlock:
		st.CodeBlock, st.CodeInfo, st.Heading = true, b.Info(), 0
		// A block right after another keeps apart from it.
		if m.b.open {
			st.CodeAlternate = codeAlternates(&m.b.style, st)
		}
		n := m.d.LineCount(i)
		for k := range n {
			line, start := m.d.Line(i, k)
			m.start(st, start)
			m.b.add(line, Attributes{})
		}
		if n == 0 {
			m.start(st, b.Start)
		}
	case parser.Frontmatter:
		kind, language := YAMLFrontMatter, "yaml"
		if b.Info() == "toml" {
			kind, language = TOMLFrontMatter, "toml"
		}
		m.source(i, ParagraphStyle{CodeBlock: true, CodeInfo: language, Verbatim: kind})
	case parser.MDXBlock:
		st.CodeBlock, st.CodeInfo, st.Verbatim, st.Heading = true, b.Info(), MDXSource, 0
		st.List, st.Checked = NoList, false
		m.source(i, st)
	case parser.HTMLBlock:
		if m.extended && needsSource(m.d.Lines(i)) {
			st.CodeBlock, st.CodeInfo, st.Verbatim, st.Heading = true, "html", RawHTML, 0
			st.List, st.Checked = NoList, false
			m.source(i, st)
			return
		}
		for _, p := range ParseHTML(m.d.Lines(i)).Paragraphs() {
			own := p.Style.quoteDepth()
			depth := own + st.quoteDepth()
			p.Style.Quote = depth > 0
			if depth > 1 {
				p.Style.QuoteDepth = depth
			}
			if own == 0 && p.Style.Callout == "" {
				// In an alert, as its empty paragraph <p></p> is: the
				// alert's kind is the paragraph's, as for its text.
				p.Style.Callout = st.Callout
			}
			p.Style.Indent += st.Indent
			m.start(p.Style, b.Start)
			add := func(s string, a Attributes) { m.b.add(s, a) }
			for _, r := range p.Runs {
				if r.Attributes.Attachment != nil || r.Attributes.Code || p.Style.CodeBlock {
					add(r.Text, r.Attributes)
				} else {
					m.text(r.Text, r.Attributes, add)
				}
			}
		}
	case parser.Quote:
		if st.Quote {
			st.QuoteDepth = st.quoteDepth() + 1
		}
		st.Quote = true
		if b.Alert != parser.NoAlert {
			st.Callout = strings.ToUpper(b.Alert.String())
		}
		first := true
		for k := range m.d.Children(i) {
			child := m.d.Block(k)
			if first && b.Alert != parser.NoAlert && child.Kind == parser.Paragraph && m.d.LineCount(k) == 0 {
				first = false
				continue // the consumed [!KIND] marker's empty paragraph
			}
			first = false
			m.block(k, st, depth)
		}
	case parser.List:
		kind := Bullets
		if b.Ordered {
			kind = Numbers
		}
		first := true
		for it := range m.d.Children(i) {
			ist := ParagraphStyle{List: kind, Indent: depth + 1, Quote: st.Quote, QuoteDepth: st.QuoteDepth, Callout: st.Callout}
			if first && b.Ordered {
				ist.Start = b.Number
			}
			first = false
			if task := m.d.Block(it).Task; task != parser.NoTask {
				ist.List, ist.Checked = Tasks, task == parser.Checked
			} else if checked, ok := m.bareTask(it); ok {
				ist.List, ist.Checked = Tasks, checked
			}
			m.item(it, ist, depth+1)
		}
	case parser.Table:
		// A row a paragraph, its cells apart by tabs, as many as the
		// header has: GitHub's tables pad short rows and drop what's past.
		cols := columnsOf(b.Align)
		cell := func(s string, a Attributes) { m.b.add(cellText(s), a) }
		for row := range m.d.Children(i) {
			rs := st
			rs.Heading, rs.Row, rs.Columns = 0, BodyRow, cols
			if m.d.Block(row).Header {
				rs.Row = HeaderRow
			}
			m.start(rs, m.d.Block(row).Start)
			k := 0
			for c := range m.d.Children(row) {
				if k >= len(cols) {
					break
				}
				if k > 0 {
					m.b.add(string(CellSeparator), Attributes{})
				}
				k++
				m.html, m.marks, m.spans, m.links = [6]int{}, nil, nil, nil
				in := m.d.Inlines(c)
				m.inlines(in, 0, len(in), Attributes{}, " ", cell)
			}
			for ; k < len(cols); k++ {
				if k > 0 {
					m.b.add(string(CellSeparator), Attributes{})
				}
			}
		}
	case parser.FootnoteDefinition:
		// The label goes before the first paragraph, after the labels of
		// the definitions it is in.
		if m.extended {
			// The paragraphs after the first are indented under it.
			m.b.note = NewObject(FootnoteDefinition, b.Label())
			under := st
			under.Indent = st.Indent + 1
			first := true
			for k := range m.d.Children(i) {
				if first {
					first = false
					m.block(k, st, depth)
				} else {
					m.block(k, under, depth)
				}
			}
			if m.b.note != nil {
				// An empty footnote still shows its mark.
				m.start(st, b.Start)
			}
			return
		}
		prev := m.b.label
		m.b.label = prev + "[" + b.Label() + "] "
		m.blocks(i, st, depth)
		if m.b.label != "" {
			// No paragraph took it: the next one takes the outer labels.
			m.b.label = prev
		}
	}
}

// source adds the lines of block i as paragraphs of style st.
func (m *mdReader) source(i int, st ParagraphStyle) {
	n := m.d.LineCount(i)
	for k := range n {
		line, start := m.d.Line(i, k)
		m.start(st, start)
		m.b.add(line, Attributes{})
	}
	if n == 0 {
		m.start(st, m.d.Block(i).Start)
	}
}

// shownTags are the elements of HTML blocks that the text shows.
var shownTags = map[string]bool{
	"a": true, "b": true, "blockquote": true, "br": true, "center": true, "code": true, "del": true,
	"div": true, "em": true, "figcaption": true, "figure": true, "font": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "hr": true, "i": true, "img": true, "ins": true,
	"li": true, "mark": true, "ol": true, "p": true, "pre": true, "s": true, "small": true, "big": true,
	"span": true, "strike": true, "strong": true, "sub": true, "sup": true, "table": true, "tbody": true,
	"td": true, "th": true, "thead": true, "tr": true, "u": true, "ul": true,
	// Elements the text reads as it reads their neighbors: the containers of
	// a page's sections, and the phrases that a style stands for.
	"address": true, "article": true, "aside": true, "cite": true, "dd": true, "dfn": true, "dl": true,
	"dt": true, "footer": true, "header": true, "kbd": true, "main": true, "nav": true, "samp": true,
	"section": true, "tfoot": true, "tt": true, "var": true, "wbr": true,
	// A picture shows the image within it and keeps the element to write back
	// (see Attachment.HTML); its <source> is not shown, and is not lost.
	"picture": true, "source": true,
	// A player shows as a box with its file's name, and is kept as written.
	"video": true, "audio": true, "track": true,
}

// plainTags are elements the text shows only without attributes, which would
// otherwise be lost: an abbreviation's title, a time's date.
var plainTags = map[string]bool{"abbr": true, "bdi": true, "bdo": true, "data": true, "q": true, "time": true}

// needsSource reports whether reading the block of HTML s as text would lose
// some of it altogether: a comment, an element the text does not show, a
// container or a heading that goes on after the block or ends in it, or a block that shows
// nothing.
func needsSource(s string) bool {
	containers := 0
	for rest := s; ; {
		_, after, found := strings.Cut(rest, "<")
		if !found {
			break
		}
		rest = after
		if after == "" {
			break
		}
		if after[0] == '!' || after[0] == '?' {
			return true
		}
		name := strings.TrimPrefix(after, "/")
		n := 0
		for n < len(name) && (isASCIIAlnum(name[n]) || n > 0 && name[n] == '-') {
			n++
		}
		tag := strings.ToLower(name[:n])
		if n > 0 && !shownTags[tag] {
			if !plainTags[tag] || !bareTag(name[n:]) {
				return true
			}
		}
		if tag == "div" || tag == "center" || len(tag) == 2 && tag[0] == 'h' && tag[1] != 'r' {
			if after[0] != '/' {
				containers++
			} else if containers--; containers < 0 {
				return true
			}
		}
	}
	if containers != 0 {
		return true
	}
	// <p></p> is how the live source writes an empty paragraph.
	if t := strings.ToLower(strings.TrimSpace(s)); (strings.HasPrefix(t, "<p>") || strings.HasPrefix(t, "<p ")) &&
		strings.HasSuffix(t, "></p>") && strings.Count(t, "<") == 2 {
		return false
	}
	for _, p := range ParseHTML(s).Paragraphs() {
		if len(p.Runs) > 0 || p.Style.Rule {
			return false
		}
	}
	return true
}

// bareTag reports whether the tag whose name was just read, at rest, has no
// attributes.
func bareTag(rest string) bool {
	rest = strings.TrimLeft(rest, " \t\r\n")
	return rest == "" || rest[0] == '>' || rest[0] == '/' && strings.TrimLeft(rest[1:], " \t\r\n") != "" && strings.TrimLeft(rest[1:], " \t\r\n")[0] == '>'
}

func isASCIIAlnum(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}

// item adds a list item: its first paragraph in the item's style ist, and
// what follows indented under it.
func (m *mdReader) item(i int, ist ParagraphStyle, depth int) {
	under := ParagraphStyle{Indent: depth + 1, Quote: ist.Quote, QuoteDepth: ist.QuoteDepth, Callout: ist.Callout}
	first := true
	for k := range m.d.Children(i) {
		b := m.d.Block(k)
		if first {
			first = false
			if _, ok := m.bareTask(i); ok {
				m.start(ist, m.d.Block(i).Start)
				continue
			}
			if b.Kind == parser.HTMLBlock {
				// An item that is a picture with a size, which Markdown
				// writes as HTML, is a block of HTML to Markdown.
				if runs, ok := loneImage(m.d.Lines(k)); ok {
					m.start(ist, b.Start)
					for _, r := range runs {
						m.b.add(r.Text, r.Attributes)
					}
					continue
				}
			}
			if b.Kind == parser.Paragraph || b.Kind == parser.Heading {
				m.block(k, ist, depth)
				continue
			}
			// An item starting with code or a list has an empty line of
			// its own, as it shows.
			m.start(ist, m.d.Block(i).Start)
		}
		m.block(k, under, depth)
	}
	if first {
		m.start(ist, m.d.Block(i).Start)
	}
}

// inlineImage returns the picture of an <img> within a line, as Markdown
// writes one with a size or a zoom: false for one with more to it than the
// editor keeps, which stays the source it is.
func inlineImage(tag string) (*Attachment, bool) {
	tag = strings.TrimSpace(tag)
	if len(tag) < 5 || !strings.EqualFold(tag[:4], "<img") || isASCIIAlnum(tag[4]) {
		return nil, false
	}
	z := xhtml.NewTokenizer(strings.NewReader(tag))
	if kind := z.Next(); kind != xhtml.StartTagToken && kind != xhtml.SelfClosingTagToken {
		return nil, false
	}
	for _, attr := range z.Token().Attr {
		switch attr.Key {
		case "src", "alt", "title":
		case "width", "height":
			if imageSide(attr.Val) == 0 && (attr.Key != "width" || imagePercent(attr.Val) == 0) {
				return nil, false
			}
		case "style":
			for _, declaration := range strings.Split(attr.Val, ";") {
				name, _, _ := strings.Cut(declaration, ":")
				if n := strings.ToLower(strings.TrimSpace(name)); n != "" && n != "zoom" && n != "width" && n != "height" {
					return nil, false
				}
			}
		default:
			return nil, false
		}
	}
	runs, ok := onlyImage(ParseHTML(tag))
	if !ok || runs[0].Attributes.Attachment.URL == "" {
		return nil, false
	}
	return runs[0].Attributes.Attachment, true
}

// loneImage returns the runs of a block of HTML that is one image, linked or
// not, and nothing else.
func loneImage(s string) ([]Run, bool) {
	if needsSource(s) {
		return nil, false
	}
	return onlyImage(ParseHTML(s))
}

// onlyImage returns the run of a text that is one image and nothing else.
func onlyImage(t Text) ([]Run, bool) {
	var runs []Run
	for i, p := range t.Paragraphs() {
		if i > 0 {
			return nil, false
		}
		runs = p.Runs
	}
	if len(runs) != 1 || runs[0].Text != string(ObjectReplacement) || runs[0].Attributes.Attachment == nil {
		return nil, false
	}
	return runs, true
}

// bareTask reports whether list item i is an empty task, [ ] or [x] with
// nothing after, as Markdown writes one: GitHub reads it as text, as it
// asks for text after the check box.
func (m *mdReader) bareTask(i int) (checked, ok bool) {
	if m.d.Block(i).Task != parser.NoTask {
		return false, false
	}
	for k := range m.d.Children(i) {
		if m.d.Block(k).Kind != parser.Paragraph || m.d.LineCount(k) != 1 {
			return false, false
		}
		switch line, _ := m.d.Line(k, 0); strings.TrimSpace(line) {
		case "[ ]":
			return false, true
		case "[x]", "[X]":
			return true, true
		}
		return false, false
	}
	return false, false
}

// softLine, as the text of a soft break, keeps it in its paragraph as a line
// separator marked so.
const softLine = "\x00soft"

// inlinePara adds a paragraph of inlines in style st; a hard line break
// starts another, indented under a list item rather than an item of its
// own.
func (m *mdReader) inlinePara(st ParagraphStyle, in []parser.Inline, sourceOffset int) {
	m.start(st, sourceOffset)
	m.html, m.marks, m.spans, m.links = [6]int{}, nil, nil, nil
	m.lineBreak = ""
	if m.extended {
		m.lineBreak = string(CellLineBreak)
	}
	softBreak := " "
	if m.preserveSoftBreaks && st.Heading == 0 {
		softBreak = "\n"
		if m.extended {
			softBreak = softLine
		}
	}
	m.inlines(in, 0, len(in), Attributes{}, softBreak, func(s string, a Attributes) {
		for {
			line, rest, br := strings.Cut(s, "\n")
			m.b.addLine(line, a)
			if !br {
				return
			}
			m.b.end()
			if st.List != NoList {
				st = ParagraphStyle{Indent: st.Indent + 1, Quote: st.Quote, QuoteDepth: st.QuoteDepth, Callout: st.Callout}
			}
			m.start(st, m.inlineEnd)
			s = rest
		}
	})
}

func (m *mdReader) inlines(in []parser.Inline, from, to int, a Attributes, softBreak string, emit func(string, Attributes)) {
	add := func(s string, a Attributes) {
		if m.html[0] > 0 {
			a.Underline = true
		}
		if m.html[1] > 0 {
			a.Strikethrough = true
		}
		if m.html[2] > 0 {
			a.Weight = 700
		}
		if m.html[3] > 0 {
			a.Italic = true
		}
		if m.html[4] > 0 {
			a.Script = ScriptSuper
		}
		if m.html[5] > 0 {
			a.Script = ScriptSub
		}
		if len(m.marks) > 0 {
			a.Background = m.marks[len(m.marks)-1]
		}
		for i := len(m.spans) - 1; i >= 0; i-- {
			if m.spans[i].ok {
				a.Color = m.spans[i].color
				break
			}
		}
		if n := len(m.links); n > 0 && a.Link == "" {
			a.Link = m.links[n-1]
		}
		emit(s, a)
	}
	for k := from; k < to; k = in[k].Next {
		n := &in[k]
		m.inlineEnd = n.End
		x := a
		switch n.Kind {
		case parser.Text:
			m.text(n.Text, a, add)
		case parser.SoftBreak:
			if softBreak == softLine {
				x.SoftBreak = true
				add(string(CellLineBreak), x)
				continue
			}
			add(softBreak, a)
		case parser.LineBreak:
			add(m.hardBreak(), a)
		case parser.Code:
			x.Code = true
			add(n.Text, x)
		case parser.Emphasis:
			x.Italic = true
			m.inlines(in, k+1, n.Next, x, softBreak, emit)
		case parser.Strong:
			x.Weight = 700
			m.inlines(in, k+1, n.Next, x, softBreak, emit)
		case parser.Strikethrough:
			x.Strikethrough = true
			m.inlines(in, k+1, n.Next, x, softBreak, emit)
		case parser.Link:
			x.Link = safeLink(n.Dest)
			m.inlines(in, k+1, n.Next, x, softBreak, emit)
		case parser.Image:
			x = a.extending()
			x.Link = m.linkOf(a) // a picture within a link keeps it
			x.Attachment = &Attachment{Name: parser.PlainText(in[k+1 : n.Next]), URL: safeLink(n.Dest), Title: n.Title}
			emit(string(ObjectReplacement), x)
		case parser.HTML:
			if m.extended && strings.HasPrefix(n.Text, "<span data-md=") {
				if object := spanObject(n.Text); object != nil {
					x = a.extending()
					x.Attachment = object
					emit(string(ObjectReplacement), x)
					m.closing++
					continue
				}
			}
			m.tag(n.Text, a, emit)
		case parser.FootnoteRef:
			if m.extended {
				x = a.extending()
				x.Attachment = NewObject(FootnoteReference, n.Text)
				emit(string(ObjectReplacement), x)
			} else {
				add("["+n.Text+"]", a)
			}
		case parser.Math:
			x = a.extending()
			// Within a line, math between $$ is within the line too: on
			// lines of its own it is a block.
			x.Attachment = NewObject(MathObject, strings.TrimSpace(n.Text))
			emit(string(ObjectReplacement), x)
		}
	}
}

// text adds s, the emoji its shortcodes name as objects.
func (m *mdReader) text(s string, a Attributes, add func(string, Attributes)) {
	if m.emoji == nil {
		add(s, a)
		return
	}
	for {
		from, to, name, char := nextEmoji(s, m.emoji)
		if to == 0 {
			break
		}
		if from > 0 {
			add(s[:from], a)
		}
		x := a
		x.Attachment = newEmoji(name, char)
		add(string(ObjectReplacement), x)
		s = s[to:]
	}
	if s != "" {
		add(s, a)
	}
}

func (m *mdReader) hardBreak() string {
	if m.lineBreak == "" {
		return "\n"
	}
	return m.lineBreak
}

// isBr reports whether inline HTML s is a line break, <br>.
func isBr(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) < 3 || s[0] != '<' || (s[1] != 'b' && s[1] != 'B') || (s[2] != 'r' && s[2] != 'R') {
		return false
	}
	if len(s) == 3 {
		return true
	}
	switch s[3] {
	case ' ', '\t', '\n', '/', '>':
		return true
	}
	return false
}

// equalFoldASCII reports whether s equals lowercase ASCII target ignoring
// ASCII letter case, without matching non-ASCII Unicode foldings like U+017F.
func equalFoldASCII(s, lower string) bool {
	if len(s) != len(lower) {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}

// tag applies an inline HTML tag: the opening and closing tags of
// underlines, strikethrough, bold, italic, scripts and highlights, and
// line breaks. Other tags and comments are left out, as a browser shows
// none, or kept as objects of their source in a document to write back.
// It reports whether the tag was one it applies.
func (m *mdReader) tag(s string, a Attributes, emit func(string, Attributes)) bool {
	source := s
	keep := func() bool {
		if m.extended {
			x := a.extending()
			x.Attachment = NewObject(HTMLObject, source)
			emit(string(ObjectReplacement), x)
		}
		return false
	}
	if at, ok := inlineImage(source); ok {
		x := a.extending()
		x.Link, x.Attachment = m.linkOf(a), at
		emit(string(ObjectReplacement), x)
		return true
	}
	s = strings.TrimSpace(s)
	if equalFoldASCII(s, "</span>") && m.closing > 0 {
		m.closing--
		return true
	}
	if len(s) < 3 || s[0] != '<' || s[len(s)-1] != '>' || strings.HasPrefix(s, "<!") || strings.HasPrefix(s, "<?") {
		return keep()
	}
	s = strings.TrimSpace(s[1 : len(s)-1])
	closing := strings.HasPrefix(s, "/")
	if closing {
		s = s[1:]
	}
	s = strings.TrimSuffix(s, "/")
	name, rest, _ := strings.Cut(strings.Join(strings.Fields(s), " "), " ")
	rest = strings.ToLower(rest)
	if equalFoldASCII(name, "span") {
		// A span with a style's color colors its text, as the editor
		// writes it; another is kept as its source, its closing tag too.
		if closing {
			if n := len(m.spans); n > 0 {
				open := m.spans[n-1]
				m.spans = m.spans[:n-1]
				if open.ok {
					return true
				}
			}
			return keep()
		}
		color, ok := spanTextColor(rest)
		m.spans = append(m.spans, spanColor{color, ok})
		if !ok {
			return keep()
		}
		return true
	}
	if m.extended && equalFoldASCII(name, "a") {
		// A link of an address alone is one of the text; another is kept as
		// its source, its closing tag too.
		if closing {
			if n := len(m.links); n > 0 {
				link := m.links[n-1]
				m.links = m.links[:n-1]
				if link != "" {
					return true
				}
			}
			return keep()
		}
		link := onlyAddress(source)
		m.links = append(m.links, link)
		return link != "" || keep()
	}
	if equalFoldASCII(name, "mark") {
		if closing {
			if len(m.marks) > 0 {
				m.marks = m.marks[:len(m.marks)-1]
			}
		} else {
			color := highlightColor
			for _, key := range []string{"background-color:", "background:"} {
				if at := strings.Index(rest, key); at >= 0 {
					value := strings.TrimLeft(rest[at+len(key):], " \t\"")
					if end := strings.IndexAny(value, ";\"' "); end >= 0 {
						value = value[:end]
					}
					if parsed, ok := parseCSSColor(value); ok {
						color = parsed
					}
					break
				}
			}
			m.marks = append(m.marks, color)
		}
		return true
	}
	which := -1
	switch {
	case equalFoldASCII(name, "br"):
		emit(m.hardBreak(), a)
		return true
	case equalFoldASCII(name, "u") || equalFoldASCII(name, "ins"):
		which = 0
	case equalFoldASCII(name, "s") || equalFoldASCII(name, "strike") || equalFoldASCII(name, "del"):
		which = 1
	case equalFoldASCII(name, "b") || equalFoldASCII(name, "strong"):
		which = 2
	case equalFoldASCII(name, "i") || equalFoldASCII(name, "em"):
		which = 3
	case equalFoldASCII(name, "sup"):
		which = 4
	case equalFoldASCII(name, "sub"):
		which = 5
	}
	if which < 0 {
		return keep()
	}
	if closing {
		m.html[which] = max(m.html[which]-1, 0)
	} else {
		m.html[which]++
	}
	return true
}

// linkOf returns the link of text in attributes a: theirs, or that of the <a>
// it is in.
func (m *mdReader) linkOf(a Attributes) string {
	if n := len(m.links); n > 0 && a.Link == "" {
		return m.links[n-1]
	}
	return a.Link
}

// onlyAddress returns the address of the opening tag of an <a> that has
// nothing else, or "".
func onlyAddress(tag string) string {
	z := xhtml.NewTokenizer(strings.NewReader(tag))
	if z.Next() != xhtml.StartTagToken {
		return ""
	}
	if attrs := z.Token().Attr; len(attrs) == 1 && attrs[0].Key == "href" {
		return safeLink(attrs[0].Val)
	}
	return ""
}

// spanTextColor is the color a span's style gives its text: the value of
// "color:", not of "background-color:".
func spanTextColor(attrs string) (style.Color, bool) {
	for at := 0; at < len(attrs); {
		i := strings.Index(attrs[at:], "color:")
		if i < 0 {
			break
		}
		i += at
		at = i + len("color:")
		if i > 0 {
			if c := attrs[i-1]; c == '-' || c >= 'a' && c <= 'z' {
				continue // background-color:, or another property's name
			}
		}
		value := strings.TrimLeft(attrs[at:], " \t\"")
		if end := strings.IndexAny(value, ";\"' "); end >= 0 {
			value = value[:end]
		}
		return parseCSSColor(value)
	}
	return style.Color{}, false
}

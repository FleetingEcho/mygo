package richtext

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// HTML returns t as HTML: paragraphs, headings, lists (task lists with
// check boxes), quotations and blocks of code, and runs in the tags and
// styles of their attributes, as browsers, mail and word processors paste
// it.
func (t Text) HTML() string {
	return paragraphsHTML(t.collectParagraphs())
}

func (t Text) collectParagraphs() []Paragraph {
	paras := make([]Paragraph, 0, t.ParagraphCount())
	for _, p := range t.Paragraphs() {
		paras = append(paras, p)
	}
	return paras
}

func paragraphsHTML(paras []Paragraph) string {
	var b strings.Builder
	b.WriteString(`<meta charset="utf-8">`)
	writeBlocks(&b, paras)
	return b.String()
}

// writeBlocks writes paragraphs as HTML blocks; those of a quotation in a
// blockquote, whatever they are.
func writeBlocks(b *strings.Builder, paras []Paragraph) {
	// open is the stack of lists open: their tags.
	var open []string
	closeLists := func(depth int) {
		for len(open) > depth {
			b.WriteString("</li></" + open[len(open)-1] + ">")
			open = open[:len(open)-1]
		}
	}
	for i := 0; i < len(paras); i++ {
		p := paras[i]
		st := p.Style
		if st.List == NoList || st.Quote {
			// What is under an item goes in it, a quotation too, the lists
			// to its depth open.
			closeLists(min(st.Indent, len(open)))
		}
		align := ""
		if st.Justify {
			align = ` style="text-align:justify"`
			switch st.Align {
			case AlignCenter:
				align = ` style="text-align:justify;text-align-last:center"`
			case AlignEnd:
				align = ` style="text-align:justify;text-align-last:right"`
			}
		} else {
			switch st.Align {
			case AlignCenter:
				align = ` style="text-align:center"`
			case AlignEnd:
				align = ` style="text-align:right"`
			}
		}
		switch {
		case st.Quote:
			j := i
			var quoted []Paragraph
			under := len(open)
			for ; j < len(paras) && paras[j].Style.Quote && paras[j].Style.Callout == st.Callout && paras[j].Style.Indent >= under; j++ {
				q := paras[j]
				q.Style.Indent -= under
				q.Style.QuoteDepth = q.Style.quoteDepth() - 1
				q.Style.Quote = q.Style.QuoteDepth > 0
				quoted = append(quoted, q)
			}
			if st.Callout != "" {
				b.WriteString(`<blockquote data-callout="` + html.EscapeString(st.Callout) + `">`)
			} else {
				b.WriteString("<blockquote>")
			}
			writeBlocks(b, quoted)
			b.WriteString("</blockquote>")
			i = j - 1
		case st.List != NoList:
			tag := "ul"
			if st.List == Numbers {
				tag = "ol"
			}
			depth := st.Indent + 1
			if len(open) >= depth && open[depth-1] != tag {
				closeLists(depth - 1)
			}
			switch {
			case len(open) >= depth:
				closeLists(depth)
				b.WriteString("</li>")
			default:
				for len(open) < depth {
					b.WriteString("<" + tag + ">")
					open = append(open, tag)
					if len(open) < depth {
						b.WriteString("<li>")
					}
				}
			}
			b.WriteString("<li" + align + ">")
			if st.List == Tasks {
				if st.Checked {
					b.WriteString(`<input type="checkbox" checked disabled> `)
				} else {
					b.WriteString(`<input type="checkbox" disabled> `)
				}
			}
			if len(p.Runs) == 0 {
				// An empty item has a line of its own, before a list or
				// a block under it too.
				b.WriteString("<br>")
			}
			writeRuns(b, p.Runs)
		case st.Rule:
			b.WriteString("<hr>")
		case st.CodeBlock:
			b.WriteString("<pre><code")
			if f := strings.Fields(st.CodeInfo); len(f) > 0 {
				// As CommonMark writes a block's language.
				b.WriteString(` class="language-` + html.EscapeString(f[0]) + `"`)
			}
			b.WriteString(">")
			empty := false
			// One block per depth and language: a code paragraph dedented out
			// of a list item is not a line of the block under it.
			for ; i < len(paras) && paras[i].Style.Indent == st.Indent && sameCodeBlock(st, paras[i].Style); i++ {
				empty = true
				for _, r := range paras[i].Runs {
					b.WriteString(html.EscapeString(r.Text))
					empty = empty && r.Text == ""
				}
				if i+1 < len(paras) && paras[i+1].Style.Indent == st.Indent && sameCodeBlock(st, paras[i+1].Style) {
					b.WriteByte('\n')
				}
			}
			i--
			// A last line that is empty shows only with a line break
			// after it.
			if empty {
				b.WriteByte('\n')
			}
			b.WriteString("</code></pre>")
		default:
			tag := blockTag(st)
			b.WriteString("<" + tag + align + ">")
			if len(p.Runs) == 0 {
				b.WriteString("<br>")
			}
			runs := p.Runs
			if st.Row == HeaderRow {
				// A header row goes as bold text, as the editor read it
				// before it had rows, so what's pasted elsewhere looks
				// as it did.
				runs = boldRuns(runs)
			}
			writeRuns(b, runs)
			b.WriteString("</" + tag + ">")
		}
	}
	closeLists(0)
}

// preLanguage returns the language of a <pre>, as its class or its
// code's names it: language-go, as CommonMark writes it, or lang-go.
func preLanguage(n *xhtml.Node) string {
	nodes := []*xhtml.Node{n}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode {
			if c.DataAtom == atom.Code {
				nodes = append(nodes, c)
			}
			break
		}
	}
	for _, n := range nodes {
		for class := range strings.FieldsSeq(attr(n, "class")) {
			for _, prefix := range []string{"language-", "lang-"} {
				if lang, ok := strings.CutPrefix(class, prefix); ok && lang != "" {
					return lang
				}
			}
		}
	}
	return ""
}

// imageSide returns the width or height an img's attribute gives, or 0.
func imageSide(s string) float32 {
	v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "px"), 32)
	if err != nil {
		return 0
	}
	return side(float32(v))
}

// imageSizes reads the size an img gives: its width and height, those of its
// style, which win as in a browser, or the style's zoom.
func imageSizes(at *Attachment, n *xhtml.Node) {
	at.Width, at.Height = imageSide(attr(n, "width")), imageSide(attr(n, "height"))
	for _, declaration := range strings.Split(attr(n, "style"), ";") {
		name, value, ok := strings.Cut(declaration, ":")
		if !ok {
			continue
		}
		value = strings.ToLower(strings.TrimSpace(value))
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "width":
			if v := imageSide(value); v > 0 {
				at.Width = v
			}
		case "height":
			if v := imageSide(value); v > 0 {
				at.Height = v
			}
		case "zoom":
			number, percent := strings.CutSuffix(value, "%")
			v, err := strconv.ParseFloat(strings.TrimSpace(number), 32)
			if percent {
				v /= 100
			}
			if err == nil && v > 0 && v <= 100 && v != 1 {
				at.Zoom = float32(v)
			}
		}
	}
	if at.Zoom > 0 {
		at.Width, at.Height = 0, 0
	}
	at.Sized = at.Width > 0 || at.Height > 0
}

// side returns v as an attachment's width or height: 0, for its picture's,
// unless it is a size, not negative, infinite or not a number.
func side(v float32) float32 {
	if !(v > 0) || v > 1e5 {
		return 0
	}
	return v
}

// maxImagePixels is how many pixels a pasted picture may have, so a small
// file that claims a huge size takes no gigabytes to decode.
const maxImagePixels = 1 << 25

// smallImage reports whether the picture of data is small enough to decode.
func smallImage(data []byte) bool {
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	return err == nil && c.Width > 0 && c.Height > 0 && int64(c.Width)*int64(c.Height) <= maxImagePixels
}

// safeLink returns a link's URL, or "" for one that runs a script where a
// browser opens it: javascript:, vbscript: and data:, written as browsers
// read them, with spaces before and tabs or newlines within.
func safeLink(s string) string {
	s = strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
	scheme := strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
	for _, bad := range []string{"javascript:", "vbscript:", "data:"} {
		if strings.HasPrefix(scheme, bad) {
			return ""
		}
	}
	return s
}

// blockTag returns the tag of a paragraph of style st: p, or h1 to h6.
func blockTag(st ParagraphStyle) string {
	if st.Heading > 0 {
		return "h" + strconv.Itoa(min(st.Heading, 6))
	}
	return "p"
}

// writeRuns writes runs as HTML: a link around the tags of the formats,
// and a span with the styles of fonts and colors.
func writeRuns(b *strings.Builder, runs []Run) {
	for i := 0; i < len(runs); i++ {
		r := runs[i]
		a := r.Attributes
		if link := safeLink(a.Link); link != "" {
			b.WriteString(`<a href="` + html.EscapeString(link) + `">`)
			for ; i < len(runs) && runs[i].Attributes.Link == a.Link; i++ {
				writeRun(b, runs[i])
			}
			i--
			b.WriteString("</a>")
			continue
		}
		writeRun(b, r)
	}
}

func writeRun(b *strings.Builder, r Run) {
	a := r.Attributes
	if a.Attachment == nil && strings.ContainsRune(r.Text, CellLineBreak) {
		br := "<br>"
		if a.SoftBreak {
			br = "\n"
		}
		for k, part := range strings.Split(r.Text, string(CellLineBreak)) {
			if k > 0 {
				b.WriteString(br)
			}
			if part != "" {
				piece := r
				piece.Text = part
				writeRun(b, piece)
			}
		}
		return
	}
	if at := a.Attachment; at != nil && at.Kind != ImageObject {
		switch at.Kind {
		case FootnoteReference:
			fmt.Fprintf(b, `<sup>[%s]</sup>`, html.EscapeString(at.Source))
		case FootnoteDefinition:
			fmt.Fprintf(b, `[%s] `, html.EscapeString(at.Source))
		default:
			b.WriteString(html.EscapeString(at.Name))
		}
		return
	}
	if at := a.Attachment; at != nil {
		src := at.URL
		w, h := at.size()
		title := ""
		if at.Title != "" {
			title = ` title="` + html.EscapeString(at.Title) + `"`
		}
		fmt.Fprintf(b, `<img src="%s" alt="%s"%s width="%d" height="%d">`, html.EscapeString(src), html.EscapeString(at.Name), title, int(w+0.5), int(h+0.5))
		return
	}
	var style []string
	if a.Font != "" {
		style = append(style, "font-family:"+cssFamily(a.Font))
	}
	if a.Size > 0 {
		style = append(style, "font-size:"+strconv.FormatFloat(float64(a.Size), 'g', 4, 32)+"px")
	}
	if a.Color.A > 0 {
		style = append(style, "color:"+cssColor(a.Color))
	}
	if a.Background.A > 0 {
		style = append(style, "background-color:"+cssColor(a.Background))
	}
	if a.Weight > 0 && a.Weight != 400 && a.Weight != 700 {
		style = append(style, "font-weight:"+strconv.Itoa(a.Weight))
	}
	var tags []string
	if a.Weight == 700 {
		tags = append(tags, "b")
	}
	if a.Italic {
		tags = append(tags, "i")
	}
	if a.Underline {
		tags = append(tags, "u")
	}
	if a.Strikethrough {
		tags = append(tags, "s")
	}
	if a.Code {
		tags = append(tags, "code")
	}
	switch a.Script {
	case ScriptSuper:
		tags = append(tags, "sup")
	case ScriptSub:
		tags = append(tags, "sub")
	}
	if a.Background.A > 0 {
		tags = append(tags, "mark")
	}
	if len(style) > 0 {
		b.WriteString(`<span style="` + html.EscapeString(strings.Join(style, ";")) + `">`)
	}
	for _, t := range tags {
		b.WriteString("<" + t + ">")
	}
	for rest := r.Text; ; {
		part, after, more := strings.Cut(rest, string(LineSeparator))
		b.WriteString(html.EscapeString(part))
		if !more {
			break
		}
		b.WriteString("<br>")
		rest = after
	}
	for k := len(tags) - 1; k >= 0; k-- {
		b.WriteString("</" + tags[k] + ">")
	}
	if len(style) > 0 {
		b.WriteString("</span>")
	}
}

// cssColor returns c as CSS.
func cssColor(c style.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("rgba(%d,%d,%d,%.3g)", c.R, c.G, c.B, float32(c.A)/255)
}

// cssFamily returns a family as CSS, quoted when it has a space.
func cssFamily(f string) string {
	if strings.ContainsAny(f, " ,") && !strings.ContainsAny(f, `"'`) {
		return `'` + f + `'`
	}
	return f
}

// parseCSSColor reads a CSS color: #rgb, #rrggbb, rgb() and rgba().
func parseCSSColor(s string) (style.Color, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || s == "transparent" || s == "inherit" || s == "initial" {
		return style.Color{}, false
	}
	if strings.HasPrefix(s, "#") {
		h := s[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if len(h) != 6 && len(h) != 8 {
			return style.Color{}, false
		}
		v, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return style.Color{}, false
		}
		if len(h) == 8 {
			return style.Color{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}, true
		}
		return style.RGB(uint8(v>>16), uint8(v>>8), uint8(v)), true
	}
	if inner, ok := strings.CutPrefix(s, "rgba("); ok {
		s = "rgb(" + inner
	}
	if inner, ok := strings.CutPrefix(s, "rgb("); ok {
		inner = strings.TrimSuffix(inner, ")")
		parts := strings.FieldsFunc(inner, func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
		if len(parts) < 3 {
			return style.Color{}, false
		}
		var c [4]float64
		c[3] = 1
		for i, p := range parts[:min(len(parts), 4)] {
			f, err := strconv.ParseFloat(strings.TrimSuffix(p, "%"), 64)
			if err != nil {
				return style.Color{}, false
			}
			if strings.HasSuffix(p, "%") {
				f = f / 100 * 255
				if i == 3 {
					f /= 255
				}
			}
			c[i] = f
		}
		if c[3] <= 0 {
			return style.Color{}, false
		}
		return style.RGBA(uint8(min(c[0], 255)), uint8(min(c[1], 255)), uint8(min(c[2], 255)), float32(min(c[3], 1))), true
	}
	return style.Color{}, false
}

// htmlBuilder builds a Text from the nodes of an HTML document.
type htmlBuilder struct {
	paras []Paragraph
	// cur is the paragraph being built, and started whether it has begun.
	cur     Paragraph
	started bool
	// space is set after whitespace, which collapses into one space.
	space bool
	// br is set after a <br>, until the next flush: a <br> that is the
	// last of a block starts no line, as browsers show it.
	br bool
	// lists are the lists open: their kinds.
	lists []ListKind
	// items are the list items open, innermost last: their depth in the
	// lists, and whether their first paragraph has ended, after which
	// what they hold is under them.
	items []openItem
	style ParagraphStyle
	pre   int
}

type openItem struct {
	depth int
	done  bool
}

// ParseHTML returns the attributed text of an HTML document or fragment,
// as a paste from a browser, mail or a word processor brings: paragraphs,
// headings, lists, task lists, quotations, blocks of code, alignment,
// bold, italic, underline, strikethrough, code and links. Fonts, sizes and
// colors are left out, as in Notes, so that what is pasted takes the
// editor's.
func ParseHTML(s string) Text {
	root, err := xhtml.Parse(strings.NewReader(s))
	if err != nil {
		return NewText(s)
	}
	b := htmlBuilder{space: true}
	b.node(root, Attributes{})
	b.flush()
	if len(b.paras) == 0 {
		return Text{}
	}
	// Leading and trailing empty paragraphs are the document's margins,
	// but for the lines of a block of code and the items of a list, as
	// Markdown keeps them.
	paras := b.paras
	for len(paras) > 1 {
		last := paras[len(paras)-1]
		if len(last.Runs) > 0 || last.Style.CodeBlock || last.Style.Rule || last.Style.List != NoList {
			break
		}
		paras = paras[:len(paras)-1]
	}
	return TextOf(paras...)
}

// table adds an HTML table as a table of the text: a row a paragraph, its
// cells apart by tabs, what a cell holds in lines of its own joined by line
// breaks. The first row is the table's header, as a table of the text has
// one. It reports false for a table with no cells, which is read as text.
func (b *htmlBuilder) table(n *xhtml.Node, a Attributes) bool {
	var rows [][]*xhtml.Node
	var th []bool
	var walk func(*xhtml.Node)
	walk = func(p *xhtml.Node) {
		for c := p.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != xhtml.ElementNode {
				continue
			}
			switch c.DataAtom {
			case atom.Thead, atom.Tbody, atom.Tfoot:
				walk(c)
			case atom.Tr:
				var cells []*xhtml.Node
				header := true
				for d := c.FirstChild; d != nil; d = d.NextSibling {
					if d.Type == xhtml.ElementNode && (d.DataAtom == atom.Td || d.DataAtom == atom.Th) {
						cells = append(cells, d)
						header = header && d.DataAtom == atom.Th
					}
				}
				if len(cells) > 0 {
					rows, th = append(rows, cells), append(th, header)
				}
			}
		}
	}
	walk(n)
	if len(rows) == 0 {
		return false
	}
	columns := 0
	for _, cells := range rows {
		columns = max(columns, len(cells))
	}
	b.flush()
	saved := b.style
	for i, cells := range rows {
		st := saved
		st.Heading, st.List, st.Checked, st.CodeBlock, st.Rule = 0, NoList, false, false, false
		st.Row, st.Columns, st.HTMLTable = BodyRow, strings.Repeat("-", columns), HTMLCells
		if i == 0 {
			st.Row = HeaderRow
			if th[0] {
				st.HTMLTable = HTMLHeaderCells
			}
		}
		b.style = st
		b.begin()
		for k := range columns {
			if k > 0 {
				b.cur.Runs = append(b.cur.Runs, Run{Text: string(CellSeparator)})
			}
			if k >= len(cells) {
				continue
			}
			cell := htmlBuilder{space: true}
			for c := cells[k].FirstChild; c != nil; c = c.NextSibling {
				cell.node(c, a)
			}
			cell.flush()
			first := true
			for _, p := range cell.paras {
				if len(p.Runs) == 0 {
					continue
				}
				if !first {
					b.cur.Runs = append(b.cur.Runs, Run{Text: string(CellLineBreak)})
				}
				first = false
				b.cur.Runs = append(b.cur.Runs, p.Runs...)
			}
		}
		b.flush()
	}
	b.style = saved
	return true
}

// flush ends the paragraph being built.
func (b *htmlBuilder) flush() {
	b.br = false
	if !b.started {
		return
	}
	p := b.cur
	// A <br> that is the last of a block starts no line, as browsers show
	// it, and trailing whitespace of a paragraph is not shown.
	if n := len(p.Runs); n > 0 && b.pre == 0 {
		p.Runs[n-1].Text = strings.TrimSuffix(p.Runs[n-1].Text, string(LineSeparator))
		p.Runs[n-1].Text = strings.TrimRight(p.Runs[n-1].Text, " ")
		if p.Runs[n-1].Text == "" {
			p.Runs = p.Runs[:n-1]
		}
	}
	b.paras = append(b.paras, p)
	b.cur, b.started, b.space = Paragraph{}, false, true
	b.firstDone()
}

// firstDone ends the first paragraph of the innermost item, if it is in
// the innermost list: what the item holds after it is under it.
func (b *htmlBuilder) firstDone() {
	if n := len(b.items); n > 0 && b.items[n-1].depth == len(b.lists) {
		b.items[n-1].done = true
	}
}

// begin starts a paragraph of style, unless one is being built.
func (b *htmlBuilder) begin() {
	if !b.started {
		st := b.style
		if n := len(b.items); n > 0 && b.items[n-1].done && b.items[n-1].depth == len(b.lists) {
			// After an item's first paragraph, what it holds is under it,
			// as Markdown reads it.
			st.List, st.Checked, st.Indent = NoList, false, len(b.lists)
		}
		b.cur = Paragraph{Style: st}
		b.started = true
	}
}

// lineBreak adds a line break (<br>) within the paragraph being built, in
// attributes a.
func (b *htmlBuilder) lineBreak(a Attributes) {
	b.begin()
	// Whitespace around a line break is not shown.
	if n := len(b.cur.Runs); n > 0 {
		b.cur.Runs[n-1].Text = strings.TrimRight(b.cur.Runs[n-1].Text, " ")
	}
	b.cur.Runs = append(b.cur.Runs, Run{Text: string(LineSeparator), Attributes: a})
	b.space = true
}

// text adds text in attributes a.
func (b *htmlBuilder) text(s string, a Attributes) {
	if b.pre > 0 {
		for i, line := range strings.Split(s, "\n") {
			if i > 0 {
				b.begin()
				b.flush()
			}
			if line != "" {
				b.begin()
				b.cur.Runs = append(b.cur.Runs, Run{Text: line, Attributes: a})
			}
		}
		return
	}
	var out strings.Builder
	for _, r := range s {
		if r == ' ' || r == '\n' || r == '\t' || r == '\r' || r == '\f' {
			if !b.space {
				out.WriteByte(' ')
				b.space = true
			}
			continue
		}
		if r == ' ' {
			r = ' '
		}
		out.WriteRune(r)
		b.space = false
	}
	if out.Len() == 0 {
		return
	}
	b.begin()
	t := out.String()
	if len(b.cur.Runs) == 0 {
		t = strings.TrimLeft(t, " ")
		if t == "" {
			return
		}
	}
	b.cur.Runs = append(b.cur.Runs, Run{Text: t, Attributes: a})
}

// node adds n and what it holds, in attributes a.
func (b *htmlBuilder) node(n *xhtml.Node, a Attributes) {
	switch n.Type {
	case xhtml.TextNode:
		b.text(n.Data, a)
		return
	case xhtml.ElementNode:
	default:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.node(c, a)
		}
		return
	}
	saved := b.style
	block := false
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Head, atom.Title, atom.Template, atom.Noscript:
		return
	case atom.Br:
		if b.pre > 0 {
			// A code block holds a paragraph per line.
			b.begin()
			b.flush()
			b.br = true
		} else {
			b.lineBreak(a)
		}
		return
	case atom.Hr:
		b.flush()
		b.begin()
		b.cur.Style.Rule = true
		b.flush()
		return
	case atom.Picture:
		// The image inside shows; the element is kept to be written back,
		// with the <source> of each color scheme that the text has no use for.
		img := findImg(n)
		if img == nil {
			break
		}
		var raw strings.Builder
		if xhtml.Render(&raw, n) == nil {
			b.image(img, a, raw.String())
			return
		}
		b.image(img, a, "")
		return
	case atom.Video, atom.Audio:
		// A player the text cannot play: a box with its name, and the element
		// kept to be written back, with its sources and controls.
		b.player(n, a)
		return
	case atom.Img:
		b.image(n, a, "")
		return
	case atom.Table:
		if b.table(n, a) {
			return
		}
	case atom.Input:
		if strings.EqualFold(attr(n, "type"), "checkbox") {
			b.begin()
			b.cur.Style.List = Tasks
			_, checked := hasAttr(n, "checked")
			b.cur.Style.Checked = checked
			b.space = true
		}
		return
	case atom.B, atom.Strong:
		a.Weight = 700
	case atom.I, atom.Em, atom.Cite, atom.Dfn, atom.Var:
		a.Italic = true
	case atom.U, atom.Ins:
		a.Underline = true
	case atom.S, atom.Strike, atom.Del:
		a.Strikethrough = true
	case atom.Sup:
		a.Script = ScriptSuper
	case atom.Sub:
		a.Script = ScriptSub
	case atom.Mark:
		if a.Background.A == 0 {
			a.Background = highlightColor
		}
	case atom.Code, atom.Kbd, atom.Samp, atom.Tt:
		if b.pre == 0 {
			a.Code = true
		}
	case atom.A:
		a.Link = safeLink(attr(n, "href"))
	case atom.Ul, atom.Ol:
		b.flush()
		// A list first in an item, which has no line of its own, ends its
		// first paragraph too.
		b.firstDone()
		kind := Bullets
		if n.DataAtom == atom.Ol {
			kind = Numbers
		}
		b.lists = append(b.lists, kind)
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.node(c, a)
		}
		b.lists = b.lists[:len(b.lists)-1]
		b.flush()
		b.style = saved
		return
	case atom.Li:
		b.flush()
		kind := Bullets
		if k := len(b.lists); k > 0 {
			kind = b.lists[k-1]
		}
		b.style = ParagraphStyle{List: kind, Indent: max(len(b.lists)-1, 0), Align: saved.Align, Quote: saved.Quote, QuoteDepth: saved.QuoteDepth}
		block = true
		b.items = append(b.items, openItem{depth: len(b.lists)})
		defer func() { b.items = b.items[:len(b.items)-1] }()
	case atom.P, atom.Div, atom.Section, atom.Article, atom.Header, atom.Footer, atom.Main, atom.Aside, atom.Nav,
		atom.Figure, atom.Figcaption, atom.Tr, atom.Dt, atom.Dd, atom.Address, atom.Center:
		b.flush()
		block = true
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		b.flush()
		b.style = ParagraphStyle{Heading: int(n.Data[1] - '0'), Align: saved.Align, Quote: saved.Quote, QuoteDepth: saved.QuoteDepth}
		block = true
	case atom.Blockquote:
		b.flush()
		if b.style.Quote {
			b.style.QuoteDepth = b.style.quoteDepth() + 1
		}
		b.style.Quote = true
		b.style.Callout = strings.ToUpper(strings.TrimSpace(attr(n, "data-callout")))
		block = true
	case atom.Pre:
		b.flush()
		b.style = ParagraphStyle{CodeBlock: true, CodeInfo: preLanguage(n), Indent: saved.Indent, Quote: saved.Quote, QuoteDepth: saved.QuoteDepth, Callout: saved.Callout}
		b.pre++
		defer func() { b.pre-- }()
		block = true
	case atom.Td, atom.Th:
		b.text(" ", a)
	}
	if style := attr(n, "style"); style != "" {
		a = applyCSS(style, a, &b.style, block)
	}
	if block {
		switch strings.ToLower(attr(n, "align")) {
		case "center":
			b.style.Align = AlignCenter
		case "right":
			b.style.Align = AlignEnd
		case "justify":
			b.style.Align, b.style.Justify = AlignStart, true
		}
	}
	paras := len(b.paras)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.node(c, a)
	}
	if block {
		if n.DataAtom == atom.P && !b.started && !b.br && b.pre == 0 {
			// An empty paragraph shows as one; <p><br></p> as one too.
			b.begin()
		}
		if n.DataAtom == atom.Li && !b.started && len(b.paras) == paras {
			// An empty item too, but not one holding only a list.
			b.begin()
		}
		b.flush()
		b.style = saved
	}
}

// applyCSS applies the declarations of a style attribute to a run's
// attributes and, for a block, its paragraph's style: weights, italics,
// lines, highlight backgrounds and alignment; fonts, sizes and foreground
// colors are left out.
func applyCSS(style string, a Attributes, ps *ParagraphStyle, block bool) Attributes {
	for decl := range strings.SplitSeq(style, ";") {
		name, value, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(strings.ToLower(name))
		value = strings.TrimSpace(strings.ToLower(value))
		value = strings.TrimSuffix(strings.TrimSpace(strings.TrimSuffix(value, "!important")), ";")
		switch name {
		case "font-weight":
			switch value {
			case "bold", "bolder":
				a.Weight = 700
			case "normal", "lighter":
				a.Weight = 0
			default:
				if w, err := strconv.Atoi(value); err == nil {
					if w >= 600 {
						a.Weight = 700
					} else {
						a.Weight = 0
					}
				}
			}
		case "font-style":
			a.Italic = value == "italic" || value == "oblique"
		case "text-decoration", "text-decoration-line":
			a.Underline = a.Underline || strings.Contains(value, "underline")
			a.Strikethrough = a.Strikethrough || strings.Contains(value, "line-through")
			if value == "none" {
				a.Underline, a.Strikethrough = false, false
			}
		case "background", "background-color":
			if color, ok := parseCSSColor(value); ok {
				a.Background = color
			}
		case "text-align":
			if block {
				switch value {
				case "center":
					ps.Align, ps.Justify = AlignCenter, false
				case "right", "end":
					ps.Align, ps.Justify = AlignEnd, false
				case "left", "start":
					ps.Align, ps.Justify = AlignStart, false
				case "justify":
					ps.Align, ps.Justify = AlignStart, true
				}
			}
		case "text-align-last":
			if block {
				switch value {
				case "center":
					ps.Align = AlignCenter
				case "right", "end":
					ps.Align = AlignEnd
				default:
					ps.Align = AlignStart
				}
			}
		}
	}
	return a
}

// attr returns the attribute key of n.
func attr(n *xhtml.Node, key string) string {
	v, _ := hasAttr(n, key)
	return v
}

func hasAttr(n *xhtml.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val, true
		}
	}
	return "", false
}

// boldRuns returns runs bold where they have no weight of their own.
func boldRuns(runs []Run) []Run {
	out := slices.Clone(runs)
	for k := range out {
		if out[k].Attributes.Weight == 0 {
			out[k].Attributes.Weight = 700
		}
	}
	return out
}

// findImg returns the first <img> within n.
func findImg(n *xhtml.Node) *xhtml.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != xhtml.ElementNode {
			continue
		}
		if c.DataAtom == atom.Img {
			return c
		}
		if f := findImg(c); f != nil {
			return f
		}
	}
	return nil
}

// image adds the <img> n as an image attachment in attributes a; html is the
// element it is kept as when it is within a <picture>.
func (b *htmlBuilder) image(n *xhtml.Node, a Attributes, html string) {
	src, alt := attr(n, "src"), attr(n, "alt")
	at := &Attachment{Name: alt, URL: src, Title: attr(n, "title"), HTML: html}
	imageSizes(at, n)
	if data, ok := strings.CutPrefix(src, "data:"); ok {
		if _, enc, ok := strings.Cut(data, ";base64,"); ok {
			if raw, err := base64.StdEncoding.DecodeString(enc); err == nil && smallImage(raw) {
				if bm, err := ui.DecodeBitmap(raw); err == nil {
					at.Image = bm
					at.URL = ""
				}
			}
		}
	}
	b.begin()
	x := a.extending()
	x.Link, x.Attachment = a.Link, at
	b.cur.Runs = append(b.cur.Runs, Run{Text: string(ObjectReplacement), Attributes: x})
	b.space = false
}

// player adds a <video> or <audio> as a box that names its file, which the
// element is kept as, for what Markdown cannot play.
func (b *htmlBuilder) player(n *xhtml.Node, a Attributes) {
	src := attr(n, "src")
	for c := n.FirstChild; src == "" && c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode && c.DataAtom == atom.Source {
			src = attr(c, "src")
		}
	}
	kind, w, h := "Audio", float32(320), float32(40)
	if n.DataAtom == atom.Video {
		kind, w, h = "Video", 320, 180
		if v := imageSide(attr(n, "width")); v > 0 {
			w = v
		}
		if v := imageSide(attr(n, "height")); v > 0 {
			h = v
		}
	}
	name := kind
	if file := path.Base(strings.SplitN(src, "?", 2)[0]); src != "" && file != "." && file != "/" {
		name += ": " + file
	}
	var raw strings.Builder
	if xhtml.Render(&raw, n) != nil {
		raw.Reset()
	}
	at := &Attachment{Name: name, Width: w, Height: h, HTML: raw.String()}
	b.begin()
	x := a.extending()
	x.Link, x.Attachment = a.Link, at
	b.cur.Runs = append(b.cur.Runs, Run{Text: string(ObjectReplacement), Attributes: x})
	b.space = false
}

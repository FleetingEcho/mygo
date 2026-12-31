package mdeditor

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image/png"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	codeeditor "github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/mermaid"
	"github.com/egoist/mygo/ui/richtext"
)

// ExportOptions says how a document becomes a page of HTML.
type ExportOptions struct {
	// Title is the page's title. Empty takes the first heading's text, or
	// else Name, such as the file's name.
	Title, Name string
	// Lang is the language of the document, a BCP 47 tag, which browsers
	// choose Chinese and Japanese characters by. Empty guesses from the text.
	Lang string
	// Image reads a local picture to put it into the page, which then needs
	// no other file. name is its path as the document has it, relative to the
	// document's folder, with slashes and no escapes, or the name between the
	// brackets of ![[name]]. What a document names is not to be trusted: read
	// only within its folder, as with os.Root, and return false for the rest.
	// A picture that is not read, and any with a nil Image, stays a reference.
	Image func(name string) (data []byte, ok bool)
	// WebImage gives a picture of the web, at an http or https address, to put
	// it into the page as Image's are. Without one, or when it returns false,
	// the page refers to the address, and one to Print shows the picture's name.
	// It is asked for one picture at a time: an app that downloads them may
	// export once to learn the addresses, and again with the pictures.
	WebImage func(address string) (data []byte, ok bool)
	// Page gives the address of the page [[name]] links to; name may end in
	// "#Heading". Without one the link is plain text.
	Page func(name string) (address string, ok bool)
	// Print makes the page one to print or make a PDF of. It loads nothing:
	// pictures not read by Image or WebImage show their name, videos and sounds too, and
	// links to files beside the document are text. Every <details> is open.
	Print bool
	// Messages are the texts the page shows. Nil is English.
	Messages *Messages
}

// ExportHTML returns the document as a page of HTML that stands on its own:
// see ExportHTML. It is called on the main thread, as Text is.
func (d *Document) ExportHTML(o ExportOptions) string { return ExportHTML(d.ensure().Text(), o) }

// ExportHTML returns text as a page of HTML with its style sheet, light or
// dark as the reader's system is, and no scripts. Headings have the anchors
// that links and tables of contents go to, footnotes link both ways, code is
// colored and Mermaid diagrams are drawn; math is its TeX source, and front
// matter is left out. HTML of the document is kept to an allow-list of
// elements and attributes, without scripts, handlers and styles, and links to
// web, mail, phone and relative addresses.
//
// It may be called from any goroutine, for a large document.
func ExportHTML(text richtext.Text, o ExportOptions) string {
	x := &exporter{
		o: o, msg: o.Messages.messages(), b: new(strings.Builder),
		ids: map[int]string{}, used: map[string]bool{}, notes: map[string]*exportNote{},
	}
	var paras []exportParagraph
	for _, p := range text.Paragraphs() {
		paras = append(paras, exportParagraph{p, len(paras)})
	}
	var index richtext.HeadingIndex
	x.headings = index.Update(richtext.NewDocument(text))
	x.nameHeadings()
	paras = x.takeNotes(paras)
	x.blocks(paras, 0, 0)
	x.writeNotes()

	title := strings.TrimSpace(o.Title)
	for _, h := range x.headings {
		if title == "" {
			title = strings.TrimSpace(plainLine(h.Title))
		}
	}
	if title == "" {
		title = strings.TrimSpace(o.Name)
	}
	if title == "" {
		title = "Document"
	}
	lang := ""
	if tag := exportLanguage(o.Lang, text.String()); tag != "" {
		lang = ` lang="` + tag + `"`
	}
	// The policy is a second wall: were something to pass the allow-list, the
	// page still runs no script.
	policy := "default-src 'none'; img-src 'self' file: http: https: data:; media-src 'self' file: http: https: data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'"
	if o.Print {
		policy = "default-src 'none'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'"
	}
	var page strings.Builder
	page.WriteString("<!DOCTYPE html>\n<html" + lang + ">\n<head>\n<meta charset=\"utf-8\">\n")
	page.WriteString(`<meta http-equiv="Content-Security-Policy" content="` + policy + "\">\n")
	page.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<meta name=\"referrer\" content=\"no-referrer\">\n")
	page.WriteString("<title>" + html.EscapeString(title) + "</title>\n<style>\n" + exportStyle)
	if x.colored {
		page.WriteString(tokenStyles())
	}
	page.WriteString("</style>\n</head>\n<body>\n<main>\n" + x.b.String() + "</main>\n</body>\n</html>\n")
	return page.String()
}

type exportParagraph struct {
	richtext.Paragraph
	index int // in the document
}

// exportNote is a footnote.
type exportNote struct {
	paras   []exportParagraph
	number  int // from 1, in the order of the references, or 0 for none yet
	refs    int
	content string
}

type exporter struct {
	o   ExportOptions
	msg *Messages
	b   *strings.Builder

	headings []richtext.Heading
	ids      map[int]string // of headings, by paragraph
	used     map[string]bool

	notes map[string]*exportNote
	// listed are the notes by number, and defined all in the text's order.
	listed, defined []*exportNote

	// colored says a block of code has colors.
	colored bool

	// Tags of the document's own HTML that are open, above floor those of the
	// element being written, and what is left out until its closing tag.
	raw   []string
	floor int
	skip  string
	depth int // of skip within itself
}

// nameHeadings gives headings the anchors followAnchor finds them by.
func (x *exporter) nameHeadings() {
	seen := map[string]int{}
	for _, h := range x.headings {
		slug := markdown.Slug(h.Anchor)
		if n := seen[slug]; n > 0 {
			seen[slug]++
			slug += "-" + strconv.Itoa(n)
		} else {
			seen[slug] = 1
		}
		if slug == "" {
			slug = "section"
		}
		id := slug
		for n := 1; x.used[id]; n++ {
			id = slug + "-" + strconv.Itoa(n)
		}
		x.used[id] = true
		x.ids[h.Paragraph] = id
	}
}

// anchor returns the address of the heading name names: its anchor or, as
// links to pages have it, its title.
func (x *exporter) anchor(name string) (string, bool) {
	if s, err := url.PathUnescape(name); err == nil {
		name = s
	}
	for _, want := range []string{strings.ToLower(name), markdown.Slug(name)} {
		for _, h := range x.headings {
			if id := x.ids[h.Paragraph]; want != "" && id == want {
				return "#" + id, true
			}
		}
	}
	return "", false
}

// takeNotes takes the footnotes out of paras, with the paragraphs under them.
func (x *exporter) takeNotes(paras []exportParagraph) []exportParagraph {
	var rest []exportParagraph
	for i := 0; i < len(paras); i++ {
		p := paras[i]
		at := firstObject(p.Paragraph)
		if at == nil || at.Kind != richtext.FootnoteDefinition || p.Style.CodeBlock || p.Style.Row != richtext.NoRow || x.notes[noteKey(at)] != nil {
			rest = append(rest, p)
			continue
		}
		note := &exportNote{}
		first := p
		first.Runs = p.Runs[1:]
		note.paras = append(note.paras, first)
		for i+1 < len(paras) && paras[i+1].Style.Indent > p.Style.Indent && quoteLevel(paras[i+1].Style) >= quoteLevel(p.Style) {
			if at := firstObject(paras[i+1].Paragraph); at != nil && at.Kind == richtext.FootnoteDefinition {
				break
			}
			i++
			note.paras = append(note.paras, paras[i])
		}
		x.notes[noteKey(at)] = note
		x.defined = append(x.defined, note)
	}
	return rest
}

func noteKey(at *richtext.Attachment) string { return strings.ToLower(at.Source) }

func firstObject(p richtext.Paragraph) *richtext.Attachment {
	if len(p.Runs) == 0 {
		return nil
	}
	return p.Runs[0].Attributes.Attachment
}

func (x *exporter) reference(at *richtext.Attachment) {
	note := x.notes[noteKey(at)]
	if note == nil {
		x.text("[^" + at.Source + "]")
		return
	}
	if note.number == 0 {
		x.listed = append(x.listed, note)
		note.number = len(x.listed)
	}
	note.refs++
	fmt.Fprintf(x.b, `<sup><a id="%s" href="#fn:%d" role="doc-noteref">%d</a></sup>`, noteRef(note.number, note.refs), note.number, note.number)
}

func noteRef(number, ref int) string {
	id := "fnref:" + strconv.Itoa(number)
	if ref > 1 {
		id += ":" + strconv.Itoa(ref)
	}
	return id
}

func (x *exporter) writeNotes() {
	// A note's text may refer to others, which then come after it; those
	// nothing refers to are last.
	write := func(from int) {
		for i := from; i < len(x.listed); i++ {
			note := x.listed[i]
			page := x.b
			x.b = new(strings.Builder)
			st := note.paras[0].Style
			x.within(func() { x.blocks(note.paras, quoteLevel(st), st.Indent+1) })
			note.content, x.b = x.b.String(), page
		}
	}
	write(0)
	for _, note := range x.defined {
		if note.number == 0 {
			x.listed = append(x.listed, note)
			note.number = len(x.listed)
			write(note.number - 1)
		}
	}
	if len(x.listed) == 0 {
		return
	}
	x.b.WriteString("<section class=\"footnotes\" role=\"doc-endnotes\">\n<ol>\n")
	for _, note := range x.listed {
		var back strings.Builder
		for ref := 1; ref <= note.refs; ref++ {
			fmt.Fprintf(&back, ` <a href="#%s" role="doc-backlink" aria-label="%s">↩</a>`, noteRef(note.number, ref), html.EscapeString(x.msg.GoToReference))
		}
		content, inside := strings.CutSuffix(note.content, "</p>\n")
		content += back.String()
		if inside {
			content += "</p>\n"
		}
		fmt.Fprintf(x.b, "<li id=\"fn:%d\">%s</li>\n", note.number, content)
	}
	x.b.WriteString("</ol>\n</section>\n")
}

func quoteLevel(st richtext.ParagraphStyle) int {
	if !st.Quote {
		return 0
	}
	return max(1, st.QuoteDepth)
}

// within writes what is in an element, and closes the tags the document's own
// HTML left open in it.
func (x *exporter) within(write func()) {
	floor := x.floor
	x.floor = len(x.raw)
	write()
	x.closeRaw(x.floor)
	x.floor = floor
	x.skip = ""
}

func (x *exporter) closeRaw(to int) {
	for len(x.raw) > to {
		x.b.WriteString("</" + x.raw[len(x.raw)-1] + ">")
		x.raw = x.raw[:len(x.raw)-1]
	}
}

func (x *exporter) text(s string) { x.b.WriteString(html.EscapeString(s)) }

// plainLine is s with its line breaks as spaces.
func plainLine(s string) string {
	return strings.ReplaceAll(s, string(richtext.LineSeparator), " ")
}

// blocks writes paragraphs that are in quote quotations and under an item of a
// list at level indent-1. A run of them that is one block is written as one.
func (x *exporter) blocks(ps []exportParagraph, quote, indent int) {
	for i := 0; i < len(ps); {
		st := ps[i].Style
		j := i + 1
		switch {
		case quoteLevel(st) > quote:
			// A callout is of the innermost quotation; what is deeper within
			// belongs to the one around it.
			callout := func(st richtext.ParagraphStyle) string {
				if quoteLevel(st) == quote+1 {
					return st.Callout
				}
				return ""
			}
			kind, least := callout(st), st.Indent
			for j < len(ps) && quoteLevel(ps[j].Style) > quote && (quoteLevel(ps[j].Style) > quote+1 || callout(ps[j].Style) == kind) {
				least = min(least, ps[j].Style.Indent)
				j++
			}
			if kind == "" {
				x.b.WriteString("<blockquote>\n")
			} else {
				class := strings.ToLower(kind)
				if strings.Trim(class, "abcdefghijklmnopqrstuvwxyz") != "" {
					class = "note"
				}
				x.b.WriteString(`<blockquote class="callout ` + class + "\">\n<p class=\"callout-title\">")
				x.text(calloutTitle(x.msg, kind))
				x.b.WriteString("</p>\n")
			}
			x.within(func() { x.blocks(ps[i:j], quote+1, least) })
			x.b.WriteString("</blockquote>\n")
		case st.List != richtext.NoList:
			for j < len(ps) && (ps[j].Style.Indent > st.Indent || ps[j].Style.List == st.List && ps[j].Style.Indent == st.Indent && quoteLevel(ps[j].Style) == quote) {
				j++
			}
			x.list(ps[i:j], quote)
		case st.CodeBlock:
			for j < len(ps) && sameCodeBlock(st, ps[j].Style) {
				j++
			}
			x.code(ps[i:j])
		case st.Row != richtext.NoRow:
			for j < len(ps) && ps[j].Style.Row == richtext.BodyRow && sameDepth(st, ps[j].Style) {
				j++
			}
			x.table(ps[i:j])
		case st.Rule:
			x.b.WriteString("<hr>\n")
		default:
			x.paragraph(ps[i], indent, i > 0 && j < len(ps))
		}
		i = j
	}
}

// list writes items of one kind and level, each with what is under it.
func (x *exporter) list(ps []exportParagraph, quote int) {
	st := ps[0].Style
	open, end := "<ul>", "</ul>\n"
	switch st.List {
	case richtext.Numbers:
		open, end = "<ol>", "</ol>\n"
		if st.Start > 1 {
			open = `<ol start="` + strconv.Itoa(st.Start) + `">`
		}
	case richtext.Tasks:
		open = `<ul class="tasks">`
	}
	x.b.WriteString(open + "\n")
	for i := 0; i < len(ps); {
		j := i + 1
		for j < len(ps) && ps[j].Style.Indent > st.Indent {
			j++
		}
		p := ps[i]
		x.b.WriteString("<li" + alignStyle(p.Style, 0) + ">")
		x.within(func() {
			if p.Style.List == richtext.Tasks {
				checked := ""
				if p.Style.Checked {
					checked = " checked"
				}
				x.b.WriteString(`<input type="checkbox" disabled` + checked + "> ")
			}
			if p.Style.Heading > 0 {
				p.Style.List = richtext.NoList
				x.paragraph(p, p.Style.Indent, false)
			} else {
				x.runs(p.Runs)
			}
			if i+1 < j {
				x.b.WriteString("\n")
				x.blocks(ps[i+1:j], quote, st.Indent+1)
			}
		})
		x.b.WriteString("</li>\n")
		i = j
	}
	x.b.WriteString(end)
}

// alignStyle is the style attribute of a paragraph levels deeper than what it
// is in.
func alignStyle(st richtext.ParagraphStyle, levels int) string {
	var css []string
	last := ""
	switch st.Align {
	case richtext.AlignCenter:
		last = "center"
	case richtext.AlignEnd:
		last = "right"
	}
	if st.Justify {
		css = append(css, "text-align:justify")
		if last != "" {
			css = append(css, "text-align-last:"+last)
		}
	} else if last != "" {
		css = append(css, "text-align:"+last)
	}
	if levels > 0 {
		css = append(css, fmt.Sprintf("margin-left:%dem", 2*levels))
	}
	if css == nil {
		return ""
	}
	return ` style="` + strings.Join(css, ";") + `"`
}

func (x *exporter) paragraph(p exportParagraph, indent int, between bool) {
	style := alignStyle(p.Style, p.Style.Indent-indent)
	if h := min(p.Style.Heading, 6); h > 0 {
		tag := "h" + strconv.Itoa(h)
		x.b.WriteString("<" + tag + ` id="` + html.EscapeString(x.ids[p.index]) + `"` + style + ">")
		x.within(func() { x.runs(p.Runs) })
		x.b.WriteString("</" + tag + ">\n")
		return
	}
	if len(p.Runs) == 0 {
		if between {
			x.b.WriteString("<p><br></p>\n")
		}
		return
	}
	if at := firstObject(p.Paragraph); at != nil && at.Kind == richtext.ContentsObject && len(p.Runs) == 1 {
		x.contents()
		return
	}
	x.b.WriteString("<p" + style + ">")
	x.within(func() { x.runs(p.Runs) })
	x.b.WriteString("</p>\n")
}

// contents writes a table of contents.
func (x *exporter) contents() {
	if len(x.headings) == 0 {
		return
	}
	x.b.WriteString(`<nav class="contents" aria-label="` + html.EscapeString(x.msg.TableOfContents) + "\">\n<ul>\n")
	top := topLevel(x.headings)
	for _, h := range x.headings {
		fmt.Fprintf(x.b, `<li class="level-%d"><a href="#%s">`, min(h.Level-top+1, 6), html.EscapeString(x.ids[h.Paragraph]))
		x.text(plainLine(contentsTitle(h, x.msg)))
		x.b.WriteString("</a></li>\n")
	}
	x.b.WriteString("</ul>\n</nav>\n")
}

// code writes a block of code, a diagram, or source of the document.
func (x *exporter) code(ps []exportParagraph) {
	st := ps[0].Style
	lines := make([]string, len(ps))
	for i, p := range ps {
		for _, r := range p.Runs {
			lines[i] += r.Text
		}
	}
	source := strings.Join(lines, "\n")
	switch st.Verbatim {
	case richtext.RawHTML:
		x.html(source, false)
		x.skip = ""
		x.b.WriteString("\n")
		return
	case richtext.YAMLFrontMatter, richtext.TOMLFrontMatter:
		return
	}
	name := st.CodeLanguage()
	if name == "mermaid" {
		if d, err := mermaid.Compile(source, 14); err == nil {
			x.b.WriteString(`<figure class="diagram">` + d.SVG(mermaid.ThemeOf(ui.LightTheme())) + "</figure>\n")
			return
		}
	}
	x.b.WriteString("<pre><code")
	if name != "" {
		x.b.WriteString(` class="language-` + html.EscapeString(name) + `"`)
	}
	x.b.WriteString(">")
	var tokenizer codeeditor.Tokenizer
	if language := codeeditor.LanguageNamed(name); name != "" && language != nil {
		tokenizer = language.Tokenizer
	}
	var state uint64
	for i, line := range lines {
		if i > 0 {
			x.b.WriteByte('\n')
		}
		at := 0
		if tokenizer != nil {
			var tokens []codeeditor.Token
			tokens, state = tokenizer.Tokenize(line, state, nil)
			for _, token := range tokens {
				end := min(token.End, len(line))
				if end <= at {
					continue
				}
				if token.Kind == 0 {
					x.text(line[at:end])
				} else {
					x.colored = true
					fmt.Fprintf(x.b, `<span class="t%d">`, token.Kind)
					x.text(line[at:end])
					x.b.WriteString("</span>")
				}
				at = end
			}
		}
		x.text(line[at:])
	}
	x.b.WriteString("\n</code></pre>\n")
}

// tokenStyles colors the kinds of tokens of code as the editor does.
func tokenStyles() string {
	var b strings.Builder
	rules := func(t *ui.Theme) {
		for kind, look := range codeeditor.DefaultTheme(t).Tokens {
			if kind == 0 || look.Color.A == 0 && !look.Bold && !look.Italic {
				continue
			}
			fmt.Fprintf(&b, ".t%d{", kind)
			if look.Color.A > 0 {
				b.WriteString("color:" + exportColor(look.Color) + ";")
			}
			if look.Bold {
				b.WriteString("font-weight:600;")
			}
			if look.Italic {
				b.WriteString("font-style:italic;")
			}
			b.WriteString("}\n")
		}
	}
	rules(ui.LightTheme())
	b.WriteString("@media screen and (prefers-color-scheme: dark) {\n")
	rules(ui.DarkTheme())
	b.WriteString("}\n")
	return b.String()
}

func exportColor(c style.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("rgba(%d,%d,%d,%.3g)", c.R, c.G, c.B, float32(c.A)/255)
}

func (x *exporter) table(ps []exportParagraph) {
	head := ps[0].Style
	rows := make([][][]richtext.Run, len(ps))
	columns := len(head.Columns)
	for i, p := range ps {
		rows[i] = cellRuns(p.Runs)
		columns = max(columns, len(rows[i]))
	}
	x.b.WriteString("<div class=\"table\"><table>\n")
	headed := head.Row == richtext.HeaderRow && head.HTMLTable != richtext.HTMLCells && head.HTMLTable != richtext.HTMLMergedCells
	for i, row := range rows {
		tag := "td"
		switch {
		case i == 0 && headed:
			tag = "th"
			x.b.WriteString("<thead>\n")
		case i == 0 || i == 1 && headed:
			x.b.WriteString("<tbody>\n")
		}
		x.b.WriteString("<tr>")
		for k := 0; k < columns; {
			span := ps[i].Style.CellSpan(k, func(k int) bool { return k >= len(row) || len(row[k]) == 0 })
			align := ""
			aligned := head.Columns
			if head.HTMLTable != richtext.NotHTMLTable {
				aligned = ps[i].Style.Columns // each row has its own
			}
			if k < len(aligned) {
				switch aligned[k] {
				case 'l':
					align = ` style="text-align:left"`
				case 'c':
					align = ` style="text-align:center"`
				case 'r':
					align = ` style="text-align:right"`
				}
			}
			if span > 1 {
				align += ` colspan="` + strconv.Itoa(span) + `"`
			}
			x.b.WriteString("<" + tag + align + ">")
			if k < len(row) {
				x.within(func() { x.runs(row[k]) })
			}
			x.b.WriteString("</" + tag + ">")
			k += span
		}
		x.b.WriteString("</tr>\n")
		if i == 0 && headed {
			x.b.WriteString("</thead>\n")
		}
	}
	if len(rows) > 1 || !headed {
		x.b.WriteString("</tbody>\n")
	}
	x.b.WriteString("</table></div>\n")
}

// cellRuns parts the runs of a row at its tabs.
func cellRuns(runs []richtext.Run) [][]richtext.Run {
	cells := [][]richtext.Run{nil}
	for _, r := range runs {
		for i, part := range strings.Split(r.Text, string(richtext.CellSeparator)) {
			if i > 0 {
				cells = append(cells, nil)
			}
			if part != "" {
				cells[len(cells)-1] = append(cells[len(cells)-1], richtext.Run{Text: part, Attributes: r.Attributes})
			}
		}
	}
	return cells
}

func (x *exporter) runs(runs []richtext.Run) {
	for i := 0; i < len(runs); {
		link := runs[i].Attributes.Link
		j := i + 1
		for j < len(runs) && runs[j].Attributes.Link == link {
			j++
		}
		write := func() {
			for _, r := range runs[i:j] {
				x.run(r)
			}
		}
		if address := x.link(link); address != "" && x.skip == "" {
			x.b.WriteString(`<a href="` + html.EscapeString(address) + `">`)
			x.within(write)
			x.b.WriteString("</a>")
		} else {
			write()
		}
		i = j
	}
}

func (x *exporter) run(r richtext.Run) {
	a := r.Attributes
	if at := a.Attachment; at != nil {
		if at.Kind == richtext.HTMLObject {
			x.html(at.Source, true)
			return
		}
		if x.skip != "" {
			return
		}
		switch at.Kind {
		case richtext.ImageObject:
			x.picture(at)
		case richtext.MathObject:
			x.b.WriteString(`<code class="math">`)
			x.text(at.Source)
			x.b.WriteString("</code>")
		case richtext.DisplayMathObject:
			x.b.WriteString(`<code class="math display">`)
			x.text(at.Source)
			x.b.WriteString("</code>")
		case richtext.EmojiObject:
			x.text(at.Name)
		case richtext.FootnoteReference:
			x.reference(at)
		case richtext.FootnoteDefinition:
			x.text("[" + at.Source + "] ")
		}
		return
	}
	if x.skip != "" {
		return
	}
	var css []string
	if family := a.Font; family != "" && !strings.ContainsFunc(family, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" ,-_", r)
	}) {
		css = append(css, "font-family:"+family)
	}
	if a.Size > 0 {
		css = append(css, "font-size:"+strconv.FormatFloat(float64(a.Size), 'g', 4, 32)+"px")
	}
	if a.Color.A > 0 {
		css = append(css, "color:"+exportColor(a.Color))
	}
	if a.Weight > 0 && a.Weight != 400 && a.Weight != 700 {
		css = append(css, "font-weight:"+strconv.Itoa(a.Weight))
	}
	var ends []string
	open := func(on bool, tag, attrs string) {
		if on {
			x.b.WriteString("<" + tag + attrs + ">")
			ends = append(ends, "</"+tag+">")
		}
	}
	open(css != nil, "span", ` style="`+strings.Join(css, ";")+`"`)
	open(a.Background.A > 0, "mark", ` style="background-color:`+exportColor(a.Background)+`"`)
	open(a.Weight == 700, "strong", "")
	open(a.Italic, "em", "")
	open(a.Underline, "u", "")
	open(a.Strikethrough, "del", "")
	open(a.Code, "code", "")
	open(a.Script == richtext.ScriptSuper, "sup", "")
	open(a.Script == richtext.ScriptSub, "sub", "")
	line := "<br>\n"
	if a.SoftBreak {
		line = "\n"
	}
	x.b.WriteString(strings.ReplaceAll(html.EscapeString(r.Text), string(richtext.LineSeparator), line))
	for _, end := range slices.Backward(ends) {
		x.b.WriteString(end)
	}
}

// link returns the address a link of the document gets in the page, "" for
// none.
func (x *exporter) link(link string) string {
	if name, ok := richtext.WikiTarget(link); ok {
		if heading, here := strings.CutPrefix(name, "#"); here {
			address, _ := x.anchor(heading)
			return address
		}
		if x.o.Page == nil {
			return ""
		}
		address, ok := x.o.Page(name)
		if !ok {
			return ""
		}
		link = address
	}
	address, kind := webAddress(link)
	switch kind {
	case addressWeb, addressOther:
		return address
	case addressRelative:
		if name, ok := strings.CutPrefix(address, "#"); ok {
			if heading, ok := x.anchor(name); ok {
				return heading
			}
			return address
		}
		if !x.o.Print {
			return address
		}
	}
	return ""
}

type addressKind uint8

const (
	addressRefused  addressKind = iota
	addressRelative             // to a file beside the page, or within it
	addressWeb
	addressOther // mail and phones
	addressImage // the picture itself
)

// webAddress returns s as a browser reads it, and what it is: an address of a
// scheme that is not known is refused, such as one that runs a script.
func webAddress(s string) (string, addressKind) {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if s == "" {
		return "", addressRefused
	}
	// Browsers take a backslash for a slash. From a file, "//host/x" is a
	// share of the network, not a page of the web.
	if strings.HasPrefix(strings.ReplaceAll(s[:min(2, len(s))], `\`, "/"), "//") {
		return "https://" + s[2:], addressWeb
	}
	i := strings.IndexAny(s, ":/?#\\")
	if i < 0 || s[i] != ':' {
		return s, addressRelative
	}
	switch strings.ToLower(s[:i]) {
	case "http", "https":
		return s, addressWeb
	case "mailto", "tel", "ftp":
		return s, addressOther
	case "data":
		if low := strings.ToLower(s); strings.HasPrefix(low, "data:image/") {
			return s, addressImage
		}
	}
	return "", addressRefused
}

// picture writes an image, or the player of a video or a sound.
func (x *exporter) picture(at *richtext.Attachment) {
	src, alt, width := at.URL, at.Name, at.Width
	if !at.Sized {
		width = 0
	}
	name, wiki := richtext.WikiTarget(src)
	if wiki {
		var size string
		name, size, _ = strings.Cut(name, "|")
		if w, err := strconv.Atoi(strings.TrimSpace(size)); err == nil && w > 0 && w < 10000 {
			width = float32(w)
		}
		if alt == "" {
			alt = name
		}
	}
	if at.HTML != "" {
		if player, _, ok := mediaTag(at.HTML); ok || src == "" {
			if x.o.Print {
				x.placeholder(at.Name, player)
			} else {
				x.html(at.HTML, true)
			}
			return
		}
		if x.o.Image == nil && !x.o.Print {
			x.html(at.HTML, true)
			return
		}
	}
	address, kind := webAddress(src)
	if kind == addressRelative && !wiki {
		if u, err := url.Parse(address); err == nil {
			name = u.Path
		}
	}
	video := false
	if wiki {
		address, kind = "", addressRefused
	} else if media, isVideo := mediaKind(address); media && kind != addressImage {
		video = isVideo
		if kind != addressRelative && kind != addressWeb || x.o.Print {
			x.placeholder(alt, address)
			return
		}
		x.player(video, address)
		return
	}
	if name != "" && (kind == addressRelative || wiki) && x.o.Image != nil {
		if data, ok := x.o.Image(name); ok {
			if uri := x.dataURI(data); uri != "" {
				address, kind = uri, addressImage
			}
		}
	}
	if kind == addressWeb && x.o.WebImage != nil {
		if data, ok := x.o.WebImage(address); ok {
			if uri := x.dataURI(data); uri != "" {
				address, kind = uri, addressImage
			}
		}
	}
	if src == "" {
		// A picture the document held itself.
		if bm, ok := at.Image.(*ui.Bitmap); ok {
			var data bytes.Buffer
			if img := bm.Image(); img != nil && png.Encode(&data, img) == nil {
				address, kind = dataURI(data.Bytes()), addressImage
			}
		}
	}
	if kind != addressImage && (x.o.Print || kind != addressRelative && kind != addressWeb) {
		x.placeholder(alt, address)
		return
	}
	x.b.WriteString(`<img src="` + html.EscapeString(address) + `" alt="` + html.EscapeString(alt) + `"`)
	if at.Title != "" {
		x.b.WriteString(` title="` + html.EscapeString(at.Title) + `"`)
	}
	switch {
	case width > 0:
		fmt.Fprintf(x.b, ` width="%d"`, int(width+0.5))
	case at.Sized && at.Height > 0:
		fmt.Fprintf(x.b, ` style="height:%dpx"`, int(at.Height+0.5))
	case at.Percent > 0:
		fmt.Fprintf(x.b, ` width="%.4g%%"`, at.Percent)
	case at.Zoom > 0:
		fmt.Fprintf(x.b, ` style="zoom:%.4g"`, at.Zoom)
	}
	x.b.WriteString(">")
}

func (x *exporter) player(video bool, address string) {
	tag := "audio"
	if video {
		tag = "video"
	}
	x.b.WriteString("<" + tag + ` controls preload="metadata" src="` + html.EscapeString(address) + `"></` + tag + ">")
}

// placeholder names a picture or a video the page does not have.
func (x *exporter) placeholder(name, address string) {
	if strings.TrimSpace(name) == "" {
		if u, err := url.Parse(address); err == nil && u.Path != "" {
			name = path.Base(u.Path)
		}
	}
	if strings.TrimSpace(name) == "" {
		return
	}
	x.b.WriteString(`<span class="missing">`)
	x.text(name)
	x.b.WriteString("</span>")
}

// dataURI returns a picture of a format browsers show as a data: address, or
// "" for anything else.
func dataURI(data []byte) string {
	kind := ""
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		kind = "png"
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		kind = "jpeg"
	case bytes.HasPrefix(data, []byte("GIF8")):
		kind = "gif"
	case bytes.HasPrefix(data, []byte("RIFF")) && len(data) > 12 && string(data[8:12]) == "WEBP":
		kind = "webp"
	case len(data) > 12 && string(data[4:12]) == "ftypavif":
		kind = "avif"
	case bytes.HasPrefix(data, []byte("BM")):
		kind = "bmp"
	case bytes.Contains(data[:min(len(data), 1024)], []byte("<svg")):
		// An <img> runs no script of its picture.
		kind = "svg+xml"
	default:
		return ""
	}
	return "data:image/" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// exportLanguage returns tag when it is one, or else the language of text's
// script when its characters are drawn as the language has them.
func exportLanguage(tag, text string) string {
	if tag != "" {
		if len(tag) < 40 && strings.Trim(tag, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-") == "" {
			return tag
		}
		return ""
	}
	han := false
	for _, r := range text {
		switch {
		case r < 0x1100:
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			return "ja"
		case unicode.Is(unicode.Hangul, r):
			return "ko"
		case unicode.Is(unicode.Han, r):
			han = true
		}
	}
	if han {
		return "zh"
	}
	return ""
}

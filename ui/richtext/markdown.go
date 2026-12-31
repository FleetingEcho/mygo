package richtext

import (
	"github.com/egoist/mygo/style"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Markdown returns t as CommonMark with GitHub's extensions: headings,
// lists and task lists, quotations, fenced blocks of code, **bold**,
// *italic*, ~~strikethrough~~, `code`, links and images; underlines are
// HTML's <u>, which Markdown keeps. Body paragraphs are apart by a blank
// line, so that they stay paragraphs. An aligned or justified paragraph or
// heading is written as HTML, <p align="center">; the alignment of lists,
// fonts and colors have no Markdown and are left out.
func (t Text) Markdown() string { return t.markdown(false) }

// markdown writes t as Markdown. With emptyParagraphs, an empty plain
// paragraph is written <p></p>, which reads back as itself: Markdown has no
// other spelling for it, as blank lines only separate. The live source uses it
// so that a visual Enter keeps both panes in step.
func (t Text) markdown(emptyParagraphs bool) string {
	var b strings.Builder
	paras := t.collectParagraphs()
	// open has the latest item of each list open, from the outside in, in
	// the quotation listQuote.
	var open []listLevel
	listQuote := ""
	prevList, prevEmpty := false, false
	// note is whether the paragraphs indented without a list are a
	// footnote's, which its definition started.
	note := false
	for i := 0; i < len(paras); i++ {
		p := paras[i]
		st := p.Style
		quote := ""
		if st.Quote {
			quote = strings.Repeat("> ", st.quoteDepth())
		}
		under := ""
		block := st.CodeBlock || st.Row != NoRow || len(quote) > len(listQuote)
		// inAlert is whether it goes on with the alert before it.
		inAlert := false
		if st.Callout != "" {
			_, starts := quoteBase(i, func(k int) ParagraphStyle { return paras[k].Style })
			inAlert = !starts
		}
		if startsNote(p) {
			note = true
		} else if st.Indent == 0 && st.List == NoList {
			note = false
		}
		if st.List == NoList {
			// Indented under an item, at the column of its text, which
			// keeps it in the item, a quotation in it too; not under one,
			// not at all: four spaces would make it code.
			k := 0
			if strings.HasPrefix(quote, listQuote) {
				k = itemsAbove(open, st.Indent)
			}
			if k > 0 && k == len(open) && prevList && prevEmpty && !block {
				// The blank line before it ends an empty item, which holds
				// no text under it.
				k--
			}
			open = open[:k]
			if k > 0 {
				under = strings.Repeat(" ", open[k-1].col)
			}
		}
		if under == "" && note && st.List == NoList && st.Indent > 0 {
			// A footnote's paragraphs after its first.
			quote = strings.Repeat("    ", st.Indent) + quote
		}
		// nested is set for an item in another.
		nested := st.List != NoList && quote == listQuote && itemsAbove(open, st.Indent) > 0
		switch {
		case inAlert && under == "" && !(st.List != NoList && prevList):
			// A quoted blank line keeps the following paragraph in this
			// alert; an unquoted one would start a new ordinary quotation.
			b.WriteString("\n" + strings.TrimRight(quote, " ") + "\n")
		case i > 0 && under != "" && block && prevList && prevEmpty:
			// An item that starts with code, a table or a quotation: a blank
			// line would end the empty item before it.
			b.WriteByte('\n')
		case (under != "" || nested && !prevList) && listQuote != "":
			// The line between goes on with the item's quotation, which a
			// blank line would end, and the item with it.
			b.WriteString("\n" + strings.TrimRight(listQuote, " ") + "\n")
		case nested && prevList && !prevEmpty && len(p.Runs) == 0 && itemsAbove(open, st.Indent) == len(open):
			// An empty item can't start a list right after the text of the
			// item it is in, which would take its marker, - as the underline
			// of a heading.
			b.WriteString("\n" + strings.TrimRight(quote, " ") + "\n")
		case i > 0 && !(st.List != NoList && prevList):
			b.WriteString("\n\n")
		case i > 0:
			b.WriteByte('\n')
		}
		// An empty task has its check box for text.
		prevList, prevEmpty = st.List != NoList, len(p.Runs) == 0 && st.List != Tasks
		if under != "" {
			quote = listQuote + under + quote[len(listQuote):]
		}
		if st.Callout != "" && !inAlert {
			b.WriteString(quote + "[!" + st.Callout + "]\n")
		}
		switch {
		case writtenAsHTML(p) && (len(p.Runs) > 0 || emptyParagraphs):
			b.WriteString(quote)
			writeHTMLParagraph(&b, p)
			continue
		case st.Rule:
			rule := "---"
			if i == 0 && hasRuleAfter(paras) {
				// Two --- lines would read as front matter.
				rule = "***"
			}
			b.WriteString(quote + rule)
			continue
		case st.Row != NoRow:
			end := tableEnd(paras, i)
			// quote holds the item's column when it is under one.
			if st.HTMLTable != NotHTMLTable {
				writeHTMLTable(&b, paras[i:end], quote)
			} else {
				writeMarkdownTable(&b, paras[i:end], quote)
			}
			i = end - 1
			prevList = false
			continue
		case st.CodeBlock:
			if st.Verbatim != NoVerbatim {
				end := codeEnd(paras, i)
				if writeVerbatim(&b, paras[i:end], quote, i == 0 && under == "") {
					i = end - 1
					continue
				}
			}
			// Backticks fence the block, tildes when its info string has
			// one, which a fence of backticks can't.
			info := codeInfo(st.CodeInfo)
			fence := "```"
			if strings.Contains(info, "`") {
				fence = "~~~"
			}
			// One pass over the block for its longest run of the
			// fence character: the fence is one longer, as codeSpan
			// fences a span. Rescanning per added backtick made
			// exporting a block quadratic in its longest run.
			longest, run := 0, 0
			for k := i; k < len(paras) && sameCodeBlock(st, paras[k].Style); k++ {
				for _, r := range plainOf(paras[k]) {
					if r == rune(fence[0]) {
						run++
						longest = max(longest, run)
					} else {
						run = 0
					}
				}
				run = 0
			}
			fence = strings.Repeat(fence[:1], max(3, longest+1))
			if strings.HasPrefix(info, fence[:1]) {
				// Not a longer fence.
				info = " " + info
			}
			b.WriteString(quote + fence + info + "\n")
			for ; i < len(paras) && sameCodeBlock(paras[i].Style, st); i++ {
				b.WriteString(quote + plainOf(paras[i]) + "\n")
			}
			i--
			b.WriteString(quote + fence)
			continue
		case st.List != NoList:
			if quote != listQuote {
				open, listQuote = open[:0], quote
			}
			// Nested in the item above it, however much deeper it is: four
			// spaces more would make it code, or text of that item.
			k := itemsAbove(open, st.Indent)
			indent, n := 4*k, 0
			if k > 0 {
				indent = max(indent, open[k-1].col)
			}
			if k < len(open) {
				n = open[k].n
			}
			b.WriteString(quote + strings.Repeat(" ", indent))
			col := indent + 2 // "- ", whose [ ] of a task is text
			switch st.List {
			case Numbers:
				if n++; n == 1 && st.Start > 1 {
					n = st.Start
				}
				s := strconv.Itoa(n)
				b.WriteString(s + ". ")
				col += len(s)
			case Tasks:
				if st.Checked {
					b.WriteString("- [x] ")
				} else {
					b.WriteString("- [ ] ")
				}
				n = 0
			default:
				b.WriteString("- ")
				n = 0
			}
			open = append(open[:k], listLevel{level: st.Indent, n: n, col: col})
			if st.Heading > 0 {
				b.WriteString(strings.Repeat("#", min(st.Heading, 6)) + " ")
			}
		case st.Heading > 0:
			b.WriteString(quote + strings.Repeat("#", min(st.Heading, 6)) + " ")
		default:
			b.WriteString(quote)
			if emptyParagraphs && len(paras) > 1 && len(p.Runs) == 0 {
				b.WriteString("<p></p>")
				continue
			}
		}
		if st.Heading > 0 {
			// A heading's closing #s are not its text: escape them, unless
			// a backslash already does, as before a heading of #s alone.
			var h strings.Builder
			writeMarkdownRuns(&h, p.Runs)
			// A heading is one line: a hard break in it is <br>.
			// The text of a heading has no block start to escape: "17. Setup".
			// A line break the paragraph had before it was a heading, soft or
			// hard, is <br>: a space would not read back as the text.
			s := strings.ReplaceAll(strings.ReplaceAll(withoutBlockEscape(h.String()), "\\\n", "<br>"), "\n", "<br>")
			if k := len(strings.TrimRight(s, "#")); k < len(s) && (k-len(strings.TrimRight(s[:k], "\\")))%2 == 0 {
				s = s[:k] + "\\" + s[k:]
			}
			from := b.Len()
			b.WriteString(s)
			if emptyParagraphs {
				spellEdgeSpaces(&b, from)
			}
			continue
		}
		from := b.Len()
		runs := p.Runs
		// A footnote with no text yet ends at its colon: the space after it,
		// spelled out as the text's, would not read back.
		emptyNote := startsNote(p) && strings.Trim(plainOf(p), " "+string(ObjectReplacement)) == ""
		if st.List == NoList && st.Row == NoRow {
			runs = standing(runs)
		}
		if hasBreak(runs) {
			// The lines after the first go on the paragraph's own indent.
			next := quote
			if st.List != NoList {
				next += strings.Repeat(" ", open[len(open)-1].col)
			} else if startsNote(p) {
				next += "    "
			}
			var w strings.Builder
			writeMarkdownRuns(&w, runs)
			b.WriteString(strings.ReplaceAll(w.String(), "\n", "\n"+next))
		} else {
			writeMarkdownRuns(&b, runs)
		}
		if emptyParagraphs && !emptyNote {
			spellEdgeSpaces(&b, from)
		}
	}
	return b.String()
}

// listLevel is an item of a list Markdown is writing: its level, its number
// if it has one, and the column where its text starts.
type listLevel struct{ level, n, col int }

// itemsAbove returns how many of the items open a paragraph indented by
// indent is in: those of the levels above it.
func itemsAbove(open []listLevel, indent int) int {
	k := len(open)
	for k > 0 && open[k-1].level >= indent {
		k--
	}
	return k
}

// codeInfo returns a block of code's info string as its opening fence
// takes it, on its line, its backslashes and entities escaped, which
// Markdown reads in it.
var codeInfoReplacer = strings.NewReplacer("\r", " ", "\n", " ")

func codeInfo(s string) string {
	if strings.ContainsAny(s, "\r\n") {
		s = codeInfoReplacer.Replace(s)
	}
	s = strings.Trim(s, " \t")
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s) && isASCIIPunct(s[i+1]):
			b.WriteByte('\\')
		case c == '&' && i+1 < len(s) && (s[i+1] == '#' || isASCIILetter(s[i+1])):
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isASCIIPunct(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}

func isASCIILetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// sameCodeBlock reports whether paragraphs of styles a and b, next to
// each other, are in one block of code: both code, of one info string and
// spelling, at the same depth of quotation and indentation.
func sameCodeBlock(a, b ParagraphStyle) bool {
	return a.CodeBlock && b.CodeBlock && a.CodeInfo == b.CodeInfo && a.Verbatim == b.Verbatim && a.CodeAlternate == b.CodeAlternate &&
		sameDepth(a, b)
}

// codeEnd returns where the block of code starting at paragraph i ends.
func codeEnd(paras []Paragraph, i int) int {
	end := i + 1
	for end < len(paras) && sameCodeBlock(paras[end].Style, paras[i].Style) {
		end++
	}
	return end
}

func hasRuleAfter(paras []Paragraph) bool {
	for _, p := range paras[1:] {
		if p.Style.Rule && !p.Style.Quote {
			return true
		}
	}
	return false
}

// writeVerbatim writes the lines of a block that is the document's own source
// as they are, each after prefix, and reports whether they read back so. Front
// matter is only that at the start of the document. When it can't, the caller
// writes them as fenced code, which keeps their text.
func writeVerbatim(b *strings.Builder, paras []Paragraph, prefix string, atStart bool) bool {
	lines := make([]string, len(paras))
	for i, p := range paras {
		lines[i] = plainOf(p)
	}
	source := strings.Join(lines, "\n")
	switch kind := paras[0].Style.Verbatim; kind {
	case YAMLFrontMatter, TOMLFrontMatter:
		fence := "---"
		if kind == TOMLFrontMatter {
			fence = "+++"
		}
		if !atStart || prefix != "" {
			return false
		}
		for _, line := range lines {
			if strings.TrimRight(line, " \t") == fence {
				return false
			}
		}
		if source != "" {
			source += "\n"
		}
		b.WriteString(fence + "\n" + source + fence)
		return true
	case MDXSource:
		var back []string
		for _, p := range readMarkdown(source, MarkdownOptions{Extensions: true, MDX: true}).Paragraphs() {
			if p.Style.Verbatim != MDXSource || p.Style.Quote || p.Style.Indent != 0 {
				return false
			}
			back = append(back, plainOf(p))
		}
		if strings.Join(back, "\n") != source {
			return false
		}
		for i, line := range lines {
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(prefix + line)
		}
		return true
	default:
		var back []string
		for _, p := range readMarkdown(source, MarkdownOptions{Extensions: true}).Paragraphs() {
			if p.Style.Verbatim != RawHTML || p.Style.Quote || p.Style.Indent != 0 {
				return false
			}
			back = append(back, plainOf(p))
		}
		// Blocks apart by blank lines read as blocks next to each other.
		if strings.Join(back, "\n") != source {
			return false
		}
		for i, line := range lines {
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(prefix + line)
		}
		return true
	}
}

func hasBreak(runs []Run) bool {
	for _, r := range runs {
		if strings.ContainsRune(r.Text, CellLineBreak) {
			return true
		}
	}
	return false
}

// splitBreaks gives each line separator of runs a run of its own.
func splitBreaks(runs []Run) []Run {
	if !hasBreak(runs) {
		return runs
	}
	var out []Run
	for _, r := range runs {
		for k, part := range strings.Split(r.Text, string(CellLineBreak)) {
			piece := r
			if k > 0 {
				piece.Text = string(CellLineBreak)
				out = append(out, piece)
			}
			if part != "" {
				piece.Text = part
				out = append(out, piece)
			}
		}
	}
	return out
}

// writeBreaks writes the line separators left in s, the Markdown of runs: a
// soft break ends the line, and a hard one ends it with a backslash. Where
// Markdown has no such break, beside an empty line or before a tag that would
// start a block of HTML, it is <br>.
func writeBreaks(s string, runs []Run) string {
	var soft []bool
	for _, r := range runs {
		for _, c := range r.Text {
			if c == CellLineBreak {
				soft = append(soft, r.Attributes.SoftBreak)
			}
		}
	}
	lines := strings.Split(s, string(CellLineBreak))
	if len(lines) != len(soft)+1 {
		return s
	}
	var b strings.Builder
	b.WriteString(lines[0])
	for i, line := range lines[1:] {
		switch {
		case strings.TrimSpace(line) == "" || strings.TrimSpace(lines[i]) == "" || startsHTMLBlock(line):
			b.WriteString("<br>")
		case soft[i]:
			b.WriteString("\n")
		default:
			b.WriteString("\\\n")
		}
		b.WriteString(line)
	}
	return b.String()
}

// startsHTMLBlock reports whether line, after a line of text, would end its
// paragraph with a block of HTML.
func startsHTMLBlock(line string) bool {
	if !strings.HasPrefix(line, "<") {
		return false
	}
	n := 0
	for range readMarkdown("x\n"+line, MarkdownOptions{}).Paragraphs() {
		n++
	}
	return n > 1
}

// mathMarkdown writes the math object that is run i. Between single dollars, a
// letter or a digit right after it would make it text, as in $HOME/$USER.
func mathMarkdown(runs []Run, i int) string {
	s := runs[i].Attributes.Attachment.markdown()
	if i+1 < len(runs) && !strings.HasPrefix(s, "$$") {
		if next := runs[i+1]; next.Text != "" && isASCIIAlnum(next.Text[0]) && len(marksOf(next.Attributes)) == 0 {
			return "$" + s + "$"
		}
	}
	return s
}

// escapeTextDollars escapes the dollar signs of s, the Markdown of runs, but
// those that math objects and code spans are written with.
func escapeTextDollars(s string, runs []Run) string {
	var keep []string
	for i, r := range runs {
		if a := r.Attributes.Attachment; a != nil && a.Kind == MathObject {
			keep = append(keep, mathMarkdown(runs, i))
		} else if a != nil && a.Kind == DisplayMathObject {
			keep = append(keep, "$$"+strings.ReplaceAll(a.Source, "\n", " ")+"$$")
		} else if r.Attributes.Code {
			keep = append(keep, codeSpan(strings.TrimSpace(r.Text)))
		}
	}
	var b strings.Builder
	for len(s) > 0 {
		if len(keep) > 0 && strings.HasPrefix(s, keep[0]) {
			b.WriteString(keep[0])
			s, keep = s[len(keep[0]):], keep[1:]
			continue
		}
		if s[0] == '$' {
			b.WriteByte('\\')
		}
		b.WriteByte(s[0])
		s = s[1:]
	}
	return b.String()
}

// startsNote reports whether p defines a footnote.
func startsNote(p Paragraph) bool {
	if len(p.Runs) == 0 {
		return false
	}
	a := p.Runs[0].Attributes.Attachment
	return a != nil && a.Kind == FootnoteDefinition
}

// plainOf returns the text of a paragraph.
func plainOf(p Paragraph) string {
	var b strings.Builder
	for _, r := range p.Runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

// mark is a Markdown mark around runs: a link (by its URL), bold, italic,
// strikethrough, underline, highlight, superscript or subscript, from the
// outside in. Code is a span of each run, fenced as its backticks need.
type mark struct {
	kind byte   // 'a', 'b', 'i', 's', 'u', 'h', 'c', 'x', 'y'
	url  string // a link's URL, a highlight's or a text color's CSS color
}

func highlightOf(a Attributes) mark {
	m := mark{kind: 'h'}
	if a.Background != highlightColor {
		m.url = cssColor(a.Background)
	}
	return m
}

func marksOf(a Attributes) []mark {
	var m []mark
	if a.Link != "" {
		m = append(m, mark{kind: 'a', url: a.Link})
	}
	if a.Bold() {
		m = append(m, mark{kind: 'b'})
	}
	if a.Italic {
		m = append(m, mark{kind: 'i'})
	}
	if a.Strikethrough {
		m = append(m, mark{kind: 's'})
	}
	if a.Underline {
		m = append(m, mark{kind: 'u'})
	}
	if a.Background.A > 0 {
		m = append(m, highlightOf(a))
	}
	if a.Color.A > 0 {
		// Markdown has no color: HTML's span keeps it, as Notion's export.
		m = append(m, mark{kind: 'c', url: cssColor(a.Color)})
	}
	switch a.Script {
	case ScriptSuper:
		m = append(m, mark{kind: 'x'})
	case ScriptSub:
		m = append(m, mark{kind: 'y'})
	}
	return m
}

// open returns the mark's opening, as HTML when html: what Markdown
// cannot open or close where it is, as bold "foo." before "bar".
func (m mark) open(html bool) string {
	switch m.kind {
	case 'a':
		return "["
	case 'b':
		if html {
			return "<strong>"
		}
		return "**"
	case 'i':
		if html {
			return "<em>"
		}
		return "*"
	case 's':
		if html {
			return "<del>"
		}
		return "~~"
	case 'u':
		return "<u>"
	case 'h':
		if m.url != "" {
			return `<mark style="background-color:` + m.url + `">`
		}
		return "<mark>"
	case 'c':
		return `<span style="color:` + m.url + `">`
	case 'x':
		return "<sup>"
	case 'y':
		return "<sub>"
	}
	return ""
}

func (m mark) close(html bool) string {
	switch m.kind {
	case 'a':
		return "](" + markdownURL(m.url) + ")"
	case 'u':
		return "</u>"
	case 'h':
		return "</mark>"
	case 'c':
		return "</span>"
	case 'x':
		return "</sup>"
	case 'y':
		return "</sub>"
	}
	if html {
		return "</" + m.open(true)[1:]
	}
	return m.open(false)
}

// writeMarkdownRuns writes runs with their marks, opening and closing
// them as they change, whitespace outside them so that they flank words
// as CommonMark wants. Where a delimiter cannot open or close (bold
// "foo." right before "bar" is not **foo.**bar), its mark is written as
// HTML, which Markdown keeps: the runs written are read back to check,
// and those still read otherwise are written in HTML whole. What would
// start a block at the start of the paragraph is escaped, as the text
// of an item or a heading too.
func writeMarkdownRuns(b *strings.Builder, runs []Run) {
	runs = displaced(joinImageLine(runs))
	if mathDollars(runs) {
		// Text that would read as math keeps its dollar signs escaped.
		var w strings.Builder
		writeMarkedRuns(&w, runs)
		b.WriteString(escapeTextDollars(w.String(), runs))
		return
	}
	writeMarkedRuns(b, runs)
}

func writeMarkedRuns(b *strings.Builder, runs []Run) {
	render := func(html map[delimKey]bool) (string, []delim) {
		s, delims := renderRuns(splitBreaks(runs), html)
		return s, delims
	}
	s, delims := render(nil)
	if len(delims) > 0 && !readsAs(writeBreaks(s, runs), runs) {
		html := map[delimKey]bool{}
		for _, d := range delims {
			if !d.flanks(s) {
				html[d.key] = true
			}
		}
		if len(html) > 0 {
			s2, _ := render(html)
			if s2 = writeBreaks(s2, runs); readsAs(s2, runs) {
				b.WriteString(s2)
				return
			}
		}
		for _, d := range delims {
			html[d.key] = true
		}
		s, _ = render(html)
	}
	s = writeBreaks(s, runs)
	if strings.Contains(s, `\~`) {
		// A tilde that opens no strikethrough, as in H~2~O, stays as it is.
		if plain := strings.ReplaceAll(s, `\~`, "~"); readsAs(plain, runs) {
			s = plain
		}
	}
	b.WriteString(s)
}

// delimKey names a mark written in Markdown: the run it opens at and its
// kind.
type delimKey struct {
	run  int
	kind byte
}

// delim is where a mark's delimiters are in what renderRuns wrote.
type delim struct {
	key                 delimKey
	char                byte
	open, close, length int
}

// flanks reports whether the delimiters can open and close where they
// are, as CommonMark's rules of flanking say, the runs of the same
// character around them taken together.
func (d delim) flanks(s string) bool {
	return canFlank(s, d.open, d.length, d.char, true) && canFlank(s, d.close, d.length, d.char, false)
}

func canFlank(s string, at, n int, c byte, left bool) bool {
	from, to := at, at+n
	for from > 0 && s[from-1] == c {
		from--
	}
	for to < len(s) && s[to] == c {
		to++
	}
	before, after := ' ', ' '
	if from > 0 {
		before, _ = utf8.DecodeLastRuneInString(s[:from])
	}
	if to < len(s) {
		after, _ = utf8.DecodeRuneInString(s[to:])
	}
	if !left {
		before, after = after, before
	}
	// Left-flanking: not before whitespace, and not before punctuation
	// unless after whitespace or punctuation; right-flanking mirrored.
	return !unicode.IsSpace(after) && (!isMarkdownPunct(after) || unicode.IsSpace(before) || isMarkdownPunct(before))
}

func isMarkdownPunct(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }

// renderRuns writes runs, the marks of html in HTML, and returns where
// the delimiters of the others are.
func renderRuns(runs []Run, html map[delimKey]bool) (string, []delim) {
	var b strings.Builder
	type opened struct {
		mark
		key delimKey
		at  int
	}
	var open []opened
	var delims []delim
	pending := ""
	first := true
	closeTo := func(n int) {
		for len(open) > n {
			o := open[len(open)-1]
			h := html[o.key]
			if c := o.close(h); !h && (o.kind == 'b' || o.kind == 'i' || o.kind == 's') {
				delims = append(delims, delim{key: o.key, char: c[0], open: o.at, close: b.Len(), length: len(c)})
			}
			b.WriteString(o.close(h))
			open = open[:len(open)-1]
		}
	}
	for i, r := range runs {
		emoji := r.Attributes.Attachment != nil && r.Attributes.Attachment.Kind == EmojiObject
		if at := r.Attributes.Attachment; at != nil && !emoji {
			closeTo(0)
			b.WriteString(pending)
			pending = ""
			if at.Kind != ImageObject {
				spelled := at.markdown()
				if r.Attributes.Tag == displacedTag {
					spelled = at.inlineHTML()
				}
				if at.Kind == MathObject {
					spelled = mathMarkdown(runs, i)
				}
				if at.Kind == DisplayMathObject && r.Attributes.Tag != standingTag {
					// Not alone in a plain paragraph: within its line.
					spelled = "$$" + strings.ReplaceAll(at.Source, "\n", " ") + "$$"
				}
				b.WriteString(spelled)
				first = false
				continue
			}
			link := safeLink(r.Attributes.Link)
			writeMarkdownImage(&b, at, link)
			first = false
			continue
		}
		core := strings.TrimFunc(r.Text, unicode.IsSpace)
		lead, trail := "", ""
		switch {
		case r.Attributes.Code && r.Text != "":
			// A code span keeps its spaces, at its ends too, and one of
			// spaces alone.
			core = r.Text
		case core == "":
			if r.Text == string(CellLineBreak) {
				// Spaces before a break would make it another, or be lost;
				// what follows starts a line.
				pending = edgeSpaceSpeller.Replace(pending)
				first = true
			}
			pending += r.Text
			continue
		default:
			lead = r.Text[:strings.Index(r.Text, core)]
			trail = r.Text[len(lead)+len(core):]
		}
		want := marksOf(r.Attributes)
		page := ""
		if (i == 0 || runs[i-1].Attributes.Link != r.Attributes.Link) && (i+1 == len(runs) || runs[i+1].Attributes.Link != r.Attributes.Link) {
			// The whole of a link to a page: its brackets are its mark.
			if page = wikiMarkdown(r); page != "" {
				want = want[1:]
			}
		}
		k := 0
		for k < len(open) && k < len(want) && open[k].mark == want[k] {
			k++
		}
		closeTo(k)
		if first {
			// Spaces at the start would make a block of code.
			at := strings.LastIndex(pending, string(CellLineBreak))
			if at >= 0 {
				at += len(string(CellLineBreak))
			} else {
				at = 0
			}
			lead = edgeSpaceSpeller.Replace(pending[at:] + lead)
			pending = pending[:at]
		}
		b.WriteString(pending + lead)
		for _, m := range want[k:] {
			key := delimKey{i, m.kind}
			open = append(open, opened{m, key, b.Len()})
			b.WriteString(m.open(html[key]))
		}
		if page != "" {
			b.WriteString(page)
		} else if emoji {
			// Text to the marks around it, unlike other objects.
			b.WriteString(strings.Repeat(r.Attributes.Attachment.markdown(), strings.Count(core, string(ObjectReplacement))))
		} else if r.Attributes.Code {
			b.WriteString(codeSpan(core))
		} else {
			s := escapeMarkdown(core)
			if r.Attributes.Link == "" {
				s = escapeURLSchemes(s)
			}
			if first {
				s = escapeBlockStart(s)
			}
			if strings.HasSuffix(s, "!") {
				// Not an image with a link after it.
				s = s[:len(s)-1] + "\\!"
			}
			b.WriteString(s)
		}
		first = false
		pending = trail
	}
	closeTo(0)
	b.WriteString(pending)
	return b.String(), delims
}

// The replacers are built once: building one costs more than a paragraph's
// export, and a document's export builds one per paragraph.
var (
	edgeSpaceSpeller = strings.NewReplacer(" ", "&#32;", "\t", "&#9;")
	angleEscaper     = strings.NewReplacer("<", "%3C", ">", "%3E")
)

// readsAs reports whether s reads back as runs, as far as Markdown keeps
// them: their text, and the marks of all but whitespace.
func readsAs(s string, runs []Run) bool {
	var got []Run
	breaks := hasBreak(runs)
	for _, p := range readMarkdown(s, MarkdownOptions{Extensions: breaks || hasObjects(runs), PreserveSoftBreaks: breaks, Emoji: emojiOf(runs)}).Paragraphs() {
		if got != nil {
			return false
		}
		got = append(p.Runs, Run{})[:len(p.Runs)]
	}
	return sameMarkRuns(got, runs)
}

// runMarks are the marks of a character that Markdown keeps.
type runMarks struct {
	bold, italic, strike, under, code bool
	script                            Script
	background, color                 style.Color
	link, atName, atURL               string
	atKind                            ObjectKind
	atSource                          string
	soft                              bool // a line separator's
}

// markScanner walks the runes of runs and the marks Markdown keeps for
// each, skipping trailing spaces and tabs outside code.
type markScanner struct {
	runs []Run
	ri   int
	bi   int
	rem  int
	cur  runMarks
}

// newMarkScanner counts the bytes of runs, less the trailing spaces and
// tabs outside code that Markdown does not keep.
func newMarkScanner(runs []Run) markScanner {
	rem := 0
	for _, r := range runs {
		rem += len(r.Text)
	}
	for i := len(runs) - 1; i >= 0; i-- {
		text := runs[i].Text
		if text == "" {
			continue
		}
		if runs[i].Attributes.Code {
			break
		}
		j := len(text)
		for j > 0 && (text[j-1] == ' ' || text[j-1] == '\t') {
			j--
			rem--
		}
		if j > 0 {
			break
		}
	}
	return markScanner{runs: runs, rem: rem}
}

// next returns the next rune and its effective Markdown marks, or false at
// the end of the scanned prefix.
func (s *markScanner) next() (rune, runMarks, bool) {
	for s.rem > 0 && s.ri < len(s.runs) {
		r := &s.runs[s.ri]
		if s.bi >= len(r.Text) {
			s.ri++
			s.bi = 0
			continue
		}
		if s.bi == 0 {
			a := r.Attributes
			s.cur = runMarks{bold: a.Bold(), italic: a.Italic, strike: a.Strikethrough, under: a.Underline, code: a.Code, script: a.Script, background: a.Background, color: a.Color, link: a.Link}
			if a.Attachment != nil {
				// A formula or a picture is written outside the marks of the
				// text around it, which show nothing on it.
				if a.Attachment.Kind != EmojiObject {
					s.cur = runMarks{link: a.Link}
				}
				s.cur.atName, s.cur.atURL = a.Attachment.Name, a.Attachment.URL
				s.cur.atKind, s.cur.atSource = a.Attachment.Kind, a.Attachment.Source
			}
		}
		c, size := utf8.DecodeRuneInString(r.Text[s.bi:])
		s.bi += size
		s.rem -= size
		m := s.cur
		if unicode.IsSpace(c) && !m.code {
			m = runMarks{soft: c == CellLineBreak && r.Attributes.SoftBreak}
		}
		return c, m, true
	}
	return 0, runMarks{}, false
}

// sameMarkRuns reports whether a and b have the same runes and Markdown
// marks, without allocating per-rune slices.
func sameMarkRuns(a, b []Run) bool {
	sa, sb := newMarkScanner(a), newMarkScanner(b)
	for {
		ca, ma, oka := sa.next()
		cb, mb, okb := sb.next()
		if oka != okb {
			return false
		}
		if !oka {
			return true
		}
		if ca != cb || ma != mb {
			return false
		}
	}
}

// codeSpan returns s as a code span, fenced by more backticks than any
// run of them in it.
func codeSpan(s string) string {
	longest, n := 0, 0
	for _, r := range s {
		if r == '`' {
			n++
			longest = max(longest, n)
		} else {
			n = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	// A space on each side, which Markdown takes off: beside a backtick,
	// and around a span that has its own on both sides, but for one of
	// spaces alone, which it keeps.
	spaced := strings.HasPrefix(s, " ") && strings.HasSuffix(s, " ") && strings.Trim(s, " ") != ""
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") || spaced {
		s = " " + s + " "
	}
	return fence + s + fence
}

func isWordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

// isEntityStart reports whether rest, the text after an "&", starts like an
// entity's name or number and a ";".
func isEntityStart(rest string) bool {
	i := 0
	if i < len(rest) && rest[i] == '#' {
		i++
	}
	n := i
	for i < len(rest) && (rest[i] >= '0' && rest[i] <= '9' || rest[i] >= 'a' && rest[i] <= 'z' || rest[i] >= 'A' && rest[i] <= 'Z') {
		i++
	}
	if i == n {
		return false
	}
	return i < len(rest) && rest[i] == ';'
}

// isTagStart reports whether c, after "<", can start an HTML tag, a closing
// tag, a comment, a declaration or an instruction.
func isTagStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '/' || c == '!' || c == '?'
}

// GFM autolinks consume backslashes literally. Escape the scheme of a
// plain URL if an escape in the same word would become part of the link.
func escapeURLSchemes(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	start := 0
	for i := 0; i < len(s); {
		end := strings.IndexAny(s[i:], " \t\r\n")
		if end < 0 {
			end = len(s) - i
		}
		word := s[i : i+end]
		last := strings.LastIndexByte(word, '\\')
		for j := range last {
			switch {
			case strings.HasPrefix(word[j:], "://"):
				if !hasURLScheme(word[:j]) {
					continue
				}
			case word[j] == '.' && strings.HasSuffix(word[:j], "www"):
			default:
				continue
			}
			b.WriteString(s[start : i+j])
			b.WriteByte('\\')
			start = i + j
		}
		i += end + 1
	}
	if start == 0 {
		return s
	}
	b.WriteString(s[start:])
	return b.String()
}

func hasURLScheme(prefix string) bool {
	for _, scheme := range []string{"http", "https", "ftp"} {
		if len(prefix) >= len(scheme) && strings.EqualFold(prefix[len(prefix)-len(scheme):], scheme) {
			return true
		}
	}
	return false
}

// escapeMarkdown escapes what Markdown would read as marks.
func escapeMarkdown(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch r {
		case '<':
			// Only a tag, a comment or a declaration starts with "<" and one of
			// these. "x < 100" is text, written as the author wrote it. At the
			// end of s the next run may continue it: escaped.
			if i+1 >= len(s) || isTagStart(s[i+1]) {
				b.WriteByte('\\')
			}
		case '\\', '*', '`', '[', ']', '~':
			b.WriteByte('\\')
		case '_':
			// Between letters or digits it opens no emphasis, as in
			// snake_case.
			before, _ := utf8.DecodeLastRuneInString(s[:i])
			after, _ := utf8.DecodeRuneInString(s[i+1:])
			if !isWordRune(before) || !isWordRune(after) {
				b.WriteByte('\\')
			}
		case '&':
			// Only an entity, as &amp; or &#38;, is read as one: "R&D" and
			// "&T" are text.
			if isEntityStart(s[i+1:]) {
				b.WriteByte('\\')
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}

// escapeBlockStart escapes the start of a body paragraph that Markdown
// would read as a heading, a list, a quotation or a rule. Only what it would
// read so: "1.3 Setup" and "#tag" are text, and are written as they are, as
// the author wrote them. A marker at the end of s may be followed by the next
// run's text, which could be a space: it is escaped.
func escapeBlockStart(s string) string {
	// blank reports whether s is at its end or at a space or a tab.
	blank := func(i int) bool { return i >= len(s) || s[i] == ' ' || s[i] == '\t' }
	// only reports whether s from i is made of c and spaces alone.
	only := func(i int, c byte) bool {
		for ; i < len(s); i++ {
			if s[i] != c && s[i] != ' ' && s[i] != '\t' {
				return false
			}
		}
		return true
	}
	switch s[0:min(1, len(s))] {
	case "":
		return s
	case ">":
		return "\\" + s
	case "#":
		i := 0
		for i < len(s) && s[i] == '#' {
			i++
		}
		if i <= 6 && blank(i) {
			return "\\" + s
		}
	case "-", "+":
		if blank(1) || s[0] == '-' && only(1, '-') {
			return "\\" + s
		}
	case "=":
		if only(0, '=') {
			return "\\" + s
		}
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i > 0 && i < len(s) && (s[i] == '.' || s[i] == ')') && blank(i+1) {
		return s[:i] + "\\" + s[i:]
	}
	return s
}

// markdownURL returns a URL as the destination of a link.
var markdownURLReplacer = strings.NewReplacer("<", "%3C", ">", "%3E")

func markdownURL(u string) string {
	if strings.ContainsAny(u, " ()<>") {
		return "<" + markdownURLReplacer.Replace(u) + ">"
	}
	return u
}

// joinImageLine puts the line under a first line that is one image of HTML on
// that line: a line of one tag would start a block of HTML, which takes the
// lines under it as they are.
func joinImageLine(runs []Run) []Run {
	if len(runs) < 2 || runs[0].Text != string(ObjectReplacement) || runs[0].Attributes.Link != "" || !runs[1].Attributes.SoftBreak {
		return runs
	}
	rest, ok := strings.CutPrefix(runs[1].Text, string(CellLineBreak))
	if at := runs[0].Attributes.Attachment; !ok || at == nil || !at.asHTML() {
		return runs
	}
	runs = slices.Clone(runs)
	runs[1].Text, runs[1].Attributes.SoftBreak = " "+rest, false
	return runs
}

// writeMarkdownImage writes an image, within a link when it has one: as HTML
// when it has a size or a zoom, which Markdown cannot spell.
func writeMarkdownImage(b *strings.Builder, at *Attachment, link string) {
	if link != "" {
		b.WriteString("[")
	}
	if inside, ok := WikiTarget(at.URL); ok && at.Name == "" && at.Title == "" && !at.asHTML() && wikiName(inside) {
		b.WriteString("![[" + inside + "]]")
	} else if at.asHTML() {
		writeHTMLImage(b, at, "")
	} else {
		b.WriteString("![" + escapeMarkdown(at.Name) + "](" + markdownURL(at.URL))
		if at.Title != "" {
			b.WriteString(` "` + titleEscaper.Replace(at.Title) + `"`)
		}
		b.WriteString(")")
	}
	if link != "" {
		b.WriteString("](" + markdownURL(link) + ")")
	}
}

var titleEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ", "\r", " ", "&", `\&`)

// spellEdgeSpaces writes the spaces that begin and end b after from as
// character references: a paragraph's leading and trailing spaces are not part
// of its Markdown text, which would leave the source and the rich text a space
// apart.
func spellEdgeSpaces(b *strings.Builder, from int) {
	all := b.String()
	text := all[from:]
	rest := strings.TrimLeft(text, " \t")
	lead := text[:len(text)-len(rest)]
	trimmed := strings.TrimRight(rest, " \t")
	tail := rest[len(trimmed):]
	if lead == "" && tail == "" {
		return
	}
	spell := edgeSpaceSpeller.Replace
	b.Reset()
	b.WriteString(all[:from])
	b.WriteString(spell(lead))
	b.WriteString(trimmed)
	b.WriteString(spell(tail))
}

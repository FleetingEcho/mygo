package richtext

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A paragraph is laid out on its own, as its row of the editor's list is
// measured and painted: its text with its runs' fonts in one layout, or,
// for a row of a table, its cells side by side, each a layout of its own.
// The layout is kept until what it was made of changes: the paragraph's
// runs, style or composition, the width, the look, or what its neighbors
// make of it (the room above it, its first line's indent, its table's
// columns). Offsets in a layout are display runes: the paragraph's runes
// with what an input method composes at the caret.

// look is how the text of an editor looks: its font and its theme.
type look struct {
	Theme
	family string
	size   float32
	lineH  float32
	indent float32 // DIPs a level of indentation takes
	tags   func(tag string) style.Attr
	// picture is EditorOptions.Picture.
	picture func(*Attachment) (ui.ImageSource, float32, float32)
}

// sizeOf returns the size of the box of the attachment at, of the picture the
// app has for it when it has none.
func (lk *look) sizeOf(at *Attachment) (w, h float32) {
	if at.wantsPicture() && lk.picture != nil {
		if _, w, h := lk.picture(at); w < 0 {
			return 1, 1 // hidden
		} else if w > 0 && h > 0 {
			return at.boxOf(w, h)
		}
	}
	return at.size()
}

// paraView is what the editor keeps of a paragraph while its row shows,
// or while the keys move through it: its layout and how it was made.
type paraView struct {
	id uint64
	// el is the row's element while it is made, and blockEl the
	// attachment's element it shows, for a block.
	el      ui.Element
	blockEl ui.Element
	block   bool
	// stand is what shows in place of the text, when stood.
	stand Stand
	stood bool
	// key is what the layout was made of; t the layout, runs the looks of
	// its runs, in display runes.
	key  layKey
	t    paraText
	runs []runLook
	// The room above and below the text, and left and right of it: the
	// paragraph is h high, its text's box at (left, above).
	above, below, left, right float32
	h                         float32
	// marker is the list marker painted beside it, laid out.
	marker    string
	markerLay *text.Layout
	// shown is what the row last painted, for the editor to tell whether
	// a change of the selection or the focus paints it again.
	shown paintKey
}

// solid reports whether the paragraph shows no text for the caret to be
// in: an element or a drawing stands for it.
func (pv *paraView) solid() bool { return pv.block || pv.stood }

// layKey is what a paragraph's layout is made of.
type layKey struct {
	runs      *seq[attrRun]
	nruns, n  int
	style     ParagraphStyle
	compose   string
	composeAt int
	width     float32
	gen       uint32
	spans     int
	ctx       paraContext
	// stood says something stands for the text, standHeight as high.
	stood       bool
	standHeight float32
	// align is EditorOptions.Align's answer.
	align Alignment
}

// paraContext is what a paragraph's neighbors make of it.
type paraContext struct {
	// margin is room above it outside what it paints (Space), above the
	// room inside.
	margin, tail float32
	above, below float32
	indent       float32
	// codeFirst and codeLast say it starts or ends a block of code;
	// quoteAbove and quoteBelow are the depths of quotation around it.
	codeFirst, codeLast       bool
	calloutFirst, calloutLast bool
	// calloutTitle is the room of an alert's title, above its first
	// paragraph; quoteBase the indentation of the quotation it is in.
	calloutTitle           float32
	quoteBase              int
	quoteAbove, quoteBelow int
	// barTop is how far below its top the bars of a quotation it starts
	// start.
	barTop float32
	// marker is its list's marker; columns its table's widths, encoded.
	marker  string
	columns string
	header  bool
}

// paintKey is what a row painted of the selection and the caret: the
// caret shows while the editor has the focus, and the selection in gray
// while it does not.
type paintKey struct {
	selA, selB   int
	caret        int
	composeCaret int
	affinity     text.Affinity
	nl, dim      bool
	marks        int // the version of EditorOptions.Marks
}

// runLook is how a run of a paragraph paints, from its start up to end,
// in display runes.
type runLook struct {
	end        int
	color, bg  style.Color
	under      bool
	strike     bool
	code       bool
	radius     float32
	attachment *Attachment
	ow, oh     float32
	od         float32 // how far an object's box hangs under the baseline
	// box is how an object that is no image draws.
	box *ObjectBox
	// own says the color is the document's own, which stays on a
	// background unless it is all but invisible there.
	own bool
}

// paraText is a paragraph laid out: one text layout, or a row's cells
// side by side.
type paraText interface {
	size() (w, h float32)
	caretAt(p text.CaretPosition) (x, y, h float32)
	positionAt(x, y float32) text.CaretPosition
	moveCaret(p text.CaretPosition, dir int) text.CaretPosition
	selection(a, b int) []text.Rect
	// line returns the runes of the visual line the caret p is on, and
	// its top and height.
	line(p text.CaretPosition) (start, end int, y, h float32)
	// each calls fn with each layout and where it is, and its first rune
	// in the paragraph.
	each(fn func(l *text.Layout, x, y float32, r0 int))
}

// plainText is a paragraph that is one layout.
type plainText struct{ l *text.Layout }

func (t plainText) size() (float32, float32) { return t.l.Width, t.l.Height }
func (t plainText) caretAt(p text.CaretPosition) (float32, float32, float32) {
	return t.l.CaretAt(p)
}
func (t plainText) positionAt(x, y float32) text.CaretPosition { return t.l.PositionAt(x, y) }
func (t plainText) moveCaret(p text.CaretPosition, dir int) text.CaretPosition {
	return t.l.MoveCaret(p, dir)
}
func (t plainText) selection(a, b int) []text.Rect { return t.l.Selection(a, b) }
func (t plainText) line(p text.CaretPosition) (int, int, float32, float32) {
	if len(t.l.Lines) == 0 {
		_, y, h := t.l.CaretAt(p)
		return 0, 0, y, h
	}
	ln := &t.l.Lines[max(0, min(t.l.CaretLine(p), len(t.l.Lines)-1))]
	return ln.Start, ln.End, ln.Y, ln.Height
}
func (t plainText) each(fn func(l *text.Layout, x, y float32, r0 int)) { fn(t.l, 0, 0, 0) }

// rowCell is a cell of a row laid out: its layout, where it is, and its
// runes in the row, from its first to the tab after it (or the row's end).
type rowCell struct {
	l      *text.Layout
	x, y   float32
	r0, r1 int
	// lead is the cell that spans this one, itself for one that shows, and
	// span how many columns it spans.
	lead, span int
}

// rowText is a row laid out: its cells in its columns, from edges[k] to
// edges[k+1], as tall as its tallest cell and its padding.
type rowText struct {
	cells []rowCell
	edges []float32
	w, h  float32
}

func (t *rowText) cellAtRune(i int) int {
	for _, c := range t.cells {
		if i <= c.r1 {
			return c.lead
		}
	}
	return t.cells[len(t.cells)-1].lead
}

// spanned reports whether a cell spans the edge before column k.
func (t *rowText) spanned(k int) bool { return k < len(t.cells) && t.cells[k].lead != k }

func (t *rowText) cellAtX(x float32) int {
	k := 0
	for k+1 < len(t.cells) && x >= t.edges[min(k+1, len(t.edges)-1)] {
		k++
	}
	return t.cells[k].lead
}

func (t *rowText) size() (float32, float32) { return t.w, t.h }

func (t *rowText) caretAt(p text.CaretPosition) (float32, float32, float32) {
	c := t.cells[t.cellAtRune(p.Index)]
	x, y, h := c.l.CaretAt(text.CaretPosition{Index: min(p.Index, c.r1) - c.r0, Affinity: p.Affinity})
	return x + c.x, y + c.y, h
}

func (t *rowText) positionAt(x, y float32) text.CaretPosition {
	c := t.cells[t.cellAtX(x)]
	p := c.l.PositionAt(x-c.x, y-c.y)
	p.Index = min(p.Index+c.r0, c.r1)
	return p
}

// moveCaret moves within a cell, and over the tab at its edge to the next
// or the one before.
func (t *rowText) moveCaret(p text.CaretPosition, dir int) text.CaretPosition {
	k := t.cellAtRune(p.Index)
	c := t.cells[k]
	local := text.CaretPosition{Index: min(p.Index, c.r1) - c.r0, Affinity: p.Affinity}
	n := c.l.MoveCaret(local, dir)
	if n.Index != local.Index {
		n.Index += c.r0
		return n
	}
	switch {
	case dir > 0 && k+c.span < len(t.cells):
		return text.CaretPosition{Index: t.cells[k+c.span].r0}
	case dir < 0 && k > 0:
		return text.CaretPosition{Index: t.cells[t.cells[k-1].lead].r1}
	}
	return p
}

func (t *rowText) selection(a, b int) []text.Rect {
	var out []text.Rect
	for _, c := range t.cells {
		s, e := max(a, c.r0), min(b, c.r1)
		if s >= e {
			continue
		}
		for _, r := range c.l.Selection(s-c.r0, e-c.r0) {
			r.X, r.Y = r.X+c.x, r.Y+c.y
			out = append(out, r)
		}
	}
	return out
}

func (t *rowText) line(p text.CaretPosition) (int, int, float32, float32) {
	c := t.cells[t.cellAtRune(p.Index)]
	s, e, y, h := plainText{c.l}.line(text.CaretPosition{Index: min(p.Index, c.r1) - c.r0, Affinity: p.Affinity})
	return s + c.r0, e + c.r0, y + c.y, h
}

func (t *rowText) each(fn func(l *text.Layout, x, y float32, r0 int)) {
	for _, c := range t.cells {
		fn(c.l, c.x, c.y, c.r0)
	}
}

// heading returns the style of headings of level, from 1.
func (lk *look) heading(level int) *HeadingStyle {
	return &lk.Headings[min(max(level, 1), 6)-1]
}

// paraStyle returns the text style of a paragraph of style st.
func (lk *look) paraStyle(st ParagraphStyle) text.Style {
	s := text.Style{Family: lk.family, Size: lk.size, LineHeight: lk.lineH}
	switch {
	case st.Heading > 0:
		h := lk.heading(st.Heading)
		s.Size *= h.Size
		s.Weight = h.Weight
		if h.LineHeight > 0 {
			s.LineHeight = h.LineHeight
		}
	case st.CodeBlock:
		s.Family = lk.CodeFont
		s.Size *= lk.CodeSize
	}
	return s
}

// sizeFor returns the size of the text of a paragraph of style st.
func (lk *look) sizeFor(st ParagraphStyle) float32 { return lk.paraStyle(st).Size }

// body reports whether a paragraph of style st is of the body's text,
// which Theme.FirstLineIndent and ParagraphSpacing set apart: not a
// heading, an item of a list, a row or code.
func body(st ParagraphStyle) bool {
	return st.Heading == 0 && st.List == NoList && !st.CodeBlock && !st.Rule && st.Callout == "" && st.Row == NoRow
}

// listed reports whether a paragraph of style st is a plain item of a list,
// which Theme.ParagraphSpacing sets apart from the body's text around the list.
func listed(st ParagraphStyle) bool {
	return st.List != NoList && st.Heading == 0 && st.Callout == ""
}

// isPicture reports whether a run of attributes a is an image.
func isPicture(a Attributes) bool { return a.Attachment != nil && a.Attachment.Kind == ImageObject }

// startsWithTag reports whether para starts with a tag kept as its source.
func startsWithTag(para *richPara) bool {
	for r := range eachRun(para.runs) {
		return r.a.Attachment != nil && r.a.Attachment.Kind == HTMLObject
	}
	return false
}

// quoteIndent is how far a level of quotation goes, in DIPs.
func (lk *look) quoteIndent() float32 {
	if lk.QuoteIndent > 0 {
		return lk.size * lk.QuoteIndent
	}
	return lk.indent * 0.75
}

// insets returns the room left and right of a paragraph's text: its
// indentation, its list's marker, a quotation's bar, a block of code's
// padding.
func (lk *look) insets(st ParagraphStyle) (left, right float32) {
	left = float32(st.Indent) * lk.indent
	if st.List != NoList {
		left += lk.indent
	}
	if st.List == Tasks {
		left += lk.taskInset()
	}
	if st.Quote {
		left += lk.quoteIndent() * float32(st.quoteDepth())
	}
	if st.CodeBlock {
		left += lk.size * lk.CodeBlockPadding[0]
		right += lk.size * lk.CodeBlockPadding[0]
	}
	if st.Callout != "" {
		left += lk.size * lk.CalloutPadding[0]
		right += lk.size * lk.CalloutPadding[0]
	}
	return left, right
}

// taskInset reserves at least one em for the check box when the task
// leaves the list indent empty.
func (lk *look) taskInset() float32 {
	if lk.TaskInset <= 0 {
		return 0
	}
	return lk.size * max(1, lk.TaskInset)
}

// context returns what paragraph p's neighbors in t make of it.
func (ed *editor) context(t Text, p int, para *richPara) paraContext {
	lk := &ed.look
	st := para.style
	n := t.ParagraphCount()
	var prev, next *richPara
	// HTML that shows nothing leaves those around it next to each other.
	passed := func(i int, q *richPara) bool {
		if ed.opts.Stand == nil || q.style.Verbatim != RawHTML && !startsWithTag(q) {
			return false
		}
		s, ok := ed.standFor(i, ed.width)
		return ok && s.hidden()
	}
	for i := p - 1; i >= 0; i-- {
		if q := seqAt(t.seq(), i); !passed(i, q) {
			prev = q
			break
		}
	}
	for i := p + 1; i < n; i++ {
		if q := seqAt(t.seq(), i); !passed(i, q) {
			next = q
			break
		}
	}
	var c paraContext
	quoteFirst, nextQuoteFirst := false, true
	if st.Quote {
		styleAt := func(i int) ParagraphStyle { return seqAt(t.seq(), i).style }
		c.quoteBase, quoteFirst = quoteBase(p, styleAt)
		if p+1 < n {
			_, nextQuoteFirst = quoteBase(p+1, styleAt)
		}
	}
	switch {
	case st.Callout != "":
		c.calloutFirst = quoteFirst
		c.calloutLast = nextQuoteFirst
		if c.calloutFirst {
			c.above = lk.size * lk.CalloutPadding[1]
			if ed.calloutLook(st).Title != "" {
				c.calloutTitle = lk.size * calloutTitleHeight
				c.above += c.calloutTitle
			}
		} else if prev != nil && lk.ParagraphSpacing > 0 && (st.List == NoList || prev.style.List == NoList) {
			c.above = lk.size * lk.ParagraphSpacing
		}
		if c.calloutLast {
			c.below = lk.size * lk.CalloutPadding[1]
		}
	case body(st):
		if lk.ParagraphSpacing > 0 && prev != nil && (body(prev.style) || listed(prev.style)) {
			c.above = lk.size * lk.ParagraphSpacing
		}
	case listed(st):
		if lk.ParagraphSpacing > 0 && prev != nil && body(prev.style) {
			c.above = lk.size * lk.ParagraphSpacing
		}
	case st.Heading > 0:
		h := lk.heading(st.Heading)
		if prev != nil {
			c.above = lk.size * h.Size * h.Top
		}
		c.below = lk.size * h.Bottom
	case st.Row != NoRow:
		// Rows touch: room only around the table.
		if prev != nil && !sameTable(prev.style, st) {
			c.above = lk.size * lk.TableSpacing
		}
		if next != nil && !sameTable(st, next.style) {
			c.below = lk.size * lk.TableSpacing
		}
		c.header = prev == nil || !sameTable(prev.style, st)
	case st.CodeBlock:
		c.codeFirst = prev == nil || !sameCodeBlock(prev.style, st)
		c.codeLast = next == nil || !sameCodeBlock(st, next.style)
		if c.codeFirst {
			c.above = lk.size * lk.CodeBlockPadding[1]
			if st.CodeLanguage() != "" && !ed.opts.HideCodeLanguageLabel {
				c.above += lk.size // room for the language label
			}
		}
		if c.codeLast {
			c.below = lk.size * lk.CodeBlockPadding[1]
		}
	}
	// A code block or callout needs room outside its painted padding.
	// Headings, tables and rules already supply their own spacing.
	if prev != nil && lk.ParagraphSpacing > 0 {
		before := prev.style
		afterBlock := before.CodeBlock || before.Callout != ""
		startsBlock := c.codeFirst || c.calloutFirst
		textOrList := func(s ParagraphStyle) bool {
			return !s.CodeBlock && s.Callout == "" && s.Heading == 0 && s.Row == NoRow && !s.Rule
		}
		if startsBlock && (afterBlock || textOrList(before)) || afterBlock && textOrList(st) {
			c.margin = lk.size * lk.ParagraphSpacing
		}
	}
	if ed.writingHeight > 0 {
		// Leave enough room to center the first and last lines as well.
		if p == 0 {
			c.margin += ed.writingHeight / 2
		}
		if p == n-1 {
			c.tail = ed.writingHeight / 2
		}
	}
	if ed.opts.Space != nil {
		// The app's room: more, outside a block of code's background, or
		// less, down to none.
		if sp := ed.opts.Space(p); sp > 0 {
			c.margin += sp
		} else if sp < 0 {
			c.above = max(0, c.above+sp)
		}
	}
	if prev != nil {
		c.quoteAbove = prev.style.quoteDepth()
	}
	if next != nil {
		c.quoteBelow = next.style.quoteDepth()
	}
	if st.quoteDepth() == 1 {
		// The bar of an alert is not that of what is next to it.
		if quoteFirst {
			c.quoteAbove = 0
		}
		if nextQuoteFirst {
			c.quoteBelow = 0
		}
	}
	if st.quoteDepth() > 0 && c.quoteAbove == 0 {
		// The room above the first paragraph of a quotation is outside
		// it. A heading that starts one keeps outside only Space's room
		// and the spacing a body paragraph would take there, the rest of
		// its room inside, so that the room above the quotation matches
		// the spacing below it.
		c.barTop = c.margin + c.above
		if st.Callout != "" {
			c.barTop = c.margin // beside its title and its padding
		}
		if st.Heading > 0 {
			var gap float32
			if lk.ParagraphSpacing > 0 && prev != nil && body(prev.style) {
				gap = lk.size * lk.ParagraphSpacing
			}
			c.barTop = c.margin + min(c.above, gap)
		}
	}
	// The first line's indent of prose: after a body paragraph of the
	// same quotation and level.
	if lk.FirstLineIndent > 0 && prev != nil && body(st) && st.Align == AlignStart {
		ps := prev.style
		if prev.n > 0 && body(ps) && ps.Align == AlignStart && ps.quoteDepth() == st.quoteDepth() && ps.Indent == st.Indent {
			c.indent = lk.size * lk.FirstLineIndent
		}
	}
	if st.List != NoList && st.List != Tasks {
		c.marker = ed.marker(t, p, st)
	}
	if st.Row != NoRow {
		c.columns = ed.tableKey(t, p)
	}
	return c
}

// listNumber returns the number of the item of a numbered list that
// paragraph p is: one more than the item of the same level before it, the
// deeper ones between them skipped, from 1 for the first.
func (ed *editor) listNumber(t Text, p int) int {
	if !ed.numbersOf.Same(t) {
		clear(ed.numbers)
		ed.numbersOf = t
	}
	if ed.numbers == nil {
		ed.numbers = map[int]int{}
	}
	if n, ok := ed.numbers[p]; ok {
		return n
	}
	s := t.seq()
	st := seqAt(s, p).style
	n := max(st.Start, 1)
	if p > 0 {
		seqEachBack(s, p-1, func(q int, rp *richPara) bool {
			qs := rp.style
			if qs.Indent > st.Indent {
				return true // under the item before, a list or not
			}
			if qs.List == NoList || qs.Indent < st.Indent {
				return false
			}
			if qs.List == Numbers {
				n = ed.listNumber(t, q) + 1
			}
			return false
		})
	}
	ed.numbers[p] = n
	return n
}

// marker returns what marks item p of a list: a bullet for its level, or
// its number, in digits, letters or Roman numerals by level.
func (ed *editor) marker(t Text, p int, st ParagraphStyle) string {
	switch st.List {
	case Bullets:
		return []string{"•", "◦", "▪"}[st.Indent%3]
	case Numbers:
		n := ed.listNumber(t, p)
		switch st.Indent % 3 {
		case 1:
			return alphaNumber(n) + "."
		case 2:
			return romanNumber(n) + "."
		}
		return strconv.Itoa(n) + "."
	}
	return ""
}

// alphaNumber returns n as letters: a, b, … z, aa.
func alphaNumber(n int) string {
	var b []byte
	for ; n > 0; n = (n - 1) / 26 {
		b = append([]byte{byte('a' + (n-1)%26)}, b...)
	}
	return string(b)
}

// romanNumber returns n in lowercase Roman numerals.
func romanNumber(n int) string {
	if n <= 0 || n >= 4000 {
		return strconv.Itoa(n)
	}
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"m", "cm", "d", "cd", "c", "xc", "l", "xl", "x", "ix", "v", "iv", "i"}
	var b []byte
	for i, val := range vals {
		for n >= val {
			b = append(b, syms[i]...)
			n -= val
		}
	}
	return string(b)
}

// runLookOf returns how a run with attributes a looks in a paragraph of
// style st, and its font beside the paragraph's.
func (lk *look) runLookOf(a Attributes, st ParagraphStyle) (runLook, text.Span) {
	r := runLook{color: a.Color, own: a.Color.IsSet(), bg: a.Background, under: a.Underline, strike: a.Strikethrough}
	sp := text.Span{Family: a.Font, Size: a.Size, Weight: a.Weight, Italic: a.Italic}
	if a.Code {
		r.code = true
		sp.Family = lk.CodeFont
		if sp.Size == 0 {
			sp.Size = lk.size * lk.CodeSize
			if st.Heading > 0 {
				sp.Size *= lk.heading(st.Heading).Size
			}
		}
		if !r.bg.IsSet() {
			r.bg = lk.CodeBackground
		}
		r.radius = max(3, sp.Size/4)
		if !st.CodeBlock {
			sp.PaddingX = lk.CodePadding
		}
	}
	if a.Script != ScriptNone {
		base := sp.Size
		if base <= 0 {
			base = lk.sizeFor(st)
		}
		sp.Size = base * 0.75
		if a.Script == ScriptSuper {
			sp.BaselineShift = base * 0.35
		} else {
			sp.BaselineShift = -base * 0.35
		}
	}
	if a.Link != "" {
		if !r.color.IsSet() {
			r.color = lk.Link
		}
		r.under = true
	}
	if st.List == Tasks && st.Checked && !lk.PlainTasksDone {
		r.strike = true
		if !r.color.IsSet() {
			r.color = lk.Muted
		}
	}
	if a.Code && !st.CodeBlock && !r.color.IsSet() && lk.InlineCode.IsSet() {
		r.color = lk.InlineCode
	}
	if st.Callout != "" && !r.color.IsSet() {
		r.color = lk.CalloutText
	}
	if st.Quote && !r.color.IsSet() {
		r.color = lk.QuoteText
	}
	if (a.Code || st.CodeBlock) && !r.color.IsSet() {
		r.color = lk.Code
	}
	if st.headerRow() && sp.Weight == 0 {
		sp.Weight = lk.TableHeaderWeight
	}
	if st.Heading > 0 && !r.color.IsSet() {
		r.color = lk.heading(st.Heading).Color
	}
	if a.Tag != "" && lk.tags != nil {
		s := style.Resolve(lk.tags(a.Tag))
		if c := s.TextColor(); c.IsSet() {
			r.color, r.own = c, true
		}
		if c := s.Background(); c.IsSet() {
			r.bg = c
		}
		if w := s.FontWeight(); w != 0 {
			sp.Weight = int(w)
		}
		sp.Italic = sp.Italic || s.Italic()
		r.under = r.under || s.Underline()
		r.strike = r.strike || s.Strikethrough()
		if rad := s.Radius(); rad > 0 {
			r.radius = rad
		}
	}
	if at := a.Attachment; at != nil {
		r.attachment = at
		r.ow, r.oh = lk.sizeOf(at)
		if at.Kind == ImageObject {
			r.under, r.strike = false, false
		}
	}
	return r, sp
}

// lineOf returns the text of paragraph p of t, without its newline.
func lineOf(t Text, p int) string { return rope.TextOf(t.text).Line(p) }

// view returns the view of paragraph p of the text shown, laid out at
// width, made if it is not kept.
func (ed *editor) view(p int, width float32) *paraView {
	t := ed.text
	para := seqAt(t.seq(), p)
	pv := ed.paras[para.id]
	if pv == nil {
		pv = &paraView{id: para.id, shown: paintKey{caret: -1}}
		ed.paras[para.id] = pv
	}
	ed.layout(pv, p, para, width)
	return pv
}

// fingerprint returns what of a paragraph its layout follows: its runs,
// which a new version of the paragraph has new ones of where they changed.
func fingerprint(para *richPara) (*seq[attrRun], int) {
	return para.runs, seqLen(para.runs)
}

// keyOf returns what paragraph p's layout at width is made of.
func (ed *editor) keyOf(p int, para *richPara, width float32) layKey {
	runs, nruns := fingerprint(para)
	k := layKey{runs: runs, nruns: nruns, n: para.n, style: para.style, width: width, gen: ed.lookGen,
		ctx: ed.context(ed.text, p, para)}
	if ed.opts.Stand != nil {
		if s, ok := ed.standFor(p, width); ok {
			k.stood, k.standHeight = true, s.Height
		}
	}
	if ed.opts.Spans != nil || ed.opts.Object != nil || ed.opts.Stand != nil {
		k.spans = ed.spansVer
	}
	if st := para.style; ed.opts.Align != nil && st.Align == AlignStart && !st.Justify && st.List == NoList && st.Row == NoRow && !st.CodeBlock {
		k.align = ed.opts.Align(p)
	}
	if ed.compose != "" && ed.caretPara() == p {
		k.compose, k.composeAt = ed.composeShown, ed.caret-ed.text.paraStart(p)
	}
	return k
}

// layout lays paragraph p out at width, unless its layout is of what it
// would be made of.
func (ed *editor) layout(pv *paraView, p int, para *richPara, width float32) {
	k := ed.keyOf(p, para, width)
	// The stand is taken anew each time: its drawing may say otherwise at
	// the same height.
	pv.stand, pv.stood = Stand{}, false
	if k.stood {
		pv.stand, pv.stood = ed.standFor(p, width)
	}
	if pv.t != nil && pv.key == k {
		return
	}
	lk := &ed.look
	st := para.style
	pv.key = k
	pv.block = blockAttachment(para) != nil && k.compose == ""
	if pv.stood {
		pv.block = pv.stand.Element != nil
	}
	pv.left, pv.right = lk.insets(st)
	pv.above, pv.below = k.ctx.margin+k.ctx.above, k.ctx.below
	w := max(width-pv.left-pv.right-1, 1)
	// The runs' texts and fonts, with the composition at its place.
	line := lineOf(ed.text, p)
	var b strings.Builder
	var spans []text.Span
	pv.runs = pv.runs[:0]
	end := 0
	add := func(s string, a Attributes) {
		if s == "" {
			return
		}
		r, sp := lk.runLookOf(a, st)
		if at := r.attachment; at != nil && at.Kind != ImageObject {
			box := ed.objectBox(at, lk.sizeFor(st), w)
			r.box = &box
			r.ow, r.oh = box.Width, box.Ascent
			sp.ObjectDescent = box.Descent
			if r.ow > w && r.ow > 0 {
				k := w / r.ow
				r.oh, r.ow, sp.ObjectDescent = r.oh*k, w, sp.ObjectDescent*k
			}
			r.ow, r.oh = max(r.ow, 1), max(r.oh, 1)
			r.od = sp.ObjectDescent
		} else if at != nil && at.Percent > 0 && at.Width <= 0 && r.ow > 1 {
			// A share of the line.
			share := w * at.Percent / 100
			if at.Height <= 0 {
				r.oh = r.oh * share / r.ow
			}
			r.ow = share
		} else if at != nil && r.ow > w {
			r.oh, r.ow = r.oh*w/r.ow, w
		}
		b.WriteString(s)
		end += rope.CountRunes(s)
		r.end, sp.End = end, end
		if r.attachment != nil {
			sp.ObjectWidth, sp.ObjectHeight = r.ow, r.oh
		}
		pv.runs = append(pv.runs, r)
		spans = append(spans, sp)
	}
	oneByte := len(line) == para.n
	off, at := 0, 0
	cAt := -1
	if k.compose != "" {
		cAt = k.composeAt
	}
	index, picture := -1, false
	for r := range eachRun(para.runs) {
		index++
		if at >= para.n {
			break
		}
		n := min(r.n, para.n-at)
		var e int
		if at+n >= para.n {
			e = len(line)
		} else if oneByte {
			e = min(off+n, len(line))
		} else {
			e = advanceRunes(line, off, n)
		}
		s := line[off:e]
		if picture && r.a.SoftBreak && s == string(CellLineBreak) && index+1 < seqLen(para.runs) && isPicture(seqAt(para.runs, index+1).a) {
			// The lines of a source that names a picture each, as badges, are
			// one line of pictures.
			s = " "
		}
		picture = isPicture(r.a)
		if cAt >= at && cAt < at+n {
			// The composition, in the typing attributes, inside this run.
			cut := runeOffset(s, cAt-at)
			add(s[:cut], r.a)
			add(k.compose, ed.doc.typingAttributes())
			cAt = -1
			add(s[cut:], r.a)
		} else {
			add(s, r.a)
		}
		off, at = e, at+n
	}
	if cAt >= 0 {
		add(k.compose, ed.doc.typingAttributes())
	}
	if ed.opts.Spans != nil && len(pv.runs) > 0 {
		spans, pv.runs = ed.restyle(p, st, b.String(), spans, pv.runs)
	}
	ts := lk.paraStyle(st)
	if st.Row != NoRow {
		pv.t = ed.layRow(p, b.String(), spans, pv.runs, ts, st, w)
		if tw := ed.tableWidths(ed.text, p, ed.width); tw != nil {
			pv.left -= tw.offset
		}
	} else {
		params := text.Params{Text: b.String(), Style: ts, Width: w, KeepSpaces: true, Indent: k.ctx.indent}
		align := st.Align
		if align == AlignStart {
			align = k.align
		}
		if align != AlignStart {
			params.Indent = 0 // a first line's, of text at the start
		}
		switch align {
		case AlignCenter:
			params.Align = text.Center
		case AlignEnd:
			params.Align = text.End
		}
		if st.Justify {
			params.Justify = true
			ed.ts.UseJustify()
		}
		if k, alone := displayAlone(para); alone && k == DisplayMathObject {
			params.Align, params.Indent, params.Justify = text.Center, 0, false
		}
		if len(spans) > 0 {
			params.Spans = text.EncodeSpans(spans)
		}
		if end > chunkRunes && !directional(params.Text) {
			// A paragraph this long is laid out in chunks.
			pv.t = ed.layChunks(pv.t, params, spans)
		} else {
			pl, ok := pv.t.(plainText)
			var l *text.Layout
			if ok && pl.l.Params.Text == params.Text && pl.l.Params.Spans == params.Spans && pl.l.Params.Style == params.Style {
				// Only its lines break again.
				l = ed.ts.LayoutFrom(pl.l, params)
			} else {
				l = ed.ts.Layout(params)
			}
			pv.t = plainText{l}
			ed.stats.laid++
		}
	}
	if st.Row != NoRow {
		ed.stats.laid++
	}
	_, h := pv.t.size()
	if h <= 0 {
		_, _, h = ed.ts.Metrics(ts)
	}
	pv.h = pv.above + h + pv.below
	if pv.stood {
		pv.above, pv.below, pv.h = k.ctx.margin, 0, 0
		if !pv.stand.hidden() {
			pv.h = pv.above + pv.stand.Height
		}
	}
	if pv.block {
		pv.h = 0
	}
	// The marker beside it.
	pv.marker, pv.markerLay = k.ctx.marker, nil
	if pv.marker != "" {
		pv.markerLay = ed.ts.Layout(text.Params{Text: pv.marker, Style: ts})
	}
}

// restyle gives the runs of paragraph p, of text s, to EditorOptions.Spans
// as ui's spans, and returns them as it says they are drawn: split where
// its spans are, each piece with the look its span gives over the run's
// font and attachment. Spans whose text is not s leave the runs as they
// were.
func (ed *editor) restyle(p int, st ParagraphStyle, s string, spans []text.Span, runs []runLook) ([]text.Span, []runLook) {
	in := make([]ui.Span, len(runs))
	at, r0 := 0, 0
	for k := range runs {
		e := at + runeOffset(s[at:], runs[k].end-r0)
		sp, rl := &spans[k], &runs[k]
		in[k] = ui.Span{Text: s[at:e], Style: style.Of(style.Font(sp.Family), style.FontSize(sp.Size), style.FontWeight(style.Weight(sp.Weight)),
			style.Italic(sp.Italic), style.LetterSpacing(sp.LetterSpacing), style.TextColor(rl.color), style.Background(rl.bg),
			style.Underline(rl.under), style.Strikethrough(rl.strike))}
		in[k].ObjectWidth, in[k].ObjectHeight, in[k].ObjectDescent = sp.ObjectWidth, sp.ObjectHeight, sp.ObjectDescent
		if sp.PaddingX > 0 || sp.PaddingStart > 0 {
			in[k].Style = style.Of(in[k].Style, style.Padding(0, sp.PaddingX, 0, sp.PaddingX+sp.PaddingStart))
		}
		at, r0 = e, runs[k].end
	}
	out := ed.opts.Spans(p, st, in)
	n := 0
	for _, o := range out {
		if !strings.HasPrefix(s[n:], o.Text) {
			return spans, runs
		}
		n += len(o.Text)
	}
	if n != len(s) {
		return spans, runs
	}
	ns := make([]text.Span, 0, len(out))
	nr := make([]runLook, 0, len(out))
	k, start := 0, 0
	for _, o := range out {
		end := start + utf8.RuneCountInString(o.Text)
		for start < end {
			for runs[k].end <= start {
				k++
			}
			seg := min(end, runs[k].end)
			sp, rl := spans[k], runs[k]
			os := style.Resolve(o.Style)
			sp.Family, sp.Size, sp.Weight, sp.Italic = os.Font(), os.FontSize(), int(os.FontWeight()), os.Italic()
			sp.LetterSpacing, sp.SpacingSet = os.LetterSpacing(), os.LetterSpacing() != 0
			// Room left and right of the run take room in its lines, the
			// larger at its start, as in a RichText's runs.
			sp.PaddingX, sp.PaddingStart = 0, 0
			if pad := os.Padding(); pad.IsSet() {
				l, r := max(pad.Left, 0), max(pad.Right, 0)
				sp.PaddingX, sp.PaddingStart = min(l, r), max(l, r)-min(l, r)
			}
			rl.color, rl.bg, rl.under, rl.strike = os.TextColor(), os.Background(), os.Underline(), os.Strikethrough()
			// An object may be given another size, as a picture being
			// dragged larger.
			if rl.attachment != nil && o.ObjectWidth > 0 {
				sp.ObjectWidth, sp.ObjectHeight, sp.ObjectDescent = o.ObjectWidth, o.ObjectHeight, o.ObjectDescent
				rl.ow, rl.oh, rl.od = o.ObjectWidth, o.ObjectHeight, o.ObjectDescent
			}
			sp.End, rl.end = seg, seg
			ns, nr = append(ns, sp), append(nr, rl)
			start = seg
		}
	}
	return ns, nr
}

// runeOffset returns the byte offset of rune i of s.
func runeOffset(s string, i int) int {
	for at := range s {
		if i == 0 {
			return at
		}
		i--
	}
	return len(s)
}

// runAt returns the look of the run holding display rune i.
func (pv *paraView) runAt(i int) *runLook {
	k := sort.Search(len(pv.runs), func(k int) bool { return pv.runs[k].end > i })
	if k >= len(pv.runs) {
		return nil
	}
	return &pv.runs[k]
}

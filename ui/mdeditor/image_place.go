package mdeditor

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui/richtext"
)

// placement is where files brought into the editor go: found as they are
// dropped or pasted, and followed through the edits made while they are read
// and copied.
type placement struct {
	// text is what the positions are of, in runes.
	text richtext.Text
	// from and to are the text a paste replaces, equal for a place alone.
	from, to int
	// between puts the files between blocks: before the paragraph that starts
	// at from, or, with last, after the last one.
	between, last bool
	// anchor and caret are the document's selection as the files came, which
	// moves after them unless the user moved it meanwhile.
	anchor, caret int
}

// caretPlace is where a paste goes: the selection.
func (state *editorState) caretPlace() placement {
	doc := state.doc
	anchor, caret := doc.Selection()
	at := placement{text: doc.Text(), from: min(anchor, caret), to: max(anchor, caret), anchor: anchor, caret: caret}
	if state.blocksSelected() {
		// Blocks selected whole stay: the files go after them.
		at.before(state.selectedSpan().End)
	}
	return at
}

// paragraphStart returns the rune paragraph index starts at, or the end of the
// text for the gap after the last one.
func paragraphStart(text richtext.Text, index int) int {
	if index >= text.ParagraphCount() {
		return text.Len()
	}
	return text.ParagraphStart(index)
}

// before makes p the gap before the paragraph index, the count of paragraphs
// for the end.
func (p *placement) before(index int) {
	p.between, p.last = true, index >= p.text.ParagraphCount()
	p.from = paragraphStart(p.text, index)
	p.to = p.from
}

// follow moves the place to where it is in text, which an edit made of the
// text it was in: what the edit left alone at the start and at the end tells
// what it changed.
func (p *placement) follow(text richtext.Text) {
	if p.text.Same(text) {
		return
	}
	was, now := []rune(p.text.String()), []rune(text.String())
	p.text = text
	head := 0
	for head < min(len(was), len(now)) && was[head] == now[head] {
		head++
	}
	tail := 0
	for tail < min(len(was), len(now))-head && was[len(was)-1-tail] == now[len(now)-1-tail] {
		tail++
	}
	move := func(at int) int {
		switch {
		case at <= head:
			return at
		case at >= len(was)-tail:
			return at + len(now) - len(was)
		}
		return head
	}
	replaced := string(was[p.from:p.to])
	p.from, p.to = move(p.from), max(move(p.from), move(p.to))
	if string(now[p.from:p.to]) != replaced {
		p.from = p.to // what a paste was to replace is no longer that
	}
	p.anchor, p.caret = move(p.anchor), move(p.caret)
	if p.between && !p.last {
		p.from, _ = text.ParagraphRange(p.from)
		p.to = p.from
	}
}

// insertFiles inserts files at the place in one step of undo, in their order.
//
// Between blocks each is a paragraph of its own, or an item of the list it is
// dropped within. At a caret they are paragraphs too, in the quotation the
// caret is in, but where that would break what the caret is in: an item of a
// list and a cell of a table take them in their line, and a heading, a rule
// and code have them after.
func insertFiles(doc *Document, p placement, files []Image) {
	files = slices.DeleteFunc(slices.Clone(files), func(f Image) bool { return f.Source == nil && f.URL == "" && f.Name == "" })
	if len(files) == 0 {
		return
	}
	p.follow(doc.Text())
	anchor, caret := doc.Selection()
	moved := anchor != p.anchor || caret != p.caret
	doc.Edit(func(e *richtext.Edit) {
		in := fileInserter{e: e}
		end := in.insert(p, files)
		if !moved {
			e.Select(end, end)
		}
	})
}

type fileInserter struct{ e *richtext.Edit }

// insert returns where the caret goes.
func (in fileInserter) insert(p placement, files []Image) int {
	text := in.e.Text()
	if p.between {
		if text.Len() > 0 {
			return in.blocks(p, files)
		}
		p.from, p.to = 0, 0
	}
	if p.from < p.to && !replaceable(text, p.from, p.to) {
		p.from = p.to
	}
	start, _ := text.ParagraphRange(p.from)
	st := text.ParagraphStyleAt(start)
	below := func() int {
		index := text.ParagraphAt(p.from) + 1
		for next := paragraphStart(text, index); index < text.ParagraphCount() && sameCodeBlock(st, text.ParagraphStyleAt(next)); next = paragraphStart(text, index) {
			index++
		}
		p.text = text
		p.before(index)
		return in.blocks(p, files)
	}
	switch {
	case st.CodeBlock || st.Rule:
		return below()
	case st.Row != richtext.NoRow || isNote(text, start):
		in.e.ReplaceString(p.from, p.to, "", richtext.Attributes{})
		return in.line(p.from, files)
	case st.List != richtext.NoList:
		in.e.ReplaceString(p.from, p.to, "", richtext.Attributes{})
		at := in.line(p.from, files[:1])
		_, end := in.e.Text().ParagraphRange(at)
		st.Checked = false
		for _, f := range files[1:] {
			in.e.ReplaceString(end, end, "\n", richtext.Attributes{})
			end = in.put(end+1, f, st)
			at = end
		}
		return at
	case st.Heading > 0:
		return below()
	}
	return in.split(p, files, besideStyle(st))
}

// split puts files in paragraphs of their own at a caret within text, and
// returns where to go on writing: in the text after them, or in a new
// paragraph at the end of the document.
func (in fileInserter) split(p placement, files []Image, st richtext.ParagraphStyle) int {
	in.e.ReplaceString(p.from, p.to, "", richtext.Attributes{})
	// Markdown keeps no spaces where a paragraph starts or ends.
	at, text := p.from, in.e.Text()
	start, end := text.ParagraphRange(at)
	from, to := at, at
	for from > start && isSpace(text, from-1) {
		from--
	}
	for to < end && isSpace(text, to) {
		to++
	}
	in.e.ReplaceString(from, to, "", richtext.Attributes{})
	at = from
	text = in.e.Text()
	start, end = text.ParagraphRange(at)
	rest := at < end || end == text.Len() && st == richtext.ParagraphStyle{}
	if at > start {
		in.e.ReplaceString(at, at, "\n", richtext.Attributes{})
		at++
	}
	for i, f := range files {
		if i < len(files)-1 || rest {
			in.e.ReplaceString(at, at, "\n", richtext.Attributes{})
		}
		at = in.put(at, f, st) + 1
	}
	if !rest {
		return at - 1
	}
	return at
}

func isSpace(text richtext.Text, at int) bool { return text.Slice(at, at+1).String() == " " }

// blocks puts files between the blocks of the document.
func (in fileInserter) blocks(p placement, files []Image) int {
	text := in.e.Text()
	at, last := p.from, p.last
	// Front matter is the first thing of a document.
	for !last && isFrontMatter(text.ParagraphStyleAt(at)) {
		_, end := text.ParagraphRange(at)
		at, last = min(end+1, text.Len()), end == text.Len()
	}
	var before, after richtext.ParagraphStyle
	fill := false // the document ends in an empty paragraph, which takes the first
	if last {
		at = text.Len()
		before = text.ParagraphStyleAt(at)
		start, end := text.ParagraphRange(at)
		fill = start == end && besideStyle(before) == richtext.ParagraphStyle{} && before.List == richtext.NoList && !before.CodeBlock && !before.Rule && before.Heading == 0 && before.Row == richtext.NoRow
	} else {
		after = text.ParagraphStyleAt(at)
		if at > 0 {
			before = text.ParagraphStyleAt(at - 1)
		}
	}
	var st richtext.ParagraphStyle
	if before.List != richtext.NoList && after.List != richtext.NoList {
		// Within a list they are items of it, which a paragraph would cut in
		// two, its numbers starting over.
		st = after
		st.ID, st.Checked = "", false
	} else if quoted := besideStyle(after); (before.Quote || before.QuoteDepth > 0) && besideStyle(before) == quoted {
		st = quoted
	}
	if !last && st.List == richtext.NoList {
		// Between an item and what it holds they are held too, or the rest
		// would be the item's no more.
		ps := paras{text: text}
		st.Indent = ps.level(ps.at(at), st, noSpan, st.Indent, 0)
	}
	for i, f := range files {
		if last {
			if i > 0 || !fill {
				count := in.e.Text().ParagraphCount()
				in.e.ReplaceParagraphs(count, count, richtext.TextOf(richtext.Paragraph{}))
				at = in.e.Text().ParagraphStart(count)
			}
			at = in.put(at, f, st)
			continue
		}
		in.e.ReplaceString(at, at, "\n", richtext.Attributes{})
		at = in.put(at, f, st) + 1
	}
	if last {
		return at
	}
	return at - 1
}

// put makes the empty paragraph at start one of f alone, of style st, and
// returns its end.
func (in fileInserter) put(start int, f Image, st richtext.ParagraphStyle) int {
	in.e.FormatParagraphs(start, start, func(p *richtext.ParagraphStyle) {
		id := p.ID
		*p = st
		p.ID = id
	})
	return in.write(start, f, true)
}

// line puts files in the line at at, apart by spaces.
func (in fileInserter) line(at int, files []Image) int {
	for i, f := range files {
		text := in.e.Text()
		start, end := text.ParagraphRange(at)
		if at > start && !isGap(text, at-1) {
			in.e.ReplaceString(at, at, " ", richtext.Attributes{})
			at, end = at+1, end+1
		}
		at = in.write(at, f, start == end)
		if text = in.e.Text(); i == len(files)-1 && at < text.Len() && !isGap(text, at) {
			in.e.ReplaceString(at, at, " ", richtext.Attributes{})
		}
	}
	return at
}

// write inserts f at at and returns its end. A video or a sound plays only
// alone in its paragraph: elsewhere it is a link.
func (in fileInserter) write(at int, f Image, alone bool) int {
	media, _ := mediaKind(f.URL)
	if f.link || media && !alone {
		name := f.Name
		if name == "" {
			name = f.URL
		}
		name = strings.Join(strings.Fields(name), " ")
		in.e.ReplaceString(at, at, name, richtext.Attributes{Link: f.URL})
		return at + len([]rune(name))
	}
	in.e.ReplaceString(at, at, string(richtext.ObjectReplacement), richtext.Attributes{Attachment: &richtext.Attachment{
		Name: strings.Join(strings.Fields(f.Name), " "), URL: f.URL, Image: f.Source, Width: f.Width, Height: f.Height, Draw: f.Draw}})
	return at + 1
}

// isGap reports whether the rune at at already keeps apart what is beside it.
func isGap(text richtext.Text, at int) bool {
	return strings.ContainsAny(text.Slice(at, at+1).String(), " \n"+string(richtext.CellSeparator)+string(richtext.CellLineBreak))
}

func isFrontMatter(st richtext.ParagraphStyle) bool {
	return st.Verbatim == richtext.YAMLFrontMatter || st.Verbatim == richtext.TOMLFrontMatter
}

// isNote reports whether the paragraph at start is the text of a footnote.
func isNote(text richtext.Text, start int) bool {
	a := text.AttributesAt(start).Attachment
	return a != nil && a.Kind == richtext.FootnoteDefinition
}

// besideStyle is the style of a paragraph of a file beside one of style st:
// it stays in the quotation, and takes nothing else of it.
func besideStyle(st richtext.ParagraphStyle) richtext.ParagraphStyle {
	return richtext.ParagraphStyle{Quote: st.Quote, QuoteDepth: st.QuoteDepth, Callout: st.Callout, Indent: st.Indent}
}

// replaceable reports whether files can take the place of the text from from
// to to: not code, nor cells of a table.
func replaceable(text richtext.Text, from, to int) bool {
	selected := text.Slice(from, to)
	if strings.ContainsRune(selected.String(), richtext.CellSeparator) {
		return false
	}
	several := strings.Contains(selected.String(), "\n")
	for at := from; ; {
		st := text.ParagraphStyleAt(at)
		if st.CodeBlock || st.Rule || several && st.Row != richtext.NoRow {
			return false
		}
		_, end := text.ParagraphRange(at)
		if end >= to {
			return true
		}
		at = end + 1
	}
}

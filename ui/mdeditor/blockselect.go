package mdeditor

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Blocks are selected whole as in Notion: Escape selects the caret's, Up and
// Down the one before or after, with Shift more of them. What is selected is
// deleted by Backspace, duplicated by ⌘D, moved by ⌘⇧ and an arrow, nested by
// Tab, and copied, cut and pasted as blocks. The block handles act on all the
// blocks a selection is in.
//
// A block is acted on with what it holds (paras), its children in a list. Each
// of those is a block too, which Down goes to from the one that holds it.

// blockSelection is the blocks selected: from the one at paragraph anchor to
// the one at head, with what they hold, while the selection stays as it was
// made.
type blockSelection struct {
	anchor, head int
	from, to     int // the document's selection then
}

// blockOf returns the block of paragraph i, without what it holds. What goes
// together is one: a folded section and its heading, a diagram's source, a
// <details> and what is in it.
func (s *standsState) blockOf(i int) block {
	i = max(0, min(i, s.count()-1))
	first, last := i, i
	if whole, ok := spanAt(s.joined, i); ok {
		first, last = whole.first, whole.last
	} else {
		joined := func(j int) bool { _, ok := spanAt(s.joined, j); return ok }
		st := s.style(i)
		for at := st; first > 0 && !joined(first-1); first-- {
			above := s.style(first - 1)
			if !sameBlock(above, at) {
				break
			}
			at = above
		}
		for at := st; last+1 < s.count() && !joined(last+1); last++ {
			next := s.style(last + 1)
			if !sameBlock(at, next) {
				break
			}
			at = next
		}
	}
	return s.blockFrom(first, last+1)
}

// blockFrom returns paragraphs first to end as a block.
func (s *standsState) blockFrom(first, end int) block {
	return block{Index: first, End: end, Start: s.start(first), EndAt: s.end(end - 1), Style: s.style(first)}
}

// branch returns b with what it holds.
func (s *standsState) branch(b block) block {
	end := b.End
	if _, whole := spanAt(s.joined, b.Index); !whole {
		for {
			next := s.branchEnd(b.End-1, end)
			if next == end {
				break
			}
			// All of the last block, as of a folded section.
			end = max(next, s.blockOf(next-1).End)
		}
	}
	if end != b.End {
		b.End, b.EndAt = end, s.end(end-1)
	}
	return b
}

// blocksBetween returns the blocks from that of paragraph first to that of
// paragraph last, with what they hold, as one.
func (s *standsState) blocksBetween(first, last int) block {
	b := s.branch(s.blockOf(first))
	for b.End <= last {
		b.End = s.branch(s.blockOf(b.End)).End
	}
	b.EndAt = s.end(b.End - 1)
	return b
}

// roots returns the blocks b is of, without what they hold.
func (s *standsState) roots(b block) []block {
	var out []block
	for i := b.Index; i < b.End; {
		root := s.blockOf(i)
		out = append(out, root)
		i = s.branch(root).End
	}
	return out
}

// shownBlocks returns the blocks of boxes, the paragraphs in view.
func (state *editorState) shownBlocks(boxes []richtext.ParagraphBox) []block {
	s := state.indexStands()
	var out []block
	for _, box := range boxes {
		// The boxes are of the last frame, which the text may have outgrown.
		if box.Index >= s.count() {
			break
		}
		if n := len(out); n > 0 && box.Index < out[n-1].End {
			if box.Height > 0 {
				out[n-1].Height = box.Top + box.Height - out[n-1].Top
			}
			continue
		}
		b := s.blockOf(box.Index)
		b.Top, b.Height = box.Top, box.Height
		out = append(out, b)
	}
	return out
}

// touched returns the first and the last paragraph the selection is in.
func (state *editorState) touched() (first, last int) {
	anchor, caret := state.doc.Selection()
	a, z := min(anchor, caret), max(anchor, caret)
	s := state.indexStands()
	first, last = s.at(a), s.at(z)
	// A selection ending at the start of a paragraph takes none of it.
	if z > a && last > first && s.start(last) == z {
		last--
	}
	return first, last
}

// selectionSpan returns target with what it holds, or all the blocks the
// selection is in when target is one of several.
func (state *editorState) selectionSpan(target block) block {
	s := state.indexStands()
	out := s.branch(target)
	if anchor, caret := state.doc.Selection(); anchor != caret {
		first, last := state.touched()
		if s.blockOf(first).Index != s.blockOf(last).Index {
			if all := s.blocksBetween(first, last); target.Index >= all.Index && target.Index < all.End {
				out = all
			}
		}
	}
	// The handles stay beside target.
	out.Top, out.Height = target.Top, target.Height
	return out
}

// blocksSelected reports whether blocks are selected, as selectBlocks left
// them.
func (state *editorState) blocksSelected() bool {
	b := state.blockSel
	if b == nil {
		return false
	}
	anchor, caret := state.doc.Selection()
	return anchor == b.from && caret == b.to && state.indexStands().start(min(b.anchor, b.head)) == min(b.from, b.to)
}

// selectBlocks selects the blocks from the one holding paragraph anchor to
// that holding head, with what they hold.
func (state *editorState) selectBlocks(anchor, head int) {
	s := state.indexStands()
	a, h := s.blockOf(anchor), s.blockOf(head)
	all := s.blocksBetween(min(a.Index, h.Index), max(a.Index, h.Index))
	from, to := all.Start, all.EndAt
	// The caret, which the view follows, is where the selection grows: at the
	// block itself, rather than at the end of all it holds.
	if h.Index < a.Index || h.Index == a.Index && all.End > h.End {
		from, to = to, from
	}
	state.doc.SetSelection(from, to)
	state.doc.SetTypingParagraph(contextOf(all.Style))
	state.blockSel = &blockSelection{anchor: a.Index, head: h.Index, from: from, to: to}
}

// selectedSpan returns the blocks selected, or those the selection is in, with
// what they hold, as one.
func (state *editorState) selectedSpan() block {
	first, last := state.touched()
	if state.blocksSelected() {
		// Empty blocks at an end of the selection are selected too.
		first, last = min(state.blockSel.anchor, state.blockSel.head), max(state.blockSel.anchor, state.blockSel.head)
	}
	return state.indexStands().blocksBetween(first, last)
}

// stepSelection moves the head of the selected blocks by dir, taking the
// anchor along unless extend.
func (state *editorState) stepSelection(dir int, extend bool) {
	s := state.indexStands()
	anchor, head := state.blockSel.anchor, state.blockSel.head
	at := s.blockOf(head)
	switch {
	case dir < 0:
		if at.Index == 0 {
			break
		}
		head = s.blockOf(at.Index - 1).Index
		if extend && head > anchor {
			// Back to a block whose going makes the selection smaller: not
			// one that another selected holds.
			for i := anchor; i <= head; {
				b := s.branch(s.blockOf(i))
				if b.End > head {
					head = i
					break
				}
				i = b.End
			}
		}
	case extend && head >= anchor:
		// More than what the last block holds, which is selected already.
		if end := s.branch(at).End; end < s.count() {
			head = end
		}
	case at.End < s.count():
		head = at.End
	}
	if !extend {
		anchor = head
	}
	state.selectBlocks(anchor, head)
}

func (state *editorState) duplicateSelected() {
	b := state.selectedSpan()
	at := duplicateBlock(state.doc, b)
	state.selectSpan(at, at+b.End-b.Index)
}

// selectSpan selects the blocks that paragraphs first to end are.
func (state *editorState) selectSpan(first, end int) {
	s := state.indexStands()
	roots := s.roots(s.blockFrom(first, end))
	state.selectBlocks(first, roots[len(roots)-1].Index)
}

func (state *editorState) deleteSelected() {
	deleteBlock(state.doc, state.selectedSpan())
	state.blockSel = nil
}

// moveSelected moves the selected blocks up or down past the block next to
// them, with what it holds. One first or last in its item goes on into the
// item before or after that, or as deep as it can be there.
func (state *editorState) moveSelected(dir int) {
	s := state.indexStands()
	b := state.selectedSpan()
	level, _ := s.branches(b.Index, b.End)
	var target int
	if dir < 0 {
		if b.Index == 0 {
			return
		}
		target = s.above(b.Index, level)
	} else {
		if b.End == s.count() {
			return
		}
		next := s.blockOf(b.End)
		if next.Style.List == richtext.NoList || next.Style.Indent >= level {
			next = s.branch(next)
		}
		target = next.End
	}
	state.moveSpan(b, target, level)
}

// above returns where the block right before paragraph i starts, that at level
// or the item that holds i.
func (s *standsState) above(i, level int) int {
	previous := s.blockOf(i - 1)
	b := previous
	for b.Style.Indent > level && b.Index > 0 {
		b = s.blockOf(b.Index - 1)
	}
	if s.branch(b).End < i {
		return previous.Index
	}
	return b.Index
}

// moveSpan moves b, keeping it selected if it is.
func (state *editorState) moveSpan(b block, target, level int) {
	selected := state.blocksSelected()
	var anchor, head int
	if selected {
		anchor, head = state.blockSel.anchor-b.Index, state.blockSel.head-b.Index
		selected = min(anchor, head) == 0 && max(anchor, head) < b.End-b.Index
	}
	at := moveBlockTo(state.doc, b, target, level)
	if selected {
		state.selectBlocks(at+anchor, at+head)
	}
}

// nestSelected nests the blocks the selection is in, with what they hold, one
// level deeper for dir 1, unless there is no item above to hold them, or one
// level less deep for -1. The selection stays.
func (state *editorState) nestSelected(dir int) {
	s := state.indexStands()
	b := state.selectedSpan()
	level, height := s.branches(b.Index, b.End)
	if dir > 0 && (level+height >= maxNesting || loneTable(s.style(b.Index)) || s.style(b.Index).Indent >= s.deepest(b.Index, s.style(b.Index), noSpan)) {
		return
	}
	selected := state.blocksSelected()
	after := s.fits(b.End)
	state.doc.Edit(func(e *richtext.Edit) {
		if dir > 0 {
			for _, root := range s.roots(b) {
				if !loneTable(root.Style) {
					indent(e, root.Index, s.branch(root).End, dir)
				}
			}
			fit(e, b.Index, b.End)
		} else {
			for _, root := range s.roots(b) {
				if root.Style.Indent > 0 {
					indent(e, root.Index, s.branch(root).End, dir)
				}
			}
		}
		if after {
			fitAfter(e, b.End)
		}
		keepCodeApart(e, b.Index, b.End)
	})
	if selected {
		state.selectBlocks(state.blockSel.anchor, state.blockSel.head)
	}
}

// inList reports whether the selection starts in an item of a list, which Tab
// nests.
func (state *editorState) inList() bool {
	anchor, caret := state.doc.Selection()
	return state.doc.Text().ParagraphStyleAt(min(anchor, caret)).List != richtext.NoList
}

// copyBlocks puts b on the clipboard as blocks, as a list of its own.
func (state *editorState) copyBlocks(b block) {
	s := state.indexStands()
	level, _ := s.branches(b.Index, b.End)
	text := s.text.SliceParagraphs(b.Index, b.End)
	if level > 0 {
		text = text.FormatParagraphs(0, text.Len(), func(st *richtext.ParagraphStyle) { st.Indent -= level })
	}
	state.c.Clipboard().SetData(richtext.BlocksData(text))
}

// pasteBlocks puts the blocks on the clipboard in place of those selected or
// of an empty paragraph the caret is in, or after the caret's block, and
// reports whether there are some. In code and tables, they are text.
func (state *editorState) pasteBlocks() bool {
	if state.readOnly {
		return false
	}
	text, ok := richtext.ReadBlocks(state.c.Clipboard().Data(richtext.Format))
	if !ok {
		return false
	}
	s := state.indexStands()
	var at block
	if state.blocksSelected() {
		at = state.selectedSpan()
	} else {
		anchor, caret := state.doc.Selection()
		if anchor != caret {
			return false
		}
		st := s.style(s.at(caret))
		if st.CodeBlock || st.Row != richtext.NoRow {
			return false
		}
		i := s.at(caret)
		b := s.blockOf(i)
		switch {
		case s.start(i) == s.end(i) && !st.Rule:
			// The item goes, and what it holds stays.
			at = s.blockFrom(i, i+1)
		case caret == b.Start:
			at = block{Index: b.Index, End: b.Index, Style: b.Style}
		default:
			b = s.branch(b)
			at = block{Index: b.End, End: b.End, Style: b.Style}
		}
	}
	// Items go on with the list they are put in; others are under its items
	// only where they would part an item from what it holds.
	copied := paras{text: text}
	least, height := copied.branches(0, copied.count())
	st, want := copied.style(0), 0
	if st.List != richtext.NoList {
		want = at.Style.Indent
	}
	level := s.level(at.Index, st, paraSpan{at.Index, at.End - 1}, want, height)
	if level != least {
		text = text.FormatParagraphs(0, text.Len(), func(st *richtext.ParagraphStyle) { st.Indent += level - least })
	}
	n := replaceBlock(state.doc, at, text)
	state.selectSpan(at.Index, at.Index+n)
	return true
}

// blockCommand does a command of the Edit menu or of its keys on selected
// blocks, and reports whether it did.
func (state *editorState) blockCommand(name string) bool {
	if name == "paste" {
		return state.pasteBlocks()
	}
	if !state.readOnly && (name == "indent" || name == "outdent") && (state.blocksSelected() || state.inList()) {
		dir := 1
		if name == "outdent" {
			dir = -1
		}
		state.nestSelected(dir)
		return true
	}
	if !state.blocksSelected() {
		return false
	}
	switch name {
	case "copy":
		state.copyBlocks(state.selectedSpan())
	case "cut":
		if state.readOnly {
			return false
		}
		state.copyBlocks(state.selectedSpan())
		state.deleteSelected()
	case "delete":
		if state.readOnly {
			return false
		}
		state.deleteSelected()
	default:
		return false
	}
	return true
}

// blockKeys are the keys of selected blocks.
func (state *editorState) blockKeys(key ui.Key, mods ui.Modifiers) bool {
	selected := state.blocksSelected()
	switch {
	case key == ui.KeyEscape && mods == 0:
		if selected {
			state.leaveBlocks()
			return true
		}
		_, caret := state.doc.Selection()
		p := state.indexStands().at(caret)
		state.selectBlocks(p, p)
		return true
	case key == ui.KeyD && mods == ui.Cmd && !state.readOnly:
		state.duplicateSelected()
		return true
	case key == ui.KeyC && mods == ui.Cmd:
		return state.blockCommand("copy")
	case key == ui.KeyX && mods == ui.Cmd:
		return state.blockCommand("cut")
	case key == ui.KeyV && mods == ui.Cmd:
		return state.blockCommand("paste")
	case key == ui.KeyTab && mods == 0:
		return state.blockCommand("indent")
	case key == ui.KeyTab && mods == ui.Shift:
		return state.blockCommand("outdent")
	case !selected:
		return false
	case (key == ui.KeyUp || key == ui.KeyDown) && (mods == 0 || mods == ui.Shift):
		dir := 1
		if key == ui.KeyUp {
			dir = -1
		}
		state.stepSelection(dir, mods == ui.Shift)
		return true
	case state.readOnly:
		return false
	case (key == ui.KeyUp || key == ui.KeyDown) && mods == ui.Cmd|ui.Shift:
		dir := 1
		if key == ui.KeyUp {
			dir = -1
		}
		state.moveSelected(dir)
		return true
	case (key == ui.KeyBackspace || key == ui.KeyDelete) && mods == 0:
		state.deleteSelected()
		return true
	case key == ui.KeyEnter && mods == 0:
		state.leaveBlocks()
		return true
	}
	return false
}

// leaveBlocks returns from selected blocks to the text, at the end of the one
// selected last.
func (state *editorState) leaveBlocks() {
	at := state.indexStands().blockOf(max(state.blockSel.anchor, state.blockSel.head)).EndAt
	state.blockSel = nil
	state.doc.SetSelection(at, at)
}

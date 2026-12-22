package mdeditor

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Blocks are selected whole as in Notion: Escape selects the caret's, Up and
// Down the one before or after, with Shift more of them. What is selected is
// deleted by Backspace, duplicated by ⌘D and moved by ⌘⇧ and an arrow. The
// block handles act on all the blocks a selection is in.

// blockSelection is the blocks selected: from the one at paragraph anchor to
// the one at head, while the selection stays as it was made.
type blockSelection struct {
	anchor, head int
	from, to     int // the document's selection then
}

// joinBlocks makes one block of what goes together: a folded section and its
// heading, a diagram's source, a <details> and what is in it.
func (state *editorState) joinBlocks(blocks []block) []block {
	s := state.indexStands()
	text := ui.Untrack(state.doc.Text)
	// last returns the last paragraph that goes with b.
	last := func(b block) (first, last int) {
		first, last = b.Index, b.End-1
		for i := b.Index; i < b.End && i < len(s.starts); i++ {
			if s.isFolded(i) {
				last = max(last, s.sectionEnd(i))
			}
			g := s.groups[i]
			switch {
			case g == nil:
			case g.kind == standDetails:
				first, last = min(first, g.first), max(last, g.close)
			default:
				first, last = min(first, g.first), max(last, g.last)
			}
		}
		return first, last
	}
	out := blocks[:0:0]
	for _, b := range blocks {
		// The boxes are of the last frame, which the text may have outgrown.
		if b.Index >= len(s.starts) {
			break
		}
		if b.End > len(s.starts) {
			b.End, b.EndAt = len(s.starts), s.ends[len(s.ends)-1]
		}
		first, end := last(b)
		if n := len(out); n > 0 && first < out[n-1].End {
			if previous := &out[n-1]; end >= previous.End {
				previous.End, previous.EndAt = end+1, s.ends[end]
				previous.Height = max(previous.Height, b.Top+b.Height-previous.Top)
			}
			continue
		}
		if first < b.Index {
			b.Index, b.Start, b.Style = first, s.starts[first], text.ParagraphStyleAt(s.starts[first])
		}
		if end >= b.End {
			b.End, b.EndAt = end+1, s.ends[end]
		}
		out = append(out, b)
	}
	return out
}

// shownBlocks returns the blocks of boxes, the paragraphs in view.
func (state *editorState) shownBlocks(boxes []richtext.ParagraphBox) []block {
	return state.joinBlocks(visibleBlocks(boxes, ui.Untrack(state.doc.Text)))
}

// allBlocks returns the blocks of the whole document.
func (state *editorState) allBlocks() []block {
	s := state.indexStands()
	boxes := make([]richtext.ParagraphBox, len(s.starts))
	for i := range boxes {
		boxes[i] = richtext.ParagraphBox{Index: i, Start: s.starts[i], Height: 1}
		if i < len(s.hidden) && s.hidden[i] {
			boxes[i].Height = 0
		}
	}
	return state.shownBlocks(boxes)
}

// span returns blocks first to last as one.
func span(blocks []block, first, last int) block {
	b := blocks[first]
	b.End, b.EndAt = blocks[last].End, blocks[last].EndAt
	b.Height = blocks[last].Top + blocks[last].Height - b.Top
	return b
}

// blockIndex returns which of blocks holds paragraph p.
func blockIndex(blocks []block, p int) int {
	for i, b := range blocks {
		if p < b.End {
			return i
		}
	}
	return len(blocks) - 1
}

// touched returns the first and the last of blocks the selection is in.
func (state *editorState) touched(blocks []block) (first, last int) {
	anchor, caret := state.doc.Selection()
	a, z := min(anchor, caret), max(anchor, caret)
	s := state.indexStands()
	p, q := s.paragraphAt(a), s.paragraphAt(z)
	// A selection ending at the start of a paragraph takes none of it.
	if z > a && q > p && s.starts[q] == z {
		q--
	}
	return blockIndex(blocks, p), blockIndex(blocks, q)
}

// selectionSpan widens target to all the blocks the selection is in, when it
// is in several and target is one of them.
func (state *editorState) selectionSpan(target block) block {
	if anchor, caret := state.doc.Selection(); anchor == caret {
		return target
	}
	blocks := state.allBlocks()
	first, last := state.touched(blocks)
	if first == last || target.Index < blocks[first].Index || target.Index >= blocks[last].End {
		return target
	}
	return span(blocks, first, last)
}

// blocksSelected reports whether blocks are selected, as selectBlocks left
// them.
func (state *editorState) blocksSelected() bool {
	b := state.blockSel
	if b == nil {
		return false
	}
	anchor, caret := state.doc.Selection()
	return anchor == b.from && caret == b.to
}

// selectBlocks selects the blocks from the one holding paragraph anchor to
// that holding head.
func (state *editorState) selectBlocks(anchor, head int) {
	blocks := state.allBlocks()
	if len(blocks) == 0 {
		return
	}
	a, h := blockIndex(blocks, anchor), blockIndex(blocks, head)
	from, to := blocks[a].Start, blocks[h].EndAt
	if h < a {
		from, to = blocks[a].EndAt, blocks[h].Start
	}
	state.doc.SetSelection(from, to)
	from, to = state.doc.Selection()
	state.blockSel = &blockSelection{anchor: blocks[a].Index, head: blocks[h].Index, from: from, to: to}
}

// selectedSpan returns the blocks the selection is in, as one.
func (state *editorState) selectedSpan() (blocks []block, first, last int, ok bool) {
	blocks = state.allBlocks()
	if len(blocks) == 0 {
		return nil, 0, 0, false
	}
	first, last = state.touched(blocks)
	if state.blocksSelected() {
		// Empty blocks at an end of the selection are selected too.
		a, h := blockIndex(blocks, state.blockSel.anchor), blockIndex(blocks, state.blockSel.head)
		first, last = min(a, h), max(a, h)
	}
	return blocks, first, last, true
}

// stepSelection moves the head of the selected blocks by dir, taking the
// anchor along unless extend.
func (state *editorState) stepSelection(dir int, extend bool) {
	blocks := state.allBlocks()
	head := max(0, min(blockIndex(blocks, state.blockSel.head)+dir, len(blocks)-1))
	anchor := blocks[head].Index
	if extend {
		anchor = state.blockSel.anchor
	}
	state.selectBlocks(anchor, blocks[head].Index)
}

func (state *editorState) duplicateSelected() {
	blocks, first, last, ok := state.selectedSpan()
	if !ok {
		return
	}
	b := span(blocks, first, last)
	count := len(paragraphList(state.doc.Text()))
	duplicateBlock(state.doc, b)
	added := len(paragraphList(state.doc.Text())) - count
	state.selectBlocks(b.End+added-(b.End-b.Index), b.End+added-1)
}

func (state *editorState) deleteSelected() {
	blocks, first, last, ok := state.selectedSpan()
	if !ok {
		return
	}
	deleteBlock(state.doc, span(blocks, first, last))
	state.blockSel = nil
}

// moveSelected moves the selected blocks before the one above, or after the
// one below.
func (state *editorState) moveSelected(dir int) {
	blocks, first, last, ok := state.selectedSpan()
	if !ok || dir < 0 && first == 0 || dir > 0 && last == len(blocks)-1 {
		return
	}
	b := span(blocks, first, last)
	n := b.End - b.Index
	var at int
	if dir < 0 {
		at = blocks[first-1].Index
		moveBlock(state.doc, b, at)
	} else {
		next := blocks[last+1].End
		moveBlock(state.doc, b, next)
		at = next - n
	}
	state.selectBlocks(at, at+n-1)
}

// blockKeys are the keys of selected blocks.
func (state *editorState) blockKeys(key ui.Key, mods ui.Modifiers) bool {
	selected := state.blocksSelected()
	switch {
	case key == ui.KeyEscape && mods == 0:
		if selected {
			_, z := state.doc.Selection()
			state.blockSel = nil
			state.doc.SetSelection(z, z)
			return true
		}
		_, caret := state.doc.Selection()
		p := state.indexStands().paragraphAt(caret)
		state.selectBlocks(p, p)
		return true
	case key == ui.KeyD && mods == ui.Cmd && !state.readOnly:
		state.duplicateSelected()
		return true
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
		anchor, caret := state.doc.Selection()
		state.blockSel = nil
		state.doc.SetSelection(max(anchor, caret), max(anchor, caret))
		return true
	}
	return false
}

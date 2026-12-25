package richtext

import (
	"unicode"

	"github.com/egoist/mygo/internal/text"
)

// Editing inline code: what is typed goes in it or after it, as the caret
// says, and a backtick makes it of what is selected.

// wrapCode takes a backtick typed over a selection within a line, with
// AutoPair: the selection becomes code, or stops being code when all of it
// is, rather than being typed over.
func (ed *editor) wrapCode(s string) bool {
	if s != "`" || !ed.opts.AutoPair || ed.opts.ReadOnly || ed.compose != "" || ed.doc.typingPara != nil {
		return false
	}
	a, z := ed.selection()
	if a == z {
		return false
	}
	p := ed.text.paraAt(a)
	if ed.text.paraAt(z) != p || seqAt(ed.text.seq(), p).style.CodeBlock {
		return false
	}
	on := false
	for _, r := range ed.text.Runs(a, z) {
		on = on || !r.Attributes.Code
	}
	ed.edit(func(e *Edit) {
		e.Format(a, z, func(x *Attributes) { x.Code = on })
		e.Select(a, z)
	})
	return true
}

// Where code within a line begins or ends, one offset has two places for the
// caret, before the edge and after it: text typed at the one on the code's
// side is code. Where the code is padded (ui.Span.PaddingX) the two show
// apart; the affinity says which the caret is at, upstream the one before.

// crossEdge takes an arrow key that moves the caret from one of the places
// of an edge to the other, and reports whether it did.
func (ed *editor) crossEdge(left bool) bool {
	before, after, ok := ed.codeEdge(ed.caret)
	if !ok {
		return false
	}
	// Right goes from the place before the edge to the one after, left back.
	from, to := before, after
	if left {
		from, to = after, before
	}
	if ed.typingCode() != from {
		return false
	}
	ed.stand(left, to)
	return true
}

// reachEdge puts a caret that an arrow key moved onto an edge at the place it
// comes to first: the one before it moving right.
func (ed *editor) reachEdge(left bool) {
	if before, after, ok := ed.codeEdge(ed.caret); ok {
		if left {
			ed.stand(false, after)
		} else {
			ed.stand(true, before)
		}
	}
}

// clickEdge has a caret clicked onto an edge type as the place clicked.
func (ed *editor) clickEdge() {
	if before, after, ok := ed.codeEdge(ed.caret); ok {
		if ed.affinity == text.Upstream {
			ed.stand(true, before)
		} else {
			ed.stand(false, after)
		}
	}
}

// stand puts the caret at a place of the edge it is on: upstream, the one
// before it, where typing is code or not.
func (ed *editor) stand(upstream, code bool) {
	ed.affinity = text.Downstream
	if upstream {
		ed.affinity = text.Upstream
	}
	a := ed.doc.TypingAttributes()
	a.Code = code
	ed.doc.SetTypingAttributes(a)
	ed.refresh()
}

// codeEdge reports whether code within a line begins or ends at i, and
// whether the rune before i and the one after are code.
func (ed *editor) codeEdge(i int) (before, after, ok bool) {
	p := ed.text.paraAt(i)
	ps := ed.text.paraStart(p)
	if seqAt(ed.text.seq(), p).style.CodeBlock {
		return false, false, false
	}
	before = i > ps && ed.text.AttributesAt(i-1).Code
	after = i < ps+seqAt(ed.text.seq(), p).n && ed.text.AttributesAt(i).Code
	return before, after, before != after
}

func (ed *editor) typingCode() bool {
	return ed.doc.TypingAttributes().Code
}

// openCode reports whether the text of a line up to the caret is within code:
// the code itself, or after a backtick still to be closed, where Markdown's
// other marks are text.
func openCode(line Text) bool {
	n := line.Len()
	if n > 0 && line.AttributesAt(n-1).Code {
		return true
	}
	open := false
	for _, r := range line.Runs(0, n) {
		if r.Attributes.Code {
			continue
		}
		for _, c := range r.Text {
			open = open != (c == '`')
		}
	}
	return open
}

// openingShortcut makes code of what a backtick typed opens, its closing one
// already there after it.
func (ed *editor) openingShortcut(ps int) {
	p := ed.caretPara()
	pe := ps + seqAt(ed.text.seq(), p).n
	start := ed.caret - 1
	if start > ps && ed.runeAt(start-1) == '`' {
		return
	}
	for end := ed.caret; end < pe; end++ {
		if ed.text.AttributesAt(end).Code {
			return
		}
		if ed.runeAt(end) != '`' {
			continue
		}
		if end == ed.caret || unicode.IsSpace(ed.runeAt(ed.caret)) || unicode.IsSpace(ed.runeAt(end-1)) ||
			end+1 < pe && ed.runeAt(end+1) == '`' {
			return
		}
		ed.edit(func(e *Edit) {
			e.Format(ed.caret, end, func(a *Attributes) { a.Code = true })
			e.ReplaceString(end, end+1, "", Attributes{})
			e.ReplaceString(start, ed.caret, "", Attributes{})
			e.Select(start, start)
		})
		// What is typed here goes in the code it opens.
		ed.stand(false, true)
		return
	}
}

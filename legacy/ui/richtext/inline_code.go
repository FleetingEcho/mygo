package richtext

import (
	"unicode"

	"github.com/egoist/mygo/legacy/ui"
)

// Editing inline code: what is typed goes in it or after it, as the caret
// says, and a backtick makes it of what is selected.

// wrapCode takes a backtick typed over a selection within a line, with
// AutoPair: the selection becomes code, or stops being code when all of it
// is, rather than being typed over.
func (v *view) wrapCode(s string) bool {
	if s != "`" || !v.opts.AutoPair || v.opts.ReadOnly || v.composing {
		return false
	}
	a, z := v.selection()
	if a == z {
		return false
	}
	p := v.shown.paraAt(a)
	if v.shown.paraAt(z) != p || v.para(p).style.CodeBlock {
		return false
	}
	on := false
	for _, r := range v.shown.Runs(a, z) {
		on = on || !r.Attributes.Code
	}
	v.record(false)
	v.edit(func(e *Edit) {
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
func (v *view) crossEdge(left bool) bool {
	before, after, ok := v.codeEdge(v.caret)
	if !ok {
		return false
	}
	// Right goes from the place before the edge to the one after, left back.
	from, to := before, after
	if left {
		from, to = after, before
	}
	if v.typingCode() != from {
		return false
	}
	v.stand(left, to)
	return true
}

// reachEdge puts a caret that an arrow key moved onto an edge at the place it
// comes to first: the one before it moving right.
func (v *view) reachEdge(left bool) {
	if before, after, ok := v.codeEdge(v.caret); ok {
		if left {
			v.stand(false, after)
		} else {
			v.stand(true, before)
		}
	}
}

// clickEdge has a caret clicked onto an edge type as the place clicked.
func (v *view) clickEdge() {
	if before, after, ok := v.codeEdge(v.caret); ok {
		if v.affinity == ui.TextUpstream {
			v.stand(true, before)
		} else {
			v.stand(false, after)
		}
	}
}

// stand puts the caret at a place of the edge it is on: upstream, the one
// before it, where typing is code or not.
func (v *view) stand(upstream, code bool) {
	v.affinity = ui.TextDownstream
	if upstream {
		v.affinity = ui.TextUpstream
	}
	v.publish()
	a := v.doc.TypingAttributes()
	a.Code = code
	v.doc.SetTypingAttributes(a)
}

// codeEdge reports whether code within a line begins or ends at i, and
// whether the rune before i and the one after are code.
func (v *view) codeEdge(i int) (before, after, ok bool) {
	p := v.shown.paraAt(i)
	ps := v.shown.paraStart(p)
	if v.para(p).style.CodeBlock {
		return false, false, false
	}
	before = i > ps && v.shown.AttributesAt(i-1).Code
	after = i < ps+v.para(p).n && v.shown.AttributesAt(i).Code
	return before, after, before != after
}

func (v *view) typingCode() bool {
	v.publish()
	return v.doc.TypingAttributes().Code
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
func (v *view) openingShortcut(ps int) {
	p := v.shown.paraAt(v.caret)
	pe := ps + v.para(p).n
	start := v.caret - 1
	if start > ps && v.runeAt(start-1) == '`' {
		return
	}
	for end := v.caret; end < pe; end++ {
		if v.shown.AttributesAt(end).Code {
			return
		}
		if v.runeAt(end) != '`' {
			continue
		}
		if end == v.caret || unicode.IsSpace(v.runeAt(v.caret)) || unicode.IsSpace(v.runeAt(end-1)) ||
			end+1 < pe && v.runeAt(end+1) == '`' {
			return
		}
		v.edit(func(e *Edit) {
			e.Format(v.caret, end, func(a *Attributes) { a.Code = true })
			e.ReplaceString(end, end+1, "", Attributes{})
			e.ReplaceString(start, v.caret, "", Attributes{})
			e.Select(start, start)
		})
		v.publish()
		// What is typed here goes in the code it opens.
		v.stand(false, true)
		return
	}
}

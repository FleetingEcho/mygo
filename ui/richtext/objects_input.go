package richtext

import (
	"strings"
	"unicode"
)

// typesObjects reports whether typing makes the objects of Markdown's extensions.
func (ed *editor) typesObjects() bool {
	return ed.opts.Object != nil && !ed.opts.NoMarkdown && !ed.opts.ReadOnly
}

// replaceWithObject replaces the runes from start to end with an object, as a
// step of undo of its own, and leaves the caret after it.
func (ed *editor) replaceWithObject(start, end int, at *Attachment) {
	ed.edit(func(e *Edit) {
		a := e.Text().AttributesAt(start).extending()
		a.Code = false
		a.Attachment = at
		e.ReplaceString(start, end, string(ObjectReplacement), a)
		e.Select(start+1, start+1)
	})
}

// plainRunes reports whether none of the runes from start to end of the text
// are code or an object, which marks typed there are not part of.
func (ed *editor) plainRunes(start, end int) bool {
	for i := start; i < end; i++ {
		if a := ed.text.AttributesAt(i); a.Code || a.Attachment != nil {
			return false
		}
	}
	return true
}

// mathShortcut turns TeX typed between dollar signs into math: $x$, by the
// rules that keep amounts of money text, and $$x$$.
func (ed *editor) mathShortcut(ps int, before []rune) {
	n := len(before)
	if !ed.typesObjects() || n < 3 || before[n-1] != '$' {
		return
	}
	marks := 1
	if before[n-2] == '$' {
		marks = 2
	}
	closeAt := n - marks
	for i := closeAt - marks; i >= 0; i-- {
		if before[i] != '$' {
			continue
		}
		if marks == 2 && !(i > 0 && before[i-1] == '$') {
			return
		}
		open := i - marks + 1
		if open > 0 && (before[open-1] == '\\' || before[open-1] == '$') {
			return
		}
		source := before[i+1 : closeAt]
		if len(source) == 0 || strings.TrimSpace(string(source)) == "" {
			return
		}
		if marks == 1 && (unicode.IsSpace(source[0]) || unicode.IsDigit(source[0]) || unicode.IsSpace(source[len(source)-1])) {
			return
		}
		// After an unclosed backtick, the dollars are in code being typed.
		if strings.Count(string(before[:open]), "`")%2 != 0 || !ed.plainRunes(ps+open, ps+n) {
			return
		}
		kind := MathObject
		if marks == 2 && open == 0 && ps+n == ps+seqAt(ed.text.seq(), ed.caretPara()).n {
			kind = DisplayMathObject
		}
		ed.replaceWithObject(ps+open, ps+n, NewObject(kind, strings.TrimSpace(string(source))))
		return
	}
}

// footnoteShortcut turns [^label] typed into a reference to the footnote.
func (ed *editor) footnoteShortcut(ps int, before []rune) {
	n := len(before)
	if !ed.typesObjects() || n < 4 || before[n-1] != ']' || ed.wikiShortcut(ps, before) {
		return
	}
	for i := n - 2; i > 0; i-- {
		switch r := before[i]; {
		case r == '^' && before[i-1] == '[':
			label := string(before[i+1 : n-1])
			if label == "" || i >= 2 && before[i-2] == '\\' || !ed.plainRunes(ps+i-1, ps+n) {
				return
			}
			ed.replaceWithObject(ps+i-1, ps+n, NewObject(FootnoteReference, label))
			return
		case r == '[' || r == ']' || r == '^' || unicode.IsSpace(r):
			return
		}
	}
}

// defineFootnote turns a reference that starts a paragraph, followed by a
// colon and the space just typed, into the footnote's definition.
func (ed *editor) defineFootnote(ps int, prefix string) bool {
	if !ed.typesObjects() || prefix != string(ObjectReplacement)+":" {
		return false
	}
	at := ed.text.AttributesAt(ps).Attachment
	if at == nil || at.Kind != FootnoteReference {
		return false
	}
	ed.replaceWithObject(ps, ps+3, NewObject(FootnoteDefinition, at.Source))
	return true
}

// objectLine turns a paragraph that is "$$" or "[toc]", at whose end Enter was
// pressed, into empty display math or a table of contents, followed by a new
// paragraph where the caret goes.
func (ed *editor) objectLine(p int) bool {
	if !ed.typesObjects() {
		return false
	}
	st := seqAt(ed.text.seq(), p).style
	if st.CodeBlock || st.Row != NoRow || st.List != NoList || st.Heading > 0 {
		return false
	}
	var kind ObjectKind
	switch line := strings.TrimSpace(lineOf(ed.text, p)); {
	case line == "$$":
		kind = DisplayMathObject
	case strings.EqualFold(line, "[toc]"):
		kind = ContentsObject
	default:
		return false
	}
	ps := ed.text.paraStart(p)
	pe := ps + seqAt(ed.text.seq(), p).n
	ed.edit(func(e *Edit) {
		a := Attributes{Attachment: NewObject(kind, "")}
		e.ReplaceString(ps, pe, string(ObjectReplacement), a)
		e.ReplaceString(ps+1, ps+1, "\n", Attributes{})
		e.Select(ps+2, ps+2)
	})
	return true
}

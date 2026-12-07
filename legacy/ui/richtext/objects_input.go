package richtext

import (
	"strings"
	"unicode"
)

// typesObjects reports whether typing makes the objects of Markdown's extensions.
func (v *view) typesObjects() bool {
	return v.opts.Object != nil && !v.opts.NoMarkdown && !v.opts.ReadOnly
}

// replaceWithObject replaces the runes from start to end with an object, as a
// step of undo of its own, and leaves the caret after it.
func (v *view) replaceWithObject(start, end int, at *Attachment) {
	v.edit(func(e *Edit) {
		a := e.Text().AttributesAt(start).extending()
		a.Code = false
		a.Attachment = at
		e.ReplaceString(start, end, string(ObjectReplacement), a)
		e.Select(start+1, start+1)
	})
}

// plainRunes reports whether none of the runes from start to end of the text
// are code or an object, which marks typed there are not part of.
func (v *view) plainRunes(start, end int) bool {
	for i := start; i < end; i++ {
		if a := v.shown.AttributesAt(i); a.Code || a.Attachment != nil {
			return false
		}
	}
	return true
}

// mathShortcut turns TeX typed between dollar signs into math: $x$, by the
// rules that keep amounts of money text, and $$x$$.
func (v *view) mathShortcut(ps int, before []rune) {
	n := len(before)
	if !v.typesObjects() || n < 3 || before[n-1] != '$' {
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
		if strings.Count(string(before[:open]), "`")%2 != 0 || !v.plainRunes(ps+open, ps+n) {
			return
		}
		kind := MathObject
		if marks == 2 && open == 0 && ps+n == ps+v.para(v.shown.paraAt(v.caret)).n {
			kind = DisplayMathObject
		}
		v.replaceWithObject(ps+open, ps+n, NewObject(kind, strings.TrimSpace(string(source))))
		return
	}
}

// footnoteShortcut turns [^label] typed into a reference to the footnote.
func (v *view) footnoteShortcut(ps int, before []rune) {
	n := len(before)
	if !v.typesObjects() || n < 4 || before[n-1] != ']' {
		return
	}
	for i := n - 2; i > 0; i-- {
		switch r := before[i]; {
		case r == '^' && before[i-1] == '[':
			label := string(before[i+1 : n-1])
			if label == "" || i >= 2 && before[i-2] == '\\' || !v.plainRunes(ps+i-1, ps+n) {
				return
			}
			v.replaceWithObject(ps+i-1, ps+n, NewObject(FootnoteReference, label))
			return
		case r == '[' || r == ']' || r == '^' || unicode.IsSpace(r):
			return
		}
	}
}

// defineFootnote turns a reference that starts a paragraph, followed by a
// colon and the space just typed, into the footnote's definition.
func (v *view) defineFootnote(ps int, prefix string) bool {
	if !v.typesObjects() || prefix != string(ObjectReplacement)+":" {
		return false
	}
	at := v.shown.AttributesAt(ps).Attachment
	if at == nil || at.Kind != FootnoteReference {
		return false
	}
	v.replaceWithObject(ps, ps+3, NewObject(FootnoteDefinition, at.Source))
	return true
}

// objectLine turns a paragraph that is "$$" or "[toc]", at whose end Enter was
// pressed, into empty display math or a table of contents, followed by a new
// paragraph where the caret goes.
func (v *view) objectLine(p int) bool {
	if !v.typesObjects() {
		return false
	}
	st := v.para(p).style
	if st.CodeBlock || st.Row != NoRow || st.List != NoList || st.Heading > 0 {
		return false
	}
	var kind ObjectKind
	switch line := strings.TrimSpace(v.lineOf(p)); {
	case line == "$$":
		kind = DisplayMathObject
	case strings.EqualFold(line, "[toc]"):
		kind = ContentsObject
	default:
		return false
	}
	ps := v.shown.paraStart(p)
	pe := ps + v.para(p).n
	v.edit(func(e *Edit) {
		a := Attributes{Attachment: NewObject(kind, "")}
		e.ReplaceString(ps, pe, string(ObjectReplacement), a)
		e.ReplaceString(ps+1, ps+1, "\n", Attributes{})
		e.Select(ps+2, ps+2)
	})
	return true
}

package richtext

import "unicode"

// pairs are the marks that come in twos: typing an opening one adds its
// closing one after the caret, and typing the closing one over it goes past.
var pairs = map[rune]rune{
	'(': ')', '[': ']', '{': '}',
	'"': '"', '\'': '\'', '`': '`',
	'（': '）', '【': '】', '「': '」', '《': '》', '“': '”', '‘': '’',
}

// pairClosers are the closing marks of pairs.
var pairClosers = func() map[rune]bool {
	m := map[rune]bool{}
	for _, c := range pairs {
		m[c] = true
	}
	return m
}()

// sameMark reports whether a pair's opening and closing marks are one,
// as quotes and backticks are, which are no pair after a word.
func sameMark(open rune) bool { return pairs[open] == open }

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

// autoPair adds the closing mark of a pair just typed, or goes past one typed
// over its twin, as code editors do. s is what was typed, at the caret.
func (v *view) autoPair(s string) {
	if !v.opts.AutoPair || v.opts.ReadOnly || v.composing {
		return
	}
	typed := []rune(s)
	if len(typed) != 1 {
		return
	}
	if a, z := v.selection(); a != z {
		return
	}
	r, caret := typed[0], v.caret
	p := v.shown.paraAt(caret)
	ps := v.shown.paraStart(p)
	pe := ps + v.para(p).n
	var prev, next rune
	if caret-1 > ps {
		prev = v.runeAt(caret - 2)
	}
	if caret < pe {
		next = v.runeAt(caret)
	}
	if pairClosers[r] && next == r {
		// Typed over its twin: the one typed stays, the twin goes, and the
		// caret ends after it.
		v.joinStep()
		v.replace(caret, caret+1, "")
		return
	}
	closer, ok := pairs[r]
	if !ok {
		return
	}
	if sameMark(r) && wordRune(prev) {
		// An apostrophe, or a quote that closes a word.
		return
	}
	if wordRune(next) || r == '`' && prev == '`' {
		// A run of backticks, as the three that fence a block of code.
		return
	}
	v.joinStep()
	v.replace(caret, caret, string(closer))
	v.doc.lock()
	v.doc.anchor, v.doc.caret = caret, caret
	v.doc.mu.Unlock()
	v.selAnchor, v.caret = caret, caret
}

// betweenPair reports whether the caret is between a pair's marks with nothing
// in them, as after typing "(": Backspace there takes both.
func (v *view) betweenPair() bool {
	if !v.opts.AutoPair {
		return false
	}
	p := v.shown.paraAt(v.caret)
	ps := v.shown.paraStart(p)
	if v.caret <= ps || v.caret >= ps+v.para(p).n {
		return false
	}
	closer, ok := pairs[v.runeAt(v.caret-1)]
	return ok && v.runeAt(v.caret) == closer
}

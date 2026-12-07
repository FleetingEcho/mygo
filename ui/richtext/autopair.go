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
func (ed *editor) autoPair(s string) {
	if !ed.opts.AutoPair || ed.opts.ReadOnly || ed.compose != "" {
		return
	}
	typed := []rune(s)
	if len(typed) != 1 {
		return
	}
	if a, z := ed.selection(); a != z {
		return
	}
	r, caret := typed[0], ed.caret
	p := ed.text.paraAt(caret)
	ps := ed.text.paraStart(p)
	pe := ps + seqAt(ed.text.seq(), p).n
	var prev, next rune
	if caret-1 > ps {
		prev = ed.runeAt(caret - 2)
	}
	if caret < pe {
		next = ed.runeAt(caret)
	}
	if pairClosers[r] && next == r {
		// Typed over its twin: the one typed stays, the twin goes, and the
		// caret ends after it.
		ed.joinStep()
		ed.replace(caret, caret+1, "", false)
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
	ed.joinStep()
	ed.replace(caret, caret, string(closer), false)
	ed.doc.lock()
	ed.doc.anchor, ed.doc.caret = caret, caret
	ed.doc.unlock()
	ed.anchor, ed.caret = caret, caret
	ed.refresh()
}

// joinStep makes the next edit join the step of undo made last.
func (ed *editor) joinStep() { ed.doc.join = true }

// betweenPair reports whether the caret is between a pair's marks with nothing
// in them, as after typing "(": Backspace there takes both.
func (ed *editor) betweenPair() bool {
	if !ed.opts.AutoPair {
		return false
	}
	p := ed.caretPara()
	ps := ed.text.paraStart(p)
	if ed.caret <= ps || ed.caret >= ps+seqAt(ed.text.seq(), p).n {
		return false
	}
	closer, ok := pairs[ed.runeAt(ed.caret-1)]
	return ok && ed.runeAt(ed.caret) == closer
}

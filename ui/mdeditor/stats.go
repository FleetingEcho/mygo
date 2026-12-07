package mdeditor

import (
	"fmt"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Stats counts what a text holds, as word processors do.
type Stats struct {
	// Words counts runs of letters and digits, which an apostrophe or a hyphen
	// inside keeps whole, and each ideograph, kana and hangul syllable.
	Words int
	// Characters counts every character but paragraph breaks and objects, such
	// as images; CharactersNoSpaces leaves out the spaces too.
	Characters, CharactersNoSpaces int
}

// Stats counts the words and characters of the document.
func (d *Document) Stats() Stats { return countText(d.Rich().Text().String()) }

func countText(s string) Stats {
	var st Stats
	inWord := false
	for _, r := range s {
		switch {
		case r == '\n' || r == richtext.ObjectReplacement:
			inWord = false
			continue
		case unicode.IsSpace(r):
			st.Characters++
			inWord = false
			continue
		}
		st.Characters++
		st.CharactersNoSpaces++
		switch {
		case isIdeograph(r):
			st.Words++
			inWord = false
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			if !inWord {
				st.Words++
			}
			inWord = true
		case inWord && (r == '\'' || r == '’' || r == '-'):
			// Inside a word: don't, well-known. Not counted as a break.
		default:
			inWord = false
		}
	}
	return st
}

func isIdeograph(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r)
}

// statsAsyncRunes is the length from which a document is counted off the UI
// thread: counting costs about as much as reading it.
const statsAsyncRunes = 200_000

// statsState is the counts the status bar shows, kept for the version of the
// document and the selection they were made for.
type statsState struct {
	version        uint64
	valid          bool
	all            Stats
	busy           bool
	generation     int
	selVersion     uint64
	selFrom, selTo int
	selValid       bool
	selected       Stats
}

// updateStats brings the counts up to the document and the selection.
func updateStats(rich *richtext.Document, state *editorState) {
	s := &state.stats
	version := ui.Untrack(rich.Version)
	text := ui.Untrack(rich.Text)
	if (!s.valid || s.version != version) && !s.busy {
		if text.Len() <= statsAsyncRunes {
			s.all, s.version, s.valid = countText(text.String()), version, true
		} else {
			s.busy = true
			s.generation++
			generation, c := s.generation, state.c
			go func() {
				all := countText(text.String())
				c.Post(func() {
					if generation != s.generation {
						return
					}
					s.all, s.version, s.valid, s.busy = all, version, true, false
					// The document may have moved on meanwhile.
					updateStats(rich, state)
					state.invalidate()
				})
			}()
		}
	}
	a, z := rich.Selection()
	a, z = min(a, z), max(a, z)
	switch {
	case a == z || z-a > statsAsyncRunes:
		s.selValid = false
	case !s.selValid || s.selVersion != version || s.selFrom != a || s.selTo != z:
		s.selected = countText(text.Slice(a, z).String())
		s.selVersion, s.selFrom, s.selTo, s.selValid = version, a, z, true
	}
}

// buildStatusBar shows the width of the text and the counts at the foot of
// the editor.
func buildStatusBar(doc *Document, state *editorState, opts Options) {
	m := state.m()
	s := &state.stats
	rich := doc.Rich()
	ui.Watch(func() [3]uint64 {
		a, c := rich.Selection()
		return [3]uint64{rich.Version(), uint64(a), uint64(c)}
	}, func([3]uint64, [3]uint64) {
		updateStats(rich, state)
		state.invalidate()
	})
	count := func(selected, all string, of func(Stats) int) func() string {
		return func() string {
			state.follow()
			if s.selValid {
				return fmt.Sprintf(selected, of(s.selected), of(s.all))
			}
			return fmt.Sprintf(all, of(s.all))
		}
	}
	look := style.Of(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
	rule()
	ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(14), style.Padding(4, 14), style.Justify(style.End)).Children(func() {
		ui.Show(func() bool { state.follow(); return state.mode() == modeText }, func() {
			contentWidthControl(doc, state, opts)
		})
		ui.Text(count(m.WordsOf, m.Words, func(s Stats) int { return s.Words })).Style(look)
		ui.Text(count(m.CharactersOf, m.Characters, func(s Stats) int { return s.Characters })).Style(look)
	})
}

package mdeditor

import (
	"fmt"
	"unicode"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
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
	results        chan statsResult
	selVersion     uint64
	selFrom, selTo int
	selValid       bool
	selected       Stats
}

type statsResult struct {
	generation int
	version    uint64
	stats      Stats
}

// updateStats brings the counts up to the document and the selection.
func updateStats(rich *richtext.Document, state *editorState) {
	s := &state.stats
	for {
		select {
		case r := <-s.results:
			if r.generation == s.generation {
				s.all, s.version, s.valid, s.busy = r.stats, r.version, true, false
			}
			continue
		default:
		}
		break
	}
	version := rich.Version()
	text := rich.Text()
	if (!s.valid || s.version != version) && !s.busy {
		if text.Len() <= statsAsyncRunes {
			s.all, s.version, s.valid = countText(text.String()), version, true
		} else {
			s.busy = true
			s.generation++
			generation, services := s.generation, state.services
			if s.results == nil {
				s.results = make(chan statsResult, 1)
			}
			results := s.results
			go func() {
				results <- statsResult{generation, version, countText(text.String())}
				services.Invalidate()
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
func buildStatusBar(c *ui.Context, doc *Document, state *editorState, opts Options) {
	m := state.m()
	s := &state.stats
	t := c.Theme()
	ui.Box(c).Height(1).FillWidth().Background(t.Border)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Padding(4, 14).Justify(ui.End).Children(func() {
		if state.source == nil && !state.sourceLoading {
			contentWidthControl(c, doc, state, opts)
		}
		var words, chars string
		if s.selValid {
			words = fmt.Sprintf(m.WordsOf, s.selected.Words, s.all.Words)
			chars = fmt.Sprintf(m.CharactersOf, s.selected.Characters, s.all.Characters)
		} else {
			words = fmt.Sprintf(m.Words, s.all.Words)
			chars = fmt.Sprintf(m.Characters, s.all.Characters)
		}
		ui.Text(c, words).FontSize(12).TextColor(t.TextMuted).SingleLine().Label(words)
		ui.Text(c, chars).FontSize(12).TextColor(t.TextMuted).SingleLine().Label(chars)
	})
}

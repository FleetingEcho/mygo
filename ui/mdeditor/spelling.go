package mdeditor

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// SpellingRange is a misspelled word: its runes in the text checked, from
// Start up to End.
type SpellingRange = struct{ Start, End int }

// Spelling checks the spelling of words, as plugins/spellcheck does with the
// system's checker. The editor calls it from goroutines of its own, more than
// one at a time.
type Spelling interface {
	// Check returns the misspelled words of text, a paragraph whose code,
	// addresses and the like are blanks. languages are the tags of
	// Options.SpellingLanguages, none for the user's own.
	Check(ctx context.Context, text string, languages []string) ([]SpellingRange, error)
	// Suggest returns the words meant by a misspelled one, the likeliest
	// first.
	Suggest(ctx context.Context, word string, languages []string) ([]string, error)
	// Learn adds a word to the user's dictionary, and Ignore has it pass until
	// the app quits.
	Learn(word string) error
	Ignore(word string) error
}

const (
	// spellingDelay is how long the text rests before it is checked.
	spellingDelay = 300 * time.Millisecond
	// spellingRunes is the longest paragraph checked.
	spellingRunes = 20_000
	// spellingKept bounds the paragraphs and the words remembered.
	spellingKept = 2000
	// spellingOffers is how many suggestions the menu has, and spellingAhead
	// how many words in view are looked up before it is asked for.
	spellingOffers = 5
	spellingAhead  = 64
)

// spellingState is what the editor knows of the spelling of its document. The
// UI thread's, but for the checker.
type spellingState struct {
	checker   Spelling
	languages []string
	rev       *ui.Signal[int] // counts what changes the marks
	// checked are the misspelled words of paragraphs, by their text as
	// checked, so that an answer never marks a text that has changed since.
	checked map[string][]SpellingRange
	// wrong are the words found misspelled, which show so in a paragraph being
	// edited until it is checked again.
	wrong map[string]bool
	// accepted are the words the user ignored or added.
	accepted    map[string]bool
	suggestions map[string][]string
	asked       map[string]bool // the words whose suggestions are on their way
	// typing says the word starting at typingAt is still being typed: it is
	// marked once the caret has left it.
	typing   bool
	typingAt int

	ctx     context.Context // of the control showing
	timer   func()
	running bool
	again   bool
	failed  bool
}

func (s *spellingState) init(opts Options) {
	s.rev = ui.NewSignal(0).OwnedWrite()
	if opts.ReadOnly {
		return
	}
	s.checker, s.languages = opts.Spelling, opts.SpellingLanguages
	s.checked, s.wrong = map[string][]SpellingRange{}, map[string]bool{}
	s.accepted, s.suggestions = map[string]bool{}, map[string][]string{}
}

func isCJK(r rune) bool {
	return r >= 0x2E80 && (unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo) ||
		r >= 0x3000 && r <= 0x303F || r >= 0xFF00 && r <= 0xFFEF)
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || r == '\'' || r == '’'
}

// spellingText returns the runes of the paragraph from start to end with
// blanks for what is no prose: code, objects, tags, pages, addresses, words
// with digits and text in Chinese, Japanese or Korean. It is empty when nothing
// is left to check.
func spellingText(text richtext.Text, start, end int) []rune {
	if st := text.ParagraphStyleAt(start); st.CodeBlock || st.Verbatim != richtext.NoVerbatim || end-start > spellingRunes {
		return nil
	}
	out := make([]rune, 0, end-start)
	for _, run := range text.Runs(start, end) {
		a := run.Attributes
		_, page := richtext.WikiTarget(a.Link)
		skip := a.Code || a.Tag != "" || a.Attachment != nil || page
		for _, r := range run.Text {
			if skip || unicode.IsSpace(r) || r == richtext.ObjectReplacement || isCJK(r) {
				r = ' '
			}
			out = append(out, r)
		}
	}
	blank := func(a, z int) {
		for i := a; i < z; i++ {
			out[i] = ' '
		}
	}
	for i := 0; i < len(out); i++ {
		// A tag of HTML, and a character by its name.
		var last rune
		switch {
		case i+1 >= len(out):
		case out[i] == '<' && (out[i+1] == '/' || unicode.IsLetter(out[i+1])):
			last = '>'
		case out[i] == '&' && (out[i+1] == '#' || unicode.IsLetter(out[i+1])):
			last = ';'
		}
		if last == 0 {
			continue
		}
		for z := i + 1; z < len(out) && out[z] != '<' && (last == '>' || out[z] != ' '); z++ {
			if out[z] == last {
				blank(i, z+1)
				i = z
				break
			}
		}
	}
	letters := false
	for i := 0; i < len(out); i++ {
		if out[i] == ' ' {
			continue
		}
		z := i
		for z < len(out) && out[z] != ' ' {
			z++
		}
		if isAddress(out[i:z]) {
			blank(i, z)
			i = z
			continue
		}
		for i < z {
			if !isWordRune(out[i]) {
				i++
				continue
			}
			a, digit := i, i > 0 && out[i-1] == '#'
			for i < z && isWordRune(out[i]) {
				digit = digit || unicode.IsDigit(out[i])
				i++
			}
			if digit {
				blank(a, i)
			} else {
				letters = true
			}
		}
	}
	if !letters {
		return nil
	}
	return out
}

// isAddress reports whether a word between blanks is an address, a path, a
// file's name or an identifier rather than prose.
func isAddress(word []rune) bool {
	slashes := 0
	for i, r := range word {
		inside := i > 0 && i+1 < len(word) && unicode.IsLetter(word[i-1]) && unicode.IsLetter(word[i+1])
		switch r {
		case '@', '\\', '_':
			return true
		case '.':
			if inside || i == 0 && len(word) > 1 && unicode.IsLetter(word[1]) {
				return true
			}
		case ':':
			if i+2 < len(word) && word[i+1] == '/' && word[i+2] == '/' {
				return true
			}
		case '/', '~':
			slashes++
			if i == 0 || slashes > 1 {
				return true
			}
		}
	}
	return false
}

// spellingRanges returns the misspelled words of the paragraph from start to
// end, and its text as checked.
func (s *spellingState) spellingRanges(text richtext.Text, start, end int) ([]SpellingRange, []rune) {
	runes := spellingText(text, start, end)
	if len(runes) == 0 {
		return nil, nil
	}
	found, ok := s.checked[string(runes)]
	if !ok {
		for i := 0; i < len(runes); i++ {
			if a := i; isWordRune(runes[i]) {
				for i < len(runes) && isWordRune(runes[i]) {
					i++
				}
				if s.wrong[string(runes[a:i])] {
					found = append(found, SpellingRange{Start: a, End: i})
				}
			}
		}
	}
	out := make([]SpellingRange, 0, len(found))
	for _, r := range found {
		if !s.accepted[string(runes[r.Start:r.End])] {
			out = append(out, r)
		}
	}
	return out, runes
}

// SetSpelling turns checking the document's spelling (Options.Spelling) on or
// off, as the switch in the settings does; it is on until then. It does not
// call Options.OnSpelling. Call it on the UI thread.
func (d *Document) SetSpelling(on bool) {
	if d.spelling == nil {
		d.spelling = ui.NewSignal(on)
		return
	}
	d.spelling.Set(on)
}

func (d *Document) spellingSignal() *ui.Signal[bool] {
	if d.spelling == nil {
		d.spelling = ui.NewSignal(true)
	}
	return d.spelling
}

// spellingOn reports whether the spelling of the document is checked.
func (state *editorState) spellingOn() bool {
	s := &state.spelling
	return s.checker != nil && !s.failed && state.doc.spelling.Get()
}

// spellingMarks is richtext.EditorOptions.Marks.
func (state *editorState) spellingMarks(start, end int) []richtext.Mark {
	s := &state.spelling
	if !state.spellingOn() {
		return nil
	}
	found, _ := s.spellingRanges(state.doc.Text(), start, end)
	_, caret := state.doc.Selection()
	typing := s.typing && state.text.Focused()
	marks := make([]richtext.Mark, 0, len(found))
	for _, r := range found {
		if typing && start+r.Start <= caret && caret <= start+r.End {
			continue
		}
		marks = append(marks, richtext.Mark{Start: r.Start, End: r.End, Color: style.Palette.Danger})
	}
	return marks
}

func (s *spellingState) changed() { s.rev.Set(s.rev.Peek() + 1) }

// buildSpelling checks the paragraphs in view once they rest.
func buildSpelling(doc *Document, state *editorState) {
	s := &state.spelling
	if s.checker == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.ctx, s.running, s.again = ctx, false, false
	s.asked = map[string]bool{}
	ui.OnCleanup(func() {
		cancel()
		if s.timer != nil {
			s.timer()
			s.timer = nil
		}
	})
	type view struct {
		version   uint64
		first, to richtext.ParagraphBox
		on        bool
	}
	ui.Watch(func() view {
		v := view{version: doc.Rich().Version(), on: doc.spelling.Get()}
		if boxes := state.geometry.boxes.Get(); len(boxes) > 0 {
			v.first, v.to = boxes[0], boxes[len(boxes)-1]
		}
		return v
	}, func(now, before view) {
		if now.on != before.on {
			s.changed()
		}
		if s.timer != nil {
			s.timer()
		}
		s.timer = state.c.After(spellingDelay, func() {
			s.timer = nil
			state.checkSpelling()
		})
	})
	type caret struct {
		version      uint64
		anchor, head int
	}
	ui.Watch(func() caret {
		a, c := doc.Selection()
		return caret{doc.Rich().Version(), a, c}
	}, func(now, before caret) {
		text := doc.Text()
		at := wordStart(text, now.head)
		was, wasAt := s.typing, s.typingAt
		inWord := now.anchor == now.head && at < now.head
		if now.version != before.version {
			s.typing, s.typingAt = inWord, at
		} else {
			s.typing = s.typing && inWord && at == s.typingAt
		}
		if was != s.typing || was && wasAt != s.typingAt {
			s.changed()
		}
		if _, word, ok := state.misspelledAt(now.anchor, now.head); ok {
			state.suggestFor([]string{word})
		}
	})
}

// wordStart returns where the word that ends at, or holds, rune i starts, i
// for none.
func wordStart(text richtext.Text, i int) int {
	start, _ := text.ParagraphRange(i)
	before := []rune(text.Slice(max(start, i-completionQuery), i).String())
	for n := len(before); n > 0 && isWordRune(before[n-1]); n-- {
		i--
	}
	return i
}

// checkSpelling checks the paragraphs in view that have not been.
func (state *editorState) checkSpelling() {
	s := &state.spelling
	if s.running {
		s.again = true
		return
	}
	if !ui.Untrack(state.spellingOn) {
		return
	}
	text := ui.Untrack(state.doc.Text)
	var texts []string
	seen := map[string]bool{}
	for _, box := range state.geometry.boxes.Peek() {
		if box.Start > text.Len() {
			break
		}
		start, end := text.ParagraphRange(box.Start)
		t := string(spellingText(text, start, end))
		if _, ok := s.checked[t]; t != "" && !ok && !seen[t] {
			seen[t] = true
			texts = append(texts, t)
		}
	}
	if len(texts) == 0 {
		return
	}
	s.running = true
	ctx, checker, languages := s.ctx, s.checker, s.languages
	go func() {
		found := make([][]SpellingRange, 0, len(texts))
		var err error
		for _, t := range texts {
			var ranges []SpellingRange
			if ranges, err = checker.Check(ctx, t, languages); err != nil {
				break
			}
			found = append(found, ranges)
		}
		state.post(func() {
			if ctx.Err() == nil {
				state.spellingFound(texts[:len(found)], found, err)
			}
		})
	}()
}

// spellingFound marks what a check found.
func (state *editorState) spellingFound(texts []string, found [][]SpellingRange, err error) {
	s := &state.spelling
	s.running = false
	if len(s.checked)+len(texts) > spellingKept {
		s.checked = map[string][]SpellingRange{}
	}
	if len(s.wrong) > spellingKept {
		s.wrong = map[string]bool{}
	}
	var words []string
	for i, t := range texts {
		runes := []rune(t)
		var ranges []SpellingRange
		for _, r := range found[i] {
			if r.Start < 0 || r.End > len(runes) || r.Start >= r.End {
				continue
			}
			word := string(runes[r.Start:r.End])
			// A checker that joins what blanks part found no word.
			if strings.ContainsRune(word, ' ') {
				continue
			}
			ranges = append(ranges, r)
			s.wrong[word] = true
			words = append(words, word)
		}
		s.checked[t] = ranges
	}
	if err != nil {
		// A checker that fails once would at every pause.
		s.failed = true
		if !errors.Is(err, errors.ErrUnsupported) {
			state.report(err)
		}
	}
	s.changed()
	state.suggestFor(words[:min(len(words), spellingAhead)])
	if s.again {
		s.again = false
		state.checkSpelling()
	}
}

// suggestFor looks up what misspelled words may mean, so that the menu has it
// as it opens.
func (state *editorState) suggestFor(words []string) {
	s := &state.spelling
	var want []string
	for _, w := range words {
		if _, ok := s.suggestions[w]; !ok && !s.asked[w] && !s.accepted[w] {
			s.asked[w] = true
			want = append(want, w)
		}
	}
	if len(want) == 0 {
		return
	}
	ctx, checker, languages := s.ctx, s.checker, s.languages
	go func() {
		for _, w := range want {
			found, err := checker.Suggest(ctx, w, languages)
			state.post(func() {
				if ctx.Err() != nil {
					return
				}
				delete(s.asked, w)
				if err != nil {
					return
				}
				if len(s.suggestions) >= spellingKept {
					s.suggestions = map[string][]string{}
				}
				s.suggestions[w] = found
			})
		}
	}()
}

// misspelledAt returns the misspelled word that the caret is in or at the edge
// of, or that is selected, and where it starts.
func (state *editorState) misspelledAt(anchor, caret int) (at int, word string, ok bool) {
	s := &state.spelling
	if !ui.Untrack(state.spellingOn) {
		return 0, "", false
	}
	a, z := min(anchor, caret), max(anchor, caret)
	text := ui.Untrack(state.doc.Text)
	start, end := text.ParagraphRange(a)
	if z > end {
		return 0, "", false
	}
	found, runes := s.spellingRanges(text, start, end)
	for _, r := range found {
		if start+r.Start <= a && z <= start+r.End && (a == z || z-a == r.End-r.Start) {
			return start + r.Start, string(runes[r.Start:r.End]), true
		}
	}
	return 0, "", false
}

// spellingMenu puts what a misspelled word may mean above the context menu.
func (state *editorState) spellingMenu(m *ui.Menu) {
	s := &state.spelling
	if s.checker == nil || state.listOpen() {
		return
	}
	anchor, caret := state.doc.Selection()
	at, word, ok := state.misspelledAt(anchor, caret)
	if !ok {
		return
	}
	msg := state.m()
	offers, known := s.suggestions[word]
	for _, with := range offers[:min(len(offers), spellingOffers)] {
		m.Item(with).OnClick(func() {
			replaceWord(state.doc, at, word, with)
			state.focusText()
		})
	}
	if known && len(offers) == 0 {
		m.Item(msg.NoSuggestions).Disabled(true)
	}
	if known {
		m.Separator()
	}
	m.Item(msg.IgnoreWord).OnClick(func() { state.acceptWord(word, s.checker.Ignore) })
	m.Item(msg.LearnWord).OnClick(func() { state.acceptWord(word, s.checker.Learn) })
	m.Separator()
}

// acceptWord takes a word for right, and tells the checker with tell.
func (state *editorState) acceptWord(word string, tell func(string) error) {
	s := &state.spelling
	s.accepted[word] = true
	s.changed()
	go func() {
		if err := tell(word); err != nil {
			state.post(func() {
				delete(s.accepted, word)
				s.changed()
				state.report(err)
			})
		}
	}()
}

// replaceWord writes with in place of the word at at, in one step of undo. The
// letters the two share stay as they are, and the others look like those they
// replace.
func replaceWord(doc *Document, at int, word, with string) {
	old, now := []rune(word), []rune(with)
	text := doc.Text()
	if at+len(old) > text.Len() || text.Slice(at, at+len(old)).String() != word {
		return
	}
	head := 0
	for head < len(old) && head < len(now) && old[head] == now[head] {
		head++
	}
	tail := 0
	for tail < len(old)-head && tail < len(now)-head && old[len(old)-1-tail] == now[len(now)-1-tail] {
		tail++
	}
	from, to := at+head, at+len(old)-tail
	attrs := text.AttributesAt(from)
	if from == to && from > at {
		attrs = text.AttributesAt(from - 1)
	}
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(from, to, string(now[head:len(now)-tail]), attrs)
		e.Select(at+len(now), at+len(now))
	})
}

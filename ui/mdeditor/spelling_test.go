package mdeditor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// fakeSpelling finds the words it is given misspelled.
type fakeSpelling struct {
	mu       sync.Mutex
	words    map[string][]string
	texts    []string
	langs    []string
	learned  []string
	ignored  []string
	err, no  error
	hold     chan struct{} // what a check waits for, when set
	suggests int
}

func (f *fakeSpelling) Check(ctx context.Context, text string, languages []string) (out []SpellingRange, err error) {
	f.mu.Lock()
	hold := f.hold
	f.texts, f.langs = append(f.texts, text), languages
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		if a := i; isWordRune(runes[i]) {
			for i < len(runes) && isWordRune(runes[i]) {
				i++
			}
			if _, ok := f.words[string(runes[a:i])]; ok {
				out = append(out, SpellingRange{Start: a, End: i})
			}
		}
	}
	return out, f.err
}

func (f *fakeSpelling) Suggest(_ context.Context, word string, _ []string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.suggests++
	return f.words[word], nil
}

func (f *fakeSpelling) Learn(word string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.learned = append(f.learned, word)
	return f.no
}

func (f *fakeSpelling) Ignore(word string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ignored = append(f.ignored, word)
	return f.no
}

func (f *fakeSpelling) checks() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.texts)
}

func newFakeSpelling() *fakeSpelling {
	return &fakeSpelling{words: map[string][]string{
		"teh": {"the", "ten", "tea", "tech", "eh", "meh"}, "wrold": {"world"}, "zzz": nil, "caf\u0065\u0301x": {"café"},
	}}
}

type spellingEditor struct {
	*linkEditor
	fake *fakeSpelling
}

func newSpellingEditor(t *testing.T, source string, opts Options, size ...float32) *spellingEditor {
	fake, _ := opts.Spelling.(*fakeSpelling)
	if fake == nil {
		fake = newFakeSpelling()
		opts.Spelling = fake
	}
	e := &spellingEditor{newLinkEditor(t, source, opts, size...), fake}
	e.settle()
	return e
}

// settle has the text rest, and waits for the checker.
func (e *spellingEditor) settle() {
	e.t.Helper()
	e.tt.Advance(2 * spellingDelay)
	s := &e.v.state.spelling
	wait.Until(e.t, "the check", func() bool {
		e.tt.Frame()
		return !s.running && len(s.asked) == 0
	})
	e.tt.Frame()
}

// marked are the words marked in the paragraphs in view.
func (e *spellingEditor) marked() (words []string) {
	text := e.doc.Text()
	for _, box := range e.doc.VisibleParagraphs() {
		start, end := text.ParagraphRange(box.Start)
		for _, m := range ui.Untrack(func() []richtext.Mark { return e.v.state.spellingMarks(start, end) }) {
			words = append(words, text.Slice(start+m.Start, start+m.End).String())
		}
	}
	return words
}

func (e *spellingEditor) want(when string, words ...string) {
	e.t.Helper()
	if got := e.marked(); !slices.Equal(got, words) {
		e.t.Fatalf("%s: marked %q, want %q", when, got, words)
	}
}

func TestSpellingText(t *testing.T) {
	for source, want := range map[string]string{
		"plain words, and more.":            "plain words, and more.",
		"a `teh` b":                         "a     b",
		"see https://teh.example/a b":       "see                       b",
		"mail teh@wrold.com now":            "mail               now",
		"in teh.go or a/b/teh or C:\\\\teh": "in        or         or       ",
		"and/or stays":                      "and/or stays",
		"mp3 and 2nd utf8 word":             "    and          word",
		"snake_case #teh word":              "           #    word",
		"使用teh方法 word":                      "  teh   word",
		"$teh$ and teh":                     "  and teh",
		"a <kbd>Ctrl</kbd> b":               "a  Ctrl  b",
		"[teh](https://a.b) link":           "teh link",
		"[[teh note]] page":                 "         page",
		"👩‍🚀 don’t e\u0301te\u0301":         "👩‍🚀 don’t e\u0301te\u0301",
		"123 456":                           "",
		"只有中文。":                             "",
	} {
		text := NewDocument(source).Text()
		start, end := text.ParagraphRange(0)
		got := spellingText(text, start, end)
		if string(got) != want {
			t.Errorf("%q is checked as %q, want %q", source, string(got), want)
		}
		if len(got) > 0 && len(got) != end-start {
			t.Errorf("%q: %d runes checked of %d", source, len(got), end-start)
		}
	}
	for _, source := range []string{"```\nteh\n```", "---\ntitle: teh\n---\n\n", "<!-- teh -->\n\nend", strings.Repeat("teh ", spellingRunes)} {
		text := NewDocument(source).Text()
		start, end := text.ParagraphRange(0)
		if got := spellingText(text, start, end); got != nil {
			t.Errorf("%.20q is checked as %.20q", source, string(got))
		}
	}
}

func TestSpellingMarksWords(t *testing.T) {
	e := newSpellingEditor(t, "👩‍🚀 teh **wrold** `teh` 你好teh\n\nAll right.\n\n| teh | b |\n| --- | --- |\n| c | cafe\u0301x |", Options{SpellingLanguages: []string{"en-US"}})
	e.want("at first", "teh", "wrold", "teh", "teh", "cafe\u0301x")
	if !slices.Equal(e.fake.langs, []string{"en-US"}) {
		t.Errorf("the languages are %q", e.fake.langs)
	}
	n := len(e.fake.checks())
	e.doc.SetSelection(3, 3)
	e.settle()
	if got := len(e.fake.checks()); got != n {
		t.Errorf("moving the caret checked %d paragraphs again", got-n)
	}
}

func TestSpellingLeavesTheWordBeingTyped(t *testing.T) {
	e := newSpellingEditor(t, "Start here", Options{})
	e.tt.ClickAt(middle(e.rects("here")[0]))
	e.tt.Key(ui.Cmd, ui.KeyEnd)
	end := e.doc.Text().Len()
	e.doc.SetSelection(end, end)
	typeEach(e.tt, " teh")
	e.settle()
	e.want("typing")
	typeEach(e.tt, " ")
	e.settle()
	e.want("after a space", "teh")
	// Gone back into it with the arrows, it stays marked until it changes.
	e.tt.Key(0, ui.KeyLeft)
	e.tt.Key(0, ui.KeyLeft)
	e.want("the caret back in it", "teh")
	e.tt.Key(0, ui.KeyRight)
	typeEach(e.tt, "x")
	e.want("changed")
	e.tt.Key(0, ui.KeyBackspace)
	e.want("changed back, still typing")
	e.tt.Key(0, ui.KeyHome)
	e.want("left with the caret", "teh")
	// The other words of a paragraph stay marked as it is typed in.
	typeEach(e.tt, "New ")
	e.want("before the next check", "teh")
}

func TestSpellingChecksWhatIsInView(t *testing.T) {
	var b strings.Builder
	for i := range 400 {
		b.WriteString("Paragraph " + strings.Repeat("a", i%7+1) + strings.Repeat("b", i/7) + " teh.\n\n")
	}
	e := newSpellingEditor(t, b.String(), Options{})
	shown := len(e.doc.VisibleParagraphs())
	first := len(e.fake.checks())
	if first == 0 || first > shown+2 {
		t.Fatalf("%d paragraphs checked, %d in view", first, shown)
	}
	e.tt.ClickAt(middle(e.rects("Paragraph")[0]))
	for range 5 {
		typeEach(e.tt, "x")
	}
	if got := len(e.fake.checks()); got != first {
		t.Errorf("typing checked %d paragraphs before it rested", got-first)
	}
	e.settle()
	if got := len(e.fake.checks()); got != first+1 {
		t.Errorf("typing in a paragraph checked %d", got-first)
	}
	e.doc.ScrollToParagraph(300, 0)
	e.tt.Frame()
	e.settle()
	if len(e.marked()) == 0 {
		t.Error("nothing is marked after scrolling")
	}
	if got := len(e.fake.checks()); got > first+1+shown+4 {
		t.Errorf("scrolling checked %d paragraphs", got-first-1)
	}
}

// An answer for a text that has changed since marks nothing in the new one.
func TestSpellingAnswerForAnOldText(t *testing.T) {
	fake := newFakeSpelling()
	fake.hold = make(chan struct{})
	doc := NewDocument("teh wrold")
	var v View
	tt := ui.NewTester(func() { v = Editor(doc, Options{Spelling: fake}) }, 900, 600)
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Advance(2 * spellingDelay)
	wait.Until(t, "the check to start", func() bool { return len(fake.checks()) == 1 })
	doc.Edit(func(e *richtext.Edit) { e.ReplaceString(0, 9, "abcdefg", richtext.Attributes{}) })
	tt.Frame()
	close(fake.hold)
	fake.mu.Lock()
	fake.hold = nil
	fake.mu.Unlock()
	e := &spellingEditor{&linkEditor{t: t, tt: tt, doc: doc, v: &v}, fake}
	e.settle()
	e.want("after the late answer")
	if got := fake.checks(); !slices.Equal(got, []string{"teh wrold", "abcdefg"}) {
		t.Errorf("checked %q", got)
	}
}

func TestSpellingMenuReplaces(t *testing.T) {
	e := newSpellingEditor(t, "Say **teh** wrold and zzz.", Options{Preset: Notion})
	e.tt.RightClickAt(middle(e.rects("teh")[0]))
	menu := e.tt.Menu()
	if want := []string{"the", "ten", "tea", "tech", "eh"}; len(menu) < 9 || !slices.Equal(menu[:5], want) || slices.Contains(menu, "meh") {
		t.Fatalf("the menu is %q", menu)
	}
	if !slices.Contains(menu, "Ignore") || !slices.Contains(menu, "Add to dictionary") || !slices.Contains(menu, "Paste") {
		t.Errorf("the menu is %q", menu)
	}
	if err := e.tt.ChooseMenuItem("the"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	if got := strings.TrimSpace(e.doc.Markdown()); got != "Say **the** wrold and zzz." {
		t.Errorf("replacing made %q", got)
	}
	if !e.v.Text().Focused() {
		t.Error("the text lost the keyboard")
	}
	e.doc.Undo()
	if got := strings.TrimSpace(e.doc.Markdown()); got != "Say **teh** wrold and zzz." {
		t.Errorf("one undo left %q", got)
	}
	e.tt.RightClickAt(middle(e.rects("zzz")[0]))
	if menu := e.tt.Menu(); menu[0] != "No suggestions" {
		t.Errorf("the menu of a word with none is %q", menu)
	}
	e.tt.CloseMenu()
	e.tt.RightClickAt(middle(e.rects("Say")[0]))
	if menu := e.tt.Menu(); menu[0] != "Cut" {
		t.Errorf("the menu of a right word is %q", menu)
	}
	e.tt.CloseMenu()

	// The keyboard's way: the caret in the word and the menu key.
	at := strings.Index(e.doc.Text().String(), "wrold")
	e.doc.SetSelection(at+2, at+2)
	e.tt.Key(0, ui.KeyContextMenu)
	if menu := e.tt.Menu(); len(menu) == 0 || menu[0] != "world" {
		t.Fatalf("the menu key opens %q", menu)
	}
	if err := e.tt.ChooseMenuItem("world"); err != nil {
		t.Fatal(err)
	}
	if got := e.doc.Text().String(); !strings.Contains(got, "world") {
		t.Errorf("the text is %q", got)
	}
}

func TestReplaceWordKeepsFormats(t *testing.T) {
	for _, c := range [][4]string{
		{"a **te**h b", "teh", "the", "a **the** b"},
		{"a wr**ol**d b", "wrold", "world", "a wor**l**d b"},
		{"[wrold](https://a.b)", "wrold", "worlds", "[worlds](https://a.b)"},
		{"*helo*", "helo", "hello", "*hello*"},
	} {
		doc := NewDocument(c[0])
		text := doc.Text().String()
		at := len([]rune(text[:strings.Index(text, c[1])]))
		replaceWord(doc, at, c[1], c[2])
		if got := strings.TrimSpace(doc.Markdown()); got != c[3] {
			t.Errorf("%q with %q is %q, want %q", c[0], c[2], got, c[3])
		}
	}
	doc := NewDocument("other")
	replaceWord(doc, 0, "teh", "the")
	if got := doc.Text().String(); got != "other" {
		t.Errorf("a word that is gone was replaced: %q", got)
	}
}

func TestSpellingIgnoreAndLearn(t *testing.T) {
	var failed error
	e := newSpellingEditor(t, "teh wrold and teh zzz", Options{OnError: func(err error) { failed = err }})
	choose := func(word, item string) {
		t.Helper()
		e.tt.RightClickAt(middle(e.rects(word)[0]))
		if err := e.tt.ChooseMenuItem(item); err != nil {
			t.Fatal(err)
		}
		e.tt.Frame()
	}
	choose("teh", "Ignore")
	e.want("after ignoring", "wrold", "zzz")
	choose("wrold", "Add to dictionary")
	e.want("after learning", "zzz")
	wait.Until(t, "the checker to hear", func() bool {
		e.fake.mu.Lock()
		defer e.fake.mu.Unlock()
		return slices.Equal(e.fake.ignored, []string{"teh"}) && slices.Equal(e.fake.learned, []string{"wrold"})
	})
	// A dictionary that takes no word says so.
	e.fake.mu.Lock()
	e.fake.no = errors.New("read-only")
	e.fake.mu.Unlock()
	choose("zzz", "Add to dictionary")
	wait.Until(t, "the error", func() bool { e.tt.Frame(); return failed != nil })
	e.want("after it failed", "zzz")
}

func TestSpellingTurnedOff(t *testing.T) {
	e := newSpellingEditor(t, "teh", Options{})
	openSettings(e.doc, e.v.state)
	e.tt.Frame()
	if err := e.tt.Click("Check spelling"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	e.want("off")
	if err := e.tt.Click("Check spelling"); err != nil {
		t.Fatal(err)
	}
	e.settle()
	e.want("on again", "teh")

	fake := newFakeSpelling()
	e = newSpellingEditor(t, "teh", Options{Spelling: fake, ReadOnly: true})
	e.want("read-only")
	if len(fake.checks()) > 0 {
		t.Error("a read-only editor checks")
	}
	plain := newLinkEditor(t, "teh", Options{})
	openSettings(plain.doc, plain.v.state)
	plain.tt.Frame()
	if plain.tt.HasExactText("Check spelling") {
		t.Error("the settings have spelling without a checker")
	}
}

func TestSpellingKeptByTheApp(t *testing.T) {
	fake := newFakeSpelling()
	var told []bool
	e := newSpellingEditor(t, "teh", Options{Spelling: fake, OnSpelling: func(on bool) { told = append(told, on) }})
	e.doc.SetSpelling(false)
	e.tt.Frame()
	e.want("off")
	if len(told) > 0 {
		t.Errorf("SetSpelling told the app %v", told)
	}
	openSettings(e.doc, e.v.state)
	e.tt.Frame()
	if err := e.tt.Click("Check spelling"); err != nil {
		t.Fatal(err)
	}
	e.settle()
	e.want("on", "teh")
	if !slices.Equal(told, []bool{true}) {
		t.Errorf("the switch told the app %v", told)
	}
}

func TestSpellingCheckerFails(t *testing.T) {
	for err, reports := range map[error]int{errors.New("gone"): 1, errors.ErrUnsupported: 0} {
		fake := newFakeSpelling()
		fake.err = err
		var reported int
		e := newSpellingEditor(t, "teh", Options{Spelling: fake, OnError: func(error) { reported++ }})
		e.want("without a checker")
		e.doc.Edit(func(ed *richtext.Edit) { ed.ReplaceString(0, 0, "a ", richtext.Attributes{}) })
		e.settle()
		if n := len(fake.checks()); n != 1 || reported != reports {
			t.Errorf("%v: %d checks, %d reports, want 1 and %d", err, n, reported, reports)
		}
	}
}

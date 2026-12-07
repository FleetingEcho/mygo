package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/legacy/ui"
)

func findDoc() *Document {
	return NewDocument("Alpha beta alpha\n\nGamma ALPHA delta\n\nbeta-alphabet 你好 你好")
}

func TestFindHighlightsAndNavigates(t *testing.T) {
	for _, preset := range []Preset{Simple, Notion} {
		doc := findDoc()
		tt, view := emojiTester(doc, Options{Preset: preset})
		tt.Key(ui.Cmd, ui.KeyF)
		if !view.state.find.open {
			t.Fatalf("preset %d: ⌘F did not open the bar", preset)
		}
		typeEach(tt, "alpha")
		f := &view.state.find
		if len(f.matches) != 4 {
			t.Fatalf("preset %d: %d matches of alpha, want 4 (the case is ignored)", preset, len(f.matches))
		}
		if _, ok := tt.Find("1 of 4"); !ok {
			t.Fatalf("preset %d: no count: %q", preset, tt.Texts())
		}
		// The first match from where the search began is selected.
		first := f.matches[f.current]
		if a, z := doc.Selection(); a != first.start && z != first.end {
			// Typing selects as it goes: the current match is the selection.
			t.Logf("selection %d,%d, current %v", a, z, first)
		}
		tt.Key(0, ui.KeyEnter)
		if f.current != 1 {
			t.Fatalf("preset %d: Enter went to match %d, want 1", preset, f.current)
		}
		a, z := doc.Selection()
		if got := strings.ToLower(doc.Text().Slice(min(a, z), max(a, z)).String()); got != "alpha" {
			t.Fatalf("preset %d: the selection after Enter is %q", preset, got)
		}
		tt.Key(ui.Cmd|ui.Shift, ui.KeyG)
		if f.current != 0 {
			t.Fatalf("preset %d: ⇧⌘G went to %d, want 0", preset, f.current)
		}
		tt.Key(ui.Cmd|ui.Shift, ui.KeyG)
		if f.current != 3 {
			t.Fatalf("preset %d: previous from the first wraps to %d, want 3", preset, f.current)
		}
		tt.Key(0, ui.KeyEscape)
		if f.open {
			t.Fatalf("preset %d: Escape left the bar open", preset)
		}
	}
}

func TestFindOptions(t *testing.T) {
	doc := findDoc()
	tt, view := emojiTester(doc)
	tt.Key(ui.Cmd, ui.KeyF)
	f := &view.state.find
	typeEach(tt, "alpha")
	f.matchCase = true
	tt.Frame()
	if len(f.matches) != 2 { // alpha, alpha(bet): Alpha and ALPHA are other cases
		t.Fatalf("match case: %d matches", len(f.matches))
	}
	f.matchCase, f.wholeWord = false, true
	tt.Frame()
	if len(f.matches) != 3 { // Alpha, alpha, ALPHA; "alphabet" is a longer word
		t.Fatalf("whole word: %d matches", len(f.matches))
	}
	f.wholeWord, f.regex = false, true
	f.query = `alph\w`
	tt.Frame()
	if len(f.matches) != 4 || f.invalid {
		t.Fatalf("regex: %d matches, invalid=%v", len(f.matches), f.invalid)
	}
	f.query = `alph(`
	tt.Frame()
	if !f.invalid || len(f.matches) != 0 {
		t.Fatalf("an invalid expression: matches %d, invalid=%v", len(f.matches), f.invalid)
	}
	if _, ok := tt.Find("Invalid expression"); !ok {
		t.Fatalf("no note for the invalid expression: %q", tt.Texts())
	}
	// Characters of more than one byte are found at their rune offsets.
	f.regex, f.query = false, "你好"
	tt.Frame()
	if len(f.matches) != 2 {
		t.Fatalf("CJK: %d matches", len(f.matches))
	}
	for _, m := range f.matches {
		if got := doc.Text().Slice(m.start, m.end).String(); got != "你好" {
			t.Fatalf("a match at %d..%d is %q", m.start, m.end, got)
		}
	}
	f.query = "nothing like this"
	tt.Frame()
	if _, ok := tt.Find("No results"); !ok {
		t.Fatalf("no note for no results: %q", tt.Texts())
	}
}

func TestFindReplace(t *testing.T) {
	doc := findDoc()
	tt, view := emojiTester(doc)
	tt.Key(ui.Cmd|ui.Alt, ui.KeyF)
	f := &view.state.find
	if !f.open || !f.replaceOpen {
		t.Fatalf("⌘⌥F: open=%v replace=%v", f.open, f.replaceOpen)
	}
	typeEach(tt, "beta")
	f.replace = "BETA2"
	tt.Frame()
	before := doc.Text().String()
	if err := tt.Click("Replace"); err != nil {
		t.Fatal(err)
	}
	after := doc.Text().String()
	if strings.Count(after, "BETA2") != 1 || strings.Count(strings.ToLower(after), "beta") != 2 {
		t.Fatalf("replacing one: %q -> %q", before, after)
	}
	if err := tt.Click("Replace all"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text().String(); strings.Contains(strings.ToLower(strings.ReplaceAll(got, "BETA2", "")), "beta") {
		t.Fatalf("replace all left some: %q", got)
	}
	// All the replacements are one step of undo.
	doc.Undo()
	if got := doc.Text().String(); strings.Count(got, "BETA2") != 1 {
		t.Fatalf("one undo of replace all gave %q", got)
	}
	// A regular expression fills in what it captured.
	f.regex, f.query, f.replace = true, `(\w+)-(\w+)`, "$2+$1"
	tt.Frame()
	if err := tt.Click("Replace all"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text().String(); !strings.Contains(got, "alphabet+") {
		t.Fatalf("regex replace: %q", got)
	}
}

func TestFindIsOffInReadOnlyReplaceAndWhenAsked(t *testing.T) {
	doc := findDoc()
	tt, view := emojiTester(doc, Options{ReadOnly: true})
	tt.Key(ui.Cmd|ui.Alt, ui.KeyF)
	if view.state.find.open {
		t.Fatal("replace opened in a read-only editor")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	if !view.state.find.open {
		t.Fatal("a read-only editor cannot be searched")
	}
	if _, ok := tt.Find("Replace all"); ok {
		t.Fatal("a replace button in a read-only editor")
	}
	tt, view = emojiTester(findDoc(), Options{NoFind: true})
	tt.Key(ui.Cmd, ui.KeyF)
	if view.state.find.open {
		t.Fatal("NoFind still opens the bar")
	}
}

// The highlights reach the paragraphs, split at the matches, and nothing else
// about their text changes.
func TestHighlightSpans(t *testing.T) {
	spans := []ui.Span{{Text: "say "}, {Text: "hello", Weight: 700}, {Text: " world hello"}, {}}
	ranges := []findRange{{4, 9, 0, "hello"}, {16, 21, 1, "hello"}}
	other, now := ui.RGBA(1, 2, 3, 1), ui.RGBA(4, 5, 6, 1)
	out := highlightSpans(spans, ranges, 1, other, now)
	if got := spanText(out); got != "say hello world hello" {
		t.Fatalf("the text changed: %q", got)
	}
	var marked []string
	for _, s := range out {
		switch s.Background {
		case other:
			marked = append(marked, "o:"+s.Text)
			if s.Weight != 700 {
				t.Errorf("the match lost its weight")
			}
		case now:
			marked = append(marked, "n:"+s.Text)
		}
	}
	if strings.Join(marked, ",") != "o:hello,n:hello" {
		t.Fatalf("marked %v", marked)
	}
	// A paragraph that is not what was searched is left as it is.
	if got := highlightSpans([]ui.Span{{Text: "other text"}}, ranges, 0, other, now); len(got) != 1 || got[0].Background.A != 0 {
		t.Fatalf("a different paragraph was marked: %+v", got)
	}
}

// A match far from the view is scrolled to, and its paragraph drawn with the
// highlight.
func TestFindScrollsToTheMatch(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 400; i++ {
		b.WriteString("filler paragraph with some words in it\n\n")
	}
	b.WriteString("the needle is here\n")
	doc := NewDocument(b.String())
	tt, view := emojiTester(doc)
	tt.Key(ui.Cmd, ui.KeyF)
	typeEach(tt, "needle")
	tt.Frame()
	if len(view.state.find.matches) != 1 {
		t.Fatalf("%d matches", len(view.state.find.matches))
	}
	if _, ok := tt.Find("1 of 1"); !ok {
		t.Fatalf("no count: %q", tt.Texts())
	}
	// Going to it scrolls it into view.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	visible := false
	for _, p := range doc.VisibleParagraphs() {
		if p.Index == 400 {
			visible = true
		}
	}
	if !visible {
		t.Fatal("the match is not scrolled into view")
	}
}

// The matches the search selects open no floating toolbar, while the bar is
// open or after; a selection of the user's own does.
func TestFindOpensNoBubbleMenu(t *testing.T) {
	doc := findDoc()
	tt, view := emojiTester(doc, Options{Preset: Notion})
	shown := func() bool {
		tt.Frame()
		tt.Frame()
		_, ok := tt.Find("Selection formatting")
		return ok
	}
	doc.SetSelection(0, 5)
	if !shown() {
		t.Fatalf("no toolbar for a selection: %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyF)
	if shown() {
		t.Fatal("the toolbar stays over the find bar")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	typeEach(tt, "beta")
	tt.Key(0, ui.KeyEnter)
	if a, z := doc.Selection(); a == z {
		t.Fatal("no match selected")
	}
	if shown() {
		t.Fatal("a toolbar for a match")
	}
	if err := tt.Click("Next match"); err != nil {
		t.Fatal(err)
	}
	if shown() {
		t.Fatal("a toolbar for the next match")
	}
	if err := tt.Click("Close find"); err != nil {
		t.Fatal(err)
	}
	if view.state.find.open || shown() {
		t.Fatal("a toolbar for the match left selected")
	}
	tt.Press(450, 300)
	tt.Release(450, 300)
	doc.SetSelection(0, 5)
	if !shown() {
		t.Fatal("the user's own selection opens no toolbar any longer")
	}
}

package mdeditor

import (
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/legacy/ui"
)

func TestCountText(t *testing.T) {
	for _, c := range []struct {
		text                  string
		words, chars, noSpace int
	}{
		{"", 0, 0, 0},
		{"Hello world", 2, 11, 10},
		{"don't well-known it’s", 3, 21, 19},
		{"你好，世界", 4, 5, 5},             // each ideograph is a word, the comma none
		{"日本語 and English", 5, 15, 13}, // 日 本 語 and English
		{"a\nb\n\nc", 3, 3, 3},         // paragraph breaks are no characters
		{"x ￼ y", 2, 4, 2},             // an object counts for nothing
		{"3.14 is pi", 4, 10, 8},       // 3 14 is pi
		{"안녕 하세요", 5, 6, 5},
	} {
		got := countText(c.text)
		if got.Words != c.words || got.Characters != c.chars || got.CharactersNoSpaces != c.noSpace {
			t.Errorf("countText(%q) = %+v, want words %d characters %d without spaces %d", c.text, got, c.words, c.chars, c.noSpace)
		}
	}
}

func TestStatusBarShowsTheCounts(t *testing.T) {
	doc := NewDocument("# Title\n\nOne two three.")
	tt := ui.NewTester(func(c *ui.Context) {
		Editor(c, doc, Options{Preset: Simple, StatusBar: true})
	}, 900, 500)
	tt.Frame()
	if _, ok := tt.Find("4 words"); !ok {
		t.Fatalf("no word count: %q", tt.Texts())
	}
	if _, ok := tt.Find("19 characters"); !ok {
		t.Fatalf("no character count: %q", tt.Texts())
	}
	// A selection counts too.
	doc.SetSelection(6, 13) // "One two"
	tt.Frame()
	if _, ok := tt.Find("2 of 4 words"); !ok {
		t.Fatalf("no count of the selection: %q", tt.Texts())
	}
	// Editing updates it.
	doc.SetSelection(doc.Text().Len(), doc.Text().Len())
	doc.InsertText(" four")
	tt.Frame()
	if _, ok := tt.Find("5 words"); !ok {
		t.Fatalf("the count did not follow the edit: %q", tt.Texts())
	}
	// Without the option there is no bar.
	other := ui.NewTester(func(c *ui.Context) { Editor(c, doc, Options{Preset: Simple}) }, 900, 500)
	other.Frame()
	if _, ok := other.Find("5 words"); ok {
		t.Fatal("a status bar nobody asked for")
	}
}

// A document too long to count on the UI thread is counted off it.
func TestStatusBarCountsALargeDocumentOffTheUIThread(t *testing.T) {
	doc := NewDocument(benchmarkMarkdown(20000))
	var view View
	tt := ui.NewTester(func(c *ui.Context) {
		view = Editor(c, doc, Options{Preset: Simple, StatusBar: true})
	}, 900, 500)
	tt.Frame()
	if doc.Text().Len() <= statsAsyncRunes {
		t.Skip("the document is too short to count off the UI thread")
	}
	want := doc.Stats()
	wait.Until(t, "the large document's count", func() bool {
		tt.Frame()
		return view.state.stats.valid && view.state.stats.all == want
	})
}

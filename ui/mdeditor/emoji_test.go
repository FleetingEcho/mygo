package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func emojiTester(doc *Document, options ...Options) (*ui.Tester, *View) {
	var opts Options
	if len(options) > 0 {
		opts = options[0]
	}
	view := new(View)
	tt := ui.NewTester(func() { *view = Editor(doc, opts) }, 900, 500)
	tt.Frame()
	tt.Press(ui.Point{X: 450, Y: 300}, 0)
	tt.Release(ui.Point{X: 450, Y: 300})
	return tt, view
}

// typeEach types s a character at a time, a frame after each, as a person does.
func typeEach(tt *ui.Tester, s string) {
	for _, r := range s {
		tt.Type(string(r))
	}
}

func TestEmojiTableIsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range emojiList() {
		if seen[e.name] {
			t.Errorf("duplicate emoji name %q", e.name)
		}
		seen[e.name] = true
		if e.char == "" || strings.ContainsAny(e.name, " :") {
			t.Errorf("bad entry %q %q", e.name, e.char)
		}
	}
	if len(emojiList()) < 300 {
		t.Errorf("only %d emoji", len(emojiList()))
	}
}

func TestEmojiAt(t *testing.T) {
	for _, c := range []struct {
		text  string
		at    int
		query string
	}{
		{":smi", 0, "smi"},
		{"hi :smi", 3, "smi"},
		{"10:30", -1, ""},
		{"http://x", -1, ""},
		{":sm ile", -1, ""},
		{"a ::b", -1, ""},
		{"(:+1", 1, "+1"},
		{":", 0, ""},
	} {
		doc := NewDocument(c.text)
		at, query := emojiAt(doc.Text(), doc.Text().Len())
		if at != c.at || query != c.query {
			t.Errorf("emojiAt(%q) = %d,%q want %d,%q", c.text, at, query, c.at, c.query)
		}
	}
}

func TestEmojiCompletes(t *testing.T) {
	// A whole :name: becomes the emoji.
	doc := NewDocument("")
	tt, _ := emojiTester(doc)
	typeEach(tt, "say :smile: now")
	if got := doc.Text().String(); got != "say 😄 now" {
		t.Fatalf("typed whole: %q", got)
	}
	// The list opens after two letters, narrows, and Enter takes the first.
	doc = NewDocument("")
	tt, view := emojiTester(doc)
	typeEach(tt, ":roc")
	if !view.state.emoji.open || view.state.emoji.visible[0].name != "rocket" {
		t.Fatalf("no list for :roc: %+v", view.state.emoji)
	}
	if _, ok := tt.Find("rocket"); !ok {
		t.Fatalf("the list is not shown: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if got := doc.Text().String(); got != "🚀" {
		t.Fatalf("Enter gave %q", got)
	}
	if view.state.emoji.open {
		t.Fatal("the list stays open")
	}
	// One letter opens nothing, and Escape closes it for this colon.
	doc = NewDocument("")
	tt, view = emojiTester(doc)
	typeEach(tt, ":s")
	if view.state.emoji.open {
		t.Fatal("a list for one letter")
	}
	typeEach(tt, "mi")
	if !view.state.emoji.open {
		t.Fatal("no list for :smi")
	}
	tt.Key(0, ui.KeyEscape)
	if view.state.emoji.open || doc.Text().String() != ":smi" {
		t.Fatalf("Escape: open=%v text %q", view.state.emoji.open, doc.Text().String())
	}
	typeEach(tt, "l")
	if view.state.emoji.open {
		t.Fatal("the list came back after Escape")
	}
	// Arrows choose.
	doc = NewDocument("")
	tt, view = emojiTester(doc)
	typeEach(tt, ":hea")
	tt.Key(0, ui.KeyDown)
	want := view.state.emoji.visible[1].char
	tt.Key(0, ui.KeyEnter)
	if got := doc.Text().String(); got != want {
		t.Fatalf("second choice gave %q, want %q", got, want)
	}
}

func TestEmojiIsNotCompletedInCodeOrWhenOff(t *testing.T) {
	doc := NewDocument("```\n\n```")
	tt, view := emojiTester(doc)
	doc.SetSelection(4, 4)
	tt.Frame()
	typeEach(tt, ":smile:")
	if view.state.emoji.open || strings.Contains(doc.Text().String(), "😄") {
		t.Fatalf("emoji in a code block: %q", doc.Text().String())
	}
	doc = NewDocument("")
	tt, _ = emojiTester(doc, Options{NoEmoji: true})
	typeEach(tt, ":smile:")
	if got := doc.Text().String(); got != ":smile:" {
		t.Fatalf("NoEmoji: %q", got)
	}
}

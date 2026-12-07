package richtext

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func autoPairTester(t *testing.T, doc *Document) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() { Editor(doc, EditorOptions{AutoPair: true}) }, 500, 400)
	focusEditor(t, tt)
	tt.Key(ui.Cmd, ui.KeyDown)
	return tt
}

func TestAutoPair(t *testing.T) {
	for _, c := range []struct{ typed, want string }{
		{"(", "()"},
		{"(a)", "(a)"}, // the closing mark goes over its twin
		{"f(a[b]) x", "f(a[b]) x"},
		{`say "hi" now`, `say "hi" now`},
		{"don't", "don't"}, // an apostrophe is no quote
		{"it's (ok)", "it's (ok)"},
		{"a(b", "a(b)"},
		{"(c)d", "(c)d"},
		{"（甲）乙", "（甲）乙"},
		{"“一”", "“一”"},
		{"`x`", "x"}, // the closing backtick goes over, then the mark formats
		{"{", "{}"},
		{"1\"", "1\""}, // a quote after a word closes it
	} {
		doc := NewDocument(Text{})
		tt := autoPairTester(t, doc)
		typeRunes(tt, c.typed)
		if got := doc.Text().String(); got != c.want {
			t.Errorf("typing %q gave %q, want %q", c.typed, got, c.want)
		}
	}
}

func TestAutoPairBackspaceTakesTheEmptyPair(t *testing.T) {
	doc := NewDocument(Text{})
	tt := autoPairTester(t, doc)
	typeRunes(tt, "a(")
	if got := doc.Text().String(); got != "a()" {
		t.Fatalf("typed: %q", got)
	}
	tt.Key(0, ui.KeyBackspace)
	if got := doc.Text().String(); got != "a" {
		t.Fatalf("backspace between a pair left %q", got)
	}
	typeRunes(tt, "(x")
	tt.Key(0, ui.KeyBackspace)
	if got := doc.Text().String(); got != "a()" {
		t.Fatalf("backspace in a pair with text left %q, want only the text taken", got)
	}
	tt.Key(0, ui.KeyBackspace)
	if got := doc.Text().String(); got != "a" {
		t.Fatalf("backspace then between the empty pair left %q", got)
	}
}

func TestAutoPairIsOffByDefault(t *testing.T) {
	doc := NewDocument(Text{})
	tt, _ := richTester(t, doc)
	typeRunes(tt, "(")
	if got := doc.Text().String(); got != "(" {
		t.Fatalf("typing ( gave %q without AutoPair", got)
	}
}

func TestLinkShortcut(t *testing.T) {
	for _, auto := range []bool{false, true} {
		doc := NewDocument(Text{})
		tt := ui.NewTester(func() { Editor(doc, EditorOptions{AutoPair: auto}) }, 500, 400)
		focusEditor(t, tt)
		typeRunes(tt, "see [the docs](https://x.dev/a) now")
		text := doc.Text()
		if got := text.String(); got != "see the docs now" {
			t.Fatalf("autopair=%v: text %q", auto, got)
		}
		if got := text.AttributesAt(6).Link; got != "https://x.dev/a" {
			t.Fatalf("autopair=%v: link %q", auto, got)
		}
		if got := text.AttributesAt(0).Link + text.AttributesAt(len("see the docs ")+1).Link; got != "" {
			t.Fatalf("autopair=%v: the link spread to %q", auto, got)
		}
	}
	// An image's brackets, and a bracket without a URL, stay as typed.
	for _, typed := range []string{"![a](b)", "[a] (b)", "[](b)", "[a]()"} {
		doc := NewDocument(Text{})
		tt, _ := richTester(t, doc)
		typeRunes(tt, typed)
		if got := doc.Text().String(); got != typed {
			t.Errorf("typing %q gave %q", typed, got)
		}
	}
}

func TestGlideToParagraph(t *testing.T) {
	doc := NewDocument(NewText(strings.Repeat("line\n", 400) + "end"))
	tt := ui.NewTester(func() { Editor(doc) }, 400, 300)
	top := func() int { return doc.VisibleParagraphs()[0].Index }
	doc.SetSelection(0, 0)
	tt.Frame()
	doc.GlideToParagraph(200, style.Start)
	for range 90 {
		tt.Advance(16 * time.Millisecond)
	}
	if got := top(); got < 199 || got > 200 {
		t.Fatalf("arrived at paragraph %d", got)
	}
}

func TestScrollViewportAndAnchor(t *testing.T) {
	doc := NewDocument(NewText(strings.Repeat("line\n", 400) + "end"))
	tt := ui.NewTester(func() { Editor(doc) }, 400, 300)
	doc.SetSelection(0, 0)
	tt.Frame()
	start, ok := doc.ScrollViewport()
	if !ok || start.Anchor.Start != 0 || start.Anchor.AtEnd {
		t.Fatalf("viewport at the top: %+v %v", start, ok)
	}
	doc.ScrollBy(500)
	tt.Frame()
	moved, _ := doc.ScrollViewport()
	if moved.Anchor.Start <= 0 || moved.ScrollVersion == start.ScrollVersion {
		t.Fatalf("viewport scrolled: %+v", moved)
	}
	doc.SetScrollAnchor(ui.TextScrollAnchor{Start: 500})
	tt.Frame()
	set, _ := doc.ScrollViewport()
	if set.Anchor.Start != 500 || set.ScrollVersion != moved.ScrollVersion {
		t.Fatalf("anchored: %+v, want paragraph at 500 with no scroll of the user's", set)
	}
	if a, z := doc.Selection(); a != 0 || z != 0 {
		t.Fatalf("selection moved to %d, %d", a, z)
	}
	doc.SetScrollAnchor(ui.TextScrollAnchor{AtEnd: true})
	tt.Frame()
	tt.Frame()
	if end, _ := doc.ScrollViewport(); !end.Anchor.AtEnd {
		t.Fatalf("at the end: %+v", end)
	}
}

func TestAttachmentRectAndJustify(t *testing.T) {
	doc := NewDocument(TextOf(Paragraph{Runs: []Run{{Text: "a "}, {Text: string(ObjectReplacement),
		Attributes: Attributes{Attachment: &Attachment{Name: "p", Width: 40, Height: 20}}}, {Text: " b"}}}))
	tt := ui.NewTester(func() { EditorBase(doc) }, 300, 100)
	tt.Frame()
	r, ok := doc.AttachmentRect(2)
	if !ok || r.W != 40 || r.H != 20 {
		t.Fatalf("attachment at %+v %v", r, ok)
	}
	if _, ok := doc.AttachmentRect(0); ok {
		t.Fatal("a box for a letter")
	}
}

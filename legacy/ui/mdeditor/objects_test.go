package mdeditor

import (
	"fmt"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

const objectsSource = `[TOC]

# Math and notes

Energy is $E = mc^2$ in a line[^1].

$$
\int_0^\infty e^{-x^2}\,dx = \frac{\sqrt{\pi}}{2}
$$

## Second section

Body.

[^1]: Einstein, 1905.`

func objectsOf(text richtext.Text) []*richtext.Attachment {
	var out []*richtext.Attachment
	at := 0
	for _, r := range text.String() {
		if r == richtext.ObjectReplacement {
			out = append(out, text.AttributesAt(at).Attachment)
		}
		at++
	}
	return out
}

func TestEditorShowsMathFootnotesAndContents(t *testing.T) {
	for _, preset := range []Preset{Simple, Notion} {
		doc := NewDocument(objectsSource)
		var kinds []richtext.ObjectKind
		for _, a := range objectsOf(doc.Text()) {
			kinds = append(kinds, a.Kind)
		}
		want := []richtext.ObjectKind{richtext.ContentsObject, richtext.MathObject, richtext.FootnoteReference, richtext.DisplayMathObject, richtext.FootnoteDefinition}
		if len(kinds) != len(want) {
			t.Fatalf("objects %v", kinds)
		}
		for i := range want {
			if kinds[i] != want[i] {
				t.Fatalf("objects %v, want %v", kinds, want)
			}
		}
		if got := doc.Markdown(); got != objectsSource {
			t.Fatalf("written back as\n%s", got)
		}
		tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc, Options{Preset: preset}) }, 900, 700)
		tt.Frame()
		tt.Frame()
		if dir := os.Getenv("MYGO_SNAPSHOT"); dir != "" {
			f, err := os.Create(dir + "/objects.png")
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, tt.Image())
			f.Close()
		}
		// The contents list the headings, and go to one.
		if err := tt.Click("Second section"); err != nil {
			t.Fatalf("preset %d: %v: %q", preset, err, tt.Texts())
		}
		_, caret := doc.Selection()
		start, end := doc.Text().ParagraphRange(caret)
		if got := doc.Text().Slice(start, end).String(); got != "Second section" {
			t.Fatalf("preset %d: the contents went to %q", preset, got)
		}
	}
}

func TestFormulaPanelEditsTheTeX(t *testing.T) {
	doc := NewDocument("a $x$ b")
	var view View
	tt := ui.NewTester(func(c *ui.Context) { view = Editor(c, doc) }, 900, 500)
	tt.Frame()
	// Beside the formula while the keyboard is elsewhere: no field yet.
	doc.SetSelection(2, 3)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Formula"); ok {
		t.Fatal("the field opened while the editor had no focus")
	}
	tt.Press(450, 300)
	tt.Release(450, 300)
	doc.SetSelection(2, 3)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Formula"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	typeEach(tt, `\frac{1}{2}`)
	if _, ok := tt.Find("Formula preview"); !ok {
		t.Fatalf("no preview: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if got := doc.Markdown(); got != `a $\frac{1}{2}$ b` {
		t.Fatalf("applied as %q", got)
	}
	// Applied, the field closes, though the caret is still beside it.
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Formula"); ok || view.state.objects.editing != nil {
		t.Fatal("the field opened again after Enter")
	}
	// What is typed is kept when the caret leaves.
	doc.SetSelection(0, 0)
	tt.Frame()
	doc.SetSelection(2, 3)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Formula"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	typeEach(tt, "y")
	doc.SetSelection(0, 0)
	tt.Frame()
	tt.Frame()
	if got := doc.Markdown(); got != `a $y$ b` {
		t.Fatalf("leaving kept %q", got)
	}
	if view.state.objects.editing != nil {
		t.Fatal("the panel stayed")
	}
	// Read only shows no field.
	doc.SetSelection(2, 3)
	ro := ui.NewTester(func(c *ui.Context) { Editor(c, doc, Options{ReadOnly: true}) }, 900, 500)
	ro.Frame()
	ro.Frame()
	if _, ok := ro.Find("Formula"); ok {
		t.Fatal("a formula field in a read-only editor")
	}
}

func TestTypedAndInsertedObjects(t *testing.T) {
	doc := NewDocument("")
	tt, view := emojiTester(doc)
	typeEach(tt, "so $a^2$")
	if got := doc.Markdown(); got != "so $a^2$" {
		t.Fatalf("typed math: %q", got)
	}
	// $$ and Enter makes a formula whose field takes the keys.
	doc.SetText(richtext.Text{})
	tt.Frame()
	typeEach(tt, "$$")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	typeEach(tt, "E=mc^2")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := doc.Markdown(); !strings.HasPrefix(got, "$$\nE=mc^2\n$$") {
		t.Fatalf("display math: %q (editing %v)", got, view.state.objects.editing)
	}
	// A footnote from the slash menu: its mark, and its text at the end.
	doc = NewDocument("Fact")
	doc.SetSelection(4, 4)
	insertFrom := func(kind SlashKind) {
		_, caret := doc.Selection()
		doc.Edit(func(e *richtext.Edit) {
			applySlashEdit(e, SlashItem{Kind: kind}, caret, caret, richtext.Attributes{})
		})
	}
	insertFrom(SlashFootnote)
	doc.InsertText("Source.")
	if got := doc.Markdown(); got != "Fact[^1]\n\n[^1]: Source." {
		t.Fatalf("footnote: %q", got)
	}
	if got := nextFootnote(doc.Text()); got != "2" {
		t.Fatalf("next footnote %q", got)
	}
	doc = NewDocument("")
	insertFrom(SlashContents)
	if got := doc.Markdown(); got != "[TOC]" {
		t.Fatalf("contents: %q", got)
	}
}

// The source beside or in place of the editor reads and writes the objects.
func TestObjectsSurviveTheSource(t *testing.T) {
	doc := NewDocument(objectsSource)
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	if got := binding.Buffer().String(); got != objectsSource {
		t.Fatalf("the source reads\n%s", got)
	}
	var view View
	tt := ui.NewTester(func(c *ui.Context) { view = Editor(c, doc, Options{SourceMode: true}) }, 900, 700)
	tt.Frame()
	openSource(t, tt)
	wait.Until(t, "the source", func() bool { tt.Frame(); return view.state.source != nil })
	tt.Key(ui.Cmd, ui.KeyEnd)
	tt.Type("\n\nMore $z$ here")
	if got := doc.Markdown(); !strings.Contains(got, "More $z$ here") {
		t.Fatalf("the document reads\n%s", got)
	}
	list := objectsOf(doc.Text())
	if last := list[len(list)-1]; last.Kind != richtext.MathObject || last.Source != "z" {
		t.Fatalf("last object %+v", last)
	}
}

// The links over a table of contents scrolled partly away stay within the
// editor, and the wheel over them scrolls the document.
func TestContentsLinksStayInTheEditor(t *testing.T) {
	var b strings.Builder
	b.WriteString("[TOC]\n\n")
	for i := range 60 {
		fmt.Fprintf(&b, "## Heading %d\n\ntext\n\n", i)
	}
	doc := NewDocument(b.String())
	tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc) }, 900, 500)
	tt.Frame()
	doc.SetSelection(0, 0)
	tt.Frame()
	tt.Frame()
	link, ok := tt.Find("Heading 5")
	if !ok {
		t.Fatalf("no link: %q", tt.Texts())
	}
	for range 4 {
		tt.Scroll(link.X+10, link.Y+10, 0, 80)
	}
	tt.Frame()
	if after, ok := tt.Find("Heading 20"); !ok || after.Y >= link.Y+15*20 {
		t.Fatalf("the wheel over the contents did not scroll: %+v from %+v", after, link)
	}
	// The toolbar's button is not covered.
	if err := tt.Click("Copy Markdown"); err != nil {
		t.Fatal(err)
	}
}

// An object's box is as tall as it asked: above and below the baseline once.
func TestObjectBoxesAreTheHeightTheyAskFor(t *testing.T) {
	doc := NewDocument("[TOC]\n\n## Alpha one\n\n## Beta two\n\n## Gamma")
	tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc) }, 900, 600)
	tt.Frame()
	doc.SetSelection(0, 0)
	tt.Frame()
	r, ok := doc.AttachmentRect(0)
	if !ok {
		t.Fatal("no box")
	}
	row := r.H / 3
	if row < 18 || row > 32 {
		t.Fatalf("three headings take %v", r.H)
	}
	a, _ := tt.Find("Alpha one")
	b, _ := tt.Find("Beta two")
	if d := b.Y - a.Y; d < row-0.5 || d > row+0.5 {
		t.Fatalf("links %v apart, rows %v", d, row)
	}
}

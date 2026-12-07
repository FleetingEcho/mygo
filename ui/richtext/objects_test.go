package richtext

import (
	"github.com/egoist/mygo/style"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

var extended = MarkdownOptions{Extensions: true, PreserveSoftBreaks: true}

// objectsOf describes a text, its objects written between braces.
func objectsOf(t Text) string {
	var b strings.Builder
	for i, p := range paragraphsOf(t) {
		if i > 0 {
			b.WriteString("|")
		}
		for _, r := range p.Runs {
			if a := r.Attributes.Attachment; a != nil {
				b.WriteString("{" + []string{"image", "math", "display", "ref", "def", "toc", "html"}[a.Kind] + " " + a.Source + "}")
			} else {
				b.WriteString(r.Text)
			}
		}
	}
	return b.String()
}

func TestExtendedMarkdownReadsAndWritesObjects(t *testing.T) {
	for _, c := range []struct{ source, objects string }{
		{"Energy $E = mc^2$ here", "Energy {math E = mc^2} here"},
		{"$$\n\\sum_{i} i\n$$", "{display \\sum_{i} i}"},
		{"[TOC]\n\n# Title", "{toc }|Title"},
		{"Fact[^1].\n\n[^1]: The source.", "Fact{ref 1}.|{def 1}The source."},
		{"A[^n]\n\n[^n]: First.\n\n    Second.", "A{ref n}|{def n}First.|Second."},
		{"costs $5 and $6 today", "costs $5 and $6 today"},
		{"a \\[bracket\\] and \\(paren\\)", "a [bracket] and (paren)"},
		{"\\[TOC\\]", "[TOC]"},
		{"\\$x\\$ is not math", "$x$ is not math"},
		{"`$x$` is code", "$x$ is code"},
		{"**$a$** bold", "{math a} bold"},
		{"no definition[^x] yet", "no definition{ref x} yet"},
		{"two $$2^n$$ inline", "two {math 2^n} inline"},
	} {
		text := ParseMarkdownWith(c.source, extended)
		if got := objectsOf(text); got != c.objects {
			t.Errorf("%q reads as %q, want %q", c.source, got, c.objects)
			continue
		}
		written := text.Markdown()
		again := ParseMarkdownWith(written, extended)
		if got := objectsOf(again); got != c.objects {
			t.Errorf("%q written %q reads back as %q, want %q", c.source, written, got, c.objects)
		}
		if second := again.Markdown(); second != written {
			t.Errorf("%q is not stable: %q then %q", c.source, written, second)
		}
	}
}

func TestMarkdownWithoutExtensionsIsUnchanged(t *testing.T) {
	text := ParseMarkdown("Energy $E$ and [TOC] and a[^1].\n\n[^1]: note")
	if got := text.String(); got != "Energy $E$ and [TOC] and a[1].\n[1] note" {
		t.Fatalf("%q", got)
	}
}

func objectTester(t *testing.T, doc *Document) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() {
		Editor(doc, EditorOptions{AutoPair: true, Object: func(*Attachment, ObjectContext) (ObjectBox, bool) { return ObjectBox{}, false }}).Style(style.Grow(1))
	}, 500, 400)
	tt.Press(ui.Point{X: 250, Y: 380}, 0)
	tt.Release(ui.Point{X: 250, Y: 380})
	return tt
}

func TestTypingMakesObjects(t *testing.T) {
	for _, c := range []struct{ typed, want string }{
		{"see $a+b$ now", "see {math a+b} now"},
		{"$$x$$", "{display x}"},
		{"pay $5 or $6$", "pay $5 or $6$"},
		{"$ x$", "$ x$"},
		{"fact[^1] done", "fact{ref 1} done"},
		{"fact[^1]\n[^1]: note", "fact{ref 1}|{def 1}note"},
		{"$$\nafter", "{display }|after"},
		{"[toc]\nafter", "{toc }|after"},
		{"`$a$`", "$a$"},
	} {
		doc := NewDocument(Text{})
		tt := objectTester(t, doc)
		for _, r := range c.typed {
			if r == '\n' {
				tt.Key(0, ui.KeyEnter)
			} else {
				tt.Type(string(r))
			}
		}
		if got := objectsOf(doc.Text()); got != c.want {
			t.Errorf("typing %q gave %q, want %q", c.typed, got, c.want)
		}
	}
	// Without a renderer nothing is made.
	doc := NewDocument(Text{})
	tt, _ := richTester(t, doc)
	typeRunes(tt, "$a$ [^1]")
	if got := doc.Text().String(); got != "$a$ [^1]" {
		t.Fatalf("%q", got)
	}
}

// An object where Markdown has no spelling for it, as a table of contents with
// text beside it, is still read back as itself.
func TestDisplacedObjectsReadBack(t *testing.T) {
	object := func(k ObjectKind, s string) Run {
		return Run{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: NewObject(k, s)}}
	}
	for _, p := range []Paragraph{
		{Runs: []Run{object(ContentsObject, ""), {Text: "after"}}},
		{Runs: []Run{{Text: "before"}, object(ContentsObject, "")}},
		{Style: ParagraphStyle{Heading: 2}, Runs: []Run{object(ContentsObject, "")}},
		{Style: ParagraphStyle{List: Bullets}, Runs: []Run{object(ContentsObject, "")}},
		{Runs: []Run{{Text: "typed before"}, object(FootnoteDefinition, "1"), {Text: "note"}}},
		{Style: ParagraphStyle{Heading: 1}, Runs: []Run{object(FootnoteDefinition, "a"), {Text: "note"}}},
		{Runs: []Run{object(DisplayMathObject, "x"), {Text: " and text"}}},
		{Runs: []Run{{Text: "a $ and "}, object(MathObject, "y"), {Text: " $ b$"}}},
		{Style: ParagraphStyle{Heading: 3}, Runs: []Run{object(DisplayMathObject, "x")}},
	} {
		text := TextOf(p)
		written := text.markdown(true)
		back := readMarkdown(written, extended)
		if back.String() != text.String() || back.ParagraphCount() != 1 {
			t.Errorf("%q written %q reads %q", objectsOf(text), written, objectsOf(back))
		}
	}
}

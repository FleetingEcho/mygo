package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

// What the editor cannot show is written back as it was.
func TestOpenedMarkdownKeepsWhatItCannotShow(t *testing.T) {
	for _, source := range []string{
		"---\ntitle: Hello\ntags: [a, b]\n---\n\nBody",
		"+++\ntitle = \"x\"\n+++\n\nBody",
		"---\n---\n\nBody",
		"<!-- comment -->\n\ntext",
		"<!--\n\nlong comment\n-->\n\ntext",
		"<details><summary>s</summary>\n\nbody\n\n</details>",
		"<video src=\"a.mp4\" controls></video>",
		"text <!-- inline --> more",
		"press <kbd>Ctrl</kbd> now",
		"> <!-- quoted -->",
		"Line one\\\nLine two",
		"- item\\\n  more\n- next",
		"> a\\\n> b",
		"H~2~O and snake_case_name",
	} {
		doc := NewDocument(source)
		if got := doc.Markdown(); got != source {
			t.Errorf("rewritten\n in %q\nout %q", source, got)
			continue
		}
		binding, err := NewBinding(doc)
		if err != nil {
			t.Errorf("%q: %v", source, err)
			continue
		}
		_ = binding
	}
}

func TestFrontMatterIsOneBlockOfSource(t *testing.T) {
	doc := NewDocument("---\ntitle: Hello\n---\n\nBody")
	text := doc.Rich().Text()
	style := text.ParagraphStyleAt(0)
	if style.Verbatim != richtext.YAMLFrontMatter || !style.CodeBlock {
		t.Fatalf("style %+v", style)
	}
	if got := text.String(); got != "title: Hello\nBody" {
		t.Fatalf("text %q", got)
	}
	// Edited, it stays front matter; moved down, it is fenced code.
	at := strings.Index(text.String(), "Hello")
	doc.Rich().Edit(func(e *richtext.Edit) { e.ReplaceString(at, at+5, "Bye", richtext.Attributes{}) })
	if got := doc.Markdown(); got != "---\ntitle: Bye\n---\n\nBody" {
		t.Fatalf("edited %q", got)
	}
	doc.Rich().Edit(func(e *richtext.Edit) { e.MoveParagraphs(0, 1, 2) })
	if got := doc.Markdown(); got != "Body\n\n```yaml\ntitle: Bye\n```" {
		t.Fatalf("moved %q", got)
	}
}

func TestLeadingRuleIsNoFrontMatter(t *testing.T) {
	doc := NewDocument("***\n\ntext\n\n---")
	again := NewDocument(doc.Markdown())
	if !again.Rich().Text().Equal(doc.Rich().Text()) && again.Markdown() != doc.Markdown() {
		t.Fatalf("%q became %q", doc.Markdown(), again.Markdown())
	}
	if again.Rich().Text().ParagraphStyleAt(0).Verbatim != richtext.NoVerbatim {
		t.Fatalf("read as front matter: %q", doc.Markdown())
	}
}

// A line of the source within a paragraph stays one.
func TestSoftBreaksStay(t *testing.T) {
	for _, source := range []string{
		"a\nb\nc", "中文第一行\n第二行", "- item\n  wrapped\n- next", "> q1\n> q2",
		"**bold\nacross** lines", "one\\\ntwo\nthree", "a\n<kbd>K</kbd>", "Fact[^1].\n\n[^1]: one\n    two",
		"- [ ] task\n  more",
	} {
		doc := NewDocument(source)
		if got := doc.Markdown(); got != source {
			t.Errorf("rewritten\n in %q\nout %q", source, got)
		}
		if _, err := NewBinding(doc); err != nil {
			t.Errorf("%q: %v", source, err)
		}
	}
	if got := NewDocument("中文\n换行").Rich().Text().String(); got != "中文 换行" {
		t.Errorf("text %q", got)
	}
}

func TestShiftEnterBreaksTheLine(t *testing.T) {
	doc := NewDocument("onetwo")
	tester := ui.NewTester(func(c *ui.Context) { Editor(c, doc, Options{}) }, 800, 600)
	tester.Frame()
	tester.Click("Markdown document")
	doc.Rich().SetSelection(3, 3)
	tester.Key(ui.Shift, ui.KeyEnter)
	if got := doc.Markdown(); got != "one\ntwo" {
		t.Fatalf("got %q", got)
	}
	tester.Type("2 ")
	if got := doc.Markdown(); got != "one\n2 two" {
		t.Fatalf("typed %q", got)
	}
}

func TestTableColumnsAlign(t *testing.T) {
	doc := NewDocument("| a | b |\n| --- | --- |\n| 1 | 2 |")
	at := strings.Index(doc.Rich().Text().String(), "2")
	doc.Rich().SetSelection(at, at)
	doc.Rich().SetAlign(ui.Center)
	if got := doc.Markdown(); got != "| a | b |\n| --- | :---: |\n| 1 | 2 |" {
		t.Fatalf("got %q", got)
	}
	if doc.Formatting().Paragraph.Align != ui.Center {
		t.Fatal("the column does not show as centered")
	}
	doc.Rich().Undo()
	if got := doc.Markdown(); got != "| a | b |\n| --- | --- |\n| 1 | 2 |" {
		t.Fatalf("undone %q", got)
	}
}

func TestPastedMarkdownIsRead(t *testing.T) {
	for _, c := range []struct{ paste, want string }{
		{"## Title\n\n- one\n- two", "## Title\n\n- one\n- two"},
		{"some **bold** words", "some **bold** words"},
		{"| a |\n|---|\n| 1 |", "| a |\n| --- |\n| 1 |"},
		{"a * b and [x] and <T>", "a \\* b and \\[x\\] and \\<T>"},
	} {
		doc := NewDocument("")
		parse := pasteParser(doc, Options{})
		tester := ui.NewTester(func(c *ui.Context) { Editor(c, doc, Options{}) }, 800, 600)
		tester.Frame()
		tester.Click("Markdown document")
		tester.SetClipboard(c.paste)
		tester.Key(ui.Cmd, ui.KeyV)
		if got := doc.Markdown(); got != c.want {
			_, read := parse(c.paste)
			t.Errorf("pasted %q (read %v): %q, want %q", c.paste, read, got, c.want)
		}
	}
}

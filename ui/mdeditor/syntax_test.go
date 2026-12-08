package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	codeeditor "github.com/egoist/mygo/ui/editor"
)

func TestCodeLanguageDoesNotChangePadding(t *testing.T) {
	doc := NewDocument("```\nconst x = 1;\n```\n\nafter")
	doc.SetSelection(0, 0)
	tt := ui.NewTester(func() { Editor(doc) }, 900, 600)
	before := doc.VisibleParagraphs()
	doc.SetCodeLanguage("tsx")
	tt.Frame()
	after := doc.VisibleParagraphs()
	if len(before) != 2 || len(after) != 2 || before[0].Top != after[0].Top || before[1].Top != after[1].Top {
		t.Fatalf("code language moved the text: before %+v, after %+v", before, after)
	}
}

func TestSelectAllInCodeBlock(t *testing.T) {
	doc := NewDocument("Before\n\n```tsx\nconst x = 1;\nreturn x;\n```\n\nAfter")
	tt := ui.NewTester(func() { Editor(doc) }, 900, 600)
	tt.ClickAt(ui.Point{X: 320, Y: 130})
	start := len("Before\n")
	end := start + len("const x = 1;\nreturn x;")
	for _, selectAll := range []func(){func() { tt.Key(ui.Ctrl, ui.KeyA) }, func() { tt.Command("selectAll") }} {
		doc.SetSelection(start+3, start+3)
		tt.Frame()
		selectAll()
		if a, z := doc.Selection(); a != start || z != end {
			t.Fatalf("selection = %d..%d, want code block %d..%d", a, z, start, end)
		}
	}
	doc.SetSelection(0, 0)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	if a, z := doc.Selection(); a != 0 || z != doc.Text().Len() {
		t.Fatalf("select all in prose = %d..%d", a, z)
	}
}

func TestJSXFenceAndLanguageMenu(t *testing.T) {
	doc := NewDocument("")
	var view View
	tt := ui.NewTester(func() {
		view = Editor(doc, Options{Preset: Notion})
	}, 900, 600)
	tt.ClickAt(ui.Point{X: 320, Y: 130})
	tt.Type("```jsx")
	tt.Key(0, ui.KeyEnter)
	if style := doc.Text().ParagraphStyleAt(0); !style.CodeBlock || style.CodeLanguage() != "jsx" {
		t.Fatalf("typed fence did not retain JSX: %+v", style)
	}
	tt.Type(`const view = <div title="hello" />;`)
	tt.Key(0, ui.KeyEnter)
	tt.Type(`return <View />;`)
	before := doc.Text()
	line := view.state.syntax.lines[0]
	var sawTag, sawKeyword, sawString bool
	start := 0
	for _, token := range line.tokens {
		text := line.text[start:token.End]
		sawTag = sawTag || token.Kind == codeeditor.TokenTag && text == "div"
		sawKeyword = sawKeyword || token.Kind == codeeditor.TokenKeyword && text == "const"
		sawString = sawString || token.Kind == codeeditor.TokenString && text == `"hello"`
		start = token.End
	}
	if !sawTag || !sawKeyword || !sawString {
		t.Fatalf("JSX highlighting = %#v for %q", line.tokens, line.text)
	}
	if button, ok := tt.Find("Code language: jsx"); !ok || button.H > 18 || button.W > 48 {
		t.Fatalf("language control is missing or oversized: %+v", button)
	}
	if err := tt.Click("Code language: jsx"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("TSX"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Markdown(); !strings.HasPrefix(got, "```tsx\n") || strings.Count(got, "```") != 2 || doc.Text().String() != before.String() {
		t.Fatalf("language change did not update the whole fence: %q", got)
	}
	doc.Undo()
	if !doc.Text().Equal(before) {
		t.Fatal("language change could not be undone in one step")
	}
}

func TestCodeSpanHook(t *testing.T) {
	doc := NewDocument("```go\npackage main\nvar x = 1\n```")
	before := doc.Text().String()
	var view View
	ui.NewTester(func() {
		view = Editor(doc, Options{Preset: Notion})
	}, 800, 500)
	if view.state.syntax == nil || len(view.state.syntax.lines) != 2 {
		t.Fatalf("highlighted code lines = %#v", view.state.syntax)
	}
	for p, line := range view.state.syntax.lines {
		if len(line.tokens) == 0 {
			t.Errorf("line %d has no tokens", p)
		}
		if doc.Text().String() != before {
			t.Fatal("tokenization changed source")
		}
	}
}

func TestColorCodeSpansPreservesTextAndFont(t *testing.T) {
	spans := []ui.Span{{Text: "package main", Style: style.Of(style.FontSize(13))}}
	theme := codeeditor.DefaultTheme(ui.LightTheme())
	colored := colorCodeSpans(spans, []codeeditor.Token{{End: 7, Kind: codeeditor.TokenKeyword}, {End: 12, Kind: codeeditor.TokenText}}, theme)
	if got := spanText(colored); got != "package main" {
		t.Fatalf("text = %q", got)
	}
	for _, span := range colored {
		if size := style.Resolve(span.Style).FontSize(); size != 13 {
			t.Fatalf("font size = %v", size)
		}
	}
	if len(colored) < 2 {
		t.Fatalf("keyword did not split spans: %#v", colored)
	}
}

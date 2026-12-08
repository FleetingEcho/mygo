package richtext

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestMarkdownGivesCodeBack writes blocks of code as they were read, the
// info string whole.
func TestMarkdownGivesCodeBack(t *testing.T) {
	for _, src := range []string{
		"- a\n- b\n\n```go\nfunc main() {}\n```",
		"```go title=main.go\npackage main\n```",
		"~~~py `x`\nprint()\n~~~",
		"```go\na\n```\n\n```py\nb\n```",
		"- item\n\n  ```sh\n  ls\n  ```",
	} {
		if got := ParseMarkdown(src).Markdown(); got != src {
			t.Errorf("%q\nwritten %q", src, got)
		}
	}
}

// TestMarkdownStillEscapes writes text that would read as Markdown, so
// that it reads back as the same text.
func TestMarkdownStillEscapes(t *testing.T) {
	for _, s := range []string{
		"*not italic*", "_nor this_", "**nor bold**", "~~nor struck~~", "`not code`",
		"[not](a link)", "<u>not underlined</u>", "<br>", "<em>",
		"&amp; stays", "a\\*b", "trailing\\", "- not an item", "1. not a list", "# not a heading",
		"> not a quotation", "---", "```", "[ ] not a task",
	} {
		for _, st := range []ParagraphStyle{{}, {List: Bullets}, {Quote: true}, {Heading: 2}} {
			want := TextOf(Paragraph{Style: st, Runs: []Run{{Text: s}}})
			md := want.Markdown()
			if got := ParseMarkdown(md); dump(got) != dump(want) {
				t.Errorf("%q in %+v written %q reads\n%s", s, st, md, dump(got))
			}
		}
	}
}

// TestLineSeparatorBreaksLine shows a paragraph's line separator as a line
// break in the editor.
func TestLineSeparatorBreaksLine(t *testing.T) {
	doc := NewDocument(TextOf(Paragraph{Runs: []Run{{Text: "one\u2028two"}}}))
	_, ed := chunkTester(t, doc, false)
	if lines := linesOf((*ed).view(0, (*ed).width).t); len(lines) != 2 {
		t.Errorf("lines %v, want 2", lines)
	}
}

// TestCodeInfo keeps a block of code's info string through HTML, JSON,
// the editor's ``` shortcut, and away when the paragraph is no code.
func TestCodeInfo(t *testing.T) {
	code := ParseMarkdown("```go\nx := 1\n```")
	html := code.HTML()
	if !strings.Contains(html, `<pre><code class="language-go">x := 1</code></pre>`) {
		t.Errorf("HTML %s", html)
	}
	if got := ParseHTML(html); dump(got) != dump(code) {
		t.Errorf("HTML reads\n%s want\n%s", dump(got), dump(code))
	}
	if st := ParseHTML(`<pre class="lang-rust">fn</pre>`).ParagraphStyleAt(0); st.CodeInfo != "rust" {
		t.Errorf("lang- class reads %+v", st)
	}
	data, err := code.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var back Text
	if err := back.UnmarshalJSON(data); err != nil || dump(back) != dump(code) {
		t.Errorf("JSON %s reads\n%s", data, dump(back))
	}
	if st := code.FormatParagraphs(0, 0, func(s *ParagraphStyle) { s.CodeBlock = false }).ParagraphStyleAt(0); st.CodeInfo != "" {
		t.Errorf("no longer code, the paragraph keeps %q", st.CodeInfo)
	}

	doc := NewDocument(Text{})
	tt, _ := richTester(t, doc)
	tt.Type("```go")
	tt.Key(0, ui.KeyEnter)
	tt.Type("x")
	tt.Key(0, ui.KeyEnter)
	tt.Type("y")
	if got, want := doc.Text().Markdown(), "```go\nx\ny\n```"; got != want {
		t.Errorf("typed %q, want %q", got, want)
	}
}

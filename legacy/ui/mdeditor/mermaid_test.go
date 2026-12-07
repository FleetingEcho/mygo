package mdeditor

import (
	"testing"

	"github.com/egoist/mygo/legacy/ui"
)

// Mermaid is a block of code like any other: shown as the text it is, with its
// language, neither colored nor drawn as a diagram, and kept as written.
func TestMermaidIsShownAsPlainCode(t *testing.T) {
	const src = "```mermaid\nflowchart LR\n    subgraph 基础 [Phase 0]\n        A0[\"00\"] --> A1[\"01\"]\n    end\n```"
	doc := NewDocument(src)
	if got := doc.Markdown(); got != src {
		t.Fatalf("mermaid was not kept as written:\n%q\nwant\n%q", got, src)
	}
	text := doc.Text()
	if got, want := text.String(), "flowchart LR\n    subgraph 基础 [Phase 0]\n        A0[\"00\"] --> A1[\"01\"]\n    end"; got != want {
		t.Fatalf("shown as %q", got)
	}
	for start := range text.Paragraphs() {
		if st := text.ParagraphStyleAt(start); !st.CodeBlock || st.CodeLanguage != "mermaid" {
			t.Fatalf("paragraph at %d: %+v", start, st)
		}
	}
	tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc) }, 800, 400)
	tt.Frame()
}

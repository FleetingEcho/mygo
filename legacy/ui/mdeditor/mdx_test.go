package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

const mdxSample = `---
title: Hi
---

import { Tabs, Tab } from '@/components'
import X from "./x"

export const meta = {
  a: 1,

  b: '}',
}

# Title

{/* a *comment* */}

<Callout type="info">
  **bold** inside a component

  - item
</Callout>

<Tabs
  items={['a', 'b']}
  onPick={(v) => v > 1}
>
    <Tab value="a">
    ## Inside a tab
    </Tab>
</Tabs>

<Chart data={data} />

{items.map((i) => (
  <Row key={i} />
))}

<>
Fragment text
</>

<Note>kept in a paragraph</Note> with text.

{version} is out.

<https://example.com>

` + "```jsx\n<Foo />\n```"

// An MDX document shows its Markdown, keeps its other source as blocks of
// code, and writes it back.
func TestMDXDocument(t *testing.T) {
	doc := NewMDXDocument(mdxSample)
	kinds := map[string]richtext.ParagraphStyle{}
	for _, p := range doc.Text().Paragraphs() {
		var s strings.Builder
		for _, r := range p.Runs {
			s.WriteString(r.Text)
		}
		kinds[strings.TrimSpace(s.String())] = p.Style
	}
	for _, source := range []string{
		`import X from "./x"`, `b: '}',`, `{/* a *comment* */}`, `<Callout type="info">`, `</Callout>`,
		`onPick={(v) => v > 1}`, `<Tab value="a">`, `</Tabs>`, `<Chart data={data} />`, `<Row key={i} />`, `<>`, `</>`,
	} {
		if st, ok := kinds[source]; !ok || st.Verbatim != richtext.MDXSource {
			t.Errorf("%q is not source: %v %+v", source, ok, st)
		}
	}
	if st := kinds["bold inside a component"]; st.CodeBlock {
		t.Errorf("text within a component is code: %+v", st)
	}
	if st := kinds["item"]; st.List == richtext.NoList {
		t.Errorf("a list within a component: %+v", st)
	}
	if st := kinds["Inside a tab"]; st.Heading != 2 {
		t.Errorf("an indented heading within a component: %+v", st)
	}
	for _, text := range []string{"Fragment text", "{version} is out."} {
		if st, ok := kinds[text]; !ok || st.CodeBlock {
			t.Errorf("%q is not text: %v %+v", text, ok, st)
		}
	}
	written := doc.Markdown()
	again := NewMDXDocument(written)
	if got := again.Markdown(); got != written {
		t.Errorf("not stable:\n%s\n---\n%s", written, got)
	}
	for _, source := range []string{"export const meta = {\n  a: 1,\n\n  b: '}',\n}", "{/* a *comment* */}", "<Tabs\n  items={['a', 'b']}\n  onPick={(v) => v > 1}\n>", "<Chart data={data} />"} {
		if !strings.Contains(written, source) {
			t.Errorf("lost %q in\n%s", source, written)
		}
	}
}

// Editing text of an MDX document in the editor, bound to its source, leaves
// the rest of the source as it was.
func TestMDXBindingKeepsSource(t *testing.T) {
	doc := NewMDXDocument(mdxSample)
	binding, err := NewBinding(doc)
	if err != nil {
		t.Fatal(err)
	}
	binding.Buffer().Set(mdxSample)
	if _, err := binding.source.Sync(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc, Options{Preset: Notion}) }, 900, 900)
	tt.Frame()
	at := len([]rune(doc.Text().String()[:strings.Index(doc.Text().String(), "inside a component")]))
	doc.SetSelection(at, at)
	doc.InsertText("still ")
	if _, err := binding.source.Sync(); err != nil {
		t.Fatal(err)
	}
	// The paragraph edited is written anew, apart from the tags; the rest of
	// the source is untouched.
	want := strings.Replace(mdxSample, "\n  **bold** inside a component", "\n\n**bold** still inside a component", 1)
	if got := binding.Buffer().String(); got != want {
		t.Errorf("source:\n%s", got)
	}
}

package mdeditor

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/legacy/ui/markdown/parser"
	"github.com/egoist/mygo/legacy/ui/richtext"
)

// Random edits of an MDX source import the same as reading it whole.
func TestMDXRandomEdits(t *testing.T) {
	o := richtext.MarkdownOptions{Extensions: true, PreserveSoftBreaks: true, MDX: true}
	pieces := []string{"<A>", "</A>", "\n", "\n\n", "{", "}", "/*", "*/", "import x\n", "export const a = {\n", "text", "    ", "- ", "# ", "```\n", "<B x={1}\n", ">", "/>", "'", "> ", "---\n"}
	ext := parser.GFM | parser.ExtMDX | parser.ExtFootnotes | parser.ExtAlerts | parser.ExtFrontmatter
	for seed := range uint64(400) {
		r := rand.New(rand.NewPCG(seed, 1))
		d := parser.New(ext)
		source := mdxSample
		d.Set(source)
		lazy := parser.NewLazy(ext)
		lazy.Set(source)
		doc := NewMDXDocument(source)
		binding, err := NewBinding(doc)
		if err != nil {
			t.Fatal(err)
		}
		binding.Buffer().Set(source)
		if _, err := binding.source.Sync(); err != nil {
			t.Fatal(err)
		}
		for step := range 25 {
			from := r.IntN(len(source) + 1)
			to := min(len(source), from+r.IntN(8))
			text := ""
			if r.IntN(3) > 0 {
				text = pieces[r.IntN(len(pieces))]
			}
			if !utf8.ValidString(source[:from]) || !utf8.ValidString(source[to:]) {
				continue
			}
			source = source[:from] + text + source[to:]
			binding.Buffer().Replace(utf8.RuneCountInString(binding.Buffer().String()[:from]), utf8.RuneCountInString(binding.Buffer().String()[:to]), text)
			if _, err := binding.source.Sync(); err != nil {
				t.Fatalf("seed %d step %d: %v\n%q", seed, step, err, source)
			}
			whole := richtext.ParseMarkdownWith(source, o)
			if got, want := strings.Trim(doc.Text().String(), "\n"), strings.Trim(whole.String(), "\n"); got != want {
				t.Fatalf("seed %d step %d:\nsource %q\ngot  %q\nwant %q", seed, step, source, got, want)
			}
			// Writing and reading back must not fail or grow without end.
			whole.Markdown()
		}
	}
}

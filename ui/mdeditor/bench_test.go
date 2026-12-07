package mdeditor

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func benchmarkText(n int) richtext.Text {
	paragraphs := make([]richtext.Paragraph, n)
	for i := range paragraphs {
		style := richtext.ParagraphStyle{}
		if i%50 == 0 {
			style.Heading = 2
		}
		paragraphs[i] = richtext.Paragraph{Style: style, Runs: []richtext.Run{
			{Text: fmt.Sprintf("Paragraph %d has ", i)},
			{Text: "bold words", Attributes: richtext.Attributes{Weight: 700}},
			{Text: " and enough prose to wrap in a narrow window."},
		}}
	}
	return richtext.TextOf(paragraphs...)
}

// BenchmarkTypeFrame types in the middle of a document with Notion's handles
// and outline enabled. Layout follows the visible paragraphs, and the outline
// index updates the paragraphs touched by each edit.
func BenchmarkTypeFrame(b *testing.B) {
	for _, n := range []int{1000, 10000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			doc := NewRichDocument(benchmarkText(n))
			tt := ui.NewTester(func() {
				Editor(doc, Options{Preset: Notion})
			}, 1000, 800)
			tt.Press(ui.Point{X: 500, Y: 400}, 0)
			tt.Release(ui.Point{X: 500, Y: 400})
			mid := doc.Text().Len() / 2
			doc.SetSelection(mid, mid)
			tt.Frame()
			b.ReportAllocs()
			for b.Loop() {
				tt.Type("x")
			}
		})
	}
}

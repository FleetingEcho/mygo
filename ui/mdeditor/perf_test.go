package mdeditor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func benchmarkMarkdown(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		switch {
		case i%50 == 0:
			fmt.Fprintf(&b, "## Section %d\n\n", i)
		case i%7 == 0:
			fmt.Fprintf(&b, "- item %d with **bold** words\n- second item\n\n", i)
		default:
			fmt.Fprintf(&b, "Paragraph %d has **bold words** and enough prose to wrap in a narrow window, 中文也有。\n\n", i)
		}
	}
	return b.String()
}

func sourceTester(n int, preset Preset) (*ui.Tester, *Document) {
	doc := NewDocument(benchmarkMarkdown(n))
	tt := ui.NewTester(func() {
		Editor(doc, Options{Preset: preset, SourceMode: true})
	}, 1000, 800)
	tt.Frame()
	return tt, doc
}

// An idle frame of a large document, in the editor and in the source.
func BenchmarkIdleFrame(b *testing.B) {
	for _, n := range []int{1000, 20000, 100000} {
		for _, source := range []bool{false, true} {
			b.Run(fmt.Sprintf("%d/source=%v", n, source), func(b *testing.B) {
				tt, _ := sourceTester(n, Notion)
				if source {
					openSource(b, tt)
				}
				b.ReportAllocs()
				for b.Loop() {
					tt.Frame()
				}
			})
		}
	}
}

func BenchmarkSourceTypeFrame(b *testing.B) {
	for _, n := range []int{1000, 20000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			tt, _ := sourceTester(n, Notion)
			openSource(b, tt)
			tt.Press(ui.Point{X: 400, Y: 400}, 0)
			tt.Release(ui.Point{X: 400, Y: 400})
			b.ReportAllocs()
			for b.Loop() {
				tt.Type("x")
			}
		})
	}
}

func BenchmarkSourceScrollFrame(b *testing.B) {
	for _, n := range []int{1000, 20000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			tt, _ := sourceTester(n, Notion)
			openSource(b, tt)
			b.ReportAllocs()
			for b.Loop() {
				tt.Scroll(ui.Point{X: 400, Y: 400}, 0, 40)
			}
		})
	}
}

func BenchmarkEnterSource(b *testing.B) {
	for _, n := range []int{1000, 20000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			tt, _ := sourceTester(n, Notion)
			b.ReportAllocs()
			for b.Loop() {
				openSource(b, tt)
				tt.Click("Editor")
				tt.Frame()
			}
		})
	}
}

func BenchmarkScrollFrame(b *testing.B) {
	for _, n := range []int{1000, 20000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			tt, _ := sourceTester(n, Notion)
			b.ReportAllocs()
			for b.Loop() {
				tt.Scroll(ui.Point{X: 400, Y: 400}, 0, 40)
			}
		})
	}
}

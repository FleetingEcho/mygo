package richtext

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkMarkdownSourceSync20KParagraphs(b *testing.B) {
	for _, rawEdit := range []bool{true, false} {
		name := "rich"
		if rawEdit {
			name = "raw"
		}
		b.Run(name, func(b *testing.B) {
			var input strings.Builder
			for i := range 20000 {
				fmt.Fprintf(&input, "Paragraph %d with ordinary prose.\n\n", i)
			}
			doc := NewDocument(ParseMarkdown(input.String()))
			source, err := NewMarkdownSource(doc, nil)
			if err != nil {
				b.Fatal(err)
			}
			at := source.raw.ByteLen() / 2
			runeAt := source.raw.RuneOffsetOfByte(at)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if rawEdit {
					source.raw.Replace(runeAt, runeAt, "x")
					if _, err := source.Sync(); err != nil {
						b.Fatal(err)
					}
					source.raw.Replace(runeAt, runeAt+1, "")
					if _, err := source.Sync(); err != nil {
						b.Fatal(err)
					}
				} else {
					doc.Edit(func(edit *Edit) {
						edit.ReplaceString(runeAt, runeAt, "x", Attributes{})
					})
					if _, err := source.Sync(); err != nil {
						b.Fatal(err)
					}
					if got, want := source.lazy.MeasureLen(), doc.Text().Len(); got != want {
						sum := 0
						for chunk := range source.lazy.Chunks() {
							sum += chunk.Measure()
						}
						b.Fatalf("tree total %d, direct total %d != rich length %d after insert", got, sum, want)
					}
					doc.Edit(func(edit *Edit) {
						edit.ReplaceString(runeAt, runeAt+1, "", Attributes{})
					})
					if _, err := source.Sync(); err != nil {
						b.Fatal(err)
					}
					if got, want := source.lazy.MeasureLen(), doc.Text().Len(); got != want {
						b.Fatalf("measure length %d != rich length %d after delete", got, want)
					}
				}
			}
		})
	}
}

package ui

import (
	"fmt"
	"strings"
	"testing"
)

// Compare edit allocation for two document sizes; allocation should follow
// chunk size and tree depth rather than document byte length.
func BenchmarkTextBufferReplace(b *testing.B) {
	for _, size := range []int{1 << 20, 8 << 20} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			doc := NewTextBuffer(strings.Repeat("a", size))
			b.ReportAllocs()
			for b.Loop() {
				doc.Replace(size/2, size/2+1, "b")
			}
		})
	}
}

// Compare tracked edit allocation for two document sizes. As with the
// untracked benchmark, capture must follow the edit rather than the document.
func BenchmarkTextBufferTrackedReplace(b *testing.B) {
	for _, size := range []int{1 << 20, 8 << 20} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			doc := NewTextBuffer(strings.Repeat("a", size))
			doc.ChangesSince(doc.Version())
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				// Follow the journal too, so the bounded history and result copy
				// are both measured without letting old versions accumulate.
				doc.Replace(size/2, size/2+1, "b")
				doc.ChangesSince(uint64(i))
			}
		})
	}
}

func BenchmarkTextAreaBufferType(b *testing.B) {
	for _, lines := range []int{10000, 100000} {
		b.Run(fmt.Sprint(lines), func(b *testing.B) {
			doc := NewTextBuffer(codeLines(lines))
			tt := bufferTester(doc, true)
			ed := tt.rt.states[tt.rt.focused].editor
			ed.move(10, false)
			tt.Frame()
			b.ReportAllocs()
			for b.Loop() {
				tt.Type("a")
			}
		})
	}
}

func TestTextBufferTrackedEditAllocationIsBounded(t *testing.T) {
	doc := NewTextBuffer(strings.Repeat("a", 8<<20))
	version := doc.Version()
	doc.ChangesSince(version)
	allocated := allocsPerRun(t, 20, func() {
		doc.Replace(100, 101, "b")
		doc.ChangesSince(version)
		version = doc.Version()
	})
	if allocated > 100 {
		t.Fatalf("small tracked edit allocates %.0f objects", allocated)
	}
}

func TestTextBufferEditAllocationIsBounded(t *testing.T) {
	doc := NewTextBuffer(strings.Repeat("a", 8<<20))
	allocated := allocsPerRun(t, 20, func() { doc.Replace(100, 101, "b") })
	if allocated > 100 {
		t.Fatalf("small indexed edit allocates %.0f objects", allocated)
	}
	if doc.ByteLen() != 8<<20 || doc.Slice(99, 102) != "aba" {
		t.Fatal("small edit corrupted document")
	}
}

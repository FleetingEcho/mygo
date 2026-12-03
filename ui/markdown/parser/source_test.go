package parser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/rope"
)

func TestSourceLineReadingAcrossChunks(t *testing.T) {
	for _, padding := range []int{0, 1, rope.ChunkBytes - 5, rope.ChunkBytes - 3, rope.ChunkBytes - 2, rope.ChunkBytes - 1, rope.ChunkBytes, rope.ChunkBytes + 1, 2*rope.ChunkBytes - 1} {
		t.Run(fmtPadding(padding), func(t *testing.T) {
			source := strings.Repeat("x", padding) + "ab\rcd\nef\r\ngh\rij\n\nlast"
			text := rope.New(source)
			for pos := 0; pos < len(source); {
				wantEnd, wantNext := lineEndAt(source, pos)
				gotEnd, gotNext := lineEndAtText(text, pos, len(source))
				if gotEnd != wantEnd || gotNext != wantNext {
					t.Fatalf("line at %d = end/next %d,%d, want %d,%d", pos, gotEnd, gotNext, wantEnd, wantNext)
				}
				if got, want := sourceSlice(text, pos, wantEnd), source[pos:wantEnd]; got != want {
					t.Fatalf("line = %q, want %q", got, want)
				}
				if got := lineStartOfText(text, pos); got != lineStartOf(source, pos) {
					t.Fatalf("line start at %d = %d, want %d", pos, got, lineStartOf(source, pos))
				}
				if gotNext <= pos {
					t.Fatalf("line at %d made no progress: next %d", pos, gotNext)
				}
				pos = gotNext
			}
			for _, rangeAt := range [][2]int{{0, len(source)}, {padding, len(source)}, {max(0, padding-2), min(len(source), padding+12)}} {
				if got, want := sourceSlice(text, rangeAt[0], rangeAt[1]), source[rangeAt[0]:rangeAt[1]]; got != want {
					t.Fatalf("slice [%d,%d) = %q, want %q", rangeAt[0], rangeAt[1], got, want)
				}
			}
		})
	}
}

func fmtPadding(padding int) string { return fmt.Sprintf("offset-%d", padding) }

func TestChunkedSourceEditsMatchWholeParse(t *testing.T) {
	prefix := strings.Repeat("first **bold** and [docs]\n\n", 700)
	source := prefix + "# Middle\n\n| A | B |\n| - | - |\r\n| 1 | 2 |\n\n```go\nprintln(\"tail\")\n```\n\n[docs]: /url\n\nfinal *text*\r\n"
	for _, at := range []int{0, rope.ChunkBytes, len(prefix) + 3, len(source) - 8} {
		d := New(Default)
		d.Set(source)
		inlinesAll(d)
		d.Edit(at, at, "X")
		if d.src != "" {
			t.Fatal("Edit materialized the whole source")
		}
		next := source[:at] + "X" + source[at:]
		got, want := dumpEditedDocument(d), dumpEditedDocument(Parse(next))
		if got != want {
			t.Fatalf("edit at %d does not match a whole parse", at)
		}
		if got := d.Source(); got != next {
			t.Fatalf("materialized source differs at %d", at)
		}
		if d.src != next {
			t.Fatal("Source did not retain its materialized view")
		}
	}
}

func TestSetAfterIncrementalEdit(t *testing.T) {
	d := New(Default)
	d.Set("one\n\ntwo\n")
	d.Edit(0, 0, "before ")
	next := "before one\n\ntwo\n"
	if d.src != "" {
		t.Fatal("incremental edit unexpectedly cached a source string")
	}
	d.Set(next)
	if got := d.Source(); got != next {
		t.Fatalf("Set after Edit produced %q, want %q", got, next)
	}
	d.Set(next + "tail\n")
	if got := d.Source(); got != next+"tail\n" {
		t.Fatalf("append-style Set produced %q", got)
	}
}

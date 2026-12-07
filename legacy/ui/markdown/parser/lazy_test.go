package parser

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

const lazyTestSource = `# Title

First **bold** paragraph with [shared].

> [!NOTE]
> A note with enough text to form its own chunk.

1. one
2. two

| A | B |
| - | - |
| 1 | 2 |

` + "```jsx\nconst view = <strong>code</strong>;\n```\n\n" + `plain paragraph that will change.

[shared]: /one

Tail *emphasis* with more text.
`

func TestLazyDocumentEditsMatchWholeParser(t *testing.T) {
	edits := []struct {
		name, from, text string
		delete           int
	}{
		{name: "plain text", from: "plain paragraph", text: "changed "},
		{name: "new paragraph", from: "plain paragraph", text: "A new paragraph.\n\n"},
		{name: "heading", from: "# Title", text: "## Updated title\n\n# Title\n\n"},
		{name: "unclosed fence", from: "plain paragraph", text: "```text\n"},
		{name: "closed fence", from: "plain paragraph", text: "```text\ncode\n```\n\n"},
		{name: "reference changed", from: "/one", delete: 4, text: "/two"},
		{name: "reference deleted", from: "[shared]: /one\n\n", delete: len("[shared]: /one\n\n")},
		{name: "table", from: "| 1 | 2 |", delete: len("| 1 | 2 |"), text: "| 3 | 4 |"},
	}
	for _, edit := range edits {
		t.Run(edit.name, func(t *testing.T) {
			d := ParseLazy(lazyTestSource)
			at := strings.Index(lazyTestSource, edit.from)
			if at < 0 {
				t.Fatalf("fixture lacks %q", edit.from)
			}
			d.Edit(at, at+edit.delete, edit.text)
			next := lazyTestSource[:at] + edit.text + lazyTestSource[at+edit.delete:]
			if d.src != "" || d.compat != nil {
				t.Fatal("Edit eagerly materialized a compatibility view")
			}
			got, want := dumpEditedDocument(d.complete()), dumpEditedDocument(Parse(next))
			if got != want {
				t.Fatalf("lazy AST:\n%s\nwhole AST:\n%s", got, want)
			}
			checkLazyDocumentChunks(t, d, next)
			checkLazyDocumentChunkInlines(t, d)
		})
	}
}

func TestLazyDocumentRandomEditsMatchWholeParser(t *testing.T) {
	d := ParseLazy(lazyTestSource)
	source := lazyTestSource
	rng := rand.New(rand.NewSource(0x6c617a79446f63))
	pieces := []string{"x", "\n\nNew paragraph\n\n", "**bold**", "```\n", "\r\n", "é"}
	for step := range 100 {
		from := rng.Intn(len(source) + 1)
		to := from
		if len(source) > 0 && rng.Intn(2) == 0 {
			to = from + rng.Intn(min(12, len(source)-from)+1)
		}
		text := pieces[rng.Intn(len(pieces))]
		d.Edit(from, to, text)
		source = source[:from] + text + source[to:]
		got, want := dumpEditedDocument(d.complete()), dumpEditedDocument(Parse(source))
		if got != want {
			t.Fatalf("step %d, edit [%d,%d) %q:\nlazy AST:\n%s\nwhole AST:\n%s", step, from, to, text, got, want)
		}
		if step%10 == 0 {
			checkLazyDocumentChunks(t, d, source)
			checkLazyDocumentChunkInlines(t, d)
		}
	}
}

func TestLazyDocumentBoundedOrdinaryContext(t *testing.T) {
	var source strings.Builder
	for i := range 20000 {
		fmt.Fprintf(&source, "Paragraph %d with ordinary prose.\n\n", i)
	}
	d := ParseLazy(source.String())
	original := source.String()
	first := d.chunks.locateMustForTest(0)
	at := len(original) / 2
	farAt := len(original)*9/10 + 1
	before, ok := d.ChunkAt(farAt)
	if !ok {
		t.Fatal("missing far chunk")
	}
	d.Edit(at, at, "x")
	if d.lastContextSource == 0 || d.lastContextSource > 2048 {
		t.Fatalf("ordinary edit read %d context bytes, want a bounded region", d.lastContextSource)
	}
	if got := d.chunks.locateMustForTest(0); got != first {
		t.Fatal("ordinary middle edit replaced an untouched leading chunk")
	}
	after, ok := d.ChunkAt(farAt + 1)
	if !ok || after.chunk != before.chunk || after.Document() != before.Document() {
		t.Fatal("ordinary edit reparsed an untouched trailing chunk")
	}
	checkLazyDocumentChunks(t, d, original[:at]+"x"+original[at:])
	if d.src != "" || d.compat != nil {
		t.Fatal("bounded edit materialized whole-document compatibility state")
	}
	d.Edit(at, at+1, "")
	if d.lastContextSource > 2048 {
		t.Fatalf("deletion read %d context bytes", d.lastContextSource)
	}
	checkLazyDocumentChunks(t, d, original)
}

func TestLazyDocumentEarlyMiddleAndTailEdits(t *testing.T) {
	var input strings.Builder
	for i := range 2000 {
		fmt.Fprintf(&input, "Paragraph %d with ordinary prose.\n\n", i)
	}
	source := input.String()
	d := ParseLazy(source)
	for _, fraction := range []float64{0, .5, .99} {
		at := int(float64(len(source)) * fraction)
		d.Edit(at, at, "x")
		source = source[:at] + "x" + source[at:]
		if d.lastContextSource > 2048 {
			t.Fatalf("insert at %.2f read %d context bytes", fraction, d.lastContextSource)
		}
		checkLazyDocumentChunks(t, d, source)
		d.Edit(at, at+1, "")
		source = source[:at] + source[at+1:]
		checkLazyDocumentChunks(t, d, source)
	}
	if got, want := dumpEditedDocument(d.complete()), dumpEditedDocument(Parse(source)); got != want {
		t.Fatal("early/middle/tail edits did not match a whole parse")
	}
}

func TestLazyDocumentRecoversQuietChunksAfterFence(t *testing.T) {
	d := ParseLazy(lazyTestSource)
	at := strings.Index(lazyTestSource, "# Title") + len("# Title")
	d.Edit(at, at, "\n\n```text")
	opened := lazyTestSource[:at] + "\n\n```text" + lazyTestSource[at:]
	if got, want := dumpEditedDocument(d.complete()), dumpEditedDocument(Parse(opened)); got != want {
		t.Fatal("document-spanning fence did not match whole parser")
	}
	d.Edit(at+len("\n\n```text"), at+len("\n\n```text"), "\n```")
	closed := lazyTestSource[:at] + "\n\n```text\n```" + lazyTestSource[at:]
	checkLazyDocumentChunks(t, d, closed)
	if d.lastContextSource >= len(closed) && len(d.chunksAsStringsForTest()) > 4 {
		t.Fatal("closing a fence did not restore local parse context")
	}
	nextAt := strings.Index(closed, "Tail *emphasis*")
	d.Edit(nextAt, nextAt, "x")
	if d.lastContextSource >= len(closed) {
		t.Fatalf("post-fence ordinary edit read the full %d-byte document", len(closed))
	}
}

func (t *lazyChunkTree) locateMustForTest(offset int) *lazyChunk {
	chunk, _ := t.locate(offset)
	return chunk
}

func (d *LazyDocument) chunksAsStringsForTest() []string {
	var chunks []string
	for chunk := range d.Chunks() {
		chunks = append(chunks, chunk.Source())
	}
	return chunks
}

func checkLazyDocumentChunkInlines(t *testing.T, d *LazyDocument) {
	t.Helper()
	type blockKey struct {
		at   int
		kind Kind
	}
	compat := d.complete()
	whole := make(map[blockKey]int, compat.Len())
	for i := 1; i < compat.Len(); i++ {
		block := compat.Block(i)
		whole[blockKey{block.Start, block.Kind}] = i
	}
	for chunk := range d.Chunks() {
		local := chunk.Document()
		for i := 1; i < local.Len(); i++ {
			block := local.Block(i)
			wantBlock, ok := whole[blockKey{chunk.Start() + block.Start, block.Kind}]
			if !ok {
				t.Fatalf("chunk at %d has local block %d (%v, %d) absent from whole AST", chunk.Start(), i, block.Kind, block.Start)
			}
			if got, want := chunk.Start()+block.End, compat.Block(wantBlock).End; got != want {
				t.Fatalf("block at %d ends at %d, want %d", chunk.Start()+block.Start, got, want)
			}
			got, want := slices.Clone(local.Inlines(i)), compat.Inlines(wantBlock)
			if len(got) != len(want) {
				t.Fatalf("block at %d has %d inlines, want %d", block.Start, len(got), len(want))
			}
			for k := range got {
				got[k].Start += chunk.Start()
				got[k].End += chunk.Start()
				if got[k] != want[k] {
					t.Fatalf("block at %d inline %d = %+v, want %+v", block.Start, k, got[k], want[k])
				}
			}
		}
	}
}

func checkLazyDocumentChunks(t *testing.T, d *LazyDocument, source string) {
	t.Helper()
	var joined strings.Builder
	offset, count := 0, 0
	for chunk := range d.Chunks() {
		count++
		if chunk.Start() != offset || chunk.End() != offset+len(chunk.Source()) {
			t.Fatalf("chunk %d span [%d,%d), want [%d,%d)", count, chunk.Start(), chunk.End(), offset, offset+len(chunk.Source()))
		}
		if chunk.Document() == nil || chunk.Document().Source() != chunk.Source() {
			t.Fatalf("chunk %d does not parse its own source", count)
		}
		if source[chunk.Start():chunk.End()] != chunk.Source() {
			t.Fatalf("chunk %d source differs", count)
		}
		joined.WriteString(chunk.Source())
		offset += len(chunk.Source())
	}
	if joined.String() != source || offset != len(source) {
		t.Fatalf("chunks cover %d bytes, want %d", offset, len(source))
	}
}

package richtext

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestMarkdownSourceInitialMeasureTotals(t *testing.T) {
	var input strings.Builder
	for i := range 20000 {
		fmt.Fprintf(&input, "Paragraph %d with ordinary prose.\n\n", i)
	}
	doc := NewDocument(ParseMarkdown(input.String()))
	s, err := NewMarkdownSource(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	sum, count := 0, 0
	for chunk := range s.lazy.Chunks() {
		sum += chunk.Measure()
		count++
	}
	if sum != s.lazy.MeasureLen() || sum != doc.Text().Len() {
		t.Fatalf("direct measure sum %d, tree total %d, rich length %d (chunks %d)", sum, s.lazy.MeasureLen(), doc.Text().Len(), count)
	}
}

func TestMarkdownSourceRichInsertDelta(t *testing.T) {
	var input strings.Builder
	for i := range 100 {
		fmt.Fprintf(&input, "Paragraph %d with ordinary prose.\n\n", i)
	}
	doc := NewDocument(ParseMarkdown(input.String()))
	s, err := NewMarkdownSource(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	runeAt := s.raw.RuneOffsetOfByte(s.raw.ByteLen() / 2)
	doc.Edit(func(edit *Edit) { edit.ReplaceString(runeAt, runeAt, "x", Attributes{}) })
	if _, err := s.Sync(); err != nil {
		t.Fatal(err)
	}
	change := s.lazy.LastChange()
	oldTotal, newTotal := 0, 0
	for _, chunk := range change.Before {
		oldTotal += chunk.Measure
	}
	for _, chunk := range change.After {
		newTotal += chunk.Chunk.Measure()
	}
	if newTotal != oldTotal+1 {
		t.Fatalf("lazy change delta = %d, want +1", newTotal-oldTotal)
	}
	if s.lazy.MeasureLen() != doc.Text().Len() {
		t.Fatalf("measure total = %d, rich length %d", s.lazy.MeasureLen(), doc.Text().Len())
	}
}

func TestMarkdownSourceOrdinaryRawAndRichEdits(t *testing.T) {
	doc := NewDocument(ParseMarkdown("# Title\n\nHello **world**.\n\none\n\ntwo\n"))
	s, err := NewMarkdownSource(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, total := doc.Text().Len(), s.lazy.MeasureLen(); got != total {
		t.Fatalf("rich bytes measured %d, want %d", total, got)
	}
	at := strings.Index(s.raw.String(), "Hello")
	s.raw.Replace(s.raw.RuneOffsetOfByte(at), s.raw.RuneOffsetOfByte(at), "Raw ")
	changes, err := s.Sync()
	if err != nil {
		t.Fatal(err)
	}
	if !changes.RichChanged || changes.RawChanged || changes.Reset {
		t.Fatalf("raw sync = %+v", changes)
	}
	if !strings.Contains(doc.Text().String(), "Raw Hello world") || doc.Text().AttributesAt(strings.Index(doc.Text().String(), "world")).Weight != 700 {
		t.Fatalf("rich text = %q", doc.Text().String())
	}
	mdAt := strings.Index(doc.Text().String(), "world")
	doc.Edit(func(edit *Edit) {
		edit.Format(mdAt, mdAt+len("world"), func(attrs *Attributes) { attrs.Italic = true })
	})
	changes, err = s.Sync()
	if err != nil {
		t.Fatal(err)
	}
	if !changes.RawChanged || changes.RichChanged || changes.Reset {
		t.Fatalf("rich sync = %+v", changes)
	}
	if !strings.Contains(s.raw.String(), "***world***") {
		t.Fatalf("Markdown = %q", s.raw.String())
	}
	richVersion := doc.Version()
	rawVersion := s.raw.Version()
	changes, err = s.Sync()
	if err != nil || changes != (MarkdownSync{}) {
		t.Fatalf("idle sync = %+v, %v", changes, err)
	}
	if doc.Version() != richVersion || s.raw.Version() != rawVersion {
		t.Fatal("idle synchronization wrote a model")
	}
}

func TestMarkdownSourcePreservesNoncanonicalRawAndRichOnlyState(t *testing.T) {
	rawText := "Title\n=====\n\nvalue\n"
	doc := NewDocument(ParseMarkdown(rawText))
	s, err := NewMarkdownSource(doc, ui.NewTextBuffer(rawText))
	if err != nil {
		t.Fatal(err)
	}
	doc.Edit(func(edit *Edit) {
		edit.FormatParagraphs(0, 0, func(style *ParagraphStyle) { style.Align = ui.Center })
	})
	changes, err := s.Sync()
	if err != nil {
		t.Fatal(err)
	}
	if changes.RawChanged || s.raw.String() != rawText {
		t.Fatalf("app-only format normalized raw: %q (%+v)", s.raw.String(), changes)
	}
	if got := doc.Text().ParagraphStyleAt(0).Align; got != ui.Center {
		t.Fatalf("alignment = %v, want center", got)
	}
	before := doc.Version()
	at := strings.Index(rawText, "Title")
	rawText = "Heading" + rawText[len("Title"):]
	s.raw.Replace(s.raw.RuneOffsetOfByte(at), s.raw.RuneOffsetOfByte(at+len("Title")), "Heading")
	changes, err = s.Sync()
	if err != nil {
		t.Fatal(err)
	}
	if !changes.RichChanged {
		t.Fatalf("semantic raw edit reported %+v", changes)
	}
	if got := s.raw.String(); got != rawText {
		t.Fatalf("raw edit echoed canonical Markdown: %q, want %q", got, rawText)
	}
	changes, err = s.Sync()
	if err != nil || changes.Reset || doc.Version() != before+1 {
		t.Fatalf("raw spelling caused another rich rewrite: %+v versions %d -> %d", changes, before, doc.Version())
	}
}

func TestMarkdownSourceSemanticallyEqualRawImportDoesNotRewriteRich(t *testing.T) {
	doc := NewDocument(ParseMarkdown("# Heading"))
	s, err := NewMarkdownSource(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	before := doc.Version()
	s.raw.Replace(0, s.raw.Len(), "Heading\n=======")
	changes, err := s.Sync()
	if err != nil {
		t.Fatal(err)
	}
	if changes.RichChanged || doc.Version() != before {
		t.Fatalf("equivalent raw import rewrote rich text: %+v, version %d -> %d", changes, before, doc.Version())
	}
	if got := s.raw.String(); got != "Heading\n=======" {
		t.Fatalf("raw spelling = %q", got)
	}
}

func TestMarkdownSourceTypingBlankLinesKeepsFollowingHeadings(t *testing.T) {
	const input = "# Playground\n\nWelcome.\n\nEdit this notebook.\n\n## Formatting\n\nTry these marks.\n\n## Lists\n\n- Item"
	doc := NewDocument(ParseMarkdown(input))
	doc.SetSelection(doc.Text().Len(), doc.Text().Len())
	s, err := NewMarkdownSource(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	at := strings.Index(s.raw.String(), "\n\n## Formatting")
	for _, r := range "\n\nFirst line\nSecond line\n\nAnother paragraph" {
		s.raw.Replace(at, at, string(r))
		at++
		if _, err := s.Sync(); err != nil {
			t.Fatalf("typing %q: %v", r, err)
		}
		if got, want := doc.Text(), ParseMarkdown(s.raw.String()); !got.Equal(want) {
			t.Fatalf("after typing %q: got %q, want %q", r, got.String(), want.String())
		}
		if got, want := s.lazy.MeasureLen(), doc.Text().Len(); got != want {
			t.Fatalf("after typing %q: measure = %d, want %d", r, got, want)
		}
		if anchor, caret := doc.Selection(); anchor != doc.Text().Len() || caret != anchor {
			t.Fatalf("after typing %q: selection = (%d, %d), want caret at document end %d", r, anchor, caret, doc.Text().Len())
		}
	}
}

func TestMarkdownSourceMapsCaretToVisualParagraph(t *testing.T) {
	const raw = "# 示例\r\n\r\n**first\r\nsecond**<br>third\r\n\r\n- item\r\n  continuation\r\n- next"
	doc := NewDocument(parseMarkdown(raw, true))
	buffer := ui.NewTextBuffer(raw)
	source, err := NewMarkdownSourceWithOptions(doc, buffer, MarkdownSourceOptions{PreserveSoftBreaks: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		word      string
		paragraph int
	}{
		{"示例", 0}, {"first", 1}, {"second", 2}, {"third", 3},
		{"item", 4}, {"continuation", 5}, {"next", 6},
	} {
		caret := buffer.RuneOffsetOfByte(strings.Index(raw, tc.word))
		if got, ok := source.ParagraphAtSource(caret); !ok || got != tc.paragraph {
			t.Errorf("source caret at %q maps to (%d, %t), want (%d, true)", tc.word, got, ok, tc.paragraph)
		}
	}
}

func TestMarkdownSourceKeepsAttachmentRuntimeOnRichExport(t *testing.T) {
	draw := func(*ui.Painter, ui.Rect) {}
	text := TextOf(Paragraph{Runs: []Run{{Text: string(ObjectReplacement), Attributes: Attributes{
		Attachment: &Attachment{Name: "preview", URL: "preview.png", Draw: draw, Data: "keep"},
	}}}})
	doc := NewDocument(text)
	s, err := NewMarkdownSource(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc.InsertText("!")
	if _, err = s.Sync(); err != nil {
		t.Fatal(err)
	}
	attachment := doc.Text().AttributesAt(0).Attachment
	if attachment == nil || attachment.Data != "keep" || attachment.Draw == nil {
		t.Fatalf("rich export discarded attachment runtime state: %+v", attachment)
	}
}

func TestMarkdownSourceRawResetAndConflict(t *testing.T) {
	doc := NewDocument(ParseMarkdown("old"))
	s, err := NewMarkdownSource(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.raw.Set("new **raw**")
	changes, err := s.Sync()
	if err != nil || !changes.Reset || !changes.RichChanged {
		t.Fatalf("snapshot reset = %+v, %v", changes, err)
	}
	if doc.Text().AttributesAt(4).Weight != 700 {
		t.Fatal("snapshot reset did not import new rich formatting")
	}
	s.raw.Replace(0, 0, "from raw\n\n")
	doc.InsertText(" from rich")
	changes, err = s.Sync()
	if err != nil || !changes.Reset || !changes.RichChanged {
		t.Fatalf("simultaneous conflict = %+v, %v", changes, err)
	}
	if !strings.HasPrefix(doc.Text().String(), "from raw") || strings.Contains(doc.Text().String(), "from rich") {
		t.Fatalf("raw did not win conflict: %q", doc.Text().String())
	}
}

func lazyLastContextBytes(doc *parser.LazyDocument) int {
	change := doc.LastChange()
	return change.BeforeEnd - change.BeforeStart
}

func assertMarkdownSourceTextMatches(t *testing.T, s *MarkdownSource) {
	t.Helper()
	got, want := s.doc.Text().String(), ParseMarkdown(s.raw.String()).String()
	if got != want {
		at := 0
		for at < len(got) && at < len(want) && got[at] == want[at] {
			at++
		}
		gotEnd, wantEnd := min(len(got), at+80), min(len(want), at+80)
		t.Fatalf("plain text differs at %d: got %q, want %q", at, got[max(0, at-40):gotEnd], want[max(0, at-40):wantEnd])
	}
}

func TestMarkdownSourceRandomRawEdits(t *testing.T) {
	input := "# Title\n\nFirst paragraph with [docs].\n\n> [!NOTE]\n> A note.\n\n- one\n- two\n\n| A | B |\n| - | - |\n| 1 | 2 |\n\n```go\nfmt.Println(\"code\")\n```\n\n[docs]: /one\n\nTail paragraph.\n"
	doc := NewDocument(ParseMarkdown(input))
	s, err := NewMarkdownSource(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(0x6d646f63757372))
	pieces := []string{"x", "**bold**", "\n\nNew paragraph\n\n", "```\n", "| value |", "[docs]"}
	for step := range 150 {
		source := s.raw.String()
		from := rng.Intn(len(source) + 1)
		to := from
		if len(source) > 0 && rng.Intn(2) == 0 {
			to = from + rng.Intn(min(12, len(source)-from)+1)
		}
		text := pieces[rng.Intn(len(pieces))]
		s.raw.Replace(s.raw.RuneOffsetOfByte(from), s.raw.RuneOffsetOfByte(to), text)
		if _, err := s.Sync(); err != nil {
			t.Fatalf("step %d: %v", step, err)
		}
		got, want := doc.Text(), ParseMarkdown(s.raw.String())
		if !got.Equal(want) {
			t.Fatalf("step %d, [%d,%d) %q: got %q, want %q (%s)", step, from, to, text, got.String(), want.String(), firstRichDifference(got, want))
		}
		if got := doc.Text().Len(); got != s.lazy.MeasureLen() {
			t.Fatalf("step %d: rich length %d, measure %d", step, got, s.lazy.MeasureLen())
		}
	}
}

func firstRichDifference(got, want Text) string {
	if got.ParagraphCount() != want.ParagraphCount() {
		return fmt.Sprintf("paragraph count: got %d, want %d", got.ParagraphCount(), want.ParagraphCount())
	}
	difference := "no internal difference found"
	seqEach(got.seq(), 0, func(i int, paragraph *richPara) bool {
		other := seqAt(want.seq(), i)
		if paragraph.style != other.style || paragraph.n != other.n || !slices.Equal(paragraph.runs, other.runs) {
			difference = fmt.Sprintf("internal paragraph %d: got n=%d style=%+v runs=%+v; want n=%d style=%+v runs=%+v", i, paragraph.n, paragraph.style, paragraph.runs, other.n, other.style, other.runs)
			return false
		}
		return true
	})
	return difference
}

func TestMarkdownSourceCrossChunkReferences(t *testing.T) {
	input := "Read [docs] here.\n\n" + strings.Repeat("An independent paragraph.\n\n", 50) + "[docs]: /one\n"
	doc := NewDocument(ParseMarkdown(input))
	s, err := NewMarkdownSource(doc, ui.NewTextBuffer(input))
	if err != nil {
		t.Fatal(err)
	}
	at := strings.LastIndex(s.raw.String(), "/one")
	if at < 0 {
		t.Fatal("reference definition is missing from the bound raw source")
	}
	s.raw.Replace(s.raw.RuneOffsetOfByte(at), s.raw.RuneOffsetOfByte(at+len("/one")), "/two")
	changes, err := s.Sync()
	if err != nil {
		t.Fatal(err)
	}
	if !changes.Reset {
		t.Fatal("definition change did not use the global resync fallback")
	}
	if got := doc.Text().AttributesAt(5).Link; got != "/two" {
		t.Fatalf("cross-chunk link = %q, want /two", got)
	}
	doc.InsertText("!")
	if _, err := s.Sync(); err != nil {
		t.Fatal(err)
	}
	if got := doc.Text().AttributesAt(5).Link; got != "/two" {
		t.Fatalf("rich export lost cross-chunk link: %q", got)
	}
}

func TestMarkdownSourceEmptyDocumentTransitions(t *testing.T) {
	doc := NewDocument(Text{})
	s, err := NewMarkdownSource(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc.InsertText("Hello")
	if changes, err := s.Sync(); err != nil || !changes.RawChanged {
		t.Fatalf("insert into empty = %+v, %v", changes, err)
	}
	if got := s.raw.String(); got != "Hello" {
		t.Fatalf("raw = %q, want Hello", got)
	}
	n := doc.Text().Len()
	doc.Edit(func(edit *Edit) { edit.ReplaceString(0, n, "", Attributes{}) })
	if _, err := s.Sync(); err != nil {
		t.Fatal(err)
	}
	if got := s.raw.String(); got != "" {
		t.Fatalf("raw after delete = %q, want empty", got)
	}
	if got := s.lazy.MeasureLen(); got != doc.Text().Len() {
		t.Fatalf("empty measure = %d, rich length %d", got, doc.Text().Len())
	}
}

func TestMarkdownSourceRichHistoryGap(t *testing.T) {
	doc := NewDocument(ParseMarkdown("start"))
	s, err := NewMarkdownSource(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range 300 {
		doc.InsertText("x")
	}
	changes, err := s.Sync()
	if err != nil || !changes.Reset || !changes.RawChanged {
		t.Fatalf("rich journal gap = %+v, %v", changes, err)
	}
	if got, want := s.raw.String(), doc.Text().Markdown(); got != want {
		t.Fatalf("gap rebuild differs: got %q, want %q", got, want)
	}
}

func TestMarkdownSourceBoundedEarlyAndMiddleEdits(t *testing.T) {
	var input strings.Builder
	for i := range 10000 {
		fmt.Fprintf(&input, "Paragraph %d with ordinary prose.\n\n", i)
	}
	doc := NewDocument(ParseMarkdown(input.String()))
	s, err := NewMarkdownSource(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	at := len(s.raw.String()) / 2
	farAt := len(s.raw.String()) * 9 / 10
	far, ok := s.lazy.ChunkAt(farAt)
	if !ok {
		t.Fatal("missing far chunk")
	}
	farText := far.Metadata().(markdownSourceChunk).text
	s.raw.Replace(s.raw.RuneOffsetOfByte(at), s.raw.RuneOffsetOfByte(at), "x")
	if _, err := s.Sync(); err != nil {
		t.Fatal(err)
	}
	assertMarkdownSourceTextMatches(t, s)
	if got := lazyLastContextBytes(s.lazy); got == 0 || got > 4096 {
		t.Fatalf("raw edit parsed %d context bytes", got)
	}
	after, _ := s.lazy.ChunkAt(farAt + 1)
	if after != far || !after.Metadata().(markdownSourceChunk).text.Same(farText) {
		t.Fatal("raw edit rebuilt an unaffected rich chunk")
	}
	doc.Edit(func(edit *Edit) {
		edit.ReplaceString(100, 100, "y", Attributes{})
	})
	if _, err := s.Sync(); err != nil {
		t.Fatal(err)
	}
	assertMarkdownSourceTextMatches(t, s)
	if got := lazyLastContextBytes(s.lazy); got > 4096 {
		t.Fatalf("rich edit parsed %d context bytes", got)
	}
	if got := doc.Text().Len(); got != s.lazy.MeasureLen() {
		t.Fatalf("measure total = %d, rich len %d", s.lazy.MeasureLen(), got)
	}
	if got, want := doc.Text(), ParseMarkdown(s.raw.String()); !got.Equal(want) {
		t.Fatalf("rich structure differs from raw Markdown: got %q, want %q", got.String(), want.String())
	}
}

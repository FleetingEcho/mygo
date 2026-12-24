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
		edit.FormatParagraphs(0, 0, func(style *ParagraphStyle) { style.ID = "title" })
	})
	changes, err := s.Sync()
	if err != nil {
		t.Fatal(err)
	}
	if changes.RawChanged || s.raw.String() != rawText {
		t.Fatalf("app-only format normalized raw: %q (%+v)", s.raw.String(), changes)
	}
	if got := doc.Text().ParagraphStyleAt(0).ID; got != "title" {
		t.Fatalf("paragraph ID = %q, want title", got)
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
	// A text set whole is imported as the edit between the two versions.
	s.raw.Set("new **raw**")
	changes, err := s.Sync()
	if err != nil || !changes.RichChanged {
		t.Fatalf("raw set = %+v, %v", changes, err)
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
		if paragraph.style != other.style || paragraph.n != other.n || !slices.Equal(flatRuns(paragraph.runs), flatRuns(other.runs)) {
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

// A visual Enter at a paragraph's end leaves an empty paragraph. Markdown only
// spells it <p></p>, which the source must write and read back, so that both
// panes stay in step while the paragraph is empty and after it has text.
func TestMarkdownSourceRichEmptyParagraphStaysInStep(t *testing.T) {
	doc := NewDocument(ParseMarkdown("Intro\n\nAsk the demo agent.\n\nTail"))
	s, err := NewMarkdownSource(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	insert := func(at int, text string) {
		doc.Edit(func(e *Edit) { e.ReplaceString(at, at, text, Attributes{}) })
		if _, err := s.Sync(); err != nil {
			t.Fatalf("after inserting %q: %v", text, err)
		}
		assertMarkdownSourceTextMatches(t, s)
		if got, want := s.lazy.MeasureLen(), doc.Text().Len(); got != want {
			t.Fatalf("after inserting %q: measure = %d, want %d", text, got, want)
		}
	}
	end := strings.Index(doc.Text().String(), "agent.") + len("agent.")
	insert(end, "\n")
	insert(end, "\n")
	if got := s.raw.String(); got != "Intro\n\nAsk the demo agent.\n\n<p></p>\n\n<p></p>\n\nTail" {
		t.Fatalf("raw = %q", got)
	}
	insert(end+1, "new")
	if !strings.Contains(s.raw.String(), "\n\nnew\n\n<p></p>\n\nTail") {
		t.Fatalf("raw missed the typed paragraph: %q", s.raw.String())
	}
	insert(end+4, "!")
}

// Backspace into an empty paragraph, a word's trailing space before Enter and
// Enter at the start of a heading each leave a state Markdown spells only
// with care; every step must keep the raw source in step with the rich text.
func TestMarkdownSourceRichEditsAroundEmptyParagraphsStayInStep(t *testing.T) {
	doc := NewDocument(ParseMarkdown("Intro\n\nAsk the demo agent.\n\n## Head\n\nTail"))
	s, err := NewMarkdownSourceWithOptions(doc, nil, MarkdownSourceOptions{PreserveSoftBreaks: true})
	if err != nil {
		t.Fatal(err)
	}
	step := func(name string, at int, del bool, text string) {
		t.Helper()
		doc.Edit(func(e *Edit) {
			if del {
				e.ReplaceString(at, at+1, "", Attributes{})
			} else {
				e.ReplaceString(at, at, text, Attributes{})
			}
		})
		if _, err := s.Sync(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, want := ParseMarkdown(s.raw.String()), doc.Text(); got.ParagraphCount() != want.ParagraphCount() || got.String() != want.String() {
			t.Fatalf("%s: raw %q, rich %q", name, s.raw.String(), want.String())
		}
		if got, want := s.lazy.MeasureLen(), doc.Text().Len(); got != want {
			t.Fatalf("%s: measure = %d, want %d", name, got, want)
		}
	}
	step("empty paragraph", 5, false, "\n")
	step("delete its break", 6, true, "")
	at := strings.Index(doc.Text().String(), "Ask") + len("Ask")
	step("trailing space", at, false, " ")
	step("split after the space", at+1, false, "\n")
	head := strings.Index(doc.Text().String(), "Head")
	step("Enter at the start of a heading", head, false, "\n")
}

type rawEdit struct {
	at, del int
	ins     string
}

// replayRawEdits applies edits to the raw source of a document, one Sync each,
// and returns what is wrong after the first one that leaves the rich text
// unlike the Markdown, or "".
func replayRawEdits(source string, edits []rawEdit) string {
	doc := NewDocument(ParseMarkdown(source))
	s, err := NewMarkdownSourceWithOptions(doc, nil, MarkdownSourceOptions{PreserveSoftBreaks: true})
	if err != nil {
		return err.Error()
	}
	for i, e := range edits {
		n := len([]rune(s.raw.String()))
		at := min(e.at, n)
		s.raw.Replace(at, min(at+e.del, n), e.ins)
		if _, err := s.Sync(); err != nil {
			return fmt.Sprintf("edit %d %+v: %v", i, e, err)
		}
		if got, want := doc.Text().String(), parseMarkdown(s.raw.String(), true).String(); got != want {
			return fmt.Sprintf("edit %d %+v\n raw  %q\n rich %q\n want %q", i, e, s.raw.String(), got, want)
		}
	}
	return ""
}

const rawEditSource = "# Title\n\nFirst paragraph here.\n\nSecond paragraph.\n\n- item one\n- item two\n\n> quote\n\nLast one."

// An empty first paragraph, such as the heading of "# " alone, has no characters.
// The chunks after it must still know that a paragraph, and so a separator,
// comes before them, or a later edit replaces the wrong range.
func TestMarkdownSourceRawEditsAfterAnEmptyFirstParagraph(t *testing.T) {
	for name, edits := range map[string][]rawEdit{
		"heading emptied, then a break further on": {{2, 0, "\n\n"}, {22, 0, "\n\n"}},
		"heading emptied, then a soft break":       {{2, 0, "\n"}, {25, 0, "\n"}},
		"heading emptied, then a deletion":         {{1, 0, "\n\n"}, {31, 1, ""}},
		"heading emptied, then a letter":           {{2, 0, "\n\n"}, {17, 0, "x"}, {70, 1, ""}},
		"empty paragraphs at the start":            {{0, 0, "\n\n"}, {2, 0, "\n\n"}, {35, 0, "\n"}, {75, 1, ""}},
	} {
		if failure := replayRawEdits(rawEditSource, edits); failure != "" {
			t.Errorf("%s: %s", name, failure)
		}
	}
}

func TestMarkdownSourceRandomRawEditsKeepRichInStep(t *testing.T) {
	for seed := int64(0); seed < 300; seed++ {
		r := rand.New(rand.NewSource(seed))
		var edits []rawEdit
		for range 25 {
			at := r.Intn(90)
			switch r.Intn(4) {
			case 0:
				edits = append(edits, rawEdit{at, 0, "\n\n"})
			case 1:
				edits = append(edits, rawEdit{at, 1, ""})
			case 2:
				edits = append(edits, rawEdit{at, 0, "x"})
			default:
				edits = append(edits, rawEdit{at, 0, "\n"})
			}
		}
		if failure := replayRawEdits(rawEditSource, edits); failure != "" {
			t.Fatalf("seed %d: %s", seed, failure)
		}
	}
}

// Undo holds whole texts. Once the source has changed the rich text, they are
// stale: undoing a step of before would put back text the source never had and
// leave the two unlike. The history ends with the import instead.
func TestMarkdownSourceImportEndsTheUndoHistory(t *testing.T) {
	doc := NewDocument(ParseMarkdown("# Title\n\nFirst paragraph.\n\nSecond paragraph."))
	s, err := NewMarkdownSourceWithOptions(doc, nil, MarkdownSourceOptions{PreserveSoftBreaks: true})
	if err != nil {
		t.Fatal(err)
	}
	doc.SetSelection(doc.Text().Len(), doc.Text().Len())
	doc.InsertText(" more")
	if _, err := s.Sync(); err != nil {
		t.Fatal(err)
	}
	if !doc.CanUndo() {
		t.Fatal("the visual edit is not undoable before the source changes")
	}
	raw := s.raw.String()
	s.raw.Replace(2, 2, "New ")
	if _, err := s.Sync(); err != nil {
		t.Fatal(err)
	}
	if doc.CanUndo() {
		t.Fatal("undo stays available across a source edit, with texts that predate it")
	}
	doc.Undo() // nothing to undo: must change nothing
	if got, want := doc.Text().String(), parseMarkdown(s.raw.String(), true).String(); got != want {
		t.Fatalf("rich %q does not match the source %q (was %q)", got, want, raw)
	}
}

// An edit rewrites its own block and nothing else: neighbours keep the
// Markdown the author wrote, even where the exporter would spell it otherwise.
func TestMarkdownSourceKeepsNeighbouringBlocksVerbatim(t *testing.T) {
	const source = "### 1.1 Stack vs heap\n\nMiddle paragraph.\n\n| | a | b |\n|--|----|----|\n| x | 1 | 2 |\n\n### 1.2 Ownership\n\nTail.\n"
	doc := NewDocument(Text{})
	src, err := NewMarkdownSourceWithOptions(doc, nil, MarkdownSourceOptions{PreserveSoftBreaks: true, Extensions: true})
	if err != nil {
		t.Fatal(err)
	}
	src.Raw().Set(source)
	if _, err := src.Sync(); err != nil {
		t.Fatal(err)
	}
	at := len([]rune(doc.Text().String()[:strings.Index(doc.Text().String(), "paragraph")]))
	doc.Edit(func(e *Edit) { e.ReplaceString(at, at, "X", Attributes{}) })
	changes, err := src.Sync()
	if err != nil || !changes.RawChanged || changes.Reset {
		t.Fatalf("Sync = %+v, %v; want a localized raw change", changes, err)
	}
	want := strings.Replace(source, "Middle paragraph", "Middle Xparagraph", 1)
	if got := src.Raw().String(); got != want {
		t.Fatalf("an edit in one paragraph rewrote its neighbours:\n got %q\nwant %q", got, want)
	}
}

func markdownSourceEditSample(t *testing.T, source, anchor, typed string) string {
	t.Helper()
	doc := NewDocument(Text{})
	src, err := NewMarkdownSourceWithOptions(doc, nil, MarkdownSourceOptions{PreserveSoftBreaks: true, Extensions: true})
	if err != nil {
		t.Fatal(err)
	}
	src.Raw().Set(source)
	if _, err := src.Sync(); err != nil {
		t.Fatal(err)
	}
	text := doc.Text().String()
	at := len([]rune(text[:strings.Index(text, anchor)])) + len([]rune(anchor))
	doc.Edit(func(e *Edit) { e.ReplaceString(at, at, typed, Attributes{}) })
	if _, err := src.Sync(); err != nil {
		t.Fatal(err)
	}
	return src.Raw().String()
}

// One edited cell changes its own line, not the table's other rows, nor its
// delimiter row, whose alignment marks the exporter would spell differently.
func TestMarkdownSourceTableEditKeepsUntouchedRows(t *testing.T) {
	const source = "Before.\n\n| # | File | Notes |\n|:-:|------|-------|\n| 1 | a.md | first |\n| 2 | b.md | second |\n| 3 | c.md | third |\n\nAfter.\n"
	got := markdownSourceEditSample(t, source, "b.md", "X")
	want := strings.Replace(source, "b.md", "b.mdX", 1)
	if got != want {
		t.Fatalf("a cell edit rewrote the table:\n got %q\nwant %q", got, want)
	}
}

// A paragraph the source breaks softly stays two lines when one is edited,
// and the blank lines the author left between blocks stay as many.
func TestMarkdownSourceKeepsSoftBreaksAndBlankGaps(t *testing.T) {
	const source = "First line\nsecond line\n\n\n\nNext block.\n"
	got := markdownSourceEditSample(t, source, "First", "X")
	want := strings.Replace(source, "First", "FirstX", 1)
	if got != want {
		t.Fatalf("the edit changed more than its word:\n got %q\nwant %q", got, want)
	}
}

// Typing at the very end of a block, where its chunk meets the next, is an
// edit of that block: the exported range is never reversed, so the source is
// not rebuilt whole when a table or a long block sits beside it.
func TestMarkdownSourceEditAtTheEdgeOfABlockStaysLocal(t *testing.T) {
	const source = "| a | b |\n|:-:|---|\n| 1 | 2 |\n\n## Heading\n\nParagraph below.\n\n| c | d |\n|:-:|---|\n| 3 | 4 |\n"
	got := markdownSourceEditSample(t, source, "Heading", "X")
	want := strings.Replace(source, "Heading", "HeadingX", 1)
	if got != want {
		t.Fatalf("typing at the end of a heading rewrote more:\n got %q\nwant %q", got, want)
	}
}

// Spaces typed at the edge of a paragraph wait while the caret is in them:
// Markdown could only spell them as entities for the moment before the next
// word, so the source stays as it was and the word brings them in whole.
func TestMarkdownSourceWaitsWhileTheCaretIsInEdgeSpaces(t *testing.T) {
	const source = "# Title\n\nFirst paragraph.\n\nLast.\n"
	doc := NewDocument(Text{})
	src, err := NewMarkdownSourceWithOptions(doc, nil, MarkdownSourceOptions{PreserveSoftBreaks: true})
	if err != nil {
		t.Fatal(err)
	}
	src.Raw().Set(source)
	if _, err := src.Sync(); err != nil {
		t.Fatal(err)
	}
	text := doc.Text().String()
	at := len([]rune(text[:strings.Index(text, "paragraph.")])) + len("paragraph.")
	typeAt := func(at int, s string) {
		doc.Edit(func(e *Edit) { e.ReplaceString(at, at, s, Attributes{}) })
		doc.SetSelection(at+len([]rune(s)), at+len([]rune(s)))
		if _, err := src.Sync(); err != nil {
			t.Fatal(err)
		}
	}
	typeAt(at, "   ")
	if got := src.Raw().String(); got != source {
		t.Fatalf("spaces at the end of a paragraph reached the source: %q", got)
	}
	typeAt(at+3, "next")
	// The source's final newline is the application's to keep.
	if want := strings.Replace(source, "paragraph.", "paragraph.   next", 1); strings.TrimRight(src.Raw().String(), "\n") != strings.TrimRight(want, "\n") {
		t.Fatalf("source after the word = %q, want %q", src.Raw().String(), want)
	}
	// A line of nothing but spaces is not written either.
	end := doc.Text().Len()
	typeAt(end, "\n")
	typeAt(end+1, "  ")
	if strings.Contains(src.Raw().String(), "&#32;") || strings.Contains(src.Raw().String(), "<p></p>") {
		t.Fatalf("a blank line of spaces was spelled out: %q", src.Raw().String())
	}
}

// A picture dropped in leaves the caret in an empty paragraph below it. That is
// a change in its own right: the source gets it at once, and does not wait as
// for an empty paragraph that is only waiting for its first letter.
func TestMarkdownSourceWritesAnObjectDroppedInWithTheCaretInAnEmptyParagraph(t *testing.T) {
	doc := NewDocument(Text{})
	src, err := NewMarkdownSourceWithOptions(doc, nil, MarkdownSourceOptions{PreserveSoftBreaks: true})
	if err != nil {
		t.Fatal(err)
	}
	src.Raw().Set("# Title\n\nText.\n")
	if _, err := src.Sync(); err != nil {
		t.Fatal(err)
	}
	at := doc.Text().Len()
	doc.SetSelection(at, at)
	doc.Edit(func(e *Edit) {
		e.ReplaceString(at, at, "\n"+string(ObjectReplacement)+"\n", Attributes{Attachment: &Attachment{Name: "shot", URL: "assets/shot.png", Width: 4, Height: 4}})
		e.Select(at+3, at+3)
	})
	if _, err := src.Sync(); err != nil {
		t.Fatal(err)
	}
	if got := src.Raw().String(); !strings.Contains(got, "![shot](assets/shot.png)") {
		t.Fatalf("the dropped picture is not in the source: %q", got)
	}
}

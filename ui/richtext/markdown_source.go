package richtext

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// ErrMarkdownSourceMismatch reports that raw Markdown and rich text do not
// describe the same structure at a synchronization boundary.
var ErrMarkdownSourceMismatch = errors.New("richtext: Markdown and rich text do not match")

// MarkdownSync describes work a MarkdownSource performed. RichChanged means
// raw Markdown was imported into the rich document; RawChanged means Markdown
// was exported into the raw buffer. Reset identifies an explicit full rebuild.
type MarkdownSync struct {
	RichChanged bool
	RawChanged  bool
	Reset       bool
}

// MarkdownSource incrementally synchronizes a rich Document with a raw,
// versioned TextBuffer. Rich text remains canonical; raw spelling outside a
// content change is preserved. Use one long-lived source per document/buffer
// pair and call Sync after applying both controls' input on the UI thread.
type MarkdownSource struct {
	doc         *Document
	raw         *ui.TextBuffer
	lazy        *parser.LazyDocument
	rawVersion  uint64
	richVersion uint64
}

// NewMarkdownSource binds an existing rich document and raw buffer. A nil raw
// buffer starts from doc.Markdown(). Initial alignment is a whole-document
// operation; later ordinary edits synchronize bounded chunks. The rich value's
// JSON-only attributes and attachment runtime data are aligned and preserved.
func NewMarkdownSource(doc *Document, raw *ui.TextBuffer) (*MarkdownSource, error) {
	if doc == nil {
		return nil, errors.New("richtext: MarkdownSource requires a rich document")
	}
	if raw == nil {
		raw = ui.NewTextBuffer(doc.Text().Markdown())
	}
	s := &MarkdownSource{doc: doc, raw: raw}
	s.lazy = parser.NewLazy(parser.GFM | parser.ExtFootnotes | parser.ExtAlerts)
	s.lazy.Set(raw.String())
	if err := mapInitialMarkdown(s, doc.Text()); err != nil {
		return nil, err
	}
	s.rawVersion = raw.Version()
	s.richVersion = doc.Version()
	raw.ChangesSince(s.rawVersion) // opt into exact journals before edits
	return s, nil
}

// Raw returns the exact raw Markdown buffer.
func (s *MarkdownSource) Raw() *ui.TextBuffer { return s.raw }

// Rich returns the canonical rich document.
func (s *MarkdownSource) Rich() *Document { return s.doc }

// Sync applies queued raw and rich changes. If both sides changed independently
// since the last Sync, raw wins as one explicit full import. History gaps and
// unknown snapshot restores likewise use full replacement, never an incorrect
// localized edit. Raw noncanonical text is not normalized merely because rich
// attributes unavailable in Markdown changed.
func (s *MarkdownSource) Sync() (MarkdownSync, error) {
	rawChanges, rawOK := s.raw.ChangesSince(s.rawVersion)
	s.doc.lock()
	richRegion, richParts, richOK := s.doc.since(s.richVersion)
	richVersion := s.doc.version
	s.doc.mu.Unlock()
	rawChanged := rawChanges.To != s.rawVersion
	richChanged := richVersion != s.richVersion

	switch {
	case !rawOK || rawChanges.Reset || rawChanged && richChanged:
		return s.rebuildFromRaw()
	case rawChanged:
		if len(rawChanges.Edits) == 0 {
			s.rawVersion = rawChanges.To
			return MarkdownSync{}, nil
		}
		beforeVersion := s.doc.Version()
		for _, edit := range rawChanges.Edits {
			s.lazy.Edit(edit.ByteStart, edit.ByteEnd, edit.Replacement)
			if s.lazy.LastChange().DefinitionsChanged {
				return s.rebuildFromRaw()
			}
			if err := s.importLazyChange(s.lazy.LastChange()); err != nil {
				return MarkdownSync{}, err
			}
		}
		s.rawVersion = rawChanges.To
		s.richVersion = s.doc.Version()
		return MarkdownSync{RichChanged: s.richVersion != beforeVersion}, nil
	case richChanged:
		if !richOK {
			return s.rebuildFromRich()
		}
		return s.exportRichChange(richRegion, richParts, richVersion)
	}
	return MarkdownSync{}, nil
}

func (s *MarkdownSource) importLazyChange(change parser.LazyChange) error {
	start, end := 0, 0
	if len(change.Before) > 0 {
		start = change.Before[0].MeasureStart
		end = start
		for _, chunk := range change.Before {
			end += chunk.Measure
			if _, ok := chunk.Metadata.(Text); !ok {
				return fmt.Errorf("%w: raw change lacks a rich fragment", ErrMarkdownSourceMismatch)
			}
		}
	}
	replacement, err := decodeLazyChunks(change.After, s.doc.Text(), start, false)
	if err != nil {
		return err
	}
	before := Text{}
	if len(change.Before) > 0 {
		before, err = joinMeasuredRange(change.Before[0].Chunk, change.Before[len(change.Before)-1].Chunk)
		if err != nil {
			return err
		}
	}
	if !before.Equal(replacement) {
		if start > 0 && len(change.After) > 0 {
			// The new first chunk starts after its predecessor's paragraph,
			// so its measured prefix includes one separating newline.
			first := change.After[0].Chunk
			first.SetMeasure(first.Measure() + 1)
		}
		s.doc.replaceImported(start, end, replacement)
	}
	return nil
}

func (s *MarkdownSource) exportRichChange(region change, parts []change, version uint64) (MarkdownSync, error) {
	_ = parts // The composed region is the range coverage; metadata retains before values.
	total := s.lazy.MeasureLen()
	first, ok := s.lazy.MeasureChunkAt(region.start)
	if !ok {
		first, ok = s.lazy.LastMeasuredChunk()
	}
	if !okChunk(first) {
		if total == 0 {
			// Inserting content into an empty document has no preceding fragment.
			return s.exportWholeWithoutFlatteningHistory(version)
		}
		return MarkdownSync{}, ErrMarkdownSourceMismatch
	}
	if previous, exists := first.Previous(); exists {
		first = previous
	}
	last, found := s.lazy.MeasureChunkAt(max(region.start, region.oldEnd-1))
	if !found {
		last, _ = s.lazy.LastMeasuredChunk()
	}
	for range 2 {
		if next, exists := last.Next(); exists {
			last = next
		}
	}
	richStart := first.MeasureStart()
	cleanRichStart := richStart
	if cleanRichStart > 0 {
		cleanRichStart++
	}
	richEnd := last.MeasureStart() + last.Measure()
	// Structural safety includes unchanged following chunks. Keep them, and
	// map the original change's net rune delta through to the region's end.
	newRichEnd := richEnd + region.newEnd - region.oldEnd
	oldRich, err := joinMeasuredRange(first, last)
	if err != nil {
		return MarkdownSync{}, err
	}
	newRich := s.doc.Text().Slice(cleanRichStart, newRichEnd)
	before, after := oldRich.Markdown(), newRich.Markdown()
	s.richVersion = version
	if before == after {
		if oldRich.Len() != newRich.Len() {
			return MarkdownSync{}, fmt.Errorf("%w: unchanged Markdown changed rich length", ErrMarkdownSourceMismatch)
		}
		for chunk := first; ; {
			start := chunk.MeasureStart()
			chunk.SetMetadata(s.doc.Text().Slice(start, start+chunk.Measure()))
			if chunk == last {
				break
			}
			next, _ := chunk.Next()
			chunk = next
		}
		return MarkdownSync{}, nil
	}
	// Lazy parsing includes the preceding quiet chunk too. Preserve its exact
	// raw prefix while replacing only the measured region.
	rawStart, rawEnd := first.Start(), last.End()
	prefix := ""
	if previous, exists := first.Previous(); exists {
		rawStart = previous.Start()
		prefix = previous.Source()
	}
	separator := ""
	if rawEnd < s.lazy.SourceLen() {
		// Markdown() omits the final newline. Restore the quiet-block boundary
		// before retained source on the right hand side of the replacement.
		separator = "\n\n"
	}
	// A range slice may begin with separator newlines of its own. Do not
	// duplicate those after the previous raw chunk's trailing separator.
	prefix = strings.TrimRight(prefix, "\r\n")
	after = strings.TrimLeft(after, "\r\n")
	if prefix != "" && after != "" {
		prefix += "\n\n"
	}
	replacement := prefix + after + separator
	s.lazy.Edit(rawStart, rawEnd, replacement)
	change := s.lazy.LastChange()
	if change.DefinitionsChanged {
		return s.rebuildFromRich()
	}
	if len(change.Before) == 0 {
		return MarkdownSync{}, fmt.Errorf("%w: rich export lost context", ErrMarkdownSourceMismatch)
	}
	base := change.Before[0].MeasureStart
	if _, err := decodeLazyChunks(change.After, s.doc.Text(), base, true); err != nil {
		return MarkdownSync{}, err
	}
	s.raw.Replace(s.raw.RuneOffsetOfByte(rawStart), s.raw.RuneOffsetOfByte(rawEnd), replacement)
	s.rawVersion = s.raw.Version()
	return MarkdownSync{RawChanged: true}, nil
}

func (s *MarkdownSource) exportWholeWithoutFlatteningHistory(version uint64) (MarkdownSync, error) {
	// Empty rich text maps to an empty raw document without a measurable chunk.
	s.lazy.Edit(0, 0, s.doc.Text().Markdown())
	change := s.lazy.LastChange()
	if _, err := decodeLazyChunks(change.After, s.doc.Text(), 0, true); err != nil {
		return MarkdownSync{}, err
	}
	s.raw.Replace(s.raw.RuneOffsetOfByte(0), s.raw.RuneOffsetOfByte(s.raw.ByteLen()), s.doc.Text().Markdown())
	s.rawVersion, s.richVersion = s.raw.Version(), version
	return MarkdownSync{RawChanged: true}, nil
}

func (s *MarkdownSource) rebuildFromRaw() (MarkdownSync, error) {
	s.lazy.Set(s.raw.String())
	joined, err := mapInitialMarkdownDecoded(s)
	if err != nil {
		return MarkdownSync{}, err
	}
	s.doc.SetText(joined)
	s.rawVersion, s.richVersion = s.raw.Version(), s.doc.Version()
	return MarkdownSync{RichChanged: true, Reset: true}, nil
}

func (s *MarkdownSource) rebuildFromRich() (MarkdownSync, error) {
	markdown := s.doc.Text().Markdown()
	s.lazy.Set(markdown)
	if err := mapInitialMarkdown(s, s.doc.Text()); err != nil {
		return MarkdownSync{}, err
	}
	s.raw.Set(markdown)
	s.rawVersion, s.richVersion = s.raw.Version(), s.doc.Version()
	return MarkdownSync{RawChanged: true, Reset: true}, nil
}

func mapInitialMarkdown(s *MarkdownSource, current Text) error {
	joined := Text{}
	position := 0
	for chunk := range s.lazy.Chunks() {
		fragment, err := markdownChunkText(chunk)
		if err != nil {
			return err
		}
		next := joinParagraphs(joined, fragment)
		leading := 0
		if position > 0 {
			leading = 1
		}
		actual := current.Slice(position+leading, next.Len())
		expected := next.Slice(position+leading, next.Len())
		if actual.Len() != expected.Len() || actual.ParagraphCount() != expected.ParagraphCount() || actual.String() != expected.String() {
			return fmt.Errorf("%w at rich offset %d", ErrMarkdownSourceMismatch, position)
		}
		chunk.SetMetadata(actual)
		chunk.SetMeasure(next.Len() - position)
		joined, position = next, next.Len()
	}
	if position != current.Len() {
		return fmt.Errorf("%w at rich offset %d (total %d)", ErrMarkdownSourceMismatch, position, current.Len())
	}
	return nil
}

func mapInitialMarkdownDecoded(s *MarkdownSource) (Text, error) {
	joined := Text{}
	for chunk := range s.lazy.Chunks() {
		fragment, err := markdownChunkText(chunk)
		if err != nil {
			return Text{}, err
		}
		previous := joined.Len()
		joined = joinParagraphs(joined, fragment)
		chunk.SetMetadata(fragment)
		chunk.SetMeasure(joined.Len() - previous)
	}
	return joined, nil
}

// decodeLazyChunks aligns decoded chunks at base. With preserve it slices the
// current doc instead of using decoded values, retaining JSON-only attributes.
func decodeLazyChunks(chunks []parser.LazyChunkSnapshot, current Text, base int, preserve bool) (Text, error) {
	joined := Text{}
	for _, chunk := range chunks {
		fragment, err := markdownChunkText(chunk.Chunk)
		if err != nil {
			return Text{}, err
		}
		previous := joined.Len()
		joined = joinParagraphs(joined, fragment)
		delta := joined.Len() - previous
		metadata := fragment
		measure := delta
		if preserve {
			leading := previous + 1
			if previous == 0 {
				leading = 0
			}
			metadata = current.Slice(base+leading, base+joined.Len())
			measure = metadata.Len()
			if base > 0 || previous > 0 {
				measure++
			}
		}
		chunk.Chunk.SetMetadata(metadata)
		chunk.Chunk.SetMeasure(measure)
	}
	if preserve {
		actualStart := base
		if actualStart > 0 {
			actualStart++
		}
		actual := current.Slice(actualStart, actualStart+joined.Len())
		if actual.ParagraphCount() != joined.ParagraphCount() || actual.String() != joined.String() {
			return Text{}, fmt.Errorf("%w at rich offset %d: got %q, want %q", ErrMarkdownSourceMismatch, base, actual.String(), joined.String())
		}
	}
	return joined, nil
}

func markdownChunkText(chunk parser.SourceChunk) (Text, error) {
	if !utf8.ValidString(chunk.Source()) {
		// Match ParseMarkdown's replacement semantics for arbitrary byte input.
		return ParseMarkdown(chunk.Source()), nil
	}
	return parseMarkdownDocument(chunk.Document()), nil
}

func joinMeasuredRange(first, last parser.SourceChunk) (Text, error) {
	joined := Text{}
	for chunk := first; ; {
		fragment, ok := chunk.Metadata().(Text)
		if !ok {
			return Text{}, fmt.Errorf("%w: missing measured rich fragment", ErrMarkdownSourceMismatch)
		}
		joined = joinParagraphs(joined, fragment)
		if chunk == last {
			return joined, nil
		}
		next, _ := chunk.Next()
		chunk = next
	}
}

func okChunk(chunk parser.SourceChunk) bool { return chunk != (parser.SourceChunk{}) }

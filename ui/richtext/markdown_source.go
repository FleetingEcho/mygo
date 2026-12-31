package richtext

import (
	"errors"
	"fmt"
	"slices"
	"sort"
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
	options     MarkdownSourceOptions
	rawSeen     ui.TextSnapshot
	richVersion uint64
	// detached is set while the source cannot be mapped block by block onto
	// the document, which holds something Markdown does not read back; written
	// is the document as the source last had it.
	detached bool
	// written is the document as the source last had it.
	written Text
	// past are the texts the source was in step with, and its spelling of
	// them, for undo and redo to bring back both.
	past []sourceState
	// waiting says that all the source lacks is a blank the caret waits in.
	waiting bool
}

// sourceState is a text of the document and the source that spelled it.
type sourceState struct {
	text Text
	raw  ui.TextSnapshot
}

// maxSourceStates is a little more than the steps of undo a document keeps.
const maxSourceStates = 256

type markdownSourceChunk struct {
	text            Text
	paragraphStarts []int
}

// MarkdownSourceOptions configures how source edits are imported.
type MarkdownSourceOptions struct {
	// PreserveSoftBreaks displays single line endings in Markdown
	// paragraphs as line breaks in the rich editor.
	PreserveSoftBreaks bool
	// Extensions reads math, footnotes and [TOC] as objects, as
	// MarkdownOptions.Extensions does. The document should be read so too.
	Extensions bool
	// MDX reads MDX, as MarkdownOptions.MDX does. The document should be
	// read so too.
	MDX bool
	// Emoji reads the shortcodes of emoji, as MarkdownOptions.Emoji does.
	// The document should be read so too.
	Emoji func(name string) string
}

func (o MarkdownSourceOptions) markdown() MarkdownOptions {
	return MarkdownOptions{PreserveSoftBreaks: o.PreserveSoftBreaks, Extensions: o.Extensions, MDX: o.MDX, Emoji: o.Emoji}
}

// NewMarkdownSource binds an existing rich document and raw buffer. A nil raw
// buffer starts from doc.Markdown(). Initial alignment is a whole-document
// operation; later ordinary edits synchronize bounded chunks. The rich value's
// JSON-only attributes and attachment runtime data are aligned and preserved.
func NewMarkdownSource(doc *Document, raw *ui.TextBuffer) (*MarkdownSource, error) {
	return NewMarkdownSourceWithOptions(doc, raw, MarkdownSourceOptions{})
}

// NewMarkdownSourceWithOptions binds a document and buffer as NewMarkdownSource
// does, using options to control the projection of Markdown into rich text.
func NewMarkdownSourceWithOptions(doc *Document, raw *ui.TextBuffer, options MarkdownSourceOptions) (*MarkdownSource, error) {
	if doc == nil {
		return nil, errors.New("richtext: MarkdownSource requires a rich document")
	}
	if raw == nil {
		raw = ui.NewTextBuffer(doc.Text().markdown(true))
	}
	s := &MarkdownSource{doc: doc, raw: raw, options: options}
	s.lazy = parser.NewLazy(options.markdown().extensions())
	s.lazy.Set(raw.String())
	if err := mapInitialMarkdown(s, doc.Text()); err != nil {
		return nil, err
	}
	s.rawSeen = raw.Snapshot()
	s.richVersion = doc.Version()
	s.written = doc.Text()
	s.remember()
	return s, nil
}

// Raw returns the exact raw Markdown buffer.
func (s *MarkdownSource) Raw() *ui.TextBuffer { return s.raw }

// Rich returns the canonical rich document.
func (s *MarkdownSource) Rich() *Document { return s.doc }

// ParagraphAtSource returns the visual paragraph for a raw caret rune index.
// Call it on the UI thread after Sync. Source without any visual text of its
// own, such as a blank line, resolves to the adjacent visual paragraph.
func (s *MarkdownSource) ParagraphAtSource(caret int) (int, bool) {
	raw := s.raw.Snapshot()
	if raw.Version() != s.rawSeen.Version() || s.doc.Version() != s.richVersion {
		return 0, false
	}
	offset := raw.ByteOffsetOfRune(caret)
	chunk, ok := s.lazy.ChunkAt(min(offset, raw.ByteLen()-1))
	if !ok {
		return 0, true
	}
	fragment, ok := chunk.Metadata().(markdownSourceChunk)
	if !ok {
		return 0, false
	}
	paragraph := 0
	starts := fragment.paragraphStarts
	if len(starts) > 0 {
		local := offset - chunk.Start()
		last := max(0, sort.Search(len(starts), func(i int) bool { return starts[i] > local })-1)
		paragraph = sort.SearchInts(starts, starts[last])
	}
	start := chunk.MeasureStart() + chunk.Measure() - fragment.text.Len()
	return s.doc.Text().paraAt(start) + paragraph, true
}

// TextPositionAtSource locates a raw caret within its visual paragraph.
// Markdown syntax can change the number of runes, so marked-up source is
// mapped proportionally within the paragraph.
func (s *MarkdownSource) TextPositionAtSource(caret int) (int, bool) {
	paragraph, ok := s.ParagraphAtSource(caret)
	if !ok {
		return 0, false
	}
	raw, text := s.raw.Snapshot(), s.doc.Text()
	start := s.sourceParagraph(raw, text, paragraph)
	end := s.sourceParagraph(raw, text, paragraph+1)
	if raw.LineAt(start) == raw.LineAt(caret) {
		_, lineEnd := raw.LineRange(raw.LineAt(caret))
		end = min(end, lineEnd)
	}
	richStart, richEnd := text.ParagraphRange(text.paraStart(paragraph))
	// A paragraph of several lines of the source keeps them apart by line
	// separators: map within the caret's line.
	if lines := strings.Split(text.Slice(richStart, richEnd).String(), string(CellLineBreak)); len(lines) > 1 && text.ParagraphStyleAt(richStart).Row == NoRow {
		k := raw.LineAt(caret) - raw.LineAt(start)
		if k >= 0 && k < len(lines) {
			from, to := raw.LineRange(raw.LineAt(caret))
			from = max(from, start)
			offset := richStart
			for _, line := range lines[:k] {
				offset += utf8.RuneCountInString(line) + 1
			}
			fraction := float64(min(max(caret-from, 0), max(to-from, 0))) / float64(max(to-from, 1))
			return offset + int(fraction*float64(utf8.RuneCountInString(lines[k]))+0.5), true
		}
	}
	fraction := float64(min(max(caret-start, 0), max(end-start, 0))) / float64(max(end-start, 1))
	return richStart + int(fraction*float64(richEnd-richStart)), true
}

// VisualScrollAnchor maps the raw viewport to a visual paragraph. The
// fractions between corresponding paragraph starts include blank source lines.
func (s *MarkdownSource) VisualScrollAnchor(anchor ui.TextScrollAnchor) (ui.TextScrollAnchor, bool) {
	raw := s.raw.Snapshot()
	line := raw.LineAt(anchor.Start)
	_, end := raw.LineRange(line)
	if line+1 < raw.LineCount() {
		end++
	}
	position := float64(anchor.Start) + anchor.Fraction*float64(end-anchor.Start)
	paragraph, ok := s.ParagraphAtSource(int(position))
	if !ok {
		return ui.TextScrollAnchor{}, false
	}
	text := s.doc.Text()
	start, end := s.sourceParagraph(raw, text, paragraph), s.sourceParagraph(raw, text, paragraph+1)
	fraction := (position - float64(start)) / float64(max(1, end-start))
	return ui.TextScrollAnchor{
		Start: text.paraStart(paragraph), Fraction: min(max(fraction, 0), 1), AtEnd: anchor.AtEnd,
	}, true
}

// SourceScrollAnchor maps a visual paragraph and fractional scroll offset
// back to the corresponding portion of the raw source.
func (s *MarkdownSource) SourceScrollAnchor(anchor ui.TextScrollAnchor) (ui.TextScrollAnchor, bool) {
	raw := s.raw.Snapshot()
	if raw.Version() != s.rawSeen.Version() || s.doc.Version() != s.richVersion {
		return ui.TextScrollAnchor{}, false
	}
	text := s.doc.Text()
	paragraph := text.paraAt(anchor.Start)
	start, end := s.sourceParagraph(raw, text, paragraph), s.sourceParagraph(raw, text, paragraph+1)
	position := float64(start) + anchor.Fraction*float64(end-start)
	line := raw.LineAt(int(position))
	lineStart, lineEnd := raw.LineRange(line)
	if line+1 < raw.LineCount() {
		lineEnd++
	}
	return ui.TextScrollAnchor{
		Start: lineStart, Fraction: (position - float64(lineStart)) / float64(max(1, lineEnd-lineStart)),
		AtEnd: anchor.AtEnd,
	}, true
}

func (s *MarkdownSource) sourceParagraph(raw ui.TextSnapshot, text Text, paragraph int) int {
	if paragraph == 0 {
		return 0
	}
	if paragraph >= text.ParagraphCount() {
		return raw.Len()
	}
	// The separator preceding the first paragraph in a chunk belongs to
	// that chunk's measure, so it also locates an empty paragraph.
	chunk, ok := s.lazy.MeasureChunkAt(text.paraStart(paragraph) - 1)
	if !ok {
		return raw.Len()
	}
	fragment, ok := chunk.Metadata().(markdownSourceChunk)
	if !ok {
		return raw.RuneOffsetOfByte(chunk.Start())
	}
	first := text.paraAt(chunk.MeasureStart() + chunk.Measure() - fragment.text.Len())
	offset := chunk.Start()
	if i := paragraph - first; i >= 0 && i < len(fragment.paragraphStarts) {
		offset += fragment.paragraphStarts[i]
	}
	return raw.RuneOffsetOfByte(offset)
}

// Sync applies queued raw and rich changes. If both sides changed independently
// since the last Sync, raw wins as one explicit full import. History gaps and
// unknown snapshot restores likewise use full replacement, never an incorrect
// localized edit. Raw noncanonical text is not normalized merely because rich
// attributes unavailable in Markdown changed.
func (s *MarkdownSource) Sync() (MarkdownSync, error) {
	changes, err := s.sync()
	if err == nil && s.richVersion == s.doc.Version() {
		s.written = s.doc.Text()
		s.remember()
	}
	return changes, err
}

// remember keeps the source's spelling of the document as it is.
func (s *MarkdownSource) remember() {
	if s.detached {
		return
	}
	now := sourceState{s.written, s.rawSeen}
	if n := len(s.past); n > 0 && s.past[n-1].text.Same(now.text) {
		s.past[n-1] = now
		return
	}
	if len(s.past) >= maxSourceStates {
		s.past = slices.Delete(s.past, 0, len(s.past)-maxSourceStates+1)
	}
	s.past = append(s.past, now)
}

// comeBack takes the source back to its spelling of a text the document came
// back to by undo or redo, which an export of the blocks would write its own
// way. It reports false where there is none, or it does not fit.
func (s *MarkdownSource) comeBack(version uint64) (MarkdownSync, bool) {
	text := s.doc.Text()
	at := -1
	for i := len(s.past) - 1; i >= 0; i-- {
		if s.past[i].text.Same(text) {
			at = i
			break
		}
	}
	if at < 0 {
		return MarkdownSync{}, false
	}
	edit, changed := s.past[at].raw.EditFrom(s.rawSeen)
	if !changed {
		return MarkdownSync{}, false
	}
	fits := false
	if !s.detached {
		s.lazy.Edit(edit.ByteStart, edit.ByteEnd, edit.Replacement)
		if change := s.lazy.LastChange(); !change.DefinitionsChanged && !change.Reset && len(change.Before) > 0 {
			_, err := s.decodeLazyChunks(change.After, text, change.Before[0].MeasureStart, true)
			fits = err == nil && s.lazy.MeasureLen() == text.Len()
		}
	}
	if !fits {
		s.lazy.Set(s.past[at].raw.String())
		if mapInitialMarkdown(s, text) != nil {
			// Not to be: parse the source as it is again.
			s.lazy.Set(s.raw.String())
			mapInitialMarkdownDecoded(s)
			s.past = slices.Delete(s.past, at, at+1)
			return MarkdownSync{}, false
		}
	}
	s.raw.Replace(edit.Start, edit.End, edit.Replacement)
	s.rawSeen, s.richVersion, s.detached = s.raw.Snapshot(), version, false
	return MarkdownSync{RawChanged: true}, true
}

// Snapshot synchronizes the two views for saving. Unlike Sync, it also writes
// what Markdown spells poorly while the caret is in it. Spaces at the end of
// the caret's paragraph, and an empty paragraph the caret waits in, are left
// out as long as nothing else changed: no one means to save the &#32; or the
// <p></p> that would keep them. The returned snapshot may be written off the
// UI thread.
func (s *MarkdownSource) Snapshot() (ui.TextSnapshot, error) {
	if _, err := s.Sync(); err != nil {
		return ui.TextSnapshot{}, err
	}
	if version := s.doc.Version(); version != s.richVersion && !s.waiting {
		s.writeDetached(version)
	}
	return s.raw.Snapshot(), nil
}

func (s *MarkdownSource) sync() (MarkdownSync, error) {
	raw := s.raw.Snapshot()
	s.doc.lock()
	richRegion, richParts, richOK := s.doc.since(s.richVersion)
	richVersion := s.doc.version
	s.doc.unlock()
	rawChanged := raw.Version() != s.rawSeen.Version()
	richChanged := richVersion != s.richVersion
	s.waiting = false
	if rawChanged {
		// The spellings kept lack what the source's own editor changed.
		s.past = nil
	}

	switch {
	case rawChanged && (richChanged || s.detached):
		s.detached = false
		return s.rebuildFromRaw()
	case rawChanged:
		edit, ok := raw.EditFrom(s.rawSeen)
		if !ok {
			s.rawSeen = raw
			return MarkdownSync{}, nil
		}
		beforeVersion := s.doc.Version()
		s.lazy.Edit(edit.ByteStart, edit.ByteEnd, edit.Replacement)
		if change := s.lazy.LastChange(); change.DefinitionsChanged || change.Reset {
			return s.rebuildFromRaw()
		}
		if err := s.importLazyChange(s.lazy.LastChange()); err != nil {
			return MarkdownSync{}, err
		}
		s.rawSeen = raw
		s.richVersion = s.doc.Version()
		return MarkdownSync{RichChanged: s.richVersion != beforeVersion}, nil
	case richChanged && s.detached:
		if changes, ok := s.comeBack(richVersion); ok {
			return changes, nil
		}
		if s.caretInEdgeSpaces(0, s.doc.Text().Len()) && withoutSpaces(s.written) == withoutSpaces(s.doc.Text()) {
			return MarkdownSync{}, nil
		}
		return s.writeDetached(richVersion), nil
	case richChanged:
		if changes, ok := s.comeBack(richVersion); ok {
			return changes, nil
		}
		if !richOK {
			return s.rebuildFromRich()
		}
		changes, err := s.exportRichChange(richRegion, richParts, richVersion)
		if errors.Is(err, ErrMarkdownSourceMismatch) {
			// The localized export failed after it began to edit the parsed
			// chunks, which then no longer match the raw text. Never leave them
			// that way: export the whole document, which starts them afresh.
			if whole, wholeErr := s.rebuildFromRich(); wholeErr == nil {
				return whole, nil
			}
		}
		if err == nil && !changes.Reset && s.richVersion == richVersion && s.lazy.MeasureLen() != s.doc.Text().Len() {
			// The edit reached chunks that measure nothing, such as an empty
			// paragraph, and left some behind. Start afresh from the rich text.
			return s.rebuildFromRich()
		}
		return changes, err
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
			if _, ok := chunk.Metadata.(markdownSourceChunk); !ok {
				return fmt.Errorf("%w: raw change lacks a rich fragment", ErrMarkdownSourceMismatch)
			}
		}
	}
	replacement, err := s.decodeLazyChunks(change.After, s.doc.Text(), start, false)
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
		// The range begins with the separator after an earlier paragraph. An
		// empty one has no characters, so only the chunks can tell.
		separatorBefore := start > 0
		if len(change.After) > 0 {
			separatorBefore = separatorBefore || hasParagraphBefore(change.After[0].Chunk)
		}
		s.doc.replaceImported(start, end, replacement, separatorBefore)
	}
	return nil
}

func (s *MarkdownSource) exportRichChange(region change, parts []change, version uint64) (MarkdownSync, error) {
	_ = parts // The composed region is the range coverage; metadata retains before values.
	total := s.lazy.MeasureLen()
	// An edit at the edge of a block (typing at the end of a heading, at the
	// start of the next paragraph) belongs to the block on either side of it:
	// the range runs from the chunk of the rune before the change to the chunk
	// of the one after it, so it is never empty or reversed.
	before0 := region.start
	if before0 > 0 {
		before0--
	}
	first, ok := s.lazy.MeasureChunkAt(before0)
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
	// An empty paragraph measures one separator and is easily missed at the
	// edge of a change: start a chunk earlier than the change's own.
	// Only an empty paragraph is that easy to miss. Ordinary neighbours stay
	// as the author wrote them: re-exporting them would rewrite Markdown the
	// edit never touched (escaping "1.1", renumbering, reflowing tables).
	for range 2 {
		previous, exists := first.Previous()
		if !exists || previous.Measure() > 1 {
			break
		}
		first = previous
	}
	// A row added below a table lands where the following block begins: a
	// range that would start with a table's body row takes the table too.
	for first.MeasureStart() > 0 && s.doc.Text().ParagraphStyleAt(first.MeasureStart()+1).Row == BodyRow {
		previous, exists := first.Previous()
		if !exists {
			break
		}
		first = previous
	}
	last, found := s.lazy.MeasureChunkAt(max(region.start, region.oldEnd))
	if !found {
		last, _ = s.lazy.LastMeasuredChunk()
	}
	for range 2 {
		next, exists := last.Next()
		if !exists || next.Measure() > 1 {
			break
		}
		last = next
	}
	// Code that came to the depth of the block next to it, as when it leaves a
	// quotation, is one block with it: the range takes that one too.
	text := s.doc.Text()
	joined := func(at int) bool {
		if at <= 0 || at >= text.Len() {
			return false
		}
		a, b := text.ParagraphStyleAt(at), text.ParagraphStyleAt(at+1)
		return a.Verbatim == NoVerbatim && sameCodeBlock(a, b)
	}
	for joined(first.MeasureStart()) {
		previous, exists := first.Previous()
		if !exists {
			break
		}
		first = previous
	}
	for joined(last.MeasureStart() + last.Measure() + region.newEnd - region.oldEnd) {
		next, exists := last.Next()
		if !exists {
			break
		}
		last = next
	}
	// An empty paragraph at the end is an empty range, which holds no
	// paragraph to export: its change of style (a rule made a heading) would go
	// unwritten. Take the paragraph before it too.
	for {
		start := first.MeasureStart()
		if start == 0 || start+1 < last.MeasureStart()+last.Measure()+region.newEnd-region.oldEnd {
			break
		}
		previous, exists := first.Previous()
		if !exists {
			break
		}
		first = previous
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
	if cleanRichStart == 0 && newRichEnd == s.doc.Text().Len() {
		// The whole document, which a single empty paragraph is too.
		newRich = s.doc.Text()
	}
	before, after := oldRich.markdown(true), newRich.markdown(true)
	if s.caretInEmptyParagraph(cleanRichStart, newRichEnd) && withoutNewlines(oldRich) == withoutNewlines(newRich) {
		// The caret waits in a paragraph that is still empty, as after Enter
		// and before the first letter, and nothing else changed. Showing <p></p>
		// for that moment is noise: leave the source as it is. The rich version
		// stays unconsumed, so the next Sync, when the caret has left or text
		// has come, writes everything that is pending at once. A picture or a
		// link dropped in, which leaves the caret in an empty paragraph below
		// it, is a change in its own right and is written.
		s.waiting = s.onlyBlank(newRich, cleanRichStart, before)
		return MarkdownSync{}, nil
	}
	if s.caretInEdgeSpaces(cleanRichStart, newRichEnd) && withoutSpaces(oldRich) == withoutSpaces(newRich) {
		// The caret waits in spaces at the edge of a paragraph, as while typing
		// the space between two words, or spaces on a line that is still blank.
		// Markdown can only spell those as entities, for a moment: leave the
		// source as it is and write everything at once when text follows or the
		// caret leaves, as for an empty paragraph.
		s.waiting = s.onlyBlank(newRich, cleanRichStart, before)
		return MarkdownSync{}, nil
	}
	if !s.representable(newRich, after) {
		if !s.caretAtDifference(cleanRichStart, newRichEnd, newRich, after) {
			// The caret has gone on, and the state stays one Markdown reads
			// back otherwise: waiting for it would keep everything typed from
			// now on out of the source. Write it as well as Markdown can.
			return s.writeDetached(version), nil
		}
		// Markdown cannot spell this state, such as an empty paragraph between
		// two others, which a visual Enter creates before the text follows.
		// Leave the raw source, its chunks and the consumed rich version
		// untouched: the next Sync composes this edit with the ones after it.
		return MarkdownSync{}, nil
	}
	s.richVersion = version
	if before == after {
		if oldRich.Len() != newRich.Len() {
			return MarkdownSync{}, fmt.Errorf("%w: unchanged Markdown changed rich length", ErrMarkdownSourceMismatch)
		}
		for chunk := first; ; {
			fragment := chunk.Metadata().(markdownSourceChunk)
			if fragment.text.paras != nil {
				end := chunk.MeasureStart() + chunk.Measure()
				// Slice reads an empty range as no paragraph at all.
				if sliced := s.doc.Text().Slice(end-fragment.text.Len(), end); sliced.paras != nil {
					fragment.text = sliced
					chunk.SetMetadata(fragment)
				}
			}
			if chunk == last {
				break
			}
			next, _ := chunk.Next()
			chunk = next
		}
		return MarkdownSync{}, nil
	}
	exported := after
	after = s.keepUnchangedLines(first, last, newRich, before, after)
	var replaced strings.Builder
	for chunk := first; ; {
		replaced.WriteString(chunk.Source())
		next, ok := chunk.Next()
		if chunk == last || !ok {
			break
		}
		chunk = next
	}
	source := strings.Trim(replaced.String(), "\r\n")
	after = keepDefinitions(source, after)
	// As mergeExport: the merge by blocks where it keeps more of the source.
	definitions := linkDefinitions(s.raw.String())
	if merged, ok := s.mergeBlocks(source, exported, definitions); ok {
		merged = strings.Trim(merged, "\n")
		if linesKept(source, merged) > linesKept(source, after) &&
			s.representable(newRich, merged+"\n\n"+strings.Join(definitions, "\n")) {
			after = merged
		}
	}
	after = matchBullets(source, after)
	// Lazy parsing includes the preceding quiet chunk too. Preserve its exact
	// raw prefix while replacing only the measured region.
	rawStart, rawEnd := first.Start(), last.End()
	prefix := ""
	// The gaps between blocks are the author's: more than one blank line stays.
	gap, separator := "\n\n", ""
	if previous, exists := first.Previous(); exists {
		rawStart = previous.Start()
		prefix = previous.Source()
		gap = fenceGap(prefix, startsWithFence(after) || endsWithFence(prefix))
	}
	if rawEnd < s.lazy.SourceLen() {
		// Markdown() omits the final newline. Restore the quiet-block boundary
		// before retained source on the right hand side of the replacement.
		next, _ := last.Next()
		separator = fenceGap(last.Source(), endsWithFence(after) || startsWithFence(next.Source()))
	} else if after != "" {
		// Keep the author's final line ending, including trailing blank lines.
		tail := last.Source()
		separator = tail[len(strings.TrimRight(tail, "\r\n")):]
	}
	// A range slice may begin with separator newlines of its own. Do not
	// duplicate those after the previous raw chunk's trailing separator.
	prefix = strings.TrimRight(prefix, "\r\n")
	after = strings.TrimLeft(after, "\r\n")
	if prefix != "" && after != "" {
		prefix += gap
	}
	replacement := prefix + after + separator
	s.lazy.Edit(rawStart, rawEnd, replacement)
	change := s.lazy.LastChange()
	if change.DefinitionsChanged || change.Reset {
		// A footnote or a link definition came or went, which every chunk may
		// read. The edited source stands if all of it reads as the document;
		// only otherwise is the whole file written the export's way.
		whole := s.raw.String()
		whole = whole[:rawStart] + replacement + whole[rawEnd:]
		s.lazy.Set(whole)
		if mapInitialMarkdown(s, s.doc.Text()) != nil {
			return s.rebuildFromRich()
		}
		s.raw.Replace(s.raw.RuneOffsetOfByte(rawStart), s.raw.RuneOffsetOfByte(rawEnd), replacement)
		s.rawSeen = s.raw.Snapshot()
		return MarkdownSync{RawChanged: true}, nil
	}
	if len(change.Before) == 0 {
		return MarkdownSync{}, fmt.Errorf("%w: rich export lost context", ErrMarkdownSourceMismatch)
	}
	base := change.Before[0].MeasureStart
	if _, err := s.decodeLazyChunks(change.After, s.doc.Text(), base, true); err != nil {
		return MarkdownSync{}, err
	}
	s.raw.Replace(s.raw.RuneOffsetOfByte(rawStart), s.raw.RuneOffsetOfByte(rawEnd), replacement)
	s.rawSeen = s.raw.Snapshot()
	return MarkdownSync{RawChanged: true}, nil
}

// blockGap is the newlines that end a block's source, at least the two of a
// blank line: the gap a block keeps from the next when it is rewritten.
func blockGap(source string) string {
	n := len(source) - len(strings.TrimRight(source, "\r\n"))
	if n > 2 && !strings.Contains(source[len(source)-n:], "\r") {
		return strings.Repeat("\n", n)
	}
	return "\n\n"
}

// fenceGap is blockGap, except that a code fence may touch the line before or
// after it, as the author wrote it: with one newline between source and the
// block, written for a fence, the fence stays against it.
func fenceGap(source string, fenced bool) string {
	n := len(source) - len(strings.TrimRight(source, "\r\n"))
	if n == 1 && fenced && !strings.Contains(source[len(source)-n:], "\r") {
		return "\n"
	}
	return blockGap(source)
}

// startsWithFence and endsWithFence report whether Markdown starts or ends with
// the line of a code fence, in a quotation too.
func startsWithFence(markdown string) bool {
	line, _, _ := strings.Cut(strings.TrimLeft(markdown, "\r\n"), "\n")
	line = strings.TrimLeft(line, "> ")
	return strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~")
}

func endsWithFence(markdown string) bool {
	trimmed := strings.TrimRight(markdown, "\r\n")
	line := strings.TrimSpace(strings.TrimLeft(trimmed[strings.LastIndex(trimmed, "\n")+1:], "> "))
	return line == "```" || line == "~~~"
}

// keepUnchangedLines spells the exported region as the author wrote it, except
// where the edit changed it. The exporter writes every block its own way (it
// aligns a table's delimiter row, escapes a "#" or a "1.", puts a blank line
// between the lines of a paragraph that the source breaks softly), so exporting
// the whole block for one edited line would rewrite lines nobody touched.
//
// The non-blank lines of the old export and of the source correspond one to
// one when the source has them. The lines the old and the new export share at
// the start and the end are then taken from the source, and only those between
// are the new export's. Blank lines where the two meet follow the source. The
// result is used only if it reads back as the edited rich text.
func (s *MarkdownSource) keepUnchangedLines(first, last parser.SourceChunk, rich Text, before, after string) string {
	var raw strings.Builder
	for chunk := first; ; {
		raw.WriteString(chunk.Source())
		if chunk == last {
			break
		}
		next, ok := chunk.Next()
		if !ok {
			return after
		}
		chunk = next
	}
	source := strings.Trim(raw.String(), "\r\n")
	if strings.Contains(source, "\r") {
		return after
	}
	old := strings.Split(source, "\n")
	was := strings.Split(strings.Trim(before, "\r\n"), "\n")
	now := strings.Split(strings.Trim(after, "\r\n"), "\n")
	// A table keeps the author's cells, whatever rows and columns come and go.
	if kept := keepTableCells(old, was, now); kept != nil {
		if merged := strings.Join(kept, "\n"); s.representable(rich, merged) {
			return merged
		}
	}
	// An empty line of a quotation, ">", separates the paragraphs inside it as a
	// blank line does outside.
	blank := func(line string) bool { return strings.Trim(line, "> \t") == "" }
	nonBlank := func(lines []string) (at []int) {
		for i, line := range lines {
			if !blank(line) {
				at = append(at, i)
			}
		}
		return at
	}
	oldAt, wasAt := nonBlank(old), nonBlank(was)
	if len(oldAt) != len(wasAt) {
		return after
	}
	nowAt := nonBlank(now)
	text := func(lines []string, at []int) []string {
		out := make([]string, len(at))
		for i, k := range at {
			out[i] = lines[k]
		}
		return out
	}
	// of gives, for each line of now with text, the line of was it still is.
	of := matchKeys(text(was, wasAt), text(now, nowAt))
	if !slices.ContainsFunc(of, func(i int) bool { return i >= 0 }) {
		return after
	}
	want := s.shapeOf(after)
	plain := strings.Trim(after, "\r\n")
	// A list item that was edited first keeps its own indentation: the export
	// writes four spaces a level where the author may have written two.
	for _, indent := range []bool{true, false} {
		merged := mergeLines(old, oldAt, now, nowAt, of, indent)
		if merged != plain && s.representable(rich, merged) && slices.Equal(s.shapeOf(merged), want) {
			return merged
		}
	}
	return after
}

// shapeOf is what Markdown reads as, as far as the blocks go: each paragraph's
// kind and text. Spellings of the source stand for those of the export only
// where they read the same.
func (s *MarkdownSource) shapeOf(markdown string) (shape []string) {
	for _, p := range readMarkdown(markdown, s.options.markdown()).Paragraphs() {
		st := p.Style
		var b strings.Builder
		fmt.Fprint(&b, st.Heading, st.List, st.Start, st.Checked, st.Indent, st.Quote, st.QuoteDepth, st.CodeBlock, st.CodeInfo, st.CodeAlternate, st.Callout, st.Rule, st.Row, st.Columns, st.CellSpans, st.Align, "|")
		for _, r := range p.Runs {
			b.WriteString(r.Text)
		}
		shape = append(shape, b.String())
	}
	return shape
}

// mergeLines is now with each line that still is one of the export before the
// edit, as of tells, spelled as the source has it, and the blank lines between
// two such neighbours as the source has them. Where lines changed, the blank
// lines at the seams follow the source too, unless lines were only added:
// nothing of the source stands there to follow. indent keeps the source's
// indentation and markers of list items among the changed lines.
func mergeLines(old []string, oldAt []int, now []string, nowAt, of []int, indent bool) string {
	gap := func(lines []string, at []int, i int) []string { return lines[at[i-1]+1 : at[i]] }
	var out []string
	last := -1 // the line of the source the previous line of out was
	for j := 0; j < len(nowAt); {
		if i := of[j]; i >= 0 {
			if j > 0 {
				if i > 0 && i > last {
					out = append(out, gap(old, oldAt, i)...)
				} else {
					out = append(out, gap(now, nowAt, j)...)
				}
			}
			out = append(out, old[oldAt[i]])
			last = i
			j++
			continue
		}
		// The run of changed lines, and the source's lines it stands for.
		end := j
		for end < len(nowAt) && of[end] < 0 {
			end++
		}
		next := len(oldAt)
		if end < len(nowAt) {
			next = of[end]
		}
		replaced := make([]string, 0, next-last-1)
		for i := last + 1; i < next; i++ {
			replaced = append(replaced, old[oldAt[i]])
		}
		changed := make([]string, 0, end-j)
		for k := j; k < end; k++ {
			changed = append(changed, now[nowAt[k]])
		}
		if indent {
			if kept := keepListIndent(changed, replaced); kept != nil {
				changed = kept
			}
		}
		for k := j; k < end; k++ {
			switch {
			case k == 0:
			case k == j && len(replaced) > 0 && last+1 > 0:
				out = append(out, gap(old, oldAt, last+1)...)
			default:
				out = append(out, gap(now, nowAt, k)...)
			}
			out = append(out, changed[k-j])
		}
		if end < len(nowAt) {
			// The gap after the run, before the line that stays.
			// A fence the author wrote right against that line, now of a
			// block apart from the one above it, stays against it.
			fence := next > 0 && next == last+1 && endsWithFence(old[oldAt[last]]) && endsWithFence(changed[len(changed)-1])
			if (len(replaced) > 0 || fence) && next > 0 {
				out = append(out, gap(old, oldAt, next)...)
			} else {
				out = append(out, gap(now, nowAt, end)...)
			}
			out = append(out, old[oldAt[next]])
			last = next
			end++
		}
		j = end
	}
	return strings.Join(out, "\n")
}

// listItem splits a list item's line into its indentation, its marker and the
// rest. ok is false for a line that is not the start of an item.
func listItem(line string) (indent, marker, rest string, ok bool) {
	body := strings.TrimLeft(line, " ")
	indent = line[:len(line)-len(body)]
	if len(body) >= 2 && strings.IndexByte("-*+", body[0]) >= 0 && body[1] == ' ' {
		return indent, body[:2], body[2:], true
	}
	i := 0
	for i < len(body) && body[i] >= '0' && body[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(body) && (body[i] == '.' || body[i] == ')') && body[i+1] == ' ' {
		return indent, body[:i+2], body[i+2:], true
	}
	return "", "", "", false
}

// keepListIndent is middle with the indentation and the marker of the source's
// list items, when its lines and the source's, those with text, are items one
// for one: the export writes four spaces a level and numbers a list from 1, as
// the rich text does not know where the author's list began or how deep he
// wrote it. A marker of the other kind (a bullet where there was a number) is
// the edit's own, and stays. It is nil if nothing changes.
func keepListIndent(middle, rawMiddle []string) []string {
	var at, rawAt []int
	for i, line := range middle {
		if strings.TrimSpace(line) != "" {
			at = append(at, i)
		}
	}
	for i, line := range rawMiddle {
		if strings.TrimSpace(line) != "" {
			rawAt = append(rawAt, i)
		}
	}
	if len(at) == 0 || len(at) != len(rawAt) {
		return nil
	}
	ordered := func(marker string) bool { return marker[0] >= '0' && marker[0] <= '9' }
	var out []string
	for k := range at {
		indent, marker, rest, ok := listItem(middle[at[k]])
		rawIndent, rawMarker, _, rawOK := listItem(rawMiddle[rawAt[k]])
		if !ok || !rawOK {
			return nil
		}
		if ordered(marker) != ordered(rawMarker) {
			rawMarker = marker
		}
		if line := rawIndent + rawMarker + rest; line != middle[at[k]] {
			if out == nil {
				out = slices.Clone(middle)
			}
			out[at[k]] = line
		}
		_ = indent
	}
	return out
}

func (s *MarkdownSource) exportWholeWithoutFlatteningHistory(version uint64) (MarkdownSync, error) {
	// A document without text has no measurable chunk, whether its source is
	// empty or a block that is, such as a rule: the whole of it is replaced.
	source := s.raw.String()
	written := s.doc.Text().markdown(true)
	if written != "" {
		written += source[len(strings.TrimRight(source, "\r\n")):]
	}
	s.lazy.Set(written)
	if err := mapInitialMarkdown(s, s.doc.Text()); err != nil {
		return MarkdownSync{}, err
	}
	s.raw.Replace(0, s.raw.Len(), written)
	s.rawSeen, s.richVersion = s.raw.Snapshot(), version
	return MarkdownSync{RawChanged: true}, nil
}

func (s *MarkdownSource) rebuildFromRaw() (MarkdownSync, error) {
	s.lazy.Set(s.raw.String())
	s.doc.SetText(mapInitialMarkdownDecoded(s))
	s.rawSeen, s.richVersion = s.raw.Snapshot(), s.doc.Version()
	return MarkdownSync{RichChanged: true, Reset: true}, nil
}

func (s *MarkdownSource) rebuildFromRich() (MarkdownSync, error) {
	// The whole document, with the author's spelling of the lines that stand.
	// A document Markdown does not read back exactly is written all the same:
	// to give up would leave what was typed out of the source.
	changes := s.writeDetached(s.doc.Version())
	changes.Reset = true
	return changes, nil
}

func mapInitialMarkdown(s *MarkdownSource, current Text) error {
	// position is the rich length of the chunks so far, and paragraphs is
	// whether any of them held a paragraph, which the next is then joined to by
	// a newline. The chunks are not joined into a text to slice again: a
	// chunk's own text is what its range of the document must read as.
	position := 0
	paragraphs := false
	for chunk := range s.lazy.Chunks() {
		fragment := s.decodeChunk(chunk)
		next, leading := position, 0
		if fragment.text.paras != nil {
			if paragraphs {
				leading = 1
			}
			next = position + leading + fragment.text.Len()
		}
		actual := current.Slice(position+leading, next)
		// Slice reads an empty range as no paragraph at all.
		want := fragment.text
		if want.Len() == 0 {
			want = Text{}
		}
		if actual.Len() != want.Len() || actual.ParagraphCount() != want.ParagraphCount() || actual.String() != want.String() {
			return fmt.Errorf("%w at rich offset %d", ErrMarkdownSourceMismatch, position)
		}
		if fragment.text.paras != nil {
			if actual.paras != nil {
				fragment.text = actual
			}
			paragraphs = true
		}
		chunk.SetMetadata(fragment)
		chunk.SetMeasure(next - position)
		position = next
	}
	if position != current.Len() {
		return fmt.Errorf("%w at rich offset %d (total %d)", ErrMarkdownSourceMismatch, position, current.Len())
	}
	return nil
}

func mapInitialMarkdownDecoded(s *MarkdownSource) Text {
	joined := Text{}
	for chunk := range s.lazy.Chunks() {
		fragment := s.decodeChunk(chunk)
		previous := joined.Len()
		joined, fragment.text = joinRead(joined, fragment.text)
		chunk.SetMetadata(fragment)
		chunk.SetMeasure(joined.Len() - previous)
	}
	return joined
}

// decodeLazyChunks aligns decoded chunks at base. With preserve it slices the
// current doc instead of using decoded values, retaining JSON-only attributes.
func (s *MarkdownSource) decodeLazyChunks(chunks []parser.LazyChunkSnapshot, current Text, base int, preserve bool) (Text, error) {
	joined := Text{}
	// Whether a paragraph lies before the first chunk. The characters before it
	// cannot tell: an empty paragraph, such as an empty heading, has none.
	paragraphBefore := base > 0 || len(chunks) > 0 && hasParagraphBefore(chunks[0].Chunk)
	// The first chunk's text starts after the separator that ends the paragraph
	// before it, which the chunk's measure holds: one past base.
	start := base
	if start > 0 {
		start++
	}
	for _, chunk := range chunks {
		fragment := s.decodeChunk(chunk.Chunk)
		previous := joined.Len()
		joinedParagraphs := joined.paras != nil
		// The parser replaces the chunks even when the rich text compares
		// equal. Account for the preceding paragraph in either case.
		leadingSeparator := paragraphBefore && !joinedParagraphs && fragment.text.paras != nil
		joined, fragment.text = joinRead(joined, fragment.text)
		delta := joined.Len() - previous
		measure := delta
		if preserve && fragment.text.paras != nil {
			leading := previous + 1
			if !joinedParagraphs {
				leading = 0
			}
			// Slice reads an empty range as no paragraph at all. Keep the parsed
			// empty paragraph, which is one.
			if sliced := current.Slice(start+leading, start+joined.Len()); sliced.paras != nil || fragment.text.Len() > 0 {
				fragment.text = sliced
			}
			measure = fragment.text.Len()
			if paragraphBefore || joinedParagraphs {
				measure++
			}
		} else if leadingSeparator {
			measure++
		}
		chunk.Chunk.SetMetadata(fragment)
		chunk.Chunk.SetMeasure(measure)
	}
	if preserve {
		actual := current.Slice(start, start+joined.Len())
		// The words may all be there, yet a block spelled with spaces before it
		// be under an item now that what was between them is gone.
		if actual.ParagraphCount() != joined.ParagraphCount() || actual.String() != joined.String() || !sameNesting(actual, joined) {
			return Text{}, fmt.Errorf("%w at rich offset %d: got %q, want %q", ErrMarkdownSourceMismatch, base, actual.String(), joined.String())
		}
	}
	return joined, nil
}

// hasParagraphBefore reports whether an earlier chunk of the document holds a
// paragraph. Chunks of blank lines hold none.
func hasParagraphBefore(chunk parser.SourceChunk) bool {
	for previous, ok := chunk.Previous(); ok; previous, ok = previous.Previous() {
		if fragment, decoded := previous.Metadata().(markdownSourceChunk); decoded && fragment.text.paras != nil {
			return true
		}
	}
	return false
}

func (s *MarkdownSource) decodeChunk(chunk parser.SourceChunk) markdownSourceChunk {
	if raw := chunk.Source(); !utf8.ValidString(raw) {
		// Match ParseMarkdown's replacement semantics for arbitrary byte input.
		return markdownSourceChunk{text: readMarkdown(raw, s.options.markdown())}
	}
	var fragment markdownSourceChunk
	fragment.text = parseMarkdownDocument(chunk.Document(), s.options.markdown(), &fragment.paragraphStarts)
	return fragment
}

func joinMeasuredRange(first, last parser.SourceChunk) (Text, error) {
	joined := Text{}
	for chunk := first; ; {
		fragment, ok := chunk.Metadata().(markdownSourceChunk)
		if !ok {
			return Text{}, fmt.Errorf("%w: missing measured rich fragment", ErrMarkdownSourceMismatch)
		}
		joined, _ = joinRead(joined, fragment.text)
		if chunk == last {
			return joined, nil
		}
		next, _ := chunk.Next()
		chunk = next
	}
}

func okChunk(chunk parser.SourceChunk) bool { return chunk != (parser.SourceChunk{}) }

// representable reports whether markdown, a rich range's export, reads back as
// the same paragraphs. Only the separator newlines at its ends may differ.
func (s *MarkdownSource) representable(rich Text, markdown string) bool {
	back := readMarkdown(markdown, s.options.markdown())
	trim := func(t Text) (string, int) {
		text := strings.Trim(t.String(), "\n")
		return text, strings.Count(text, "\n")
	}
	got, gotParas := trim(back)
	want, wantParas := trim(rich)
	return got == want && gotParas == wantParas && sameNesting(back, rich)
}

// sameNesting reports whether the paragraphs of a and b that say something are
// of the same kinds, at the same levels.
func sameNesting(a, b Text) bool {
	return slices.Equal(nesting(a), nesting(b))
}

func nesting(t Text) (levels []ParagraphStyle) {
	for _, p := range t.Paragraphs() {
		if len(p.Runs) == 0 {
			continue
		}
		st := p.Style
		levels = append(levels, ParagraphStyle{Indent: st.Indent, List: st.List, Quote: st.Quote, QuoteDepth: st.QuoteDepth, Heading: st.Heading, CodeBlock: st.CodeBlock, Row: st.Row})
	}
	return levels
}

// onlyBlank reports whether rich, the document's text from start, reads as
// before once the blank the caret is in is taken out: the spaces beside it at
// an end of its paragraph, or the plain empty paragraphs it stands among.
func (s *MarkdownSource) onlyBlank(rich Text, start int, before string) bool {
	_, caret := s.doc.Selection()
	at := caret - start
	if at < 0 || at > rich.Len() {
		return false
	}
	from, to := lineRange(rich, at)
	if from < to {
		runes := []rune(rich.Slice(from, to).String())
		space := func(r rune) bool { return r == ' ' || r == '\t' }
		head, tail := 0, len(runes)
		for tail > 0 && space(runes[tail-1]) {
			tail--
		}
		for head < tail && space(runes[head]) {
			head++
		}
		rich = rich.ReplaceString(from+tail, to, "", Attributes{})
		rich = rich.ReplaceString(from, from+head, "", Attributes{})
		to, at = from+tail-head, from
	}
	if a, z := rich.ParagraphRange(at); a == z {
		blank := func(i int) bool {
			a, z := rich.ParagraphRange(i)
			st := rich.ParagraphStyleAt(i)
			st.ID = ""
			return a == z && st == ParagraphStyle{}
		}
		if !blank(at) {
			return rich.markdown(true) == before
		}
		for from > 0 && blank(from-1) {
			from--
		}
		for to < rich.Len() && blank(to+1) {
			to++
		}
		if from > 0 {
			from--
		} else if to < rich.Len() {
			to++
		}
		rich = rich.ReplaceString(from, to, "", Attributes{})
	}
	return rich.markdown(true) == before
}

// withoutSpaces is a text's content without its blanks and line breaks, to tell
// a change that only adds or removes those from one that has content.
func withoutSpaces(t Text) string {
	return strings.NewReplacer(" ", "", "\t", "", "\n", "").Replace(t.String())
}

// withoutNewlines is a text's content without its paragraph breaks, to tell a
// change that only adds or removes empty paragraphs from one that has content.
func withoutNewlines(t Text) string { return strings.ReplaceAll(t.String(), "\n", "") }

// lineRange returns the range of the line of its paragraph, between line
// breaks, that i is in.
func lineRange(t Text, i int) (start, end int) {
	from, end := t.ParagraphRange(i)
	start = from
	for k, r := range []rune(t.Slice(from, end).String()) {
		if r != CellLineBreak {
			continue
		}
		if from+k >= i {
			return start, from + k
		}
		start = from + k + 1
	}
	return start, end
}

// caretInEdgeSpaces reports whether the rich selection is a caret within [start,
// end] that stands in the spaces at a paragraph's start or end, or in a
// paragraph of nothing else.
func (s *MarkdownSource) caretInEdgeSpaces(start, end int) bool {
	anchor, caret := s.doc.Selection()
	if anchor != caret || caret < start || caret > end {
		return false
	}
	text := s.doc.Text()
	if text.ParagraphStyleAt(caret).CodeBlock {
		// The spaces of code are written as they are.
		return false
	}
	from, to := lineRange(text, caret)
	paragraph := []rune(text.Slice(from, to).String())
	if len(paragraph) == 0 {
		return false
	}
	// In a table's row a tab parts the cells: a column added is content.
	row := text.ParagraphStyleAt(caret).Row != NoRow
	space := func(r rune) bool { return r == ' ' || r == '\t' && !row }
	at := caret - from
	if at < 0 || at > len(paragraph) {
		return false
	}
	leading := 0
	for leading < len(paragraph) && space(paragraph[leading]) {
		leading++
	}
	if leading == len(paragraph) {
		return true // nothing but spaces
	}
	if leading > 0 && at <= leading {
		return true // typing the leading spaces
	}
	trailing := 0
	for trailing < len(paragraph) && space(paragraph[len(paragraph)-1-trailing]) {
		trailing++
	}
	return trailing > 0 && at >= len(paragraph)-trailing
}

// caretInEmptyParagraph reports whether the rich selection is a caret in an
// empty paragraph within [start, end].
func (s *MarkdownSource) caretInEmptyParagraph(start, end int) bool {
	anchor, caret := s.doc.Selection()
	text := s.doc.Text()
	// A document of one empty paragraph is empty Markdown: nothing to wait for.
	if anchor != caret || caret < start || caret > end || text.ParagraphCount() < 2 {
		return false
	}
	from, to := text.ParagraphRange(caret)
	// An empty row of a table of one column is a row.
	return from == to && text.ParagraphStyleAt(caret).Row == NoRow
}

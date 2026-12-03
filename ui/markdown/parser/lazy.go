package parser

import (
	"iter"
	"slices"
	"strings"

	"github.com/egoist/mygo/internal/rope"
)

// LazyDocument parses top-level Markdown chunks. An edit reparses the context
// around its range, while retained chunks keep their source and parsed state
// and compute absolute offsets from tree parents. Source and Block provide
// whole-document compatibility views on demand; ChunkAt and Chunks avoid those
// whole-document views for incremental consumers.
type LazyDocument struct {
	ext    Extensions
	text   rope.Text
	src    string
	chunks lazyChunkTree
	shared *definitionScope
	compat *Document
	change LazyChange

	// lastContextSource is visible to package tests. It measures the old
	// source pulled into the latest edit's final local parse.
	lastContextSource int
	// fmEnd is where the closing fence of the front matter ends, 0 when
	// the document has none (ExtFrontmatter).
	fmEnd int
}

// LazyChunkSnapshot preserves a chunk's source and measure state across an
// edit. Document points to the chunk-local parsed AST and Metadata is the
// incremental caller's state.
type LazyChunkSnapshot struct {
	Chunk                 SourceChunk
	Document              *Document
	Source                string
	Start, End            int
	MeasureStart, Measure int
	Metadata              any
}

// LazyChange describes the bounded source region replaced by the latest Edit.
// Before/After are ordered snapshots, never the whole document.
type LazyChange struct {
	Version                uint64
	BeforeStart, BeforeEnd int
	AfterStart, AfterEnd   int
	Before, After          []LazyChunkSnapshot
	DefinitionsChanged     bool
	Reset                  bool
}

// LastChange returns snapshots of the latest change. It is meaningful until
// the next Set or Edit, while its detached old chunks no longer live in the
// tree.
func (d *LazyDocument) LastChange() LazyChange { return d.change }

// MeasureLen returns the sum of all caller-defined measures in O(1).
func (d *LazyDocument) MeasureLen() int { return lazyChunkMeasureSize(d.chunks.root) }

// LastMeasuredChunk returns the last positive-measure chunk in source order.
func (d *LazyDocument) LastMeasuredChunk() (SourceChunk, bool) {
	var last func(*lazyChunk) *lazyChunk
	last = func(chunk *lazyChunk) *lazyChunk {
		if chunk == nil {
			return nil
		}
		if lazyChunkMeasureSize(chunk.right) > 0 {
			return last(chunk.right)
		}
		if chunk.measure > 0 {
			return chunk
		}
		return last(chunk.left)
	}
	chunk := last(d.chunks.root)
	return SourceChunk{chunk}, chunk != nil
}

// MeasureChunkAt returns a chunk by caller-defined measure rather than raw
// UTF-8 byte offset. Zero-measure chunks are skipped.
func (d *LazyDocument) MeasureChunkAt(offset int) (SourceChunk, bool) {
	chunk, _ := d.chunks.locateMeasure(offset)
	return SourceChunk{chunk}, chunk != nil
}

// SourceChunk is one quiet, top-level region of a LazyDocument. Its parsed
// Document's offsets are local to Source. A SourceChunk remains valid only
// until its LazyDocument changes, like the pointers returned by Block.
type SourceChunk struct{ chunk *lazyChunk }

// Start returns the absolute UTF-8 byte offset of the chunk's source.
func (c SourceChunk) Start() int { return lazyChunkOffset(c.chunk) }

// End returns the absolute UTF-8 byte offset just past the chunk's source.
func (c SourceChunk) End() int { return c.Start() + len(c.chunk.text) }

// Source returns the exact, possibly noncanonical source of the chunk.
func (c SourceChunk) Source() string { return c.chunk.text }

// Document returns the chunk's parsed local AST. It is read-only to callers.
func (c SourceChunk) Document() *Document { return c.chunk.doc }

// SetMeasure assigns the chunk's caller-defined measure, such as its rich-text
// rune length, and updates only its ancestors' sums.
func (c SourceChunk) SetMeasure(measure int) { setLazyChunkMeasure(c.chunk, measure) }

// Measure returns the caller-defined length assigned by SetMeasure.
func (c SourceChunk) Measure() int { return c.chunk.measure }

// MeasureStart returns the sum of caller-defined measures in preceding chunks.
func (c SourceChunk) MeasureStart() int { return lazyChunkMeasureOffset(c.chunk) }

// SetMetadata associates incremental caller state with this chunk. It is nil
// until assigned and is retained through exact-boundary tree changes.
func (c SourceChunk) SetMetadata(metadata any) { c.chunk.metadata = metadata }

// Metadata returns the chunk's incremental caller state.
func (c SourceChunk) Metadata() any { return c.chunk.metadata }

// Previous returns the preceding chunk, in source order.
func (c SourceChunk) Previous() (SourceChunk, bool) {
	previous := previousLazyChunk(c.chunk)
	return SourceChunk{previous}, previous != nil
}

// Next returns the following chunk, in source order.
func (c SourceChunk) Next() (SourceChunk, bool) {
	next := nextLazyChunk(c.chunk)
	return SourceChunk{next}, next != nil
}

// NewLazy returns an empty incrementally chunk-parsed document using ext.
func NewLazy(ext Extensions) *LazyDocument {
	d := &LazyDocument{ext: ext}
	d.Set("")
	return d
}

// ParseLazy parses src with the Default extensions into independent
// top-level chunks. The initial parse is whole-document; later Edit calls
// retain chunks outside the affected Markdown context.
func ParseLazy(src string) *LazyDocument {
	d := NewLazy(Default)
	d.Set(src)
	return d
}

// Extensions returns what the document reads beyond CommonMark.
func (d *LazyDocument) Extensions() Extensions { return d.ext }

// Set replaces the whole document. Unlike incremental Edit, Set deliberately
// parses the whole input and rebuilds its chunk index.
func (d *LazyDocument) Set(src string) {
	d.change = LazyChange{Version: d.change.Version + 1, Reset: true}
	full := New(d.ext)
	full.Set(src)
	d.text, d.src = rope.New(src), src
	d.compat = full
	d.fmEnd = frontmatterEnd(full)
	d.shared = scopeFromDocument(full)
	d.chunks = lazyChunkTree{}
	for _, bounds := range lazyPartition(full) {
		start, end := bounds[0], bounds[1]
		part := src[start:end]
		local := New(d.extensionsAt(start))
		local.shared = d.shared
		local.Set(part)
		d.chunks.root = mergeLazyChunks(d.chunks.root, d.chunks.newChunk(part, local))
	}
}

// Source returns the whole document, materializing a string only on request.
func (d *LazyDocument) Source() string {
	if d.src == "" && d.text.Len() != 0 {
		d.src = d.text.String()
	}
	return d.src
}

// String returns Source.
func (d *LazyDocument) String() string { return d.Source() }

// SourceLen returns the number of UTF-8 bytes without materializing Source.
func (d *LazyDocument) SourceLen() int { return d.text.Len() }

// Len returns the whole compatibility AST's number of blocks. Incremental
// consumers should use Chunks instead when all blocks are not actually needed.
func (d *LazyDocument) Len() int { return d.complete().Len() }

// Block returns a block of the whole compatibility AST.
func (d *LazyDocument) Block(i int) *Block { return d.complete().Block(i) }

// Children returns the child block indices of block i in the compatibility AST.
func (d *LazyDocument) Children(i int) iter.Seq[int] { return d.complete().Children(i) }

// Inlines returns block i's inline content in the compatibility AST.
func (d *LazyDocument) Inlines(i int) []Inline { return d.complete().Inlines(i) }

// LineCount returns the number of source lines in compatibility block i.
func (d *LazyDocument) LineCount(i int) int { return d.complete().LineCount(i) }

// Line returns source line k of compatibility block i and its absolute offset.
func (d *LazyDocument) Line(i, k int) (string, int) { return d.complete().Line(i, k) }

// Footnote resolves a footnote definition in the compatibility AST.
func (d *LazyDocument) Footnote(label string) (int, bool) { return d.complete().Footnote(label) }

// ChunkAt returns the lazily parsed chunk containing a UTF-8 byte offset.
// An offset exactly at a chunk boundary selects the next chunk.
func (d *LazyDocument) ChunkAt(offset int) (SourceChunk, bool) {
	chunk, _ := d.chunks.locate(offset)
	return SourceChunk{chunk}, chunk != nil
}

// Chunks iterates exact source chunks in order without materializing the whole
// compatibility AST. Each chunk's Start is computed lazily.
func (d *LazyDocument) Chunks() iter.Seq[SourceChunk] {
	return func(yield func(SourceChunk) bool) {
		var walk func(*lazyChunk) bool
		walk = func(chunk *lazyChunk) bool {
			return chunk == nil || walk(chunk.left) && yield(SourceChunk{chunk}) && walk(chunk.right)
		}
		walk(d.chunks.root)
	}
}

// Edit replaces whole-document source bytes [from,to) with text. The parser
// reparses only the context required to reach a previously quiet boundary.
// Source and compatibility ASTs are rebuilt on explicit request afterward.
func (d *LazyDocument) Edit(from, to int, text string) {
	if from < 0 || to < from || to > d.text.Len() {
		panic("lazy markdown edit out of bounds")
	}
	if from == to && text == "" {
		return
	}
	d.change = LazyChange{Version: d.change.Version + 1}
	d.compat = nil
	d.src = ""
	d.lastContextSource = 0

	first, last := d.editContext(from, to)
	oldRegion := chunkRangeText(first, last)
	start := lazyChunkOffset(first)
	end := start + len(oldRegion)
	if first == nil {
		start, end = 0, 0
	}
	if d.frontmatterMoved(from, to, text) {
		// Whether the document starts with front matter, and where it
		// ends, changes how all of it up to there reads: parse it whole.
		version := d.change.Version
		d.Set(d.text.Replace(from, to, text).String())
		d.change.Version = version
		return
	}
	work := New(d.extensionsAt(start))
	work.shared = d.shared
	d.parseInto(work, oldRegion)
	beforeDefs := slices.Clone(work.defs)
	work.Edit(from-start, to-start, text)

	if next := nextLazyChunk(last); next != nil {
		boundary := lazyChunkOffset(last) - start + len(text) - (to - from)
		for !quietAt(work, boundary) {
			last = next
			next = nextLazyChunk(next)
			addition := last.text
			end += len(addition)
			boundary = work.sourceLen()
			combined := work.Source() + addition
			work = New(d.extensionsAt(start))
			work.shared = d.shared
			d.parseInto(work, combined)
			if next == nil {
				break
			}
		}
	}

	before := snapshotLazyChunks(first, last)
	d.replaceChunks(start, end, work)
	afterEnd := start + work.sourceLen()
	d.change.BeforeStart, d.change.BeforeEnd = start, end
	d.change.AfterStart, d.change.AfterEnd = start, afterEnd
	d.change.Before = before
	d.change.After = snapshotLazyRange(d.chunks.root, start, afterEnd)
	d.text = d.text.Replace(from, to, text)
	if !sameDefinitions(beforeDefs, work.defs) {
		d.change.DefinitionsChanged = true
		d.rebuildDefinitionScope()
	} else {
		work.shared = d.shared
	}
}

// replaceChunks swaps a region, restoring quiet boundaries in the new text
// so even a previously document-spanning construct cannot leave later small
// edits with one permanently coarse chunk.
func (d *LazyDocument) replaceChunks(from, to int, work *Document) {
	left, rest := d.chunks.split(d.chunks.root, from)
	_, right := d.chunks.split(rest, to-from)
	var inserted *lazyChunk
	parts := lazyPartition(work)
	for _, bounds := range parts {
		raw := work.sourceSlice(bounds[0], bounds[1])
		local := work
		if len(parts) > 1 || bounds[0] != 0 || bounds[1] != work.sourceLen() {
			local = New(d.extensionsAt(from + bounds[0]))
			local.shared = d.shared
			local.Set(raw)
		}
		inserted = mergeLazyChunks(inserted, d.chunks.newChunk(raw, local))
	}
	d.chunks.root = mergeLazyChunks(left, mergeLazyChunks(inserted, right))
}

func snapshotLazyChunks(first, last *lazyChunk) []LazyChunkSnapshot {
	var snapshots []LazyChunkSnapshot
	for chunk := first; chunk != nil; chunk = nextLazyChunk(chunk) {
		snapshots = append(snapshots, snapshotLazyChunk(chunk))
		if chunk == last {
			break
		}
	}
	return snapshots
}

func snapshotLazyRange(root *lazyChunk, from, to int) []LazyChunkSnapshot {
	var snapshots []LazyChunkSnapshot
	var walk func(*lazyChunk) bool
	walk = func(chunk *lazyChunk) bool {
		if chunk == nil {
			return true
		}
		leftmost := chunk
		for leftmost.left != nil {
			leftmost = leftmost.left
		}
		if lazyChunkOffset(leftmost) >= to {
			return false
		}
		rightmost := chunk
		for rightmost.right != nil {
			rightmost = rightmost.right
		}
		if lazyChunkOffset(rightmost)+len(rightmost.text) <= from {
			return true
		}
		if !walk(chunk.left) {
			return false
		}
		start := lazyChunkOffset(chunk)
		if start >= to {
			return false
		}
		if start+len(chunk.text) > from {
			snapshots = append(snapshots, snapshotLazyChunk(chunk))
		}
		return walk(chunk.right)
	}
	walk(root)
	return snapshots
}

func snapshotLazyChunk(chunk *lazyChunk) LazyChunkSnapshot {
	start := lazyChunkOffset(chunk)
	return LazyChunkSnapshot{
		Chunk: SourceChunk{chunk}, Document: chunk.doc, Source: chunk.text,
		Start: start, End: start + len(chunk.text),
		MeasureStart: lazyChunkMeasureOffset(chunk), Measure: chunk.measure,
		Metadata: chunk.metadata,
	}
}

func (d *LazyDocument) parseInto(doc *Document, source string) {
	d.lastContextSource = len(source)
	doc.Set(source)
}

// editContext includes the block preceding the edit, the block at its end,
// and two following blocks when available. The final next block gives Edit a
// known quiet boundary at which resynchronization can be proven.
func (d *LazyDocument) editContext(from, to int) (first, last *lazyChunk) {
	if d.chunks.root == nil {
		return nil, nil
	}
	lastNode := func(c *lazyChunk) *lazyChunk {
		for c != nil && c.right != nil {
			c = c.right
		}
		return c
	}
	first, _ = d.chunks.locate(min(from, d.text.Len()-1))
	if first == nil {
		first = lastNode(d.chunks.root)
	}
	if previous := previousLazyChunk(first); previous != nil {
		first = previous
	}
	last, _ = d.chunks.locate(min(to, d.text.Len()-1))
	if last == nil {
		last = lastNode(first)
	}
	for range 2 {
		if next := nextLazyChunk(last); next != nil {
			last = next
		}
	}
	return first, last
}

func quietAt(doc *Document, at int) bool {
	for i := range doc.Children(0) {
		block := doc.Block(i)
		if block.parse.quiet && block.parse.joined == 0 && int(block.parse.firstLine) == at {
			return true
		}
	}
	return false
}

func chunkRangeText(first, last *lazyChunk) string {
	if first == nil {
		return ""
	}
	var out strings.Builder
	remaining := lazyChunkOffset(last) + len(last.text) - lazyChunkOffset(first)
	out.Grow(remaining)
	for chunk := first; chunk != nil; chunk = nextLazyChunk(chunk) {
		out.WriteString(chunk.text)
		if chunk == last {
			break
		}
	}
	return out.String()
}

func nextLazyChunk(chunk *lazyChunk) *lazyChunk {
	if chunk == nil {
		return nil
	}
	if chunk.right != nil {
		chunk = chunk.right
		for chunk.left != nil {
			chunk = chunk.left
		}
		return chunk
	}
	for chunk.parent != nil && chunk == chunk.parent.right {
		chunk = chunk.parent
	}
	return chunk.parent
}

func previousLazyChunk(chunk *lazyChunk) *lazyChunk {
	if chunk == nil {
		return nil
	}
	if chunk.left != nil {
		chunk = chunk.left
		for chunk.right != nil {
			chunk = chunk.right
		}
		return chunk
	}
	for chunk.parent != nil && chunk == chunk.parent.left {
		chunk = chunk.parent
	}
	return chunk.parent
}

func lazyPartition(doc *Document) [][2]int {
	starts := []int{0}
	for i := range doc.Children(0) {
		block := doc.Block(i)
		at := int(block.parse.firstLine)
		if at > starts[len(starts)-1] && block.parse.quiet && block.parse.joined == 0 {
			starts = append(starts, at)
		}
	}
	parts := make([][2]int, 0, len(starts))
	for i, start := range starts {
		end := doc.sourceLen()
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		if start < end {
			parts = append(parts, [2]int{start, end})
		}
	}
	return parts
}

func (d *LazyDocument) complete() *Document {
	if d.compat == nil {
		d.compat = New(d.ext)
		d.compat.Set(d.Source())
	}
	return d.compat
}

func scopeFromDocument(doc *Document) *definitionScope {
	scope := &definitionScope{refs: map[string]linkRef{}, notes: map[string]struct{}{}}
	for _, definition := range doc.defs {
		if _, exists := scope.refs[definition.key]; !exists {
			scope.refs[definition.key] = definition.linkRef
		}
	}
	for label := range doc.notes {
		scope.notes[label] = struct{}{}
	}
	return scope
}

func sameDefinitions(a, b []definition) bool {
	return slices.EqualFunc(a, b, func(x, y definition) bool {
		return x.key == y.key && x.dest == y.dest && x.title == y.title
	})
}

func (d *LazyDocument) rebuildDefinitionScope() {
	old := d.shared
	if old == nil {
		old = &definitionScope{refs: map[string]linkRef{}, notes: map[string]struct{}{}}
	}
	next := &definitionScope{refs: map[string]linkRef{}, notes: map[string]struct{}{}}
	for chunk := range d.Chunks() {
		doc := chunk.Document()
		for _, definition := range doc.defs {
			if _, exists := next.refs[definition.key]; !exists {
				next.refs[definition.key] = definition.linkRef
			}
		}
		for label := range doc.notes {
			next.notes[label] = struct{}{}
		}
	}
	changed := map[string]bool{}
	if old != nil {
		for key, ref := range old.refs {
			if current, ok := next.refs[key]; !ok || current.dest != ref.dest || current.title != ref.title {
				changed[key] = true
			}
		}
		for key := range old.notes {
			if _, ok := next.notes[key]; !ok {
				changed["^"+key] = true
			}
		}
	}
	for key, ref := range next.refs {
		if previous, ok := old.refs[key]; !ok || previous.dest != ref.dest || previous.title != ref.title {
			changed[key] = true
		}
	}
	for key := range next.notes {
		if _, ok := old.notes[key]; !ok {
			changed["^"+key] = true
		}
	}
	d.shared = next
	for chunk := range d.Chunks() {
		doc := chunk.Document()
		doc.shared = next
		for i := range doc.oldInl {
			for _, label := range doc.oldInl[i].labels {
				if changed[label] {
					doc.oldInl[i].text = "" // never reuse stale reference results
					break
				}
			}
		}
		for i := range doc.blocks {
			block := &doc.blocks[i]
			if !block.inlOK || len(block.labels) == 0 {
				continue
			}
			for _, label := range block.labels {
				if changed[label] {
					block.inlOK, block.inl, block.labels = false, nil, nil
					block.rev++
					break
				}
			}
		}
	}
}

// extensionsAt returns the extensions a part of the document starting at
// offset is read with: only the part at its start can have front matter.
func (d *LazyDocument) extensionsAt(offset int) Extensions {
	if offset > 0 {
		return d.ext &^ ExtFrontmatter
	}
	return d.ext
}

// frontmatterEnd returns where the closing fence of d's front matter ends,
// or 0.
func frontmatterEnd(d *Document) int {
	if d.ext&ExtFrontmatter == 0 {
		return 0
	}
	if fm, ok := New(d.ext).frontmatter(d.Source()); ok {
		return fm.closeEnd
	}
	return 0
}

// frontmatterMoved reports whether replacing [from,to) with text makes front
// matter come, go or end elsewhere, and keeps fmEnd when it only shifts. It
// reads past the lines edited only when a fence may have come or gone.
func (d *LazyDocument) frontmatterMoved(from, to int, text string) bool {
	if d.ext&ExtFrontmatter == 0 {
		return false
	}
	next := d.text.Replace(from, to, text)
	head := next.Slice(0, min(next.Len(), maxFenceLine+8))
	if fence, _, _ := openingFence(head); fence == "" {
		return d.fmEnd != 0
	}
	if d.fmEnd != 0 {
		if from > d.fmEnd {
			return false
		}
		shifted := d.fmEnd + len(text) - (to - from)
		limit := min(next.Len(), max(d.fmEnd, shifted)+maxFenceLine+2)
		fm, ok := New(d.ext).frontmatter(next.Slice(0, limit))
		if !ok || to > d.fmEnd-3 || fm.closeEnd != shifted {
			return !ok || fm.closeEnd != d.fmEnd || to <= d.fmEnd
		}
		d.fmEnd = shifted
		return false
	}
	// None yet: only a fence on a line edited, or the opening one just
	// written, can make it.
	first := next.LineStart(next.LineOf(from))
	last := next.LineEnd(next.LineOf(from + len(text)))
	edited := next.Slice(first, last)
	if first > 0 && !strings.Contains(edited, "---") && !strings.Contains(edited, "+++") {
		return false
	}
	_, ok := New(d.ext).frontmatter(next.String())
	return ok
}

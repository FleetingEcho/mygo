package parser

// lazyChunk is an immutable ordered run of source bytes in an implicit
// treap. Only the tree links and size change as chunks are rearranged.
// doc belongs to the parser layer above; the tree never interprets it.
type lazyChunk struct {
	text        string
	doc         *Document
	pri         uint64
	left        *lazyChunk
	right       *lazyChunk
	parent      *lazyChunk
	size        int
	measure     int // caller-defined units, such as rendered runes
	measureSize int
	metadata    any
}

// lazyChunkTree allocates chunks and holds the root of their treap. Roots
// split and merged together must come from the same lazyChunkTree, so their
// priorities are unique. The zero value is ready to use.
type lazyChunkTree struct {
	root *lazyChunk
	id   uint64
}

// newChunk makes a detached chunk. Empty runs have no tree node.
func (t *lazyChunkTree) newChunk(text string, doc *Document) *lazyChunk {
	if text == "" {
		return nil
	}
	if t.id == ^uint64(0) {
		panic("lazy chunk priority space exhausted")
	}
	t.id++
	return &lazyChunk{
		text: text,
		doc:  doc,
		pri:  lazyChunkPriority(t.id),
		size: len(text),
	}
}

// lazyChunkPriority is SplitMix64's finalizer. Its shifts and odd
// multipliers are a bijection, so distinct IDs have distinct priorities,
// while the mixing keeps sequential IDs from making a lopsided treap.
func lazyChunkPriority(id uint64) uint64 {
	id ^= id >> 30
	id *= 0xbf58476d1ce4e5b9
	id ^= id >> 27
	id *= 0x94d049bb133111eb
	id ^= id >> 31
	return id
}

func lazyChunkSize(c *lazyChunk) int {
	if c == nil {
		return 0
	}
	return c.size
}

func updateLazyChunk(c *lazyChunk) {
	c.size = len(c.text) + lazyChunkSize(c.left) + lazyChunkSize(c.right)
	c.measureSize = c.measure + lazyChunkMeasureSize(c.left) + lazyChunkMeasureSize(c.right)
}

func lazyChunkMeasureSize(c *lazyChunk) int {
	if c == nil {
		return 0
	}
	return c.measureSize
}

func lazyChunkMeasureOffset(c *lazyChunk) int {
	if c == nil {
		return 0
	}
	offset := lazyChunkMeasureSize(c.left)
	for c.parent != nil {
		p := c.parent
		if c == p.right {
			offset += lazyChunkMeasureSize(p.left) + p.measure
		}
		c = p
	}
	return offset
}

func setLazyChunkMeasure(c *lazyChunk, measure int) {
	delta := measure - c.measure
	c.measure = measure
	for parent := c; parent != nil; parent = parent.parent {
		parent.measureSize += delta
	}
}

func clearLazyChunkParent(c *lazyChunk) *lazyChunk {
	if c != nil {
		c.parent = nil
	}
	return c
}

// locate returns the chunk holding offset and the byte offset within it.
// An offset at a chunk's end selects the next chunk at local offset zero.
// Negative offsets and the end of the text return nil, zero. Offsets are
// bytes, not runes, and may point into a UTF-8 encoding.
func (t *lazyChunkTree) locate(offset int) (*lazyChunk, int) {
	return locateLazyChunk(t.root, offset)
}

// locateMeasure locates by caller-defined weight, skipping zero-weight
// chunks. As with byte offsets, a boundary selects the next weighty chunk.
func (t *lazyChunkTree) locateMeasure(offset int) (*lazyChunk, int) {
	if offset < 0 || offset >= lazyChunkMeasureSize(t.root) {
		return nil, 0
	}
	c := t.root
	for c != nil {
		left := lazyChunkMeasureSize(c.left)
		if offset < left {
			c = c.left
			continue
		}
		offset -= left
		if offset < c.measure {
			return c, offset
		}
		offset -= c.measure
		c = c.right
	}
	return nil, 0
}

func locateLazyChunk(root *lazyChunk, offset int) (*lazyChunk, int) {
	if offset < 0 || offset >= lazyChunkSize(root) {
		return nil, 0
	}
	c := root
	for c != nil {
		left := lazyChunkSize(c.left)
		if offset < left {
			c = c.left
			continue
		}
		offset -= left
		if offset < len(c.text) {
			return c, offset
		}
		offset -= len(c.text)
		c = c.right
	}
	return nil, 0
}

// lazyChunkOffset computes a chunk's absolute byte position from its
// ancestors. It does not visit or update any of the following chunks.
func lazyChunkOffset(c *lazyChunk) int {
	if c == nil {
		return 0
	}
	offset := lazyChunkSize(c.left)
	for c.parent != nil {
		p := c.parent
		if c == p.right {
			offset += lazyChunkSize(p.left) + len(p.text)
		}
		c = p
	}
	return offset
}

// split divides root at byte position at. At a chunk boundary it retains
// every chunk and its doc. Inside a chunk it creates two chunks with nil
// docs, leaving that parsed state to be rebuilt by the caller.
func (t *lazyChunkTree) split(root *lazyChunk, at int) (left, right *lazyChunk) {
	if at < 0 || at > lazyChunkSize(root) {
		panic("lazy chunk split out of bounds")
	}
	if at == 0 {
		return nil, clearLazyChunkParent(root)
	}
	if at == lazyChunkSize(root) {
		return clearLazyChunkParent(root), nil
	}
	c, local := locateLazyChunk(root, at)
	if local != 0 {
		// Isolate the old chunk with boundary splits before replacing it.
		// Merging at the top level then preserves the heap ordering even if
		// either new priority is higher than an old ancestor's priority.
		start := at - local
		left, rest := splitLazyChunkBoundary(root, start)
		_, right = splitLazyChunkBoundary(rest, len(c.text))
		before := t.newChunk(c.text[:local], nil)
		after := t.newChunk(c.text[local:], nil)
		return mergeLazyChunks(left, before), mergeLazyChunks(after, right)
	}
	return splitLazyChunkBoundary(root, at)
}

// splitLazyChunkBoundary splits at a position already known to be between
// chunks. Recursion and merging touch only the search path.
func splitLazyChunkBoundary(c *lazyChunk, at int) (left, right *lazyChunk) {
	if c == nil {
		return nil, nil
	}
	leftSize := lazyChunkSize(c.left)
	if at < leftSize {
		a, b := splitLazyChunkBoundary(c.left, at)
		c.left = b
		if b != nil {
			b.parent = c
		}
		updateLazyChunk(c)
		return clearLazyChunkParent(a), clearLazyChunkParent(c)
	}
	if at == leftSize {
		a := c.left
		c.left = nil
		updateLazyChunk(c)
		return clearLazyChunkParent(a), clearLazyChunkParent(c)
	}

	local := at - leftSize
	if local < len(c.text) {
		panic("lazy chunk split is not at a chunk boundary")
	}
	if local == len(c.text) {
		b := c.right
		c.right = nil
		updateLazyChunk(c)
		return clearLazyChunkParent(c), clearLazyChunkParent(b)
	}
	a, b := splitLazyChunkBoundary(c.right, local-len(c.text))
	c.right = a
	if a != nil {
		a.parent = c
	}
	updateLazyChunk(c)
	return clearLazyChunkParent(c), clearLazyChunkParent(b)
}

// mergeLazyChunks joins two ordered roots. Every byte in left precedes
// every byte in right; their chunks must come from one priority sequence.
func mergeLazyChunks(left, right *lazyChunk) *lazyChunk {
	if left == nil {
		return clearLazyChunkParent(right)
	}
	if right == nil {
		return clearLazyChunkParent(left)
	}
	if left.pri > right.pri {
		left.right = mergeLazyChunks(left.right, right)
		left.right.parent = left
		updateLazyChunk(left)
		return clearLazyChunkParent(left)
	}
	right.left = mergeLazyChunks(left, right.left)
	right.left.parent = right
	updateLazyChunk(right)
	return clearLazyChunkParent(right)
}

// replace drops [from, to) and inserts text with doc in its place. It uses
// only split and merge, retaining chunks outside the structurally divided
// boundary pieces. Programmatic text may be empty to delete the range.
func (t *lazyChunkTree) replace(from, to int, text string, doc *Document) {
	if from < 0 || to < from || to > lazyChunkSize(t.root) {
		panic("lazy chunk replacement out of bounds")
	}
	left, rest := t.split(t.root, from)
	_, right := t.split(rest, to-from)
	middle := t.newChunk(text, doc)
	t.root = mergeLazyChunks(left, mergeLazyChunks(middle, right))
}

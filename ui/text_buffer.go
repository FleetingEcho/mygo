package ui

import (
	"io"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/internal/rope"
)

// TextBuffer stores editable UTF-8 text in an indexed, persistent tree.
// Small edits copy bounded chunks and tree paths, not the whole document.
// Rune offsets are used by Slice/Replace, matching Element.TextSelection;
// UTF16Offset/RuneOffset and TextForRange bridge native input coordinates.
// The zero value is an empty buffer. Methods are safe from any goroutine.
// Schedule edits with Window.Update to invalidate a view showing the buffer.
type TextBuffer struct {
	mu           sync.RWMutex
	root         *rope.Node
	version      uint64
	journal      []textVersionChanges
	journalBytes int
	tracking     atomic.Bool
	record       func([]TextEdit, bool)
	follow       func(*editor, TextSnapshot)
}

// TextSnapshot is an immutable, inexpensive view of a buffer. It shares
// unchanged chunks and can be read concurrently with further edits.
type TextSnapshot struct {
	root    *rope.Node
	version uint64
}

// TextEdit replaces the half-open range in the text immediately before it.
// Start and End are rune offsets, ByteStart and ByteEnd the corresponding
// UTF-8 byte offsets. Edits from one ChangesSince call are in application
// order, so later offsets include earlier replacements' effects.
type TextEdit struct {
	Start, End         int
	ByteStart, ByteEnd int
	Replacement        string
}

// TextChanges are the edits that take a buffer from version From to version
// To. Reset requests a full resynchronization because a replacement had no
// exact range information. A false return from ChangesSince instead means
// the bounded journal no longer reaches From.
type TextChanges struct {
	From, To uint64
	Edits    []TextEdit
	Reset    bool
}

type textVersionChanges struct {
	version uint64
	edits   []TextEdit
	reset   bool
	bytes   int
}

const (
	textChangeJournalLimit = 128
	textChangeJournalBytes = 1 << 20
)

// NewTextBuffer creates indexed storage owning its text chunks. A small
// surviving fragment cannot pin the original large input string.
func NewTextBuffer(s string) *TextBuffer { return &TextBuffer{root: rope.Build(s)} }

func (b *TextBuffer) Snapshot() TextSnapshot {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return TextSnapshot{root: b.root, version: b.version}
}

func (b *TextBuffer) Len() int        { return b.Snapshot().Len() }
func (b *TextBuffer) ByteLen() int    { return b.Snapshot().ByteLen() }
func (b *TextBuffer) UTF16Len() int   { return b.Snapshot().UTF16Len() }
func (b *TextBuffer) LineCount() int  { return b.Snapshot().LineCount() }
func (b *TextBuffer) Version() uint64 { return b.Snapshot().version }

// ChangesSince returns the exact edits after a version, including edits
// published by text controls. The first call opts the buffer into journaling,
// so callers must establish their baseline before edits they need to follow;
// buffers nobody follows allocate no journal. The result owns its slice and is
// consistent through To even if another goroutine edits the buffer afterward.
// ok is false when since is later than the current version or the bounded
// journal has discarded it. Reset requests a full resynchronization to the
// current text, rather than replaying Edits.
func (b *TextBuffer) ChangesSince(since uint64) (changes TextChanges, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.journal == nil {
		b.journal = make([]textVersionChanges, 0)
		// Keep recording out of applications that never follow changes.
		b.record = b.recordChangesLocked
		b.follow = applyBufferChanges
		b.tracking.Store(true)
	}
	changes.From, changes.To = since, b.version
	if since == b.version {
		return changes, true
	}
	if since > b.version || len(b.journal) == 0 || since < b.journal[0].version-1 {
		return changes, false
	}
	for _, entry := range b.journal {
		if entry.version <= since {
			continue
		}
		if entry.reset {
			changes.Edits = nil
			changes.Reset = true
			return changes, true
		}
		changes.Edits = append(changes.Edits, entry.edits...)
	}
	return changes, true
}

// String materializes the document for export. Controls do not call it
// during ordinary editing; Slice and WriteTo avoid that full allocation.
func (b *TextBuffer) String() string              { return b.Snapshot().String() }
func (b *TextBuffer) Slice(start, end int) string { return b.Snapshot().Slice(start, end) }
func (b *TextBuffer) UTF16Offset(index int) int   { return b.Snapshot().UTF16Offset(index) }
func (b *TextBuffer) RuneOffset(index int) int    { return b.Snapshot().RuneOffset(index) }
func (b *TextBuffer) RuneOffsetOfByte(index int) int {
	return b.Snapshot().RuneOffsetOfByte(index)
}
func (b *TextBuffer) TextForRange(r TextInputRange) (string, TextInputRange) {
	return b.Snapshot().TextForRange(r)
}
func (b *TextBuffer) WriteTo(w io.Writer) (int64, error) { return b.Snapshot().WriteTo(w) }

// Set replaces the document. Existing snapshots retain their own version.
func (b *TextBuffer) Set(s string) { b.Restore(TextSnapshot{root: rope.Build(s)}) }

// Restore adopts a snapshot in constant time and advances the version.
// ChangesSince reports Restore as a full reset, since snapshots do not carry
// their edit provenance.
func (b *TextBuffer) Restore(s TextSnapshot) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.root = s.root
	b.version++
	b.recordChanges(nil, true)
}

// Replace replaces a half-open rune range, clamping it to the document.
func (b *TextBuffer) Replace(start, end int, s string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := rope.Sum(b.root).Runes
	start, end = max(0, min(start, end, n)), max(0, min(max(start, end), n))
	byteStart, byteEnd := rope.ByteOfRune(b.root, start), rope.ByteOfRune(b.root, end)
	b.root = rope.Replace(b.root, start, end, s)
	b.version++
	b.recordChanges([]TextEdit{{Start: start, End: end, ByteStart: byteStart, ByteEnd: byteEnd, Replacement: s}}, false)
}

// ReplaceUTF16 adjusts surrogate interiors down to whole runes, replaces
// the range, and returns the actual old UTF-16 range it replaced.
func (b *TextBuffer) ReplaceUTF16(r TextInputRange, s string) TextInputRange {
	b.mu.Lock()
	defer b.mu.Unlock()
	view := TextSnapshot{root: b.root}
	a, z := view.RuneOffset(min(r.Start, r.End)), view.RuneOffset(max(r.Start, r.End))
	actual := TextInputRange{Start: view.UTF16Offset(a), End: view.UTF16Offset(z)}
	byteStart, byteEnd := rope.ByteOfRune(b.root, a), rope.ByteOfRune(b.root, z)
	b.root = rope.Replace(b.root, a, z, s)
	b.version++
	b.recordChanges([]TextEdit{{Start: a, End: z, ByteStart: byteStart, ByteEnd: byteEnd, Replacement: s}}, false)
	return actual
}

// compareRestore prevents a widget from overwriting a concurrent program edit.
// Nil edits mean an unknown replacement, reported as a full reset.
func (b *TextBuffer) compareRestore(before TextSnapshot, root *rope.Node, edits []TextEdit) (TextSnapshot, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.root != before.root || b.version != before.version {
		return TextSnapshot{root: b.root, version: b.version}, false
	}
	b.root = root
	b.version++
	b.recordChanges(edits, edits == nil)
	return TextSnapshot{root: root, version: b.version}, true
}

func (b *TextBuffer) recordChanges(edits []TextEdit, reset bool) {
	if b.record != nil {
		b.record(edits, reset)
	}
}

// recordChangesLocked retains inserted text, not either whole document.
// Cloning prevents a small inserted substring from pinning a large input.
func (b *TextBuffer) recordChangesLocked(edits []TextEdit, reset bool) {
	if b.journal == nil {
		return
	}
	if reset {
		clear(b.journal)
		b.journal = b.journal[:0]
		b.journalBytes = 0
		b.journal = append(b.journal, textVersionChanges{version: b.version, reset: true})
		return
	}
	owned := make([]TextEdit, len(edits))
	bytes := 0
	for i, edit := range edits {
		edit.Replacement = strings.Clone(edit.Replacement)
		owned[i] = edit
		bytes += len(edit.Replacement)
	}
	b.journal = append(b.journal, textVersionChanges{version: b.version, edits: owned, bytes: bytes})
	b.journalBytes += bytes
	for len(b.journal) > 1 && (len(b.journal) > textChangeJournalLimit || b.journalBytes > textChangeJournalBytes) {
		b.journalBytes -= b.journal[0].bytes
		b.journal[0] = textVersionChanges{}
		b.journal = b.journal[1:]
	}
}

func (b *TextBuffer) tracksChanges() bool { return b.tracking.Load() }

func (s TextSnapshot) Len() int        { return rope.Sum(s.root).Runes }
func (s TextSnapshot) ByteLen() int    { return rope.Sum(s.root).Bytes }
func (s TextSnapshot) UTF16Len() int   { return rope.Sum(s.root).Units }
func (s TextSnapshot) LineCount() int  { return rope.Sum(s.root).Lines + 1 }
func (s TextSnapshot) Version() uint64 { return s.version }
func (s TextSnapshot) String() string  { return s.Slice(0, s.Len()) }
func (s TextSnapshot) Slice(start, end int) string {
	a, z := max(0, min(start, end, s.Len())), max(0, min(max(start, end), s.Len()))
	return sliceBytes(s.root, rope.ByteOfRune(s.root, a), rope.ByteOfRune(s.root, z))
}
func (s TextSnapshot) UTF16Offset(index int) int {
	return rope.Prefix(s.root, rope.ByteOfRune(s.root, index)).Units
}
func (s TextSnapshot) RuneOffset(index int) int {
	return rope.RuneOfUnit(s.root, max(0, min(index, s.UTF16Len())))
}

// RuneOffsetOfByte returns the number of runes before a UTF-8 byte offset,
// in O(tree depth). Markdown range mappings use byte offsets, while replacing
// text in a TextBuffer uses rune offsets.
func (s TextSnapshot) RuneOffsetOfByte(index int) int {
	return rope.Prefix(s.root, max(0, min(index, s.ByteLen()))).Runes
}

// ByteOffsetOfRune returns the UTF-8 byte offset of a rune index.
func (s TextSnapshot) ByteOffsetOfRune(index int) int {
	return rope.ByteOfRune(s.root, index)
}

func (s TextSnapshot) TextForRange(r TextInputRange) (string, TextInputRange) {
	a, z := s.RuneOffset(min(r.Start, r.End)), s.RuneOffset(max(r.Start, r.End))
	return nativeText(s.Slice(a, z)), TextInputRange{Start: s.UTF16Offset(a), End: s.UTF16Offset(z)}
}

// LineRange returns a line's rune offsets, excluding its following newline.
// The terminal empty line after a newline is counted; line indices clamp.
func (s TextSnapshot) LineRange(line int) (int, int) {
	line = max(0, min(line, s.LineCount()-1))
	a := rope.Prefix(s.root, rope.LineStart(s.root, line)).Runes
	z := s.Len()
	if line+1 < s.LineCount() {
		z = rope.Prefix(s.root, rope.LineStart(s.root, line+1)).Runes - 1
	}
	return a, z
}
func (s TextSnapshot) Line(line int) string { a, z := s.LineRange(line); return s.Slice(a, z) }
func (s TextSnapshot) LineAt(index int) int {
	return rope.Prefix(s.root, rope.ByteOfRune(s.root, index)).Lines
}

func (s TextSnapshot) WriteTo(w io.Writer) (int64, error) { return rope.WriteTo(s.root, w) }

// sliceBytes returns bytes a to b of a tree.
func sliceBytes(n *rope.Node, a, b int) string {
	var t rope.Text
	if n != nil {
		t = rope.TextOf(n)
	}
	return t.Slice(a, b)
}

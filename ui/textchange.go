package ui

import (
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
)

// TextEdit is a replacement that turns one version of a text into another, in
// runes and in bytes of the version before it.
type TextEdit struct {
	Start, End         int
	ByteStart, ByteEnd int
	Replacement        string
}

// EditFrom returns the one replacement that turns old into s, and false when
// the two hold the same text. Edits far apart come back as one that spans
// them. It reads only the chunks the two versions do not share.
func (s TextSnapshot) EditFrom(old TextSnapshot) (TextEdit, bool) {
	prefix, suffix := rope.Common(old.root, s.root)
	was, is := old.ByteLen(), s.ByteLen()
	if was == is && prefix == was {
		return TextEdit{}, false
	}
	// To the edges of runes, in both texts.
	for prefix > 0 && (!old.runeStartAt(prefix) || !s.runeStartAt(prefix)) {
		prefix--
	}
	for suffix > 0 && (!old.runeStartAt(was-suffix) || !s.runeStartAt(is-suffix)) {
		suffix--
	}
	a, z := prefix, was-suffix
	return TextEdit{
		Start: old.RuneOffsetOfByte(a), End: old.RuneOffsetOfByte(z),
		ByteStart: a, ByteEnd: z,
		Replacement: s.byteSlice(prefix, is-suffix),
	}, true
}

func (s TextSnapshot) byteSlice(a, z int) string {
	return rope.TextOf(s.root).Slice(a, z)
}

func (s TextSnapshot) runeStartAt(off int) bool {
	if off <= 0 || off >= s.ByteLen() {
		return true
	}
	return utf8.RuneStart(s.byteSlice(off, off+1)[0])
}

// RuneOffsetOfByte returns the rune that starts at byte off, or the count of
// runes before it.
func (s TextSnapshot) RuneOffsetOfByte(off int) int {
	return rope.Prefix(s.root, max(0, min(off, s.ByteLen()))).Runes
}

// ByteOffsetOfRune returns the byte rune index starts at.
func (s TextSnapshot) ByteOffsetOfRune(index int) int {
	return rope.ByteOfRune(s.root, max(0, min(index, s.Len())))
}

// RuneOffsetOfByte returns the rune that starts at byte off.
func (b *TextBuffer) RuneOffsetOfByte(off int) int { return b.Snapshot().RuneOffsetOfByte(off) }

// TextScrollAnchor locates the top of an editor by the rune offset of its
// first visible paragraph and the fraction scrolled through that paragraph.
// AtEnd indicates that the viewport has reached the bottom of a scrollable
// document.
type TextScrollAnchor struct {
	Start    int
	Fraction float64
	AtEnd    bool
}

// TextScrollViewport is an editor's scroll anchor. ScrollVersion advances on
// scrolling and caret reveals, independent of linked movements.
type TextScrollViewport struct {
	Anchor        TextScrollAnchor
	ScrollVersion uint64
	TextVersion   uint64
	CaretReveal   bool
	// CaretFraction is the caret line's relative vertical position within
	// the viewport, if the editor has focus and the line is visible.
	CaretFraction float64
	CaretVisible  bool
}

package ui

import (
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
)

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

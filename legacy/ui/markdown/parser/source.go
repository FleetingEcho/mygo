package parser

import (
	"strings"

	"github.com/egoist/mygo/internal/rope"
)

// sourceSlice returns bytes [start,end) without allocating when they fall in
// one immutable rope leaf. Source strings made of several leaves own their
// joined bytes, as a block's text does.
func sourceSlice(src rope.Text, start, end int) string {
	start, end = max(0, min(start, src.Len())), max(0, min(end, src.Len()))
	if start >= end {
		return ""
	}
	var single string
	var joined strings.Builder
	parts := 0
	src.Chunks(start, end, func(chunk string) bool {
		parts++
		if parts == 1 && len(chunk) == end-start {
			single = chunk
			return false
		}
		if parts == 1 {
			joined.Grow(end - start)
		}
		joined.WriteString(chunk)
		return true
	})
	if single != "" {
		return single
	}
	return joined.String()
}

// lineEndAtText returns the text end and next-line start for the line at pos,
// bounded by end, accepting LF, CR and CRLF across rope leaves.
func lineEndAtText(src rope.Text, pos, end int) (lineEnd, next int) {
	end = min(end, src.Len())
	pos = max(0, min(pos, end))
	if pos >= end {
		return end, end
	}
	lineEnd, next = end, end
	absolute := pos
	src.Chunks(pos, end, func(chunk string) bool {
		i := strings.IndexAny(chunk, "\r\n")
		if i < 0 {
			absolute += len(chunk)
			return true
		}
		at := absolute + i
		lineEnd, next = at, at+1
		if chunk[i] == '\r' {
			if i+1 < len(chunk) {
				if at+1 < end && chunk[i+1] == '\n' {
					next++
				}
			} else if at+1 < end && src.ByteAt(at+1) == '\n' {
				next++
			}
		}
		return false
	})
	return lineEnd, next
}

func lineEndFromText(src rope.Text, from, end int) int {
	lineEnd, _ := lineEndAtText(src, from, end)
	return lineEnd
}

// lineStartOfText returns the start of the line holding off. It deliberately
// treats a lone CR as a line ending too, unlike rope's LF-only line index.
func lineStartOfText(src rope.Text, off int) int {
	off = max(0, min(off, src.Len()))
	for off > 0 {
		b := src.ByteAt(off - 1)
		if b == '\n' || b == '\r' {
			break
		}
		off--
	}
	return off
}

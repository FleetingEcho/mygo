package rope

import "unicode/utf8"

// Diff returns the one range in which a and b differ: bytes start to endA
// of a are bytes start to endB of b, and the rest of the two is the same.
// All three are at the starts of runes. Chunks the two share are compared
// at once.
func Diff(a, b *Node) (start, endA, endB int) {
	x, y := chunksOf(a), chunksOf(b)
	na, nb := Sum(a).Bytes, Sum(b).Bytes
	limit := min(na, nb)
	// The bytes the same from the start.
	for i, j, xo, yo := 0, 0, 0, 0; i < len(x) && j < len(y); {
		s, t := x[i][xo:], y[j][yo:]
		n := min(len(s), len(t))
		if s[:n] != t[:n] {
			k := 0
			for s[k] == t[k] {
				k++
			}
			start += k
			break
		}
		start += n
		if xo += n; xo == len(x[i]) {
			i, xo = i+1, 0
		}
		if yo += n; yo == len(y[j]) {
			j, yo = j+1, 0
		}
	}
	// And from the end, not reaching into those.
	same := 0
	for i, j, xo, yo := len(x)-1, len(y)-1, 0, 0; i >= 0 && j >= 0; {
		s, t := x[i][:len(x[i])-xo], y[j][:len(y[j])-yo]
		n := min(len(s), len(t))
		if s[len(s)-n:] != t[len(t)-n:] {
			k := 0
			for s[len(s)-1-k] == t[len(t)-1-k] {
				k++
			}
			same += k
			break
		}
		same += n
		if xo += n; xo == len(x[i]) {
			i, xo = i-1, 0
		}
		if yo += n; yo == len(y[j]) {
			j, yo = j-1, 0
		}
	}
	same = min(same, limit-start)
	endA, endB = na-same, nb-same
	// Whole runes: back from a byte within one at the start, on from one
	// at the end.
	for start > 0 && start < na && !utf8.RuneStart(byteAt(a, start)) {
		start--
	}
	for endA < na && !utf8.RuneStart(byteAt(a, endA)) {
		endA, endB = endA+1, endB+1
	}
	return start, endA, endB
}

func byteAt(n *Node, off int) byte { return Text{n}.ByteAt(off) }

// chunksOf returns the texts of the leaves of n, in order.
func chunksOf(n *Node) []string {
	var out []string
	Chunks(n, 0, Sum(n).Bytes, func(s string) bool {
		if s != "" {
			out = append(out, s)
		}
		return true
	})
	return out
}

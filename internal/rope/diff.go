package rope

// leaves calls fn with the text of each leaf of n in order, or from the last
// when back is set, until it returns false.
func leaves(n *Node, back bool, fn func(s string) bool) bool {
	if n == nil {
		return true
	}
	if n.left == nil {
		return fn(n.text)
	}
	a, b := n.left, n.right
	if back {
		a, b = b, a
	}
	return leaves(a, back, fn) && leaves(b, back, fn)
}

// Common returns how many bytes a and b start with alike, and how many they
// end with alike past those, so that b is a with the bytes between replaced.
// Chunks the two trees share compare without their bytes being read.
func Common(a, b *Node) (prefix, suffix int) {
	if a == b {
		return Sum(a).Bytes, 0
	}
	most := min(Sum(a).Bytes, Sum(b).Bytes)
	prefix = alike(a, b, false, most)
	suffix = alike(a, b, true, most-prefix)
	return prefix, suffix
}

// alike counts the bytes a and b share from their start, or from their end,
// up to most.
func alike(a, b *Node, back bool, most int) int {
	var rest []string
	leaves(b, back, func(s string) bool { rest = append(rest, s); return true })
	n, k, cur := 0, 0, ""
	leaves(a, back, func(s string) bool {
		for len(s) > 0 && n < most {
			for len(cur) == 0 {
				if k == len(rest) {
					return false
				}
				cur = rest[k]
				k++
			}
			m := min(len(s), len(cur), most-n)
			var x, y string
			if back {
				x, y = s[len(s)-m:], cur[len(cur)-m:]
			} else {
				x, y = s[:m], cur[:m]
			}
			if x != y {
				for i := range m {
					if back && x[m-1-i] != y[m-1-i] || !back && x[i] != y[i] {
						n += i
						return false
					}
				}
			}
			n += m
			if back {
				s, cur = s[:len(s)-m], cur[:len(cur)-m]
			} else {
				s, cur = s[m:], cur[m:]
			}
		}
		return n < most
	})
	return n
}

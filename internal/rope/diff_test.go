package rope

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDiff(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	parts := []string{"a", "b", "é", "è", "😀", "\n", "x"}
	random := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteString(parts[r.IntN(len(parts))])
		}
		return b.String()
	}
	for i := range 2000 {
		old := random(r.IntN(40))
		if i%20 == 0 {
			old = random(6000) // several chunks
		}
		a := Build(old)
		n := Sum(a).Runes
		from := r.IntN(n + 1)
		to := from + r.IntN(n-from+1)
		b := Replace(a, from, to, random(r.IntN(6)))
		s, az, bz := Diff(a, b)
		was, now := TextOf(a).String(), TextOf(b).String()
		if s > az || s > bz || az > len(was) || bz > len(now) {
			t.Fatalf("Diff(%q, %q) = %d, %d, %d", was, now, s, az, bz)
		}
		if got := was[:s] + now[s:bz] + was[az:]; got != now {
			t.Fatalf("Diff(%q, %q) = %d, %d, %d: applied %q", was, now, s, az, bz, got)
		}
		for _, off := range []int{s, az} {
			if off < len(was) && !utf8.RuneStart(was[off]) {
				t.Fatalf("Diff(%q, %q) cuts a rune at %d", was, now, off)
			}
		}
		if bz < len(now) && !utf8.RuneStart(now[bz]) {
			t.Fatalf("Diff(%q, %q) cuts a rune of the new text at %d", was, now, bz)
		}
	}
	if s, az, bz := Diff(Build("abc"), Build("abc")); s != 3 || az != 3 || bz != 3 {
		t.Fatalf("the same text: %d, %d, %d", s, az, bz)
	}
}

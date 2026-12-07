package rope

import (
	"math/rand"
	"strings"
	"testing"
)

func TestCommon(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	words := []string{"a", "é", "漢", "😀", "\n", " "}
	random := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteString(words[r.Intn(len(words))])
		}
		return b.String()
	}
	for range 400 {
		old := random(r.Intn(6000))
		a := Build(old)
		n := Sum(a).Runes
		start := r.Intn(n + 1)
		b := Replace(a, start, start+r.Intn(n-start+1)/(1+r.Intn(8)), random(r.Intn(40)))
		if r.Intn(4) == 0 {
			b = Build(TextOf(b).Slice(0, Sum(b).Bytes)) // chunks not shared
		}
		now := TextOf(b).Slice(0, Sum(b).Bytes)
		prefix, suffix := Common(a, b)
		if prefix+suffix > min(len(old), len(now)) || old[:prefix] != now[:prefix] || old[len(old)-suffix:] != now[len(now)-suffix:] {
			t.Fatalf("prefix %d, suffix %d of %d and %d bytes", prefix, suffix, len(old), len(now))
		}
		if prefix < min(len(old), len(now)) && old[prefix] == now[prefix] {
			t.Fatalf("prefix %d is short", prefix)
		}
	}
}

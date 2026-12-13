//go:build !mygo_noinspector

package ui

import (
	"strings"
	"testing"
)

// A key that holds much is not printed to be compared: the window would stop
// while it was.
func TestPrintsSameLeavesLargeKeys(t *testing.T) {
	type held struct {
		name  string
		items []int
		index map[string][]byte
		next  *held
	}
	small := func() *held { return &held{name: "a", items: []int{1, 2}, next: &held{}} }
	a, b := small(), small()
	b.next = a.next
	if !printsSame(a, b) {
		t.Fatal("small keys that look alike are not told the same")
	}
	for name, large := range map[string]func() any{
		"slice":  func() any { return &held{items: make([]int, 1<<20)} },
		"string": func() any { return &held{name: strings.Repeat("x", 1<<20)} },
		"map":    func() any { return &held{index: map[string][]byte{"a": make([]byte, 1<<20)}} },
		"struct": func() any { return held{items: make([]int, 1<<20)} },
	} {
		if printsSame(large(), large()) {
			t.Errorf("a large %s was printed", name)
		}
	}
	// What a pointer within leads to is not printed, so it does not count.
	deep := &held{next: &held{items: make([]int, 1<<20)}}
	if !printsSame(deep, deep) {
		t.Fatal("a large thing behind an inner pointer counted")
	}
}

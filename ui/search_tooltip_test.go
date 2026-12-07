package ui

import (
	"testing"
	"time"
)

// The button clearing a search field says so on hover: its cross alone
// may not be read.
func TestSearchFieldClearTooltip(t *testing.T) {
	tt := NewTester(func() { SearchField(NewSignal("needle")).Label("Search code") }, 280, 100)
	count := func() (n int) {
		for _, s := range tt.Texts() {
			if s == "Clear" {
				n++
			}
		}
		return n
	}
	before := count()
	if err := tt.Hover("Clear"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if count() <= before {
		t.Fatalf("no tooltip: %q", tt.Texts())
	}
}

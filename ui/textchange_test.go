package ui

import "testing"

func TestTextSnapshotEditFrom(t *testing.T) {
	b := NewTextBuffer("héllo 漢字 world")
	for _, edit := range []func(){
		func() { b.Replace(1, 2, "e") },
		func() { b.Replace(0, 0, "😀 ") },
		func() { b.Replace(b.Len(), b.Len(), "!") },
		func() { b.Replace(8, 10, "汉字") },
		func() { b.Set("something else") },
		func() { b.Set("") },
	} {
		old := b.Snapshot()
		edit()
		now := b.Snapshot()
		e, ok := now.EditFrom(old)
		if !ok {
			t.Fatalf("no edit from %q to %q", old.String(), now.String())
		}
		s := old.String()
		if got := s[:e.ByteStart] + e.Replacement + s[e.ByteEnd:]; got != now.String() {
			t.Fatalf("%+v of %q gives %q, not %q", e, s, got, now.String())
		}
		if got := old.Slice(0, e.Start) + e.Replacement + old.Slice(e.End, old.Len()); got != now.String() {
			t.Fatalf("%+v in runes of %q gives %q, not %q", e, s, got, now.String())
		}
	}
	b.Set("same")
	old := b.Snapshot()
	b.Set("same")
	if _, ok := b.Snapshot().EditFrom(old); ok {
		t.Fatal("an edit between equal texts")
	}
}

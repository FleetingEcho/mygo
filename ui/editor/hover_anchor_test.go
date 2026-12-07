package editor

import "testing"

func TestHoverCardAnchorUsesRangeMidpoint(t *testing.T) {
	ct := newEditorTest(t, "", "|abcdefghij")
	var left [2]float32
	for i, end := range []int{2, 8} {
		ct.st.ShowHover(2, end, "anchor", nil)
		ct.tt.Frame()
		ct.tt.Frame()
		left[i] = ct.st.ed.parts.hoverAnchor.Bounds().X
	}
	startRect, startOK := ct.st.ed.caretRect(2)
	midRect, midOK := ct.st.ed.caretRect(5)
	if !startOK || !midOK {
		t.Fatal("hover source positions are not laid out")
	}
	got, want := left[1]-left[0], midRect.X-startRect.X
	if delta := got - want; delta < -0.01 || delta > 0.01 {
		t.Fatalf("anchor moved %v for range 2..8, want midpoint delta %v", got, want)
	}
}

func TestChangesSince(t *testing.T) {
	b := NewBuffer("abc")
	since := b.Version()
	b.Edit(Edit{Start: 1, End: 2, Text: "xy"})
	changes, now, ok := b.ChangesSince(since)
	if !ok || len(changes) != 1 || changes[0][0] != (Change{OldStart: 1, OldEnd: 2, NewStart: 1, NewEnd: 3}) || now.Version() != b.Version() {
		t.Fatalf("ChangesSince = %v, %v, %v", changes, now.Version(), ok)
	}
	if _, _, ok := b.ChangesSince(b.Version() + 1); ok {
		t.Fatal("a version to come has changes")
	}
}

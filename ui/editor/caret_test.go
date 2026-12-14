package editor

import "testing"

// With PlainCaret a click only places the caret: nothing is lit and the find
// bar opens empty. A selection still does both. Not parallel: the setting is
// the package's.
func TestPlainCaretLightsAndSeedsNothing(t *testing.T) {
	PlainCaret = true
	defer func() { PlainCaret = false }()
	ct := newEditorTest(t, "", "foo; bar|; foo;")
	ed := &ct.st.ed
	lit := func() string {
		f := &frame{first: 0, last: 0}
		ed.prepare(f)
		return f.occurrence
	}
	if got := lit(); got != "" {
		t.Fatalf("the caret lit %q", got)
	}
	ed.find.show(ed, false)
	if ed.find.query != "" {
		t.Fatalf("the caret seeded find with %q", ed.find.query)
	}
	ed.find.open = false
	ct.st.Select(0, 3)
	if got := lit(); got != "foo" {
		t.Fatalf("the selection lit %q", got)
	}
	ed.find.show(ed, false)
	if ed.find.query != "foo" {
		t.Fatalf("the selection seeded find with %q", ed.find.query)
	}
}

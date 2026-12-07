package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/style"
)

// changeTracker replays a buffer's changes on a copy of its text.
type changeTracker struct {
	version uint64
	text    string
}

func trackChanges(b *TextBuffer) *changeTracker {
	changes, ok := b.ChangesSince(b.Version())
	if !ok {
		panic("no baseline")
	}
	return &changeTracker{version: changes.To, text: b.String()}
}

func (tr *changeTracker) sync(t *testing.T, b *TextBuffer) TextChanges {
	t.Helper()
	changes, ok := b.ChangesSince(tr.version)
	if !ok || changes.From != tr.version {
		t.Fatalf("changes since %d: %+v, %v", tr.version, changes, ok)
	}
	if changes.Reset {
		tr.text = b.String()
	}
	for _, e := range changes.Edits {
		at := func(i int) int { return len(string([]rune(tr.text)[:i])) }
		if e.Start < 0 || e.End < e.Start || e.End > utf8.RuneCountInString(tr.text) ||
			e.ByteStart != at(e.Start) || e.ByteEnd != at(e.End) {
			t.Fatalf("edit %+v of %q", e, tr.text)
		}
		tr.text = tr.text[:e.ByteStart] + e.Replacement + tr.text[e.ByteEnd:]
	}
	tr.version = changes.To
	if tr.text != b.String() {
		t.Fatalf("replayed %q, the buffer holds %q", tr.text, b.String())
	}
	return changes
}

func TestTextBufferChanges(t *testing.T) {
	b := NewTextBuffer("a")
	b.Replace(1, 1, "b")
	if _, ok := b.ChangesSince(0); ok {
		t.Fatal("edits made before anyone followed were recorded")
	}
	b = NewTextBuffer("A😀cafe")
	tr, all := trackChanges(b), trackChanges(b)
	b.Replace(2, 5, "é")
	c := tr.sync(t, b)
	if len(c.Edits) != 1 || c.Edits[0] != (TextEdit{Start: 2, End: 5, ByteStart: 5, ByteEnd: 8, Replacement: "é"}) {
		t.Fatalf("Replace: %+v", c)
	}
	b.ReplaceUTF16(TextInputRange{Start: 3, End: 4}, "😀")
	if c = tr.sync(t, b); c.Edits[0] != (TextEdit{Start: 2, End: 3, ByteStart: 5, ByteEnd: 7, Replacement: "😀"}) {
		t.Fatalf("ReplaceUTF16: %+v", c)
	}
	b.Replace(-3, 100, "z")
	tr.sync(t, b)
	if c = all.sync(t, b); len(c.Edits) != 3 {
		t.Fatalf("all the changes: %+v", c)
	}

	b.Set("after")
	if c = tr.sync(t, b); !c.Reset || len(c.Edits) != 0 {
		t.Fatalf("Set: %+v", c)
	}
	b.Replace(b.Len(), b.Len(), "!")
	if c = tr.sync(t, b); c.Reset || len(c.Edits) != 1 {
		t.Fatalf("after a reset: %+v", c)
	}
	for range textChangeJournalLimit + 20 {
		b.Replace(b.Len(), b.Len(), "x")
	}
	if _, ok := b.ChangesSince(tr.version); ok {
		t.Fatal("a version older than the journal was told")
	}
	if c, ok := b.ChangesSince(b.Version() - 1); !ok || len(c.Edits) != 1 || c.To != b.Version() {
		t.Fatalf("the last change: %+v, %v", c, ok)
	}
	if _, ok := b.ChangesSince(b.Version() + 1); ok {
		t.Fatal("changes since a later version")
	}

	// A view's edit of a version gone changes nothing.
	ver := b.Version()
	b.Replace(0, 0, "p")
	if _, ok := b.commit(ver, rope.Build("widget"), []TextEdit{{Replacement: "widget"}}); ok {
		t.Fatal("a stale edit of a view won")
	}
	if c, _ := b.ChangesSince(b.Version()); len(c.Edits) != 0 {
		t.Fatalf("a refused edit was recorded: %+v", c)
	}
}

func TestTextBufferOffsets(t *testing.T) {
	b := NewTextBuffer("a😀é\nz")
	s := b.Snapshot()
	for byteAt, runeAt := range map[int]int{0: 0, 1: 1, 5: 2, 7: 3, 8: 4, 100: 5, -1: 0} {
		if got := b.RuneOffsetOfByte(byteAt); got != runeAt {
			t.Errorf("RuneOffsetOfByte(%d) = %d, want %d", byteAt, got, runeAt)
		}
	}
	for runeAt, byteAt := range map[int]int{0: 0, 1: 1, 2: 5, 3: 7, 5: 9, 9: 9} {
		if got := s.ByteOffsetOfRune(runeAt); got != byteAt {
			t.Errorf("ByteOffsetOfRune(%d) = %d, want %d", runeAt, got, byteAt)
		}
	}
}

// TestTextBufferChangesOfViews follows what is typed, composed, undone and
// redone in an input and an area editing the buffer.
func TestTextBufferChangesOfViews(t *testing.T) {
	for _, multi := range []bool{false, true} {
		b := NewTextBuffer("A😀cafe")
		tr := trackChanges(b)
		tt := NewTester(func() {
			var el Element
			if multi {
				el = TextAreaBuffer(b).Element
			} else {
				el = TextInputBuffer(b).Element
			}
			el.Label("field").Style(style.Width(300), style.Height(100)).AutoFocus()
		}, 400, 300)
		tt.Type("!")
		if c := tr.sync(t, b); c.Reset {
			t.Fatalf("typing reset: %+v", c)
		}
		tt.Compose("にほ", 2)
		tt.Type("日本")
		tr.sync(t, b)
		for _, name := range []string{"undo", "undo", "redo"} {
			tt.Command(name)
			if c := tr.sync(t, b); c.Reset || len(c.Edits) != 1 {
				t.Fatalf("%s: %+v", name, c)
			}
		}
		tt.Key(Cmd, KeyA)
		tt.Type("new")
		tr.sync(t, b)
		if tr.text != "new" {
			t.Fatalf("multi %v: %q", multi, tr.text)
		}
	}
}

// TestFollowedBufferKeepsCaretAndScroll makes the app's edits of a followed
// buffer where they are: the caret and the view stay with their text.
func TestFollowedBufferKeepsCaretAndScroll(t *testing.T) {
	b := NewTextBuffer(strings.Repeat("line\n", 200) + "tail")
	b.ChangesSince(b.Version())
	tt := NewTester(func() {
		TextAreaBuffer(b).Label("area").Style(style.Width(300), style.Height(100))
	}, 400, 300)
	ed := editOf(t, tt, "area")
	ed.setSelection(500, 504)
	tt.Frame()
	top, topOff := ed.top, ed.topOff
	if top == 0 {
		t.Fatal("the selection did not scroll into view")
	}
	b.Replace(0, 0, "first\nsecond\n")
	tt.Frame()
	if a, z := ed.sel(); a != 513 || z != 517 {
		t.Errorf("selection %d, %d, want 513, 517", a, z)
	}
	if ed.top != top+2 || ed.topOff != topOff {
		t.Errorf("top %d+%v, want %d+%v", ed.top, ed.topOff, top+2, topOff)
	}
	if got := ed.whole(); got != b.String() {
		t.Errorf("the area shows %d bytes, the buffer %d", len(got), b.ByteLen())
	}
	if ed.pending != nil {
		t.Errorf("the app's edits were left to commit: %+v", ed.pending)
	}
}

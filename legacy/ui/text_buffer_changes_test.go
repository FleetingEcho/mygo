package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
)

type textBufferChangeTracker struct {
	version uint64
	text    string
}

func trackTextBufferChanges(b *TextBuffer) textBufferChangeTracker {
	version := b.Version()
	changes, ok := b.ChangesSince(version)
	if !ok {
		panic("cannot establish an initial TextBuffer change baseline")
	}
	return textBufferChangeTracker{version: changes.To, text: b.String()}
}

func (tr *textBufferChangeTracker) sync(t *testing.T, b *TextBuffer) TextChanges {
	t.Helper()
	changes, ok := b.ChangesSince(tr.version)
	if !ok {
		t.Fatalf("changes since %d are unavailable", tr.version)
	}
	if changes.From != tr.version {
		t.Fatalf("changes start at %d, want %d", changes.From, tr.version)
	}
	if changes.Reset {
		tr.text = b.String()
	} else {
		for _, edit := range changes.Edits {
			if edit.Start < 0 || edit.End < edit.Start || edit.End > utf8.RuneCountInString(tr.text) {
				t.Fatalf("invalid rune range [%d,%d) in %q", edit.Start, edit.End, tr.text)
			}
			if edit.ByteStart != len(tr.text[:utf8ByteOfRuneForTest(tr.text, edit.Start)]) ||
				edit.ByteEnd != len(tr.text[:utf8ByteOfRuneForTest(tr.text, edit.End)]) {
				t.Fatalf("byte range [%d,%d) does not match rune range [%d,%d)", edit.ByteStart, edit.ByteEnd, edit.Start, edit.End)
			}
			if edit.ByteStart < 0 || edit.ByteEnd < edit.ByteStart || edit.ByteEnd > len(tr.text) {
				t.Fatalf("invalid byte range [%d,%d)", edit.ByteStart, edit.ByteEnd)
			}
			tr.text = tr.text[:edit.ByteStart] + edit.Replacement + tr.text[edit.ByteEnd:]
		}
	}
	tr.version = changes.To
	if tr.text != b.String() {
		t.Fatalf("replayed changes produced %q, buffer holds %q", tr.text, b.String())
	}
	return changes
}

func utf8ByteOfRuneForTest(s string, index int) int {
	if index <= 0 {
		return 0
	}
	at := 0
	for i := range s {
		if at == index {
			return i
		}
		at++
	}
	return len(s)
}

func TestTextBufferChangeTrackingIsOptIn(t *testing.T) {
	b := NewTextBuffer("a")
	b.Replace(b.Len(), b.Len(), "b")
	version := b.Version()
	if _, ok := b.ChangesSince(0); ok {
		t.Fatal("edits before the first baseline were recorded")
	}
	b.Replace(b.Len(), b.Len(), "c")
	changes, ok := b.ChangesSince(version)
	if !ok || len(changes.Edits) != 1 || changes.Edits[0].Replacement != "c" {
		t.Fatalf("changes after opting in = %+v, %v", changes, ok)
	}
}

func TestTextBufferChangesByteAndRuneRanges(t *testing.T) {
	b := NewTextBuffer("A😀cafe")
	tracker := trackTextBufferChanges(b)
	all := tracker

	b.Replace(2, 5, "é")
	changes := tracker.sync(t, b)
	if len(changes.Edits) != 1 {
		t.Fatalf("Replace recorded %d edits, want 1", len(changes.Edits))
	}
	edit := changes.Edits[0]
	if edit.Start != 2 || edit.End != 5 || edit.ByteStart != 5 || edit.ByteEnd != 8 || edit.Replacement != "é" {
		t.Fatalf("Replace edit = %+v", edit)
	}

	b.ReplaceUTF16(TextInputRange{Start: 3, End: 4}, "😀")
	changes = tracker.sync(t, b)
	edit = changes.Edits[0]
	if edit.Start != 2 || edit.End != 3 || edit.ByteStart != 5 || edit.ByteEnd != 7 || edit.Replacement != "😀" {
		t.Fatalf("ReplaceUTF16 edit = %+v", edit)
	}
	b.Replace(1, 2, "")
	tracker.sync(t, b)
	if got, want := tracker.text, "A😀e"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	if got := all.sync(t, b); len(got.Edits) != 3 {
		t.Fatalf("cumulative edit count = %d, want 3", len(got.Edits))
	}
}

func TestTextBufferChangesCaptureIMEUndoAndRedo(t *testing.T) {
	b := NewTextBuffer("A😀cafe")
	tt := bufferTester(b, true)
	defer tt.rt.close()
	tracker := trackTextBufferChanges(b)
	client := tt.h.ime.Client

	client.ReplaceText(&TextInputRange{Start: 6, End: 7}, "é")
	tt.Frame()
	tracker.sync(t, b)
	client.SetMarkedText(&TextInputRange{Start: 6, End: 7}, "😀", TextInputRange{Start: 2, End: 2})
	tt.Frame()
	tracker.sync(t, b)
	var order platform.InputComposition
	order.End(client)
	order.Replace(client, nil, "e")
	tt.Frame()
	tracker.sync(t, b)
	tt.Key(Cmd, KeyZ)
	tracker.sync(t, b)
	tt.Key(Cmd, KeyZ)
	tracker.sync(t, b)
	tt.Key(Cmd|Shift, KeyZ)
	tracker.sync(t, b)
	if got, want := tracker.text, "A😀café"; got != want {
		t.Fatalf("final text = %q, want %q", got, want)
	}
}

func TestTextBufferChangesCaptureQueuedOperations(t *testing.T) {
	b := NewTextBuffer("abc")
	tt := bufferTester(b, true)
	defer tt.rt.close()
	tracker := trackTextBufferChanges(b)

	// Build a multi-operation frame: commit queued Backspace input together
	// with a typed string.
	tt.rt.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(KeyBackspace)})
	tt.rt.event(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.Key(KeyBackspace)})
	tt.rt.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: "XY"})
	tt.Frame()
	changes := tracker.sync(t, b)
	if got, want := b.String(), "abXY"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	if len(changes.Edits) < 2 {
		t.Fatalf("queued operations produced %+v, want separate edits", changes.Edits)
	}
}

func TestTextBufferChangesResetAndHistoryGap(t *testing.T) {
	b := NewTextBuffer("before")
	tracker := trackTextBufferChanges(b)
	b.Set("after")
	changes := tracker.sync(t, b)
	if !changes.Reset || len(changes.Edits) != 0 {
		t.Fatalf("Set changes = %+v, want full reset", changes)
	}
	b.Replace(b.Len(), b.Len(), "!")
	changes = tracker.sync(t, b)
	if changes.Reset || len(changes.Edits) != 1 || changes.Edits[0].Replacement != "!" {
		t.Fatalf("post-reset changes = %+v", changes)
	}

	for range textChangeJournalLimit + 20 {
		b.Replace(b.Len(), b.Len(), "x")
	}
	if _, ok := b.ChangesSince(0); ok {
		t.Fatal("old journal version did not report a history gap")
	}
	changes, ok := b.ChangesSince(b.Version() - 1)
	if !ok || len(changes.Edits) != 1 || changes.To != b.Version() {
		t.Fatalf("latest changes = %+v, %v", changes, ok)
	}
}

func TestTextBufferChangesCASFailureKeepsProgramEdit(t *testing.T) {
	b := NewTextBuffer("before")
	before := b.Snapshot()
	tracker := trackTextBufferChanges(b)
	b.Replace(0, b.Len(), "program")
	tracker.sync(t, b)
	other := NewTextBuffer("widget").Snapshot()
	if _, ok := b.compareRestore(before, other.root, []TextEdit{{Replacement: "widget"}}); ok {
		t.Fatal("stale widget edit won the compare-and-swap")
	}
	if got := b.String(); got != "program" {
		t.Fatalf("text = %q, want program", got)
	}
	changes, ok := b.ChangesSince(tracker.version)
	if !ok || len(changes.Edits) != 0 || changes.To != tracker.version {
		t.Fatalf("failed CAS added changes: %+v, %v", changes, ok)
	}

	b.Replace(b.Len(), b.Len(), strings.Repeat("!", 1))
	tracker.sync(t, b)
}

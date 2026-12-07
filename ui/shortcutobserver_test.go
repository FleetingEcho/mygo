package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestObserveShortcuts(t *testing.T) {
	var events []ShortcutEvent
	var ran []string
	chosen := NewSignal("one")
	query := NewSignal("")
	open := NewSignal(false)
	tt := NewTester(func() {
		Current().ObserveShortcuts(func(ev ShortcutEvent) { events = append(events, ev) })
		Shortcut(Cmd, KeyK, func() { ran = append(ran, "palette") })
		DescribeShortcut(ShortcutDescriptor{ID: "app/palette", Label: "Open the palette", AlreadyRecorded: true}, Cmd, KeyK)
		TextInput(query).OnSubmit(func() { ran = append(ran, "submit") }).Label("Summary")
		List([]string{"one", "two", "three"}, func(s string) string { return s }, func(s string, r ListRow) {
			Text(s)
		}).Select(chosen).Style(style.Height(120)).Label("Fruit list").
			OnShortcut(0, KeyJ, func() { ran = append(ran, "down") }).
			DescribeShortcut(ShortcutDescriptor{ID: "list/down", Label: "Move down"}, 0, KeyJ)
		Button("Done").OnClick(func() { ran = append(ran, "done") })
		Popover(Box().Label("anchor"), open, func(Element) { Button("Inside").AutoFocus() })
	}, 400, 400)
	take := func() []ShortcutEvent {
		out := events
		events = nil
		return out
	}
	one := func(what string, want ShortcutEvent) {
		t.Helper()
		got := take()
		if len(got) != 1 || got[0] != want {
			t.Fatalf("%s: %+v, want %+v", what, got, want)
		}
	}

	tt.Click("one")
	if got := take(); len(got) != 0 {
		t.Fatalf("a click: %+v", got)
	}
	tt.Key(0, KeyDown)
	one("a list's arrow", ShortcutEvent{Key: KeyDown, Receiver: "Fruit list", Label: "Fruit list"})
	if chosen.Peek() != "two" {
		t.Fatalf("chosen %q", chosen.Peek())
	}
	tt.Key(0, KeyJ)
	one("a described shortcut of an element", ShortcutEvent{Key: KeyJ, Receiver: "Fruit list", ActionID: "list/down", Label: "Move down"})
	tt.Key(Cmd, KeyK)
	one("a window's shortcut", ShortcutEvent{Modifiers: Cmd, Key: KeyK, ActionID: "app/palette", Label: "Open the palette", AlreadyRecorded: true})

	tt.Click("Summary")
	tt.Type("draft")
	tt.Key(0, KeyBackspace)
	tt.Key(0, KeyLeft)
	if got := take(); len(got) != 0 {
		t.Fatalf("editing: %+v", got)
	}
	tt.Key(0, KeyEnter)
	one("a submit", ShortcutEvent{Key: KeyEnter, Receiver: "Summary", Label: "Summary"})

	tt.Focus("Done")
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyTab)
	if got := take(); len(got) != 0 {
		t.Fatalf("a button's Enter and Tab: %+v", got)
	}

	open.Set(true)
	tt.Frame()
	tt.Key(0, KeyEscape)
	if got := take(); len(got) != 1 || got[0].Key != KeyEscape || open.Peek() {
		t.Fatalf("Escape closing a popover: %+v, open %v", got, open.Peek())
	}
	want := []string{"down", "palette", "submit", "done"}
	if len(ran) != len(want) {
		t.Fatalf("ran %q, want %q", ran, want)
	}
}

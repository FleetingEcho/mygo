package ui

import "github.com/egoist/mygo/internal/reactive"

// ShortcutEvent is a key the window's UI took as a command, as
// ObserveShortcuts tells it.
type ShortcutEvent struct {
	Modifiers Modifiers
	Key       Key
	Repeat    bool
	// Receiver is the Label of the element that took the key, "" for one
	// without a Label and for a window's Shortcut.
	Receiver string
	// ActionID, Label and AlreadyRecorded are those of the
	// ShortcutDescriptor of the key (DescribeShortcut); Label is Receiver
	// without one.
	ActionID        string
	Label           string
	AlreadyRecorded bool
}

// ShortcutDescriptor says what a shortcut does, for the observer of
// shortcuts (ObserveShortcuts).
type ShortcutDescriptor struct {
	ID    string
	Label string
	// AlreadyRecorded says the code taking the key logs it itself, so that
	// an observer writing a log leaves it out.
	AlreadyRecorded bool
}

// ObserveShortcuts has fn told of each key the window's UI takes as a
// command: by a widget, as a list's arrows or the Escape closing a popover,
// by an OnKey, OnShortcut or OverlayShortcut, by a window's Shortcut, or
// by a text input submitting (OnSubmit). Typing and editing in text inputs
// and editors, Tab and the arrows moving the focus, and Space and Enter
// clicking a button are not told. fn runs after the key was taken, as a
// handler does; nil stops observing. A log of what the user did from the
// keyboard is its use.
func (c *Context) ObserveShortcuts(fn func(ShortcutEvent)) {
	e := c.e
	if fn == nil {
		e.keyTaken = nil
		return
	}
	e.keyTaken = func(at nodeID, window bool, receiver string, k KeyEvent) {
		ev := ShortcutEvent{Modifiers: k.Mods, Key: k.Key, Repeat: k.Repeat, Receiver: receiver}
		if list := e.described[shortcutPlace{at, window, k.Mods, k.Key}]; len(list) > 0 {
			d := list[len(list)-1]
			ev.ActionID, ev.Label, ev.AlreadyRecorded = d.ID, d.Label, d.AlreadyRecorded
		}
		if ev.Label == "" {
			ev.Label = receiver
		}
		e.handle(func() { fn(ev) })
	}
}

// shortcutPlace is where a shortcut is described: an element, or the
// window's shortcuts made in it.
type shortcutPlace struct {
	at     nodeID
	window bool
	mods   Modifiers
	key    Key
}

// DescribeShortcut says what key pressed with mods does on the element, as
// an OnShortcut, OverlayShortcut or OnSubmit of it has it, to the
// observer of shortcuts, for as long as the element lasts.
//
//	list.OnShortcut(0, ui.KeyJ, down).
//		DescribeShortcut(ui.ShortcutDescriptor{ID: "list/down", Label: "Move down"}, 0, ui.KeyJ)
func (el Element) DescribeShortcut(d ShortcutDescriptor, mods Modifiers, key Key) Element {
	if id := el.node(); id != 0 {
		describeShortcut(el.c.e, shortcutPlace{id, false, mods, key}, d)
	}
	return el
}

// DescribeShortcut says what a window's Shortcut made by the component
// does, for the observer of shortcuts, for as long as the component lasts,
// as Shortcut does.
func DescribeShortcut(d ShortcutDescriptor, mods Modifiers, key Key) {
	c := here()
	if c.parent == 0 {
		panic(madeOutside())
	}
	describeShortcut(c.e, shortcutPlace{c.e.kept(c.parent), true, mods, key}, d)
}

func describeShortcut(e *engine, at shortcutPlace, d ShortcutDescriptor) {
	if e.described == nil {
		e.described = map[shortcutPlace][]*ShortcutDescriptor{}
	}
	p := &d
	e.described[at] = append(e.described[at], p)
	reactive.OnCleanup(func() {
		list := e.described[at]
		for i, o := range list {
			if o == p {
				list = append(list[:i], list[i+1:]...)
				break
			}
		}
		if len(list) == 0 {
			delete(e.described, at)
		} else {
			e.described[at] = list
		}
	})
}

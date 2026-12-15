package ui

// FocusInOverlay reports whether the element with the keyboard focus is in an
// overlay that is open: a menu, a popover or a dialog, which takes the focus as
// it opens and gives it back as it closes. An app that moves the focus after a
// click, as to the control nearest to it, leaves it where this is true: the
// click opened what has it.
func (c *Context) FocusInOverlay() bool {
	e := c.e
	id := e.focused
	for range 1000 { // against cycles of parents
		if id == 0 {
			return false
		}
		parent := e.n(id).parent
		if parent == 0 {
			break
		}
		id = parent
	}
	for _, l := range e.layers {
		if l.root == id && !l.gone {
			return true
		}
	}
	return false
}

// FocusSelectsText reports whether the element with the keyboard focus is text
// the user can select but not edit, as a press on it leaves the focus there:
// Copy and Select All are its own. An app that moves the focus after a click,
// as to the control nearest to it, leaves it where this is true.
func (c *Context) FocusSelectsText() bool {
	e := c.e
	if e.focused == 0 || e.disabledIn(e.focused, 0) {
		return false
	}
	x := e.ext[e.focused]
	if x == nil {
		return false
	}
	switch w := x.widget.(type) {
	case *selScope:
		return true
	case *textNode:
		// A text selected on its own, or one of a Selectable container,
		// which a press gives the focus.
		return w.selectable || e.scopeOfText(e.focused) != nil
	case *textEdit:
		return w.readOnly
	}
	return e.scopeOfText(e.focused) != nil
}

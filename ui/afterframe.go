package ui

// frameHooks are the AfterFrame functions of a window.
type frameHooks struct {
	fns []*func()
	// gone says the last hook left: its dispatcher does nothing more.
	gone bool
}

// framedHooks are the hooks of the windows that have any.
var framedHooks = map[*engine]*frameHooks{}

// AfterFrame runs fn after each frame the window lays out and presents, for
// as long as the component calling it lasts: for what is placed by where the
// frame put other things, as a menu beside a caret an element drew itself.
// fn reads the layout (Element.Bounds) and sets signals, which the next
// frame shows; a value set as it was makes no frame.
func AfterFrame(fn func()) {
	e := Current().e
	h := framedHooks[e]
	if h == nil {
		h = &frameHooks{}
		framedHooks[e] = h
		e.afterFrame(func() {
			if h.gone {
				return
			}
			for _, hook := range h.fns {
				e.handle(*hook)
			}
		})
	}
	hook := &fn
	h.fns = append(h.fns, hook)
	OnCleanup(func() {
		for i, x := range h.fns {
			if x == hook {
				// A new slice: a frame may be going through the old one.
				h.fns = append(h.fns[:i:i], h.fns[i+1:]...)
				break
			}
		}
		if len(h.fns) == 0 {
			h.gone = true
			delete(framedHooks, e)
		}
	})
}

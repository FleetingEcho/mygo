package ui

import "time"

// wheelDuration is how long a notch of a mouse wheel scrolls: along a
// short ease out, as browsers scroll them, rather than the whole notch at
// once.
const wheelDuration = 150 * time.Millisecond

// wheelGlide is the notches of a wheel on their way through a scroll
// container: it scrolls dx, dy in all from start, along an ease out, to
// the offset toX, toY, and left the offset at lastX, lastY in the last
// frame. What moves the content meanwhile moves where it goes by as much,
// so that it does not throw it off; it lands on toX, toY exactly,
// whatever the frames it took.
//
// A list is moved by steps instead, doneX, doneY of dx, dy so far: where
// it says it is scrolled counts the rows above as estimated, which changes
// as they are measured or forgotten without the rows in view moving.
type wheelGlide struct {
	id           nodeID
	gen          uint32
	start        time.Time
	dx, dy       float32
	toX, toY     float32
	lastX, lastY float32
	doneX, doneY float32
}

// wheeler is a virtual list (List, GridView), which scrolls its rows by
// its own offsets rather than the node's: the notches of a wheel glide
// through them.
type wheeler interface {
	// notch returns how far a notch of dx, dy scrolls the rows, 0, 0
	// where they cannot move; wheelAt returns where they are scrolled,
	// and wheelBy scrolls them, reporting whether they moved.
	notch(dx, dy float32) (float32, float32)
	wheelAt() (x, y float32)
	wheelBy(dx, dy float32) bool
}

// wheelAt returns where container id is scrolled, as its notches move it.
func (e *engine) wheelAt(id nodeID) (float32, float32) {
	x := e.x(id)
	if w, ok := x.virt.(wheeler); ok {
		return w.wheelAt()
	}
	return x.scrollX, x.scrollY
}

// wheelScroll scrolls container id by a notch of dx, dy smoothly, on top
// of what notches on their way there have left to go.
func (e *engine) wheelScroll(id nodeID, dx, dy float32) {
	// It takes over from a scroll on its way (ScrollTo, ScrollIntoView),
	// as the content scrolled by the wheel at once does (scrollBy).
	e.stopScroll(id)
	now := e.clock()
	for i := range e.wheels {
		g := &e.wheels[i]
		if g.id != id || g.gen != e.n(id).gen {
			continue
		}
		// The notch goes on from where the ease is by now, not from
		// where the last frame left the content: a fast wheel's notches
		// come just before each frame, and starting each over from
		// there would leave every frame almost nothing to move. Reversed,
		// it turns at once, from where the content is.
		ax, ay := e.wheelAt(id)
		g.shifted(ax, ay)
		if _, ok := e.x(id).virt.(wheeler); ok {
			// A list is moved by steps (doneX, doneY of dx, dy), so the notch
			// goes on from where the ease is by now, as for the rest, and
			// what the steps still owe the ease is carried over. Reversed, it
			// turns at once, from where the content is.
			ease := g.eased(now)
			remX, remY := g.dx*(1-ease), g.dy*(1-ease)
			owedX, owedY := g.dx*ease-g.doneX, g.dy*ease-g.doneY
			if remX*dx < 0 {
				remX, owedX = 0, 0
			}
			if remY*dy < 0 {
				remY, owedY = 0, 0
			}
			g.start = now
			g.dx, g.dy = remX+dx, remY+dy
			g.doneX, g.doneY = -owedX, -owedY
			e.wake()
			return
		}
		rest := 1 - g.eased(now)
		fx, fy := g.toX-g.dx*rest, g.toY-g.dy*rest
		if (g.toX-fx)*dx < 0 {
			fx, g.toX = ax, ax
		}
		if (g.toY-fy)*dy < 0 {
			fy, g.toY = ay, ay
		}
		g.start = now
		g.toX, g.toY = g.toX+dx, g.toY+dy
		g.dx, g.dy = g.toX-fx, g.toY-fy
		e.wake()
		return
	}
	e.wheels = append(e.wheels, e.newWheelGlide(id, now, dx, dy))
	e.wake()
}

// newWheelGlide starts a glide of container id by dx, dy from where it
// is scrolled.
func (e *engine) newWheelGlide(id nodeID, now time.Time, dx, dy float32) wheelGlide {
	x, y := e.wheelAt(id)
	return wheelGlide{id: id, gen: e.n(id).gen, start: now, dx: dx, dy: dy,
		toX: x + dx, toY: y + dy, lastX: x, lastY: y}
}

// shifted moves where the glide goes by what moved the content since
// its last frame, which is at x, y.
func (g *wheelGlide) shifted(x, y float32) {
	g.toX += x - g.lastX
	g.toY += y - g.lastY
	g.lastX, g.lastY = x, y
}

// eased returns how far along its ease the glide is at now, from 0 to 1.
func (g *wheelGlide) eased(now time.Time) float32 {
	el := now.Sub(g.start)
	if el >= wheelDuration {
		return 1
	}
	f := float32(max(el, 0)) / float32(wheelDuration)
	return 1 - (1-f)*(1-f)*(1-f)
}

// glideWheels moves the containers that notches of a wheel scroll to the
// frame's time.
func (e *engine) glideWheels(now time.Time) {
	kept := e.wheels[:0]
	for _, g := range e.wheels {
		if !e.alive(g.id, g.gen) {
			continue
		}
		if now.Before(g.start) {
			// A notch came while this frame waited for the display, so the
			// frame's time is before the glide's: the glide starts with
			// it, as an animation starts with the first frame that shows
			// it, and its frames' times move it only forward.
			g.start = now
		}
		f := g.eased(now)
		if w, ok := e.x(g.id).virt.(wheeler); ok {
			// A list moves its rows, which its next layout keeps within
			// the content as it measures them.
			ddx, ddy := g.dx*f-g.doneX, g.dy*f-g.doneY
			g.doneX, g.doneY = g.dx*f, g.dy*f
			still := ddx == 0 && ddy == 0
			// It stops there, or at the end of the content.
			if (still || w.wheelBy(ddx, ddy)) && f < 1 {
				kept = append(kept, g)
			}
			continue
		}
		x0, y0 := e.wheelAt(g.id)
		g.shifted(x0, y0)
		// Where the ease puts it, which at its end is toX, toY.
		x, y := g.toX, g.toY
		if f < 1 {
			x, y = g.toX-g.dx*(1-f), g.toY-g.dy*(1-f)
		}
		ddx, ddy := x-x0, y-y0
		e.scrollBy(g.id, ddx, ddy)
		g.lastX, g.lastY = e.wheelAt(g.id)
		moved := g.lastX != x0 || g.lastY != y0
		// It stops there, or at the end of the content.
		if f < 1 && (moved || ddx == 0 && ddy == 0) {
			kept = append(kept, g)
		}
	}
	e.wheels = kept
	if len(kept) > 0 {
		e.rehover()
	}
}

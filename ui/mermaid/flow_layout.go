package mermaid

import (
	"cmp"
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
)

// A flowchart is laid out in layers, as Sugiyama's method does: the edges
// that close a cycle are turned around, each node takes the rank after those
// that lead to it, an edge across ranks gets a point in each, the nodes of a
// rank are ordered to cross little, and then placed near their neighbors.
// The layout is of ranks going down; the other directions mirror it.

// vertex is a node of the layout, or a point of an edge between ranks.
type vertex struct {
	node  int // the graph's node, or -1
	group *flowGroup
	rank  int
	// across and along are its size across the ranks' flow and along it.
	across, along float32
	at            float32 // its center across the flow
	up, down      []int
}

type flowLayout struct {
	g        *flowGraph
	vertices []vertex
	ranks    [][]int
	// paths are the vertices of each edge, from its from to its to; flipped
	// edges were turned around to rank them.
	paths   [][]int
	flipped []bool
}

const (
	nodeGap    = 32 // between nodes of a rank
	pointGap   = 14 // beside the point of an edge
	rankGap    = 44 // between ranks
	groupPad   = 14
	flowMargin = 12
)

func (d *Diagram) flowchart(lines []statement) error {
	g, err := parseFlow(lines)
	if err != nil {
		return err
	}
	return d.layoutGraph(g)
}

// layoutGraph draws a graph of nodes and links, as a flowchart, a state, a
// class or an entity diagram is.
func (d *Diagram) layoutGraph(g *flowGraph) error {
	sideways := g.direction == "LR" || g.direction == "RL"
	labels := make([]label, len(g.nodes))
	l := &flowLayout{g: g}
	for i, n := range g.nodes {
		var w, h float32
		if n.table != nil {
			w, h = d.measureTable(n.table)
		} else {
			labels[i] = d.measure(n.label, 1, false)
			w, h = nodeSize(n.shape, labels[i], d.size)
		}
		v := vertex{node: i, group: n.group, across: w, along: h}
		if sideways {
			v.across, v.along = h, w
		}
		l.vertices = append(l.vertices, v)
	}
	edgeLabels := make([]label, len(g.edges))
	labelled := false
	for i, e := range g.edges {
		edgeLabels[i] = d.measure(e.label, 0.9, false)
		labelled = labelled || e.label != "" || e.fromText != "" || e.toText != ""
	}
	if err := l.rank(labelled); err != nil {
		return err
	}
	// The middle point of an edge holds its label.
	for i, path := range l.paths {
		if edgeLabels[i].h > 0 && len(path) > 2 {
			v := &l.vertices[path[len(path)/2]]
			v.across, v.along = edgeLabels[i].w+8, edgeLabels[i].h
			if sideways {
				v.across, v.along = v.along, v.across
			}
		}
	}
	l.order()
	l.place()
	d.drawFlow(l, labels, edgeLabels)
	return nil
}

// nodeSize returns the size of a shape around a label.
func nodeSize(shape shapeKind, l label, size float32) (w, h float32) {
	w, h = l.w+size*2, l.h+size
	switch shape {
	case shapeStart, shapeEnd:
		return size * 1.3, size * 1.3
	case shapeBar:
		return size * 5, size * 0.55
	case shapeCircle:
		w = max(w, h)
		h = w
	case shapeDiamond:
		// The label fits the rectangle inside the diamond.
		w, h = l.w+l.h+size*2, (l.w+l.h)*0.55+size*1.4
		w, h = max(w, h), min(max(w, h)*0.75, h)
	case shapeHexagon, shapeSlant, shapeBackSlant, shapeTrapezoid, shapeInverted, shapeFlag, shapeStadium:
		w += size
	case shapeCylinder:
		h += size
	case shapeSubroutine:
		w += 14
	}
	return max(w, size*3), h
}

// rank gives each vertex its rank and each edge its points. With labelled,
// every edge spans two ranks or more, for a point to hold a label.
func (l *flowLayout) rank(labelled bool) error {
	g := l.g
	out := make([][]int, len(g.nodes))
	for i, e := range g.edges {
		if e.from != e.to {
			out[e.from] = append(out[e.from], i)
		}
	}
	l.flipped = make([]bool, len(g.edges))
	state := make([]uint8, len(g.nodes)) // 1 on the path, 2 done
	var visit func(n int)
	visit = func(n int) {
		state[n] = 1
		for _, i := range out[n] {
			switch to := g.edges[i].to; state[to] {
			case 0:
				visit(to)
			case 1:
				l.flipped[i] = true
			}
		}
		state[n] = 2
	}
	for n := range g.nodes {
		if state[n] == 0 {
			visit(n)
		}
	}
	ends := func(i int) (int, int) {
		if l.flipped[i] {
			return g.edges[i].to, g.edges[i].from
		}
		return g.edges[i].from, g.edges[i].to
	}
	span := func(i int) int {
		n := g.edges[i].length
		if labelled {
			n *= 2
		}
		return n
	}
	// The longest path from a source, in topological order.
	waiting := make([]int, len(g.nodes))
	next := make([][]int, len(g.nodes))
	for i, e := range g.edges {
		if e.from != e.to {
			a, b := ends(i)
			waiting[b]++
			next[a] = append(next[a], i)
		}
	}
	var queue []int
	for n := range g.nodes {
		if waiting[n] == 0 {
			queue = append(queue, n)
		}
	}
	for head := 0; head < len(queue); head++ {
		n := queue[head]
		for _, i := range next[n] {
			_, b := ends(i)
			l.vertices[b].rank = max(l.vertices[b].rank, l.vertices[n].rank+span(i))
			if waiting[b]--; waiting[b] == 0 {
				queue = append(queue, b)
			}
		}
	}
	// A source sits just before what it leads to.
	for k := len(queue) - 1; k >= 0; k-- {
		n := queue[k]
		lead, fed := math.MaxInt, false
		for i, e := range g.edges {
			if e.from == e.to {
				continue
			}
			a, b := ends(i)
			fed = fed || b == n
			if a == n {
				lead = min(lead, l.vertices[b].rank-span(i))
			}
		}
		if !fed && lead != math.MaxInt {
			l.vertices[n].rank = lead
		}
	}
	l.paths = make([][]int, len(g.edges))
	for i, e := range g.edges {
		if e.from == e.to {
			l.paths[i] = []int{e.from}
			continue
		}
		a, b := ends(i)
		path := []int{a}
		group := l.vertices[a].group
		if l.vertices[b].group != group {
			group = nil
		}
		for r := l.vertices[a].rank + 1; r < l.vertices[b].rank; r++ {
			path = append(path, len(l.vertices))
			l.vertices = append(l.vertices, vertex{node: -1, rank: r, group: group, across: 2})
			if len(l.vertices) > 8*maxElements {
				return errTooLarge
			}
		}
		path = append(path, b)
		for k := 1; k < len(path); k++ {
			l.vertices[path[k-1]].down = append(l.vertices[path[k-1]].down, path[k])
			l.vertices[path[k]].up = append(l.vertices[path[k]].up, path[k-1])
		}
		if l.flipped[i] {
			slices.Reverse(path)
		}
		l.paths[i] = path
	}
	count := 0
	for _, v := range l.vertices {
		count = max(count, v.rank+1)
	}
	l.ranks = make([][]int, count)
	for i, v := range l.vertices {
		l.ranks[v.rank] = append(l.ranks[v.rank], i)
	}
	return nil
}

// order sorts each rank by the mean position of the neighbors in the rank
// before, sweeping down and up, keeping the members of a group together, and
// keeps the order that crossed least.
func (l *flowLayout) order() {
	pos := make([]float64, len(l.vertices))
	index := func() {
		for _, rank := range l.ranks {
			for k, v := range rank {
				pos[v] = float64(k)
			}
		}
	}
	index()
	crossings := func() int {
		n := 0
		for _, rank := range l.ranks {
			var seen []float64
			for _, v := range rank {
				below := make([]float64, 0, len(l.vertices[v].down))
				for _, u := range l.vertices[v].down {
					below = append(below, pos[u])
				}
				slices.Sort(below)
				for _, p := range below {
					for _, q := range seen {
						if q > p {
							n++
						}
					}
				}
				seen = append(seen, below...)
			}
		}
		return n
	}
	best, bestN := cloneRanks(l.ranks), crossings()
	for sweep := range 8 {
		down := sweep%2 == 0
		for k := range l.ranks {
			r := k
			if !down {
				r = len(l.ranks) - 1 - k
			}
			keys := map[int]float64{}
			for _, v := range l.ranks[r] {
				near := l.vertices[v].up
				if !down {
					near = l.vertices[v].down
				}
				keys[v] = pos[v]
				if len(near) > 0 {
					sum := 0.0
					for _, u := range near {
						sum += pos[u]
					}
					keys[v] = sum / float64(len(near))
				}
			}
			// A group goes where its members' mean is.
			means, counts := map[*flowGroup]float64{}, map[*flowGroup]int{}
			for _, v := range l.ranks[r] {
				for gr := l.vertices[v].group; gr != nil; gr = gr.parent {
					means[gr] += keys[v]
					counts[gr]++
				}
			}
			chain := func(v int) []*flowGroup {
				var out []*flowGroup
				for gr := l.vertices[v].group; gr != nil; gr = gr.parent {
					out = append(out, gr)
				}
				slices.Reverse(out)
				return out
			}
			slices.SortStableFunc(l.ranks[r], func(a, b int) int {
				ga, gb := chain(a), chain(b)
				i := 0
				for i < len(ga) && i < len(gb) && ga[i] == gb[i] {
					i++
				}
				ka, kb, oa, ob := keys[a], keys[b], 0, 0
				if i < len(ga) {
					ka, oa = means[ga[i]]/float64(counts[ga[i]]), ga[i].order
				}
				if i < len(gb) {
					kb, ob = means[gb[i]]/float64(counts[gb[i]]), gb[i].order
				}
				return cmp.Or(cmp.Compare(ka, kb), cmp.Compare(oa, ob))
			})
			for i, v := range l.ranks[r] {
				pos[v] = float64(i)
			}
		}
		if n := crossings(); n < bestN {
			best, bestN = cloneRanks(l.ranks), n
		}
	}
	l.ranks = best
}

func cloneRanks(r [][]int) [][]int {
	out := make([][]int, len(r))
	for i := range r {
		out[i] = slices.Clone(r[i])
	}
	return out
}

// gap is the room between two neighbors of a rank.
func (l *flowLayout) gap(a, b int) float32 {
	va, vb := &l.vertices[a], &l.vertices[b]
	g := float32(nodeGap)
	if va.node < 0 || vb.node < 0 {
		g = pointGap
	}
	// Room for the boxes of the groups between them.
	for _, v := range [2][2]*vertex{{va, vb}, {vb, va}} {
		for gr := v[0].group; gr != nil && !within(v[1].group, gr); gr = gr.parent {
			g += groupPad
		}
	}
	return g
}

func within(g, outer *flowGroup) bool {
	for ; g != nil; g = g.parent {
		if g == outer {
			return true
		}
	}
	return false
}

// place puts the vertices across the flow: packed in order, then moved
// toward the mean of their neighbors as far as their rank lets them.
func (l *flowLayout) place() {
	for _, rank := range l.ranks {
		x := float32(0)
		for k, v := range rank {
			if k > 0 {
				x += l.gap(rank[k-1], v)
			}
			l.vertices[v].at = x + l.vertices[v].across/2
			x += l.vertices[v].across
		}
		for _, v := range rank {
			l.vertices[v].at -= x / 2
		}
	}
	for sweep := range 24 {
		down := sweep%2 == 0
		for k := range l.ranks {
			r := k
			if !down {
				r = len(l.ranks) - 1 - k
			}
			rank := l.ranks[r]
			want := make([]float32, len(rank))
			weight := make([]float32, len(rank))
			for i, v := range rank {
				near := l.vertices[v].up
				if !down || len(near) == 0 {
					near = l.vertices[v].down
				}
				want[i], weight[i] = l.vertices[v].at, 0.01
				if len(near) > 0 {
					sum := float32(0)
					for _, u := range near {
						sum += l.vertices[u].at
					}
					want[i], weight[i] = sum/float32(len(near)), 1
					// The points of a long edge hold their line straight.
					if l.vertices[v].node < 0 {
						weight[i] = 4
					}
				}
			}
			l.settle(rank, want, weight)
		}
	}
}

// settle places the vertices of a rank as near to want as their order and
// gaps allow, by pooling the neighbors that would overlap.
func (l *flowLayout) settle(rank []int, want, weight []float32) {
	offset := make([]float32, len(rank))
	for i := 1; i < len(rank); i++ {
		a, b := rank[i-1], rank[i]
		offset[i] = offset[i-1] + l.vertices[a].across/2 + l.gap(a, b) + l.vertices[b].across/2
	}
	type pool struct {
		sum, weight float32
		n           int
	}
	var pools []pool
	for i := range rank {
		p := pool{(want[i] - offset[i]) * weight[i], weight[i], 1}
		for len(pools) > 0 {
			q := pools[len(pools)-1]
			if q.sum/q.weight <= p.sum/p.weight {
				break
			}
			p = pool{p.sum + q.sum, p.weight + q.weight, p.n + q.n}
			pools = pools[:len(pools)-1]
		}
		pools = append(pools, p)
	}
	i := 0
	for _, p := range pools {
		for range p.n {
			l.vertices[rank[i]].at = p.sum/p.weight + offset[i]
			i++
		}
	}
}

func (d *Diagram) drawFlow(l *flowLayout, labels, edgeLabels []label) {
	g := l.g
	// The ranks along the flow.
	along := make([]float32, len(l.ranks))
	y := float32(0)
	gap := float32(rankGap)
	if len(edgeLabels) > 0 && slices.ContainsFunc(edgeLabels, func(x label) bool { return x.h > 0 }) {
		gap = rankGap / 2
	}
	groupGap := float32(len(g.groups)) * d.size
	gap += min(groupGap, 2*d.size)
	for r, rank := range l.ranks {
		h := float32(0)
		for _, v := range rank {
			h = max(h, l.vertices[v].along)
		}
		along[r] = y + h/2
		y += h + gap
	}
	length := y - gap
	// at places a vertex in the diagram's plane, as its direction turns it.
	at := func(v int) point {
		a, f := l.vertices[v].at, along[l.vertices[v].rank]
		switch g.direction {
		case "BT":
			return point{a, length - f}
		case "LR":
			return point{f, a}
		case "RL":
			return point{length - f, a}
		}
		return point{a, f}
	}
	boxes := make([]ui.Rect, len(g.nodes))
	for i := range g.nodes {
		c := at(i)
		w, h := l.vertices[i].across, l.vertices[i].along
		if g.direction == "LR" || g.direction == "RL" {
			w, h = h, w
		}
		boxes[i] = ui.Rect{X: c.x - w/2, Y: c.y - h/2, W: w, H: h}
	}
	// The groups behind all, the outer ones first: a box around its members.
	type box struct {
		r     ui.Rect
		title label
	}
	groups := map[*flowGroup]*box{}
	for i := len(g.groups) - 1; i >= 0; i-- {
		gr := g.groups[i]
		var r ui.Rect
		for k, n := range g.nodes {
			if n.group == gr {
				r = union(r, boxes[k])
			}
		}
		for _, inner := range g.groups {
			if inner.parent == gr && groups[inner] != nil {
				r = union(r, groups[inner].r)
			}
		}
		if r.W == 0 {
			continue
		}
		title := d.measure(gr.title, 0.9, true)
		w := max(r.W+2*groupPad, title.w+2*groupPad)
		r = ui.Rect{X: r.X + r.W/2 - w/2, Y: r.Y - groupPad - title.h, W: w, H: r.H + 2*groupPad + title.h}
		groups[gr] = &box{r, title}
	}
	for _, gr := range g.groups {
		if b := groups[gr]; b != nil {
			d.shape(shapeRound, b.r, colorPanel, colorLine)
			d.text(b.title, b.r.X+b.r.W/2, b.r.Y+4+b.title.h/2, colorMuted)
		}
	}
	type placed struct {
		l label
		p point
	}
	var over []placed
	for i, e := range g.edges {
		if e.hidden {
			continue
		}
		path := l.paths[i]
		var pts []point
		if e.from == e.to {
			// A loop on the node's right side.
			r := boxes[e.from]
			x, cy := r.X+r.W, r.Y+r.H/2
			pts = []point{{x, cy - r.H/5}, {x + 28, cy - r.H/3}, {x + 28, cy + r.H/3}, {x, cy + r.H/5}}
			if edgeLabels[i].h > 0 {
				over = append(over, placed{edgeLabels[i], point{x + 32 + edgeLabels[i].w/2, cy}})
			}
		} else {
			for _, v := range path {
				pts = append(pts, at(v))
			}
			first, last := g.nodes[e.from], g.nodes[e.to]
			from, fromShape := boxes[e.from], first.shape
			to, toShape := boxes[e.to], last.shape
			if b := groups[e.fromGroup]; b != nil {
				from, fromShape = b.r, shapeRect
				for len(pts) > 2 && inside(from, pts[1]) {
					pts = slices.Delete(pts, 1, 2)
				}
				pts[0] = point{from.X + from.W/2, from.Y + from.H/2}
			}
			if b := groups[e.toGroup]; b != nil {
				to, toShape = b.r, shapeRect
				for len(pts) > 2 && inside(to, pts[len(pts)-2]) {
					pts = slices.Delete(pts, len(pts)-2, len(pts)-1)
				}
				pts[len(pts)-1] = point{to.X + to.W/2, to.Y + to.H/2}
			}
			start := clip(fromShape, from, pts[1])
			pts[len(pts)-1] = clip(toShape, to, pts[len(pts)-2])
			pts[0] = start
			if edgeLabels[i].h > 0 {
				mid := at(path[len(path)/2])
				if len(path) == 2 {
					mid = point{(pts[0].x + pts[1].x) / 2, (pts[0].y + pts[1].y) / 2}
				}
				over = append(over, placed{edgeLabels[i], mid})
			}
		}
		width := float32(1.25)
		if e.thick {
			width = 2.75
		}
		d.line(pts, width, e.dashed, true, colorLine)
		d.arrow(e.headTo, pts[len(pts)-2], pts[len(pts)-1], colorLine)
		d.arrow(e.headFrom, pts[1], pts[0], colorLine)
		for _, end := range [2]struct {
			text        string
			at, towards point
		}{{e.fromText, pts[0], pts[1]}, {e.toText, pts[len(pts)-1], pts[len(pts)-2]}} {
			if end.text == "" {
				continue
			}
			l := d.measure(end.text, 0.85, false)
			p := toward(end.at, end.towards, 22)
			over = append(over, placed{l, point{p.x + l.w/2 + 6, p.y}})
		}
	}
	for i, n := range g.nodes {
		r := boxes[i]
		if n.table != nil {
			d.drawTable(n.table, r)
			continue
		}
		switch n.shape {
		case shapeStart, shapeBar:
			d.shape(n.shape, r, colorLine, colorNone)
			continue
		case shapeEnd:
			d.shape(shapeCircle, r, colorBackground, colorLine)
			d.shape(shapeStart, ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}, colorLine, colorNone)
			continue
		case shapeNote:
			d.shape(shapeNote, r, colorPanel, colorLine)
			d.text(labels[i], r.X+r.W/2, r.Y+r.H/2, colorText)
			continue
		}
		d.shape(n.shape, r, colorFill, colorBorder)
		cy := r.Y + r.H/2
		if n.shape == shapeCylinder {
			cy += min(r.H/6, 9) / 2
		}
		d.text(labels[i], r.X+r.W/2, cy, colorText)
	}
	// Labels over the lines they name.
	for _, p := range over {
		d.shape(shapeRect, ui.Rect{X: p.p.x - p.l.w/2 - 3, Y: p.p.y - p.l.h/2, W: p.l.w + 6, H: p.l.h}, colorBackground, colorNone)
		d.text(p.l, p.p.x, p.p.y, colorText)
	}
	d.frame(flowMargin)
}

func inside(r ui.Rect, p point) bool {
	return p.x >= r.X && p.x <= r.X+r.W && p.y >= r.Y && p.y <= r.Y+r.H
}

// clip returns where the line from the middle of a shape toward to leaves it.
func clip(shape shapeKind, r ui.Rect, to point) point {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	dx, dy := to.x-cx, to.y-cy
	if dx == 0 && dy == 0 {
		return point{cx, cy}
	}
	ax, ay := abs(dx)/(r.W/2), abs(dy)/(r.H/2)
	var k float32
	switch shape {
	case shapeDiamond:
		k = 1 / (ax + ay)
	case shapeCircle, shapeStart, shapeEnd:
		k = 1 / float32(math.Hypot(float64(ax), float64(ay)))
	default:
		k = 1 / max(ax, ay)
	}
	return point{cx + dx*k, cy + dy*k}
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func union(a, b ui.Rect) ui.Rect {
	if a.W == 0 {
		return b
	}
	if b.W == 0 {
		return a
	}
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return ui.Rect{X: x, Y: y, W: max(a.X+a.W, b.X+b.W) - x, H: max(a.Y+a.H, b.Y+b.H) - y}
}

// frame moves the items so that all of them are within the diagram, margin
// around them, and sets its size.
func (d *Diagram) frame(margin float32) {
	var all ui.Rect
	for i := range d.items {
		it := &d.items[i]
		r := it.r
		if len(it.points) > 0 {
			x0, y0, x1, y1 := it.points[0].x, it.points[0].y, it.points[0].x, it.points[0].y
			for _, p := range it.points {
				x0, y0, x1, y1 = min(x0, p.x), min(y0, p.y), max(x1, p.x), max(y1, p.y)
			}
			r = ui.Rect{X: x0, Y: y0, W: max(x1-x0, 1), H: max(y1-y0, 1)}
		}
		all = union(all, r)
	}
	dx, dy := margin-all.X, margin-all.Y
	for i := range d.items {
		it := &d.items[i]
		it.r.X, it.r.Y = it.r.X+dx, it.r.Y+dy
		for k := range it.points {
			it.points[k].x, it.points[k].y = it.points[k].x+dx, it.points[k].y+dy
		}
	}
	d.width, d.height = all.W+2*margin, all.H+2*margin
}

package mermaid

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

type branch struct {
	indent   int
	label    label
	shape    shapeKind
	children []*branch
	w, h     float32
	// tall is the room the branch and those under it take.
	tall float32
}

const (
	branchGap = 10
	levelGap  = 36
)

// mindmapNode reads a node: id[square], id(rounded), id((circle)), a bang, a
// cloud, id{{hexagon}} or bare text.
func mindmapNode(s string) (string, shapeKind) {
	for _, b := range []struct {
		open, close string
		shape       shapeKind
	}{{"((", "))", shapeCircle}, {"))", "((", shapeHexagon}, {"{{", "}}", shapeHexagon},
		{"[", "]", shapeRect}, {")", "(", shapeStadium}, {"(", ")", shapeRound}} {
		if i := strings.Index(s, b.open); i >= 0 && strings.HasSuffix(s, b.close) && len(s)-len(b.close) >= i+len(b.open) &&
			!strings.ContainsAny(s[:i], " \t") {
			return labelText(s[i+len(b.open) : len(s)-len(b.close)]), b.shape
		}
	}
	return labelText(s), shapeStadium
}

// mindmap reads the branches from their indentation, and draws the root in
// the middle with its branches to the right and to the left.
func (d *Diagram) mindmap(source string) error {
	var root *branch
	var open []*branch
	seen, front, count := false, false, 0
	for i, line := range strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if t == "---" && (front || !seen) {
			front = !front
			continue
		}
		if front || t == "" || strings.HasPrefix(t, "%%") || strings.HasPrefix(t, "::icon") || strings.HasPrefix(t, ":::") {
			continue
		}
		if !seen {
			seen = t == "mindmap"
			if !seen {
				return statement{line: i + 1}.errorf("unknown statement %q", t)
			}
			continue
		}
		indent := len(strings.ReplaceAll(line, "\t", "    ")) - len(strings.TrimLeft(strings.ReplaceAll(line, "\t", "    "), " "))
		text, shape := mindmapNode(t)
		b := &branch{indent: indent, shape: shape}
		b.label = d.measure(text, 0.95, root == nil)
		b.w, b.h = nodeSize(shape, b.label, d.size)
		if count++; count > maxElements {
			return errTooLarge
		}
		for len(open) > 0 && open[len(open)-1].indent >= indent {
			open = open[:len(open)-1]
		}
		switch {
		case root == nil:
			root = b
		case len(open) == 0:
			return statement{line: i + 1}.errorf("a second root")
		default:
			parent := open[len(open)-1]
			parent.children = append(parent.children, b)
		}
		open = append(open, b)
		if len(open) > 32 {
			return errTooLarge
		}
	}
	if root == nil {
		return statement{line: 1}.errorf("no nodes")
	}
	root.measureBranch()
	// The first half of the branches go right, the rest left.
	half, sum, total := 0, float32(0), float32(0)
	for _, c := range root.children {
		total += c.tall
	}
	for half < len(root.children) && sum < total/2 {
		sum += root.children[half].tall
		half++
	}
	d.shape(root.shape, ui.Rect{X: -root.w / 2, Y: -root.h / 2, W: root.w, H: root.h}, colorFill, colorBorder)
	d.text(root.label, 0, 0, colorText)
	d.branches(root.children[:half], 0, root.w/2, 0, 1)
	d.branches(root.children[half:], half, -root.w/2, 0, -1)
	d.frame(flowMargin)
	return nil
}

func (b *branch) measureBranch() {
	var under float32
	for i, c := range b.children {
		c.measureBranch()
		if i > 0 {
			under += branchGap
		}
		under += c.tall
	}
	b.tall = max(b.h, under)
}

// branches draws the branches of a node whose side is at (x, y), to the right
// when dir is 1 and to the left when -1, in the color of their first branch.
func (d *Diagram) branches(children []*branch, color int, x, y, dir float32) {
	total := float32(-branchGap)
	for _, c := range children {
		total += c.tall + branchGap
	}
	top := y - total/2
	for i, c := range children {
		// A negative color is the one of the branch this grows from.
		n := -1 - color
		if color >= 0 {
			n = color + i
		}
		cy := top + c.tall/2
		near := x + dir*levelGap
		mid := x + dir*levelGap/2
		d.line([]point{{x, y}, {mid, y}, {mid, cy}, {near, cy}}, 1.5, false, true, colorLine)
		left := min(near, near+dir*c.w)
		r := ui.Rect{X: left, Y: cy - c.h/2, W: c.w, H: c.h}
		d.items = append(d.items, item{kind: itemSeries, shape: c.shape, r: r, series: n, alpha: 0.22})
		d.text(c.label, r.X+r.W/2, cy, colorText)
		d.branches(c.children, -1-n, near+dir*c.w, cy, dir)
		top += c.tall + branchGap
	}
}

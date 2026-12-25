// Package mermaid lays out and draws Mermaid flowcharts and sequence
// diagrams in Go, without a browser:
//
//	d, err := mermaid.Compile("graph LR\n  A[Start] --> B{OK?}", 14)
//	w, h := d.Size()
//	d.Draw(painter, x, y, mermaid.ThemeOf(painter.Theme()))
//
// Compile returns an error for a kind of diagram or a statement it does not
// know, so that an app shows the source rather than a wrong picture. Styling
// statements (style, classDef, linkStyle, click) are skipped.
package mermaid

import (
	"errors"
	"fmt"
	"html"
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Theme is the colors a diagram is drawn in.
type Theme struct {
	// Text is the color of labels, Muted that of the less important ones.
	Text, Muted style.Color
	// Line is the color of edges and arrows, Border that of shapes and
	// Fill their inside. Panel fills groups and notes.
	Line, Border, Fill, Panel style.Color
	// Background is what the diagram is drawn on, as behind an edge's label.
	Background style.Color
}

// ThemeOf returns the colors of a window's theme.
func ThemeOf(t *ui.Theme) Theme {
	return Theme{Text: t.Text, Muted: t.TextMuted, Line: t.TextMuted, Border: t.Accent,
		Fill: t.Surface, Panel: t.Border.Alpha(0.35), Background: t.Background}
}

// Diagram is a diagram laid out.
type Diagram struct {
	width, height float32
	size          float32
	items         []item
	labels        []string
}

// Size returns how large the diagram is, in DIPs.
func (d *Diagram) Size() (w, h float32) { return d.width, d.height }

// Labels returns the diagram's texts, as to describe it to assistive
// technology or to search it.
func (d *Diagram) Labels() []string { return d.labels }

// maxSource and maxElements bound what is laid out: a diagram past them shows
// as its source.
const (
	maxSource   = 64 << 10
	maxElements = 600
)

var errTooLarge = errors.New("mermaid: the diagram is too large")

// Compile lays out the diagram of source, its labels in text of size DIPs.
func Compile(source string, size float32) (*Diagram, error) {
	if len(source) > maxSource {
		return nil, errTooLarge
	}
	if size <= 0 {
		size = 14
	}
	lines := statements(source)
	if len(lines) == 0 {
		return nil, errors.New("mermaid: empty diagram")
	}
	head := strings.Fields(lines[0].text)
	d := &Diagram{size: size}
	var err error
	switch strings.TrimSuffix(head[0], "-v2") {
	case "graph", "flowchart":
		err = d.flowchart(lines)
	case "sequenceDiagram":
		err = d.sequence(lines[1:])
	case "stateDiagram":
		err = d.state(lines)
	case "classDiagram":
		err = d.class(lines[1:])
	case "erDiagram":
		err = d.entities(lines[1:])
	case "pie":
		err = d.pie(lines)
	case "gantt":
		err = d.gantt(lines[1:])
	case "mindmap":
		err = d.mindmap(source)
	default:
		err = fmt.Errorf("mermaid: %q diagrams are not supported", head[0])
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

// statement is a line of the source, with its number for errors.
type statement struct {
	text string
	line int
}

func (s statement) errorf(format string, args ...any) error {
	return fmt.Errorf("mermaid: line %d: %s", s.line, fmt.Sprintf(format, args...))
}

// statements returns the lines of source that say something: without
// comments, directives and front matter. A semicolon ends a statement too.
func statements(source string) []statement {
	var out []statement
	lines := strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n")
	front := false
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if t == "---" && (front || len(out) == 0) {
			front = !front
			continue
		}
		if front || t == "" || strings.HasPrefix(t, "%%") {
			continue
		}
		for _, part := range splitOutside(t, ';') {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, statement{part, i + 1})
			}
		}
	}
	return out
}

// splitOutside splits s at sep where it is outside quotes and brackets and is
// no end of an entity such as #35;.
func splitOutside(s string, sep byte) []string {
	var out []string
	depth, quoted, start := 0, false, 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '[' || c == '(' || c == '{':
			depth++
		case c == ']' || c == ')' || c == '}':
			depth = max(depth-1, 0)
		case c == sep && depth == 0:
			if j := strings.LastIndexAny(s[:i], "#&"); j >= start && !strings.ContainsAny(s[j:i], " \t") {
				continue
			}
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// labelText is the text a label of the source shows.
func labelText(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`' {
		s = strings.NewReplacer("**", "", "`", "").Replace(s)
	}
	for _, br := range []string{"<br/>", "<br />", "<br>", `\n`} {
		s = strings.ReplaceAll(s, br, "\n")
	}
	return html.UnescapeString(strings.ReplaceAll(s, "#quot;", `"`))
}

// The items a diagram is drawn of, in the order they are painted.
type itemKind uint8

const (
	itemShape itemKind = iota
	itemLine
	itemHead
	itemText
	itemWedge  // a slice of a pie
	itemSeries // a box in the color of a series
)

type colorRole uint8

const (
	colorNone colorRole = iota
	colorText
	colorMuted
	colorLine
	colorBorder
	colorFill
	colorPanel
	colorBackground
)

type shapeKind uint8

const (
	shapeRect shapeKind = iota
	shapeRound
	shapeStadium
	shapeSubroutine
	shapeCylinder
	shapeCircle
	shapeDiamond
	shapeHexagon
	shapeFlag
	shapeSlant
	shapeBackSlant
	shapeTrapezoid
	shapeInverted
	shapeStart // a state diagram's, a dot
	shapeEnd
	shapeBar // a fork or a join
	shapeNote
)

type headKind uint8

const (
	headNone headKind = iota
	headArrow
	headOpen
	headCircle
	headCross
	headTriangle    // inheritance
	headDiamond     // composition
	headDiamondOpen // aggregation
	// The ends of an entity relationship, crow's foot.
	headOne
	headZeroOne
	headZeroMany
	headOneMany
)

type point struct{ x, y float32 }

type item struct {
	kind   itemKind
	shape  shapeKind
	head   headKind
	r      ui.Rect
	points []point
	// curved rounds the corners of a line.
	curved, dashed bool
	width          float32
	fill, stroke   colorRole
	text           *ui.TextLayout
	// series picks the color of a slice, a task or a branch, and alpha how
	// strong it is.
	series int
	alpha  float32
	// from and to are a slice's angles, in turns.
	from, to float32
}

// measure lays out a label, its lines centered on each other when drawn.
func (d *Diagram) measure(s string, scale float32, bold bool) label {
	if s == "" {
		return label{}
	}
	d.labels = append(d.labels, s)
	weight := style.Weight(400)
	if bold {
		weight = 700
	}
	var l label
	for line := range strings.SplitSeq(s, "\n") {
		t := ui.ShapeText(strings.TrimSpace(line), style.Of(style.FontSize(d.size*scale), style.FontWeight(weight)), 0)
		l.lines = append(l.lines, t)
		l.w = max(l.w, t.Width)
		l.h += t.Height
	}
	return l
}

type label struct {
	lines []*ui.TextLayout
	w, h  float32
}

// text adds a label centered at (cx, cy).
func (d *Diagram) text(l label, cx, cy float32, color colorRole) {
	y := cy - l.h/2
	for _, t := range l.lines {
		d.items = append(d.items, item{kind: itemText, r: ui.Rect{X: cx - t.Width/2, Y: y, W: t.Width, H: t.Height}, text: t, fill: color})
		y += t.Height
	}
}

func (d *Diagram) shape(k shapeKind, r ui.Rect, fill, stroke colorRole) {
	d.items = append(d.items, item{kind: itemShape, shape: k, r: r, fill: fill, stroke: stroke, width: 1.25})
}

func (d *Diagram) line(points []point, width float32, dashed, curved bool, color colorRole) {
	d.items = append(d.items, item{kind: itemLine, points: points, width: width, dashed: dashed, curved: curved, stroke: color})
}

// arrow adds the head of a line that comes from from and ends at tip.
func (d *Diagram) arrow(k headKind, from, tip point, color colorRole) {
	if k != headNone {
		d.items = append(d.items, item{kind: itemHead, head: k, points: []point{from, tip}, fill: colorBackground, stroke: color, width: 1.25})
	}
}

// Draw draws the diagram with its top left corner at (x, y).
func (d *Diagram) Draw(p *ui.Painter, x, y float32, t Theme) {
	d.draw(&canvas{p: p}, x, y, t)
}

func (d *Diagram) draw(p *canvas, x, y float32, t Theme) {
	colors := [...]style.Color{colorText: t.Text, colorMuted: t.Muted, colorLine: t.Line, colorBorder: t.Border,
		colorFill: t.Fill, colorPanel: t.Panel, colorBackground: t.Background}
	for i := range d.items {
		it := &d.items[i]
		switch it.kind {
		case itemShape:
			drawShape(p, it, x, y, colors[it.fill], colors[it.stroke], it.fill != colorNone, it.stroke != colorNone)
		case itemText:
			p.Text(it.text, x+it.r.X, y+it.r.Y, colors[it.fill])
		case itemLine:
			path := p.newPath()
			trace(path, it.points, x, y, it.curved)
			if it.dashed {
				path.Dash(0, 4, 3)
			}
			p.StrokePath(path, it.width, colors[it.stroke])
		case itemHead:
			drawHead(p, it, x, y, colors[it.fill], colors[it.stroke])
		case itemWedge:
			drawWedge(p, it, x, y, series(it.series), colors[colorBackground])
		case itemSeries:
			drawShape(p, it, x, y, series(it.series).Alpha(it.alpha), style.Color{}, true, false)
		}
	}
}

// trace follows points, rounding the corners between them when curved.
func trace(path *path, pts []point, x, y float32, curved bool) {
	path.MoveTo(x+pts[0].x, y+pts[0].y)
	for i := 1; i < len(pts); i++ {
		if !curved || i == len(pts)-1 {
			path.LineTo(x+pts[i].x, y+pts[i].y)
			continue
		}
		a, b, c := pts[i-1], pts[i], pts[i+1]
		in, out := toward(b, a, 12), toward(b, c, 12)
		path.LineTo(x+in.x, y+in.y)
		path.QuadTo(x+b.x, y+b.y, x+out.x, y+out.y)
	}
}

// toward is the point at most r from a in the direction of b, no farther than
// halfway.
func toward(a, b point, r float32) point {
	dx, dy := b.x-a.x, b.y-a.y
	n := float32(math.Hypot(float64(dx), float64(dy)))
	if n == 0 {
		return a
	}
	k := min(r, n/2) / n
	return point{a.x + dx*k, a.y + dy*k}
}

func drawHead(p *canvas, it *item, x, y float32, back, color style.Color) {
	from, tip := it.points[0], it.points[1]
	dx, dy := tip.x-from.x, tip.y-from.y
	n := float32(math.Hypot(float64(dx), float64(dy)))
	if n == 0 {
		return
	}
	ux, uy := dx/n, dy/n
	// at is the point back along the line and aside of it from the tip.
	at := func(back, side float32) (float32, float32) {
		return x + tip.x - ux*back - uy*side, y + tip.y - uy*back + ux*side
	}
	path := p.newPath()
	// outline fills a shape with the background, hiding the line under it.
	outline := func() {
		p.FillPath(path, back)
		p.StrokePath(path, it.width, color)
	}
	bar := func(back float32) {
		q := p.newPath()
		q.MoveTo(at(back, 6)).LineTo(at(back, -6))
		p.StrokePath(q, it.width, color)
	}
	ring := func(back float32) {
		cx, cy := at(back, 0)
		path.Circle(cx, cy, 4)
		outline()
	}
	foot := func() {
		q := p.newPath()
		q.MoveTo(at(0, 6)).LineTo(at(10, 0)).LineTo(at(0, -6))
		p.StrokePath(q, it.width, color)
	}
	switch it.head {
	case headTriangle:
		path.MoveTo(at(0, 0)).LineTo(at(12, 7)).LineTo(at(12, -7)).Close()
		outline()
	case headDiamond, headDiamondOpen:
		path.MoveTo(at(0, 0)).LineTo(at(8, 5)).LineTo(at(16, 0)).LineTo(at(8, -5)).Close()
		if it.head == headDiamond {
			p.FillPath(path, color)
		} else {
			outline()
		}
	case headOne:
		bar(7)
		bar(12)
	case headZeroOne:
		bar(7)
		ring(15)
	case headZeroMany:
		foot()
		ring(15)
	case headOneMany:
		foot()
		bar(13)
	case headArrow:
		path.MoveTo(at(0, 0)).LineTo(at(9, 4.5)).LineTo(at(9, -4.5)).Close()
		p.FillPath(path, color)
	case headOpen:
		path.MoveTo(at(8, 5)).LineTo(at(0, 0)).LineTo(at(8, -5))
		p.StrokePath(path, it.width, color)
	case headCircle:
		cx, cy := at(4, 0)
		path.Circle(cx, cy, 4)
		p.FillPath(path, color)
	case headCross:
		path.MoveTo(at(10, 4.5)).LineTo(at(1, -4.5)).MoveTo(at(10, -4.5)).LineTo(at(1, 4.5))
		p.StrokePath(path, 1.6, color)
	}
}

func drawShape(p *canvas, it *item, x, y float32, fill, stroke style.Color, filled, stroked bool) {
	r := ui.Rect{X: x + it.r.X, Y: y + it.r.Y, W: it.r.W, H: it.r.H}
	rounded := func(radius float32) {
		if filled {
			p.Fill(r, fill, radius)
		}
		if stroked {
			p.Border(r, stroke, it.width, radius)
		}
	}
	path := p.newPath()
	paint := func() {
		if filled {
			p.FillPath(path, fill)
		}
		if stroked {
			p.StrokePath(path, it.width, stroke)
		}
	}
	polygon := func(pts ...float32) {
		path.MoveTo(pts[0], pts[1])
		for i := 2; i < len(pts); i += 2 {
			path.LineTo(pts[i], pts[i+1])
		}
		path.Close()
		paint()
	}
	l, t, rt, b := r.X, r.Y, r.X+r.W, r.Y+r.H
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	s := min(r.H/2, 14)
	switch it.shape {
	case shapeRect:
		rounded(4)
	case shapeStart, shapeBar:
		radius := float32(2)
		if it.shape == shapeStart {
			radius = min(r.W, r.H) / 2
		}
		rounded(radius)
	case shapeNote:
		rounded(2)
	case shapeRound:
		rounded(10)
	case shapeStadium, shapeCircle:
		rounded(min(r.W, r.H) / 2)
	case shapeSubroutine:
		rounded(2)
		p.Line(l+7, t, l+7, b, it.width, stroke)
		p.Line(rt-7, t, rt-7, b, it.width, stroke)
	case shapeCylinder:
		e := min(r.H/6, 9)
		path.MoveTo(l, t+e).CubeTo(l, t-e/3, rt, t-e/3, rt, t+e).LineTo(rt, b-e).CubeTo(rt, b+e/3, l, b+e/3, l, b-e).Close()
		paint()
		rim := p.newPath()
		rim.MoveTo(l, t+e).CubeTo(l, t+e*2.3, rt, t+e*2.3, rt, t+e)
		p.StrokePath(rim, it.width, stroke)
	case shapeDiamond:
		polygon(cx, t, rt, cy, cx, b, l, cy)
	case shapeHexagon:
		polygon(l+s, t, rt-s, t, rt, cy, rt-s, b, l+s, b, l, cy)
	case shapeFlag:
		polygon(l, t, rt, t, rt, b, l, b, l+s, cy)
	case shapeSlant:
		polygon(l+s, t, rt, t, rt-s, b, l, b)
	case shapeBackSlant:
		polygon(l, t, rt-s, t, rt, b, l+s, b)
	case shapeTrapezoid:
		polygon(l+s, t, rt-s, t, rt, b, l, b)
	case shapeInverted:
		polygon(l, t, rt, t, rt-s, b, l+s, b)
	}
}

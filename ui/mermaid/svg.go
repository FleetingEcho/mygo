package mermaid

import (
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SVG returns the diagram as an <svg> element to put in a page of HTML, its
// labels in the font around it. A color of t is a custom property with the
// color for when the page sets none, so that a style sheet can give the
// diagram its own, as those of a dark page: --mermaid-text, --mermaid-muted,
// --mermaid-line, --mermaid-border, --mermaid-fill, --mermaid-panel and
// --mermaid-background.
func (d *Diagram) SVG(t Theme) string {
	var b strings.Builder
	w, h := number(d.width), number(d.height)
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" class="mermaid" role="img" width="%s" height="%s" viewBox="0 0 %s %s" aria-label="%s">`,
		w, h, w, h, html.EscapeString(strings.Join(d.labels, ", ")))
	d.draw(&canvas{svg: &b, theme: t}, 0, 0, t)
	b.WriteString("</svg>")
	return b.String()
}

// canvas is what a diagram is drawn on: a window's painter, or an SVG.
type canvas struct {
	p     *ui.Painter
	svg   *strings.Builder
	theme Theme
}

// path is a path of either.
type path struct {
	ui.Path
	d      *strings.Builder
	dashes string
}

func (c *canvas) newPath() *path {
	p := new(path)
	if c.svg != nil {
		p.d = new(strings.Builder)
	}
	return p
}

func (p *path) add(op byte, at ...float32) {
	if p.d == nil {
		return
	}
	p.d.WriteByte(op)
	for i, v := range at {
		if i > 0 {
			p.d.WriteByte(' ')
		}
		p.d.WriteString(number(v))
	}
}

func (p *path) MoveTo(x, y float32) *path {
	p.Path.MoveTo(x, y)
	p.add('M', x, y)
	return p
}

func (p *path) LineTo(x, y float32) *path {
	p.Path.LineTo(x, y)
	p.add('L', x, y)
	return p
}

func (p *path) QuadTo(cx, cy, x, y float32) *path {
	p.Path.QuadTo(cx, cy, x, y)
	p.add('Q', cx, cy, x, y)
	return p
}

func (p *path) CubeTo(ax, ay, bx, by, x, y float32) *path {
	p.Path.CubeTo(ax, ay, bx, by, x, y)
	p.add('C', ax, ay, bx, by, x, y)
	return p
}

func (p *path) Close() *path {
	p.Path.Close()
	p.add('Z')
	return p
}

func (p *path) Circle(cx, cy, r float32) *path {
	p.Path.Circle(cx, cy, r)
	p.add('M', cx-r, cy)
	p.add('A', r, r, 0, 0, 0, cx+r, cy)
	p.add('A', r, r, 0, 0, 0, cx-r, cy)
	p.add('Z')
	return p
}

func (p *path) Dash(offset, on, off float32) {
	p.Path.Dash(offset, on, off)
	p.dashes = number(on) + " " + number(off)
}

// number writes v as SVG does, to a hundredth.
func number(v float32) string {
	return strconv.FormatFloat(math.Round(float64(v)*100)/100, 'f', -1, 64)
}

// color is c as CSS: a color of the theme by its name.
func (c *canvas) color(v style.Color) string {
	css := fmt.Sprintf("rgba(%d,%d,%d,%s)", v.R, v.G, v.B, number(float32(v.A)/255))
	if v.A == 255 {
		css = fmt.Sprintf("#%02x%02x%02x", v.R, v.G, v.B)
	}
	t := &c.theme
	for _, named := range []struct {
		name  string
		color style.Color
	}{{"text", t.Text}, {"muted", t.Muted}, {"line", t.Line}, {"border", t.Border}, {"fill", t.Fill}, {"panel", t.Panel}, {"background", t.Background}} {
		if named.color == v {
			return "var(--mermaid-" + named.name + "," + css + ")"
		}
	}
	return css
}

func (c *canvas) FillPath(p *path, color style.Color) {
	if c.svg == nil {
		c.p.FillPath(&p.Path, color)
		return
	}
	fmt.Fprintf(c.svg, `<path d="%s" style="fill:%s"/>`, p.d, c.color(color))
}

func (c *canvas) StrokePath(p *path, width float32, color style.Color) {
	if c.svg == nil {
		c.p.StrokePath(&p.Path, width, color)
		return
	}
	dash := ""
	if p.dashes != "" {
		dash = ` stroke-dasharray="` + p.dashes + `"`
	}
	fmt.Fprintf(c.svg, `<path d="%s" stroke-width="%s"%s style="fill:none;stroke:%s"/>`, p.d, number(width), dash, c.color(color))
}

func (c *canvas) Line(x1, y1, x2, y2, width float32, color style.Color) {
	if c.svg == nil {
		c.p.Line(x1, y1, x2, y2, width, color)
		return
	}
	c.StrokePath(c.newPath().MoveTo(x1, y1).LineTo(x2, y2), width, color)
}

func (c *canvas) Fill(r ui.Rect, color style.Color, radius float32) {
	if c.svg == nil {
		c.p.Fill(r, color, radius)
		return
	}
	fmt.Fprintf(c.svg, `<rect x="%s" y="%s" width="%s" height="%s" rx="%s" style="fill:%s"/>`,
		number(r.X), number(r.Y), number(r.W), number(r.H), number(radius), c.color(color))
}

// Border draws a line within r, which SVG centers on the edge.
func (c *canvas) Border(r ui.Rect, color style.Color, width, radius float32) {
	if c.svg == nil {
		c.p.Border(r, color, width, radius)
		return
	}
	fmt.Fprintf(c.svg, `<rect x="%s" y="%s" width="%s" height="%s" rx="%s" stroke-width="%s" style="fill:none;stroke:%s"/>`,
		number(r.X+width/2), number(r.Y+width/2), number(max(r.W-width, 0)), number(max(r.H-width, 0)), number(max(radius-width/2, 0)), number(width), c.color(color))
}

// Text writes a line centered where it is, as the page's font may be wider or
// narrower than the one it was laid out in.
func (c *canvas) Text(l *ui.TextLayout, x, y float32, color style.Color) {
	if c.svg == nil {
		c.p.Text(l, x, y, color)
		return
	}
	if len(l.Lines) == 0 {
		return
	}
	bold := ""
	if l.Params.Style.Weight >= 600 {
		bold = ` font-weight="700"`
	}
	fmt.Fprintf(c.svg, `<text x="%s" y="%s" font-size="%s"%s text-anchor="middle" style="fill:%s">%s</text>`,
		number(x+l.Width/2), number(y+l.Lines[0].Baseline), number(l.Params.Style.Size), bold, c.color(color), html.EscapeString(string(l.Runes)))
}

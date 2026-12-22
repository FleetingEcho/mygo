package mermaid

import (
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// seriesColors tell slices, tasks and branches apart, in light and dark.
var seriesColors = [...]style.Color{
	style.RGB(76, 120, 219), style.RGB(232, 134, 58), style.RGB(68, 160, 110), style.RGB(196, 85, 120),
	style.RGB(140, 110, 200), style.RGB(52, 158, 176), style.RGB(186, 150, 42), style.RGB(130, 130, 140),
}

func series(i int) style.Color { return seriesColors[i%len(seriesColors)] }

// drawWedge fills the slice of a pie: r is the pie's box, and points[0] the
// angles it goes from and to, in turns clockwise from the top.
func drawWedge(p *ui.Painter, it *item, x, y float32, fill, edge style.Color) {
	cx, cy := x+it.r.X+it.r.W/2, y+it.r.Y+it.r.H/2
	radius := float64(it.r.W / 2)
	from, to := float64(it.from)*2*math.Pi-math.Pi/2, float64(it.to)*2*math.Pi-math.Pi/2
	at := func(a float64) (float64, float64) {
		return float64(cx) + radius*math.Cos(a), float64(cy) + radius*math.Sin(a)
	}
	path := new(ui.Path)
	whole := it.to-it.from > 0.999
	sx, sy := at(from)
	if whole {
		path.MoveTo(float32(sx), float32(sy))
	} else {
		path.MoveTo(cx, cy).LineTo(float32(sx), float32(sy))
	}
	// The arc, in curves of a quarter turn or less.
	n := int(math.Ceil((to - from) / (math.Pi / 2)))
	step := (to - from) / float64(n)
	k := 4.0 / 3 * math.Tan(step/4) * radius
	for i := range n {
		a, b := from+float64(i)*step, from+float64(i+1)*step
		ax, ay := at(a)
		bx, by := at(b)
		path.CubeTo(float32(ax-k*math.Sin(a)), float32(ay+k*math.Cos(a)), float32(bx+k*math.Sin(b)), float32(by-k*math.Cos(b)), float32(bx), float32(by))
	}
	path.Close()
	p.FillPath(path, fill)
	if !whole {
		p.StrokePath(path, 1.5, edge)
	}
}

func (d *Diagram) pie(lines []statement) error {
	title, showData := "", false
	type slice struct {
		name  string
		value float64
	}
	var slices []slice
	var total float64
	for i, s := range lines {
		t := s.text
		if i == 0 {
			t = strings.TrimSpace(strings.TrimPrefix(t, "pie"))
			if rest, ok := strings.CutPrefix(t, "showData"); ok {
				showData, t = true, strings.TrimSpace(rest)
			}
			if t == "" {
				continue
			}
		}
		if rest, ok := strings.CutPrefix(t, "title "); ok {
			title = labelText(rest)
			continue
		}
		if strings.HasPrefix(t, "acc") {
			continue
		}
		at := strings.LastIndexByte(t, ':')
		if at < 0 || !strings.HasPrefix(t, `"`) {
			return s.errorf("unknown statement %q", t)
		}
		value, err := strconv.ParseFloat(strings.TrimSpace(t[at+1:]), 64)
		if err != nil || !(value >= 0) || math.IsInf(value, 0) {
			return s.errorf("a slice needs a number of zero or more")
		}
		slices = append(slices, slice{labelText(t[:at]), value})
		total += value
		if len(slices) > maxElements {
			return errTooLarge
		}
	}
	if total <= 0 {
		return statement{line: 1}.errorf("nothing to show")
	}
	radius := d.size * 7
	head := d.measure(title, 1.15, true)
	top := head.h
	if top > 0 {
		top += d.size
	}
	legend := radius*2 + d.size*2
	row := d.size * 1.7
	y := top + max(radius-float32(len(slices))*row/2, 0)
	from := 0.0
	for i, s := range slices {
		share := s.value / total
		if share > 0 {
			d.items = append(d.items, item{kind: itemWedge, r: ui.Rect{X: 0, Y: top, W: radius * 2, H: radius * 2},
				from: float32(from), to: float32(from + share), series: i})
		}
		from += share
		text := s.name + "  " + strconv.FormatFloat(share*100, 'f', 1, 64) + "%"
		if showData {
			text += " (" + strconv.FormatFloat(s.value, 'f', -1, 64) + ")"
		}
		l := d.measure(text, 0.95, false)
		d.items = append(d.items, item{kind: itemSeries, shape: shapeRect, r: ui.Rect{X: legend, Y: y + row/2 - d.size*0.4, W: d.size * 0.8, H: d.size * 0.8}, series: i, alpha: 1})
		d.text(l, legend+d.size*1.4+l.w/2, y+row/2, colorText)
		y += row
	}
	if head.h > 0 {
		d.text(head, max(radius, head.w/2), head.h/2, colorText)
	}
	d.frame(flowMargin)
	return nil
}

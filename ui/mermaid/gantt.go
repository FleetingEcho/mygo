package mermaid

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type task struct {
	name, section, id           string
	start, end                  time.Time
	done, active, crit, diamond bool
}

// ganttLayout is the Go layout of a gantt's dateFormat.
func ganttLayout(format string) (string, bool) {
	layout := strings.NewReplacer("YYYY", "2006", "YY", "06", "MM", "01", "DD", "02", "HH", "15", "mm", "04", "ss", "05").Replace(format)
	return layout, strings.IndexFunc(layout, func(r rune) bool { return r >= 'A' && r <= 'z' }) < 0
}

// ganttDuration reads 3d, 2w, 36h, 90m or 10s.
func ganttDuration(s string) (time.Duration, bool) {
	units := map[byte]time.Duration{'w': 7 * 24 * time.Hour, 'd': 24 * time.Hour, 'h': time.Hour, 'm': time.Minute, 's': time.Second}
	if len(s) < 2 {
		return 0, false
	}
	unit, ok := units[s[len(s)-1]]
	n, err := strconv.ParseFloat(s[:len(s)-1], 64)
	if !ok || err != nil || !(n >= 0 && n <= 10000) {
		return 0, false
	}
	return time.Duration(n * float64(unit)), true
}

var axisFields = strings.NewReplacer("%Y", "2006", "%y", "06", "%m", "01", "%d", "02", "%e", "_2",
	"%b", "Jan", "%B", "January", "%a", "Mon", "%A", "Monday", "%H", "15", "%M", "04")

func (d *Diagram) gantt(lines []statement) error {
	layout, axis, title, section := "2006-01-02", "", "", ""
	excluded := map[string]bool{}
	var tasks []*task
	ids := map[string]*task{}
	var end time.Time
	// skipped reports whether no work is done on the day of t.
	skipped := func(t time.Time) bool {
		day := t.Weekday()
		return excluded["weekends"] && (day == time.Saturday || day == time.Sunday) ||
			excluded[strings.ToLower(day.String())] || excluded[t.Format(layout)]
	}
	for _, s := range lines {
		word, rest, _ := strings.Cut(s.text, " ")
		rest = strings.TrimSpace(rest)
		switch word {
		case "title":
			title = labelText(rest)
			continue
		case "dateFormat":
			var ok bool
			if layout, ok = ganttLayout(rest); !ok {
				return s.errorf("unknown date format %q", rest)
			}
			continue
		case "axisFormat":
			axis = axisFields.Replace(rest)
			continue
		case "section":
			section = labelText(rest)
			continue
		case "excludes":
			for _, v := range strings.FieldsFunc(rest, func(r rune) bool { return r == ',' || r == ' ' }) {
				excluded[strings.ToLower(v)] = true
			}
			continue
		case "todayMarker", "tickInterval", "weekday", "inclusiveEndDates", "topAxis", "displayMode", "click", "accTitle:", "accDescr:":
			continue
		}
		name, meta, ok := strings.Cut(s.text, ":")
		if !ok {
			return s.errorf("unknown statement %q", s.text)
		}
		t := &task{name: labelText(name), section: section}
		var fields []string
		for f := range strings.SplitSeq(meta, ",") {
			switch f = strings.TrimSpace(f); f {
			case "done":
				t.done = true
			case "active":
				t.active = true
			case "crit":
				t.crit = true
			case "milestone":
				t.diamond = true
			case "":
			default:
				fields = append(fields, f)
			}
		}
		if len(fields) == 3 {
			t.id, fields = fields[0], fields[1:]
		}
		if len(fields) == 0 || len(fields) > 2 {
			return s.errorf("a task needs a length")
		}
		// The start: a date, after other tasks, or where the last ended.
		t.start = end
		if len(fields) == 2 {
			if after, ok := strings.CutPrefix(fields[0], "after "); ok {
				// A time alone is of year 0, before the zero time.
				t.start = time.Time{}
				for id := range strings.FieldsSeq(after) {
					before := ids[id]
					if before == nil {
						return s.errorf("no task %q before this one", id)
					}
					if t.start.IsZero() || before.end.After(t.start) {
						t.start = before.end
					}
				}
			} else if at, err := time.Parse(layout, fields[0]); err == nil {
				t.start = at
			} else {
				return s.errorf("unknown start %q", fields[0])
			}
		}
		if t.start.IsZero() {
			return s.errorf("the task has no start")
		}
		length := fields[len(fields)-1]
		if n, ok := ganttDuration(length); ok {
			t.end = t.start.Add(n)
			// Days without work push the end out.
			for day, i := t.start, 0; day.Before(t.end) && i < 20000; day, i = day.AddDate(0, 0, 1), i+1 {
				if skipped(day) {
					t.end = t.end.AddDate(0, 0, 1)
				}
			}
		} else if at, err := time.Parse(layout, length); err == nil && !at.Before(t.start) {
			t.end = at
		} else {
			return s.errorf("unknown length %q", length)
		}
		end = t.end
		tasks = append(tasks, t)
		if t.id != "" {
			ids[t.id] = t
		}
		if len(tasks) > maxElements/2 {
			return errTooLarge
		}
	}
	if len(tasks) == 0 {
		return statement{line: 1}.errorf("no tasks")
	}
	d.drawGantt(title, axis, tasks)
	return nil
}

func (d *Diagram) drawGantt(title, axis string, tasks []*task) {
	first := slices.MinFunc(tasks, func(a, b *task) int { return a.start.Compare(b.start) }).start
	last := slices.MaxFunc(tasks, func(a, b *task) int { return a.end.Compare(b.end) }).end
	total := max(last.Sub(first), time.Hour)
	if axis == "" {
		axis = "01-02"
		switch {
		case total <= 48*time.Hour:
			axis = "15:04"
		case total > 180*24*time.Hour:
			axis = "2006-01"
		}
	}
	names := make([]label, len(tasks))
	var wide float32
	for i, t := range tasks {
		names[i] = d.measure(t.name, 0.95, false)
		wide = max(wide, names[i].w)
	}
	head := d.measure(title, 1.15, true)
	left := wide + d.size*2
	width := d.size * 40
	row := d.size * 1.9
	top := head.h
	if top > 0 {
		top += d.size * 0.5
	}
	x := func(t time.Time) float32 { return left + width*float32(float64(t.Sub(first))/float64(total)) }
	// The height of the chart: the tasks and a row for each section.
	height, section := float32(0), ""
	for _, t := range tasks {
		if t.section != section {
			section = t.section
			height += row
		}
		height += row
	}
	// Ticks a whole number of days, weeks or hours apart.
	step := time.Hour
	for _, s := range []time.Duration{time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour,
		48 * time.Hour, 7 * 24 * time.Hour, 14 * 24 * time.Hour, 30 * 24 * time.Hour, 91 * 24 * time.Hour, 365 * 24 * time.Hour} {
		if step = s; total/s <= 8 {
			break
		}
	}
	for total/step > 12 {
		step *= 2
	}
	for at := first; !at.After(last); at = at.Add(step) {
		px := x(at)
		d.line([]point{{px, top}, {px, top + height}}, 1, true, false, colorLine)
		l := d.measure(at.Format(axis), 0.8, false)
		d.text(l, px, top+height+l.h/2+2, colorMuted)
	}
	y, section, group := top, "", -1
	for i, t := range tasks {
		if t.section != section {
			section = t.section
			group++
			l := d.measure(section, 0.95, true)
			d.text(l, l.w/2, y+row/2, colorText)
			y += row
		}
		color := max(group, 0)
		if t.crit {
			color = 3
		}
		alpha := float32(0.85)
		switch {
		case t.done:
			alpha = 0.35
		case t.active:
			alpha = 1
		}
		d.text(names[i], d.size+names[i].w/2, y+row/2, colorText)
		if t.diamond {
			s := row * 0.6
			px := x(t.start.Add(t.end.Sub(t.start) / 2))
			d.items = append(d.items, item{kind: itemSeries, shape: shapeDiamond, r: ui.Rect{X: px - s/2, Y: y + (row-s)/2, W: s, H: s}, series: color, alpha: alpha})
		} else {
			d.items = append(d.items, item{kind: itemSeries, shape: shapeRect, r: ui.Rect{X: x(t.start), Y: y + row*0.2, W: max(x(t.end)-x(t.start), 2), H: row * 0.6}, series: color, alpha: alpha})
		}
		y += row
	}
	if head.h > 0 {
		d.text(head, left+width/2, head.h/2, colorText)
	}
	d.frame(flowMargin)
}

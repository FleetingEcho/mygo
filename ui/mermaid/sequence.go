package mermaid

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

type participant struct {
	id    string
	label label
	actor bool
	x, w  float32
}

type seqKind uint8

const (
	seqMessage seqKind = iota
	seqNote
	seqOpen // loop, alt, opt, par, critical, break, rect
	seqElse // else, and, option
	seqEnd
	seqActivate
	seqDeactivate
)

type seqStep struct {
	kind     seqKind
	from, to int
	text     string
	word     string // the block's kind, or where a note stands
	dashed   bool
	head     headKind
	both     bool
}

type sequence struct {
	people []*participant
	ids    map[string]int
	steps  []seqStep
	title  string
}

func (q *sequence) person(id string) int {
	id = strings.TrimSpace(id)
	if i, ok := q.ids[id]; ok {
		return i
	}
	q.ids[id] = len(q.people)
	q.people = append(q.people, &participant{id: id})
	return len(q.people) - 1
}

// arrows are the arrows of messages, the longer first.
var arrows = []struct {
	text         string
	dashed, both bool
	head         headKind
}{
	{"<<-->>", true, true, headArrow},
	{"<<->>", false, true, headArrow},
	{"-->>", true, false, headArrow},
	{"->>", false, false, headArrow},
	{"-->", true, false, headNone},
	{"--x", true, false, headCross},
	{"--)", true, false, headOpen},
	{"->", false, false, headNone},
	{"-x", false, false, headCross},
	{"-)", false, false, headOpen},
}

func parseSequence(lines []statement) (*sequence, []string, error) {
	q := &sequence{ids: map[string]int{}}
	var names []string
	named := map[int]string{}
	depth, number := 0, 0
	numbered := false
	for _, s := range lines {
		word, rest, _ := strings.Cut(s.text, " ")
		rest = strings.TrimSpace(rest)
		switch low := strings.ToLower(word); low {
		case "participant", "actor", "create":
			actor := low == "actor"
			if low == "create" {
				kind, after, _ := strings.Cut(rest, " ")
				actor, rest = kind == "actor", after
			}
			id, alias, ok := strings.Cut(rest, " as ")
			// The type of A@{ "type": "database" } is styling: it draws as
			// any participant does.
			id, _, _ = strings.Cut(id, "@{")
			if id = strings.TrimSpace(id); id == "" {
				return nil, nil, s.errorf("participant without a name")
			}
			i := q.person(id)
			q.people[i].actor = actor
			if ok {
				named[i] = labelText(alias)
			}
		case "autonumber":
			numbered = true
		case "title", "title:":
			q.title = labelText(strings.TrimPrefix(rest, ":"))
		case "activate", "deactivate":
			k := seqActivate
			if low == "deactivate" {
				k = seqDeactivate
			}
			q.steps = append(q.steps, seqStep{kind: k, from: q.person(rest)})
		case "destroy", "link", "links", "acctitle:", "accdescr:":
		case "loop", "alt", "opt", "par", "critical", "break", "rect", "box":
			depth++
			text := labelText(rest)
			if low == "rect" {
				text = ""
			}
			if low != "box" {
				q.steps = append(q.steps, seqStep{kind: seqOpen, word: low, text: text})
			} else {
				q.steps = append(q.steps, seqStep{kind: seqOpen, word: "", text: ""})
			}
		case "else", "and", "option":
			if depth == 0 {
				return nil, nil, s.errorf("%s outside a block", word)
			}
			q.steps = append(q.steps, seqStep{kind: seqElse, text: labelText(rest)})
		case "end":
			if depth == 0 {
				return nil, nil, s.errorf("end without a block")
			}
			depth--
			q.steps = append(q.steps, seqStep{kind: seqEnd})
		case "note":
			where, text, ok := strings.Cut(rest, ":")
			if !ok {
				return nil, nil, s.errorf("a note without text")
			}
			step := seqStep{kind: seqNote, text: labelText(text), from: -1}
			for _, w := range []string{"left of ", "right of ", "over "} {
				if len(where) > len(w) && strings.EqualFold(where[:len(w)], w) {
					step.word = strings.Fields(w)[0]
					a, b, two := strings.Cut(where[len(w):], ",")
					step.from = q.person(a)
					step.to = step.from
					if two {
						step.to = q.person(b)
					}
				}
			}
			if step.from < 0 {
				return nil, nil, s.errorf("unknown note %q", where)
			}
			q.steps = append(q.steps, step)
		default:
			head, text, _ := strings.Cut(s.text, ":")
			at, k := -1, 0
			for i := 0; i < len(head) && at < 0; i++ {
				for j, a := range arrows {
					if strings.HasPrefix(head[i:], a.text) {
						at, k = i, j
						break
					}
				}
			}
			if at <= 0 {
				return nil, nil, s.errorf("unknown statement %q", s.text)
			}
			a := arrows[k]
			to := strings.TrimSpace(head[at+len(a.text):])
			activate := 0
			if strings.HasPrefix(to, "+") {
				activate, to = 1, to[1:]
			} else if strings.HasPrefix(to, "-") {
				activate, to = -1, to[1:]
			}
			if strings.TrimSpace(to) == "" {
				return nil, nil, s.errorf("a message to no one")
			}
			from := q.person(head[:at])
			step := seqStep{kind: seqMessage, from: from, to: q.person(to), text: labelText(text), dashed: a.dashed, head: a.head, both: a.both}
			if numbered {
				number++
				step.text = strings.TrimSpace(strconv.Itoa(number) + ". " + step.text)
			}
			q.steps = append(q.steps, step)
			if activate > 0 {
				q.steps = append(q.steps, seqStep{kind: seqActivate, from: step.to})
			} else if activate < 0 {
				q.steps = append(q.steps, seqStep{kind: seqDeactivate, from: from})
			}
		}
		if len(q.steps)+len(q.people) > maxElements {
			return nil, nil, errTooLarge
		}
	}
	if depth > 0 {
		return nil, nil, lines[len(lines)-1].errorf("a block without end")
	}
	if len(q.people) == 0 {
		return nil, nil, statement{line: 1}.errorf("no participants")
	}
	for i, p := range q.people {
		name := p.id
		if n, ok := named[i]; ok {
			name = n
		}
		names = append(names, name)
	}
	return q, names, nil
}

const (
	seqMargin    = 12
	seqColumnGap = 40
	activeWidth  = 10
)

func (d *Diagram) sequence(lines []statement) error {
	q, names, err := parseSequence(lines)
	if err != nil {
		return err
	}
	s := d.size
	head := float32(0)
	for i, p := range q.people {
		p.label = d.measure(names[i], 1, false)
		p.w = max(p.label.w+s*1.6, s*6)
		h := p.label.h + s
		if p.actor {
			h = p.label.h + s*2.6
		}
		head = max(head, h)
	}
	texts := make([]label, len(q.steps))
	for i, st := range q.steps {
		texts[i] = d.measure(st.text, 0.9, false)
	}
	// Columns far enough apart for the heads and for what goes between two.
	n := len(q.people)
	gaps := make([]float32, n) // gaps[i] is between i and i+1
	for i := 0; i+1 < n; i++ {
		gaps[i] = q.people[i].w/2 + q.people[i+1].w/2 + seqColumnGap
	}
	need := func(a, b int, room float32) {
		if a > b {
			a, b = b, a
		}
		have := float32(0)
		for i := a; i < b; i++ {
			have += gaps[i]
		}
		if b > a && room > have {
			for i := a; i < b; i++ {
				gaps[i] += (room - have) / float32(b-a)
			}
		}
	}
	for i, st := range q.steps {
		w := texts[i].w + s*2
		switch {
		case st.kind == seqMessage && st.from == st.to && st.from+1 < n:
			need(st.from, st.from+1, w+40)
		case st.kind == seqMessage:
			need(st.from, st.to, w)
		case st.kind == seqNote && st.word == "right" && st.from+1 < n:
			need(st.from, st.from+1, w+s)
		case st.kind == seqNote && st.word == "left" && st.from > 0:
			need(st.from-1, st.from, w+s)
		case st.kind == seqNote && st.word == "over" && st.from != st.to:
			need(st.from, st.to, w-s*2)
		case st.kind == seqNote && st.word == "over":
			if st.from > 0 {
				need(st.from-1, st.from, w/2+q.people[st.from-1].w/2+s)
			}
			if st.from+1 < n {
				need(st.from, st.from+1, w/2+q.people[st.from+1].w/2+s)
			}
		}
	}
	x := float32(0)
	for i, p := range q.people {
		p.x = x
		x += gaps[i]
	}

	// The steps down the diagram, drawn into layers: blocks behind the
	// lifelines, activations over them, messages and notes over those.
	type frame struct {
		word     string
		text     label
		top      float32
		lo, hi   float32
		dividers []float32
		elses    []label
	}
	var stack []*frame
	var blocks, bars, marks Diagram
	widen := func(x0, x1 float32) {
		for _, f := range stack {
			f.lo, f.hi = min(f.lo, x0), max(f.hi, x1)
		}
	}
	active := make([][]float32, n) // the tops of the open activations
	bar := func(i int, top, bottom float32) {
		depth := len(active[i])
		bars.shape(shapeRect, ui.Rect{X: q.people[i].x - activeWidth/2 + float32(depth)*4, Y: top, W: activeWidth, H: max(bottom-top, 8)}, colorFill, colorBorder)
	}
	// edge is where a line from x meets the activation of participant i.
	edge := func(i int, from float32) float32 {
		c := q.people[i].x
		if len(active[i]) == 0 {
			return c
		}
		if from > c {
			return c + activeWidth/2 + float32(len(active[i])-1)*4
		}
		return c - activeWidth/2
	}
	y := head + s*0.5
	for k, st := range q.steps {
		t := texts[k]
		switch st.kind {
		case seqMessage:
			y += max(t.h, s) + s*0.4
			// An arrow that activates starts its receiver's bar here.
			if st.from == st.to {
				x0 := edge(st.from, q.people[st.from].x+1)
				pts := []point{{x0, y}, {x0 + 34, y}, {x0 + 34, y + s*1.4}, {x0, y + s*1.4}}
				marks.line(pts, 1.25, st.dashed, false, colorLine)
				marks.arrow(st.head, pts[2], pts[3], colorLine)
				marks.text(t, x0+42+t.w/2, y+s*0.7, colorText)
				widen(x0-s, x0+42+t.w+s)
				y += s * 1.4
				break
			}
			a, b := q.people[st.from].x, q.people[st.to].x
			x0, x1 := edge(st.from, b), edge(st.to, a)
			if k+1 < len(q.steps) && q.steps[k+1].kind == seqActivate && q.steps[k+1].from == st.to {
				x1 = b - activeWidth/2
				if a > b {
					x1 = b + activeWidth/2
				}
			}
			marks.line([]point{{x0, y}, {x1, y}}, 1.25, st.dashed, false, colorLine)
			marks.arrow(st.head, point{x0, y}, point{x1, y}, colorLine)
			if st.both {
				marks.arrow(st.head, point{x1, y}, point{x0, y}, colorLine)
			}
			mid := (a + b) / 2
			marks.text(t, mid, y-t.h/2-2, colorText)
			widen(min(a, b, mid-t.w/2)-s, max(a, b, mid+t.w/2)+s)
		case seqNote:
			w, h := t.w+s*1.4, t.h+s*0.8
			y += s * 0.6
			var left float32
			switch st.word {
			case "left":
				left = q.people[st.from].x - w - s*0.6
			case "right":
				left = q.people[st.from].x + s*0.6
			default:
				a, b := q.people[st.from].x, q.people[st.to].x
				a, b = min(a, b), max(a, b)
				if a != b {
					w = max(w, b-a+s*2)
				}
				left = (a+b)/2 - w/2
			}
			marks.shape(shapeRect, ui.Rect{X: left, Y: y, W: w, H: h}, colorBackground, colorNone)
			marks.shape(shapeRect, ui.Rect{X: left, Y: y, W: w, H: h}, colorPanel, colorLine)
			marks.text(t, left+w/2, y+h/2, colorText)
			widen(left-s*0.6, left+w+s*0.6)
			y += h
		case seqOpen:
			y += s * 0.8
			f := &frame{word: st.word, text: t, top: y, lo: float32(1e9), hi: float32(-1e9)}
			stack = append(stack, f)
			y += s*1.4 + t.h*0.3
		case seqElse:
			if len(stack) > 0 {
				f := stack[len(stack)-1]
				y += s * 0.8
				f.dividers = append(f.dividers, y)
				f.elses = append(f.elses, t)
				y += max(t.h, s) + s*0.3
			}
		case seqEnd:
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			y += s * 0.8
			if f.word == "" {
				break
			}
			if f.lo > f.hi {
				f.lo, f.hi = q.people[0].x-s, q.people[n-1].x+s
			}
			tag := d.measure(f.word, 0.85, true)
			f.hi = max(f.hi, f.lo+tag.w+s*1.5+f.text.w+s*2)
			r := ui.Rect{X: f.lo, Y: f.top, W: f.hi - f.lo, H: y - f.top}
			if f.word == "rect" {
				blocks.shape(shapeRect, r, colorPanel, colorNone)
			} else {
				blocks.shape(shapeRect, r, colorNone, colorLine)
				blocks.shape(shapeRect, ui.Rect{X: r.X, Y: r.Y, W: tag.w + s, H: tag.h + 4}, colorPanel, colorLine)
				blocks.text(tag, r.X+(tag.w+s)/2, r.Y+(tag.h+4)/2, colorText)
				if f.text.h > 0 {
					blocks.text(f.text, r.X+tag.w+s*1.8+f.text.w/2, r.Y+(tag.h+4)/2, colorMuted)
				}
				for i, dy := range f.dividers {
					blocks.line([]point{{r.X, dy}, {r.X + r.W, dy}}, 1, true, false, colorLine)
					if f.elses[i].h > 0 {
						// Over the lifelines it crosses.
						marks.shape(shapeRect, ui.Rect{X: r.X + r.W/2 - f.elses[i].w/2 - 3, Y: dy + 2, W: f.elses[i].w + 6, H: f.elses[i].h}, colorBackground, colorNone)
						marks.text(f.elses[i], r.X+r.W/2, dy+f.elses[i].h/2+2, colorMuted)
					}
				}
			}
			widen(f.lo-s*0.6, f.hi+s*0.6)
		case seqActivate:
			active[st.from] = append(active[st.from], y)
		case seqDeactivate:
			if l := active[st.from]; len(l) > 0 {
				top := l[len(l)-1]
				active[st.from] = l[:len(l)-1]
				bar(st.from, top, y)
			}
		}
	}
	y += s
	for i := range active {
		for len(active[i]) > 0 {
			top := active[i][len(active[i])-1]
			active[i] = active[i][:len(active[i])-1]
			bar(i, top, y)
		}
	}

	d.items = append(d.items, blocks.items...)
	for _, p := range q.people {
		d.line([]point{{p.x, head}, {p.x, y}}, 1, true, false, colorLine)
	}
	d.items = append(d.items, bars.items...)
	d.items = append(d.items, marks.items...)
	for _, p := range q.people {
		for _, top := range []float32{0, y} {
			if p.actor {
				d.actor(p, top, head)
				continue
			}
			r := ui.Rect{X: p.x - p.w/2, Y: top, W: p.w, H: head}
			d.shape(shapeRect, r, colorFill, colorBorder)
			d.text(p.label, p.x, top+head/2, colorText)
		}
	}
	if q.title != "" {
		title := d.measure(q.title, 1.15, true)
		d.text(title, (q.people[0].x+q.people[n-1].x)/2, -title.h, colorText)
	}
	d.frame(seqMargin)
	return nil
}

// actor draws a stick figure over its name, in a head h high at top.
func (d *Diagram) actor(p *participant, top, h float32) {
	s := d.size
	cy := top + s*0.45
	d.shape(shapeCircle, ui.Rect{X: p.x - s*0.35, Y: cy - s*0.35, W: s * 0.7, H: s * 0.7}, colorFill, colorBorder)
	neck, hip := cy+s*0.35, cy+s*1.1
	d.line([]point{{p.x, neck}, {p.x, hip}}, 1.25, false, false, colorBorder)
	d.line([]point{{p.x - s*0.6, neck + s*0.25}, {p.x + s*0.6, neck + s*0.25}}, 1.25, false, false, colorBorder)
	d.line([]point{{p.x - s*0.45, hip + s*0.6}, {p.x, hip}, {p.x + s*0.45, hip + s*0.6}}, 1.25, false, false, colorBorder)
	d.text(p.label, p.x, top+h-p.label.h/2, colorText)
}

package tex

import (
	"math"
	"strconv"
	"strings"
	"sync"

	itext "github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// box is laid out math: its advance width, how far it reaches above the
// baseline and below it, and how to draw it with its baseline at y.
type box struct {
	w, asc, desc float32
	draw         func(p *ui.Painter, x, y float32, c style.Color)
}

// level is how small the math is: the display and text styles are full size,
// scripts 70% and scripts of scripts 50%.
type level uint8

const (
	display level = iota
	text
	script
	scriptScript
)

func (l level) scale() float32 {
	switch l {
	case script:
		return 0.7
	case scriptScript:
		return 0.5
	}
	return 1
}

// smaller is the style of scripts, and fraction parts.
func (l level) smaller() level { return min(l+1, scriptScript) }

// engine lays math out at a size.
type engine struct{ size float32 }

func (e engine) em(l level) float32 { return e.size * l.scale() }

type shaped struct {
	layout *itext.Layout
	w      float32
	asc    float32
	desc   float32
}

var shapedMu sync.Mutex
var shapedCache = map[itext.Style]*shapedTexts{}

// shapedTexts are the texts shaped in one font.
type shapedTexts struct{ m map[string]*shaped }

var shapedCount int

// shape returns s shaped in font, which texts of a size and variant share.
func shape(s string, font itext.Style) *shaped {
	shapedMu.Lock()
	defer shapedMu.Unlock()
	if sh, ok := shapedCache[font]; ok {
		if x, ok := sh.m[s]; ok {
			return x
		}
	}
	if shapedCount > 4096 {
		clear(shapedCache)
		shapedCount = 0
	}
	sys := itext.Shared()
	l := sys.Layout(itext.Params{Text: s, Style: font})
	asc, desc, _ := sys.Metrics(font)
	if len(l.Lines) > 0 {
		asc = l.Lines[0].Baseline
	}
	sh := &shaped{layout: l, w: l.Width, asc: asc, desc: desc}
	if shapedCache[font] == nil {
		shapedCache[font] = &shapedTexts{m: map[string]*shaped{}}
	}
	shapedCache[font].m[s] = sh
	shapedCount++
	return sh
}

func fontOf(v variant, size float32) itext.Style {
	f := itext.Style{Size: size}
	switch v {
	case vItalic:
		f.Italic = true
	case vBold:
		f.Weight = 700
	case vMono:
		f.Family = "monospace"
	case vSans:
		f.Family = "sans-serif"
	}
	return f
}

// glyphs is a box of text in a font.
func glyphs(s string, font itext.Style) box {
	sh := shape(s, font)
	return box{w: sh.w, asc: sh.asc * 0.82, desc: sh.desc * 0.7,
		draw: func(p *ui.Painter, x, y float32, c style.Color) {
			p.Text(sh.layout, x, y-sh.asc, c)
		}}
}

func (b box) shifted(dy float32) box { // dy raises
	d := b.draw
	return box{w: b.w, asc: b.asc + dy, desc: max(b.desc-dy, 0), draw: func(p *ui.Painter, x, y float32, c style.Color) {
		if d != nil {
			d(p, x, y-dy, c)
		}
	}}
}

func empty(w float32) box { return box{w: w} }

// row puts boxes side by side.
func row(items []box) box {
	var r box
	for _, b := range items {
		r.w += b.w
		r.asc = max(r.asc, b.asc)
		r.desc = max(r.desc, b.desc)
	}
	items = append([]box(nil), items...)
	r.draw = func(p *ui.Painter, x, y float32, c style.Color) {
		for _, b := range items {
			if b.draw != nil {
				b.draw(p, x, y, c)
			}
			x += b.w
		}
	}
	return r
}

func (e engine) space(em float32, l level) box { return empty(em * e.em(l)) }

type class uint8

const (
	ord class = iota
	op
	bin
	rel
	punct
	open
	closing
)

func classOf(n *node) class {
	switch n.kind {
	case nBigOp, nOperator:
		return op
	case nSymbol:
		switch n.text {
		case "=", "<", ">", "≤", "≥", "≠", "≈", "≡", "∼", "≃", "≅", "∝", "≪", "≫", "≺", "≻", "≐", "⊂", "⊃", "⊆", "⊇", "∈", "∉", "∋",
			"→", "←", "⇒", "⇐", "↔", "⇔", "⟹", "⟸", "↦", "⟶", "⟵", "↗", "↘", "↪", "⇀", "∣", "∥", "⊥", ":":
			return rel
		case "+", "-", "−", "±", "∓", "×", "÷", "⋅", "∗", "⋆", "∘", "∙", "⊕", "⊖", "⊗", "⊙", "∪", "∩", "∖", "∧", "∨", "⊎":
			return bin
		case ",", ";":
			return punct
		case "(", "[", "⟨", "⌊", "⌈", "{":
			return open
		case ")", "]", "⟩", "⌋", "⌉", "}":
			return closing
		}
	}
	return ord
}

// layout lays out a node.
func (e engine) layout(n *node, l level, v variant) box {
	em := e.em(l)
	switch n.kind {
	case nGroup:
		return e.hlist(n.kids, l)
	case nSymbol:
		s := n.text
		if s == "-" {
			s = "−"
		}
		variant := n.variant
		if variant == vItalic {
			variant = v
		}
		if n.variant == vBlackboard || n.variant == vCalligraphic {
			variant = n.variant
		}
		switch variant {
		case vBlackboard:
			s = mapRunes(s, blackboardRune)
			variant = vRoman
		case vCalligraphic:
			s = mapRunes(s, calligraphicRune)
			variant = vRoman
		}
		return glyphs(s, fontOf(variant, em))
	case nOperator:
		return glyphs(n.text, fontOf(vRoman, em))
	case nBigOp:
		scale := float32(1)
		if l == display {
			scale = 1.35
		}
		g := glyphs(n.text, fontOf(vRoman, em*scale))
		if n.text == "∫" || n.text == "∬" || n.text == "∭" || n.text == "∮" {
			// An integral hangs below the line as it rises above.
			g.asc, g.desc = em*0.95*scale*0.75, em*0.3*scale
		}
		return g.shifted(-g.desc*0.1 + 0)
	case nText:
		return glyphs(n.text, fontOf(n.variant, em))
	case nSpace:
		f, _ := strconv.ParseFloat(n.text, 32)
		return empty(float32(f) * em)
	case nFrac:
		return e.frac(n, l, v)
	case nSqrt:
		return e.sqrt(n, l, v)
	case nScripts:
		return e.scripts(n, l, v)
	case nAccent:
		return e.accent(n, l, v)
	case nLimits:
		return e.limits(n, l, v)
	case nDelimited:
		inner := e.layout(n.kids[0], l, v)
		return e.fence(inner, n.left, n.right, l)
	case nMatrix:
		return e.matrix(n, l, v)
	}
	return empty(0)
}

func mapRunes(s string, f func(rune) rune) string {
	return strings.Map(f, s)
}

// hlist lays out a group, with the spaces around relations and operators.
func (e engine) hlist(kids []*node, l level) box {
	var items []box
	em := e.em(l)
	variantNow := vItalic
	for i, k := range kids {
		if k.kind == nStyle {
			switch k.text {
			case "displaystyle":
				l = display
			case "textstyle":
				l = text
			case "scriptstyle":
				l = script
			case "scriptscriptstyle":
				l = scriptScript
			}
			em = e.em(l)
			continue
		}
		c := classOf(k)
		if k.kind == nScripts {
			c = classOf(k.kids[0])
		}
		before, after := float32(0), float32(0)
		switch c {
		case rel:
			before, after = 0.28, 0.28
		case bin:
			// A sign with nothing to its left is a sign, not an operator.
			if i > 0 && classOf(kids[i-1]) != bin && classOf(kids[i-1]) != rel && classOf(kids[i-1]) != open && classOf(kids[i-1]) != punct && i < len(kids)-1 {
				before, after = 0.22, 0.22
			}
		case punct:
			after = 0.17
		case op:
			after = 0.17
			if i > 0 {
				before = 0.17
			}
		}
		if l >= script {
			before, after = 0, 0
		}
		if before > 0 {
			items = append(items, empty(before*em))
		}
		items = append(items, e.layout(k, l, variantNow))
		if after > 0 {
			items = append(items, empty(after*em))
		}
	}
	if len(items) == 0 {
		return empty(0)
	}
	return row(items)
}

const axisHeight = 0.25

func (e engine) frac(n *node, l level, v variant) box {
	em := e.em(l)
	sub := l.smaller()
	if n.text == "display" {
		sub = text
	} else if n.text == "text" {
		sub = script
	}
	num, den := e.layout(n.kids[0], sub, v), e.layout(n.kids[1], sub, v)
	thick := max(em*0.06, 0.6)
	if n.text == "binom" {
		thick = 0
	}
	pad := em * 0.12
	w := max(num.w, den.w) + 2*pad
	gap := em * 0.18
	axis := em * axisHeight
	numUp := axis + thick/2 + gap + num.desc
	denDown := -(axis - thick/2 - gap - den.asc) // below the baseline
	denDown = max(denDown, den.asc-axis+thick/2+gap)
	b := box{w: w, asc: numUp + num.asc, desc: denDown + den.desc}
	b.draw = func(p *ui.Painter, x, y float32, c style.Color) {
		if num.draw != nil {
			num.draw(p, x+(w-num.w)/2, y-numUp, c)
		}
		if den.draw != nil {
			den.draw(p, x+(w-den.w)/2, y+denDown, c)
		}
		if thick > 0 {
			p.Line(x+pad/2, y-axis, x+w-pad/2, y-axis, thick, c)
		}
	}
	if n.left != "" {
		return e.fence(b, n.left, n.right, l)
	}
	return b
}

func (e engine) sqrt(n *node, l level, v variant) box {
	em := e.em(l)
	body := e.layout(n.kids[0], l, v)
	gap := em * 0.14
	thick := max(em*0.06, 0.6)
	top := body.asc + gap + thick
	hook := em * 0.55
	var index box
	indexW := float32(0)
	if len(n.kids) > 1 {
		index = e.layout(n.kids[1], scriptScript, v)
		indexW = max(index.w-hook*0.55, 0)
	}
	b := box{w: indexW + hook + body.w + em*0.08, asc: top + em*0.05, desc: body.desc}
	b.draw = func(p *ui.Painter, x, y float32, c style.Color) {
		x0 := x + indexW
		low := y + body.desc
		pts := [][2]float32{
			{x0, y - top*0.42},
			{x0 + hook*0.25, y - top*0.5},
			{x0 + hook*0.55, low},
			{x0 + hook, y - top},
			{x0 + hook + body.w + em*0.06, y - top},
		}
		p.StrokePolyline(pts, thick, c)
		if body.draw != nil {
			body.draw(p, x0+hook+em*0.02, y, c)
		}
		if index.draw != nil {
			index.draw(p, x, y-top*0.55, c)
		}
	}
	return b
}

func (e engine) scripts(n *node, l level, v variant) box {
	em := e.em(l)
	base := n.kids[0]
	b := e.layout(base, l, v)
	var sup, sub box
	hasSup, hasSub := n.sup != nil, n.sub != nil
	sl := l.smaller()
	if l == display {
		sl = script
	}
	if hasSup {
		sup = e.layout(n.sup, sl, v)
	}
	if hasSub {
		sub = e.layout(n.sub, sl, v)
	}
	limits := (base.kind == nBigOp && l == display && base.text != "∫" && base.text != "∬" && base.text != "∭" && base.text != "∮") ||
		(base.kind == nOperator && limitOperators[base.text] && l == display)
	if limits {
		w := max(b.w, max(sup.w, sub.w))
		gap := em * 0.1
		asc := b.asc
		desc := b.desc
		supUp, subDown := float32(0), float32(0)
		if hasSup {
			supUp = b.asc + gap + sup.desc
			asc = supUp + sup.asc
		}
		if hasSub {
			subDown = b.desc + gap + sub.asc
			desc = subDown + sub.desc
		}
		return box{w: w, asc: asc, desc: desc, draw: func(p *ui.Painter, x, y float32, c style.Color) {
			if b.draw != nil {
				b.draw(p, x+(w-b.w)/2, y, c)
			}
			if hasSup && sup.draw != nil {
				sup.draw(p, x+(w-sup.w)/2, y-supUp, c)
			}
			if hasSub && sub.draw != nil {
				sub.draw(p, x+(w-sub.w)/2, y+subDown, c)
			}
		}}
	}
	supRaise := max(em*0.38, b.asc-em*0.3)
	if hasSup && onlyPrimes(n.sup) {
		// The prime's glyph already stands high.
		supRaise = max(em*0.08, b.asc-em*0.75)
	}
	subDrop := max(em*0.2, b.desc+em*0.08)
	if hasSup && hasSub {
		// Keep them apart.
		if need := em*0.15 - ((supRaise - sup.desc) - (sub.asc - subDrop)); need > 0 {
			subDrop += need
		}
	}
	w := b.w + max(sup.w, sub.w) + em*0.04
	asc, desc := b.asc, b.desc
	if hasSup {
		asc = max(asc, supRaise+sup.asc)
	}
	if hasSub {
		desc = max(desc, subDrop+sub.desc)
	}
	return box{w: w, asc: asc, desc: desc, draw: func(p *ui.Painter, x, y float32, c style.Color) {
		if b.draw != nil {
			b.draw(p, x, y, c)
		}
		x += b.w + em*0.02
		if hasSup && sup.draw != nil {
			sup.draw(p, x, y-supRaise, c)
		}
		if hasSub && sub.draw != nil {
			sub.draw(p, x, y+subDrop, c)
		}
	}}
}

func onlyPrimes(n *node) bool {
	if n.kind != nGroup || len(n.kids) == 0 {
		return false
	}
	for _, k := range n.kids {
		if k.text != "′" {
			return false
		}
	}
	return true
}

func (e engine) accent(n *node, l level, v variant) box {
	em := e.em(l)
	base := e.layout(n.kids[0], l, v)
	mark := glyphs(n.text, fontOf(vRoman, em))
	up := base.asc - em*0.15
	if n.text == "‾" {
		up = base.asc + em*0.05
	}
	return box{w: base.w, asc: base.asc + em*0.28, desc: base.desc, draw: func(p *ui.Painter, x, y float32, c style.Color) {
		if base.draw != nil {
			base.draw(p, x, y, c)
		}
		if n.text == "‾" {
			p.Line(x+em*0.05, y-up-em*0.12, x+base.w-em*0.05, y-up-em*0.12, max(em*0.06, 0.6), c)
			return
		}
		if mark.draw != nil {
			mark.draw(p, x+(base.w-mark.w)/2, y-up, c)
		}
	}}
}

func (e engine) limits(n *node, l level, v variant) box {
	em := e.em(l)
	body := e.layout(n.kids[0], l, v)
	thick := max(em*0.06, 0.6)
	over := n.text == "overline" || n.text == "overbrace"
	b := body
	if over {
		b.asc = body.asc + em*0.2
	} else {
		b.desc = body.desc + em*0.2
	}
	b.draw = func(p *ui.Painter, x, y float32, c style.Color) {
		if body.draw != nil {
			body.draw(p, x, y, c)
		}
		if over {
			p.Line(x, y-body.asc-em*0.1, x+body.w, y-body.asc-em*0.1, thick, c)
		} else {
			p.Line(x, y+body.desc+em*0.1, x+body.w, y+body.desc+em*0.1, thick, c)
		}
	}
	return b
}

// fence puts delimiters around a box, as tall as it.
func (e engine) fence(inner box, left, right string, l level) box {
	em := e.em(l)
	h := inner.asc + inner.desc
	scale := float32(math.Min(3.4, math.Max(1, float64(h/(em*1.15)))))
	mid := (inner.asc - inner.desc) / 2 // the middle of the content above the baseline
	delim := func(s string) box {
		if s == "" {
			return empty(em * 0.1)
		}
		if s == "|" || s == "‖" || s == "∣" {
			n := float32(1)
			if s == "‖" {
				n = 2
			}
			w := em*0.18 + (n-1)*em*0.14
			t := max(em*0.06, 0.6)
			half := max(h/2+em*0.1, em*0.55)
			return box{w: w, asc: mid + half, desc: max(half-mid, 0), draw: func(p *ui.Painter, x, y float32, c style.Color) {
				for i := float32(0); i < n; i++ {
					xx := x + em*0.09 + i*em*0.14
					p.Line(xx, y-mid-half, xx, y-mid+half, t, c)
				}
			}}
		}
		if scale > 1.2 && strings.Contains("()[]{}", s) && len(s) == 1 {
			return drawnDelimiter(s, em, mid, max(h/2+em*0.08, em*0.6))
		}
		g := glyphs(s, fontOf(vRoman, em*scale))
		sh := shape(s, fontOf(vRoman, em*scale))
		return box{w: g.w, asc: g.asc, desc: g.desc, draw: func(p *ui.Painter, x, y float32, c style.Color) {
			// The glyph's middle is about a third of its size above its baseline.
			base := y - mid + em*scale*0.3
			p.Text(sh.layout, x, base-sh.asc, c)
		}}
	}
	lb, rb := delim(left), delim(right)
	return row([]box{lb, inner, rb})
}

// drawnDelimiter strokes a parenthesis, bracket or brace reaching half above
// and below mid, which is above the baseline. A glyph scaled that tall would
// grow as wide and heavy.
func drawnDelimiter(s string, em, mid, half float32) box {
	w := em * 0.42
	thick := max(em*0.065, 0.7)
	mirror := s == ")" || s == "]" || s == "}"
	return box{w: w, asc: mid + half, desc: max(half-mid, 0), draw: func(p *ui.Painter, x, y float32, c style.Color) {
		cy := y - mid
		// at places a point: u across from the outer side, v from -1 to 1 down.
		at := func(u, v float32) [2]float32 {
			if mirror {
				u = 1 - u
			}
			return [2]float32{x + w*(0.18+0.64*u), cy + half*v}
		}
		var pts [][2]float32
		switch s {
		case "(", ")":
			for i := 0; i <= 16; i++ {
				v := float32(i)/8 - 1
				pts = append(pts, at(v*v*v*v*0.45+v*v*0.5, v))
			}
		case "[", "]":
			pts = [][2]float32{at(0.85, -1), at(0.1, -1), at(0.1, 1), at(0.85, 1)}
		default:
			k := min(em*0.3/half, 0.45)
			pts = [][2]float32{
				at(1, -1), at(0.62, -1+k*0.3), at(0.5, -1+k), at(0.5, -k), at(0.36, -k*0.35), at(0, 0),
				at(0.36, k*0.35), at(0.5, k), at(0.5, 1-k), at(0.62, 1-k*0.3), at(1, 1),
			}
		}
		p.StrokePolyline(pts, thick, c)
	}}
}

func (e engine) matrix(n *node, l level, v variant) box {
	em := e.em(l)
	sub := l
	if n.text == "matrix" || strings.HasSuffix(n.text, "matrix") || n.text == "cases" || n.text == "array" {
		sub = max(l, text)
	}
	rows := make([][]box, len(n.rows))
	cols := 0
	for i, r := range n.rows {
		rows[i] = make([]box, len(r))
		for j, cell := range r {
			rows[i][j] = e.layout(cell, sub, v)
		}
		cols = max(cols, len(r))
	}
	widths := make([]float32, cols)
	for _, r := range rows {
		for j, b := range r {
			widths[j] = max(widths[j], b.w)
		}
	}
	heightAsc := make([]float32, len(rows))
	heightDesc := make([]float32, len(rows))
	for i, r := range rows {
		heightAsc[i], heightDesc[i] = em*0.7, em*0.2
		for _, b := range r {
			heightAsc[i] = max(heightAsc[i], b.asc)
			heightDesc[i] = max(heightDesc[i], b.desc)
		}
	}
	aligned := n.text == "aligned" || n.text == "align" || n.text == "align*" || n.text == "split" || n.text == "eqnarray"
	leftAligned := n.text == "cases"
	colGap := em * 1
	if aligned {
		colGap = 0
	}
	rowGap := em * 0.35
	total := float32(0)
	for _, w := range widths {
		total += w
	}
	total += colGap * float32(max(cols-1, 0))
	totalH := float32(0)
	for i := range rows {
		totalH += heightAsc[i] + heightDesc[i]
	}
	totalH += rowGap * float32(max(len(rows)-1, 0))
	axis := em * axisHeight
	body := box{w: total, asc: totalH/2 + axis, desc: totalH/2 - axis}
	body.draw = func(p *ui.Painter, x, y float32, c style.Color) {
		top := y - body.asc
		for i, r := range rows {
			baseline := top + heightAsc[i]
			xx := x
			for j := 0; j < cols; j++ {
				if j < len(r) && r[j].draw != nil {
					cx := xx + (widths[j]-r[j].w)/2
					switch {
					case aligned && j%2 == 0:
						cx = xx + widths[j] - r[j].w
					case aligned || leftAligned:
						cx = xx
					}
					r[j].draw(p, cx, baseline, c)
				}
				xx += widths[j] + colGap
			}
			top += heightAsc[i] + heightDesc[i] + rowGap
		}
	}
	if n.left == "" && n.right == "" {
		return body
	}
	return e.fence(body, n.left, n.right, l)
}

// Layout is math laid out at a size, ready to draw.
type Layout struct {
	// Width, Ascent and Descent are its size in DIPs: how wide it is and how
	// far it reaches above and below its baseline.
	Width, Ascent, Descent float32
	// Err is why the source did not parse, in which case the layout is the
	// source as text.
	Err error
	box box
}

type layoutKey struct {
	src     string
	size    float32
	display bool
}

var layoutMu sync.Mutex
var layoutCache = map[layoutKey]*Layout{}

// Compile lays out src, which is the TeX of math between the dollars, at a
// font size in DIPs. In display, sums and limits stack their limits and
// fractions are full size, as in math set on a line of its own. Layouts are
// cached by their arguments.
func Compile(src string, size float32, display bool) *Layout {
	key := layoutKey{src, size, display}
	layoutMu.Lock()
	defer layoutMu.Unlock()
	if l, ok := layoutCache[key]; ok {
		return l
	}
	if len(layoutCache) > 2048 {
		clear(layoutCache)
	}
	l := compile(src, size, display)
	layoutCache[key] = l
	return l
}

func compile(src string, size float32, displayStyle bool) *Layout {
	root, err := parse(src)
	if err != nil {
		b := glyphs(src, itext.Style{Size: size})
		return &Layout{Width: b.w, Ascent: b.asc, Descent: b.desc, Err: err, box: b}
	}
	lv := text
	if displayStyle {
		lv = display
	}
	b := engine{size: size}.layout(root, lv, vItalic)
	return &Layout{Width: b.w, Ascent: b.asc, Descent: b.desc, box: b}
}

// Draw draws the math with its baseline at y and its left edge at x.
func (l *Layout) Draw(p *ui.Painter, x, y float32, color style.Color) {
	if l.box.draw != nil {
		l.box.draw(p, x, y, color)
	}
}

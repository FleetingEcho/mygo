package richtext

import (
	"sort"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// checkmark draws the check of a task done.
var checkmark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><path d="M3.5 8.5l3 3 6-7" fill="none" stroke="#000" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>`))

// draw paints paragraph id in r, its row's box: what its style shows
// behind it, the selection, its text and attachments, its list's marker,
// the composition and the caret.
func (ed *editor) draw(id uint64, p *ui.Painter, r ui.Rect) {
	i, ok := ed.index(id)
	if !ok {
		return
	}
	pv := ed.view(i, r.W)
	ed.stats.painted++
	pv.shown = ed.paintKeyOf(i, pv)
	lk := &ed.look
	st := pv.key.style
	x, y := r.X+pv.left, r.Y+pv.above
	r.H = min(r.H, pv.h)
	if pv.stood {
		ed.drawStand(p, pv, r)
		return
	}
	ed.paintBlock(p, pv, r)
	if t, ok := pv.t.(*rowText); ok {
		ed.paintRow(p, pv, t, x, y)
		ed.paintCells(p, pv, t, x, y)
		ed.paintTableHandles(p, pv, t, x, y)
	}
	// The selection.
	if k := pv.shown; k.selA < k.selB || k.nl {
		sel := lk.Selection
		if k.dim {
			sel = style.Palette.Text.Alpha(0.12)
		}
		for _, s := range pv.t.selection(k.selA, k.selB) {
			p.Fill(ui.Rect{X: x + s.X, Y: y + s.Y, W: s.W, H: s.H}, sel, 0)
		}
		if k.nl {
			// The newline selected, as a space after the line.
			cx, cy, ch := pv.t.caretAt(text.CaretPosition{Index: ed.displayLen(i, pv), Affinity: text.Upstream})
			p.Fill(ui.Rect{X: x + cx, Y: y + cy, W: lk.size * 0.35, H: ch}, sel, 0)
		}
	}
	// The runs' backgrounds, code's pills and highlights.
	start := 0
	for k := range pv.runs {
		rl := &pv.runs[k]
		if rl.bg.IsSet() && rl.attachment == nil {
			for _, s := range pv.t.selection(start, rl.end) {
				pad := float32(0)
				if rl.code {
					pad = 2
				}
				p.Fill(ui.Rect{X: x + s.X - pad, Y: y + s.Y, W: s.W + 2*pad, H: s.H}, rl.bg, rl.radius)
			}
		}
		start = rl.end
	}
	// The text, each run in its color, and its lines.
	base := lk.Text
	if st.Quote {
		base = lk.QuoteText
	}
	colors := ed.paintColors(p, pv, base)
	marks := ed.marksOf(i)
	pv.t.each(func(l *text.Layout, lx, ly float32, r0 int) {
		p.TextColored(l, x+lx, y+ly, base, func(c int) (style.Color, bool) {
			k := sort.Search(len(pv.runs), func(k int) bool { return pv.runs[k].end > r0+c })
			if k < len(pv.runs) && colors[k].IsSet() {
				return colors[k], true
			}
			return style.Color{}, false
		})
		start := 0
		for k := range pv.runs {
			rl := &pv.runs[k]
			a, b := max(start-r0, 0), min(rl.end-r0, len(l.Runes))
			if (rl.under || rl.strike) && a < b {
				c := base
				if colors[k].IsSet() {
					c = colors[k]
				}
				p.Decorate(l, x+lx, y+ly, a, b, c, rl.under, rl.strike)
			}
			start = rl.end
		}
		paintMarks(p, marks, l, x+lx, y+ly, r0)
		ed.paintObjects(p, pv, l, x+lx, y+ly, r0)
	})
	ed.paintMarker(p, pv, x, y)
	if i == 0 && ed.text.Len() == 0 && ed.compose == "" && ed.opts.Placeholder != "" {
		pl := ed.ts.Layout(text.Params{Text: ed.opts.Placeholder, Style: lk.paraStyle(st), Width: max(r.W-pv.left-pv.right, 1)})
		p.Text(pl, x, y, lk.Muted)
	}
	// What an input method composes, underlined.
	if ed.compose != "" && ed.caretPara() == i {
		cl := ed.caret - ed.text.paraStart(i)
		for _, s := range pv.t.selection(cl, cl+len([]rune(ed.compose))) {
			p.Fill(ui.Rect{X: x + s.X, Y: y + s.Y + s.H - 2, W: s.W, H: 1}, lk.Text, 0)
		}
	}
	if pv.shown.caret >= 0 {
		cx, cy, ch := ed.caretIn(i, pv)
		w := max(1/p.Scale(), 1)
		p.Fill(ui.Rect{X: x + cx, Y: y + cy, W: w, H: ch}, lk.Caret, 0)
	}
}

// drawStand paints what stands for a paragraph's text, and the selection
// over it.
func (ed *editor) drawStand(p *ui.Painter, pv *paraView, r ui.Rect) {
	if pv.stand.Draw == nil || pv.stand.hidden() {
		return
	}
	box := ui.Rect{X: r.X, Y: r.Y + pv.above, W: r.W, H: pv.stand.Height}
	p.Clip(box, 0, func() { pv.stand.Draw(p, box) })
	if pv.shown.selA < pv.shown.selB {
		p.Fill(box, ed.look.Selection, 6)
	}
}

// paintColors returns the color each run paints its text in: its own, or
// one legible on its background.
func (ed *editor) paintColors(p *ui.Painter, pv *paraView, base style.Color) []style.Color {
	colors := make([]style.Color, len(pv.runs))
	var under style.Color
	for k := range pv.runs {
		rl := &pv.runs[k]
		colors[k] = rl.color
		if !rl.bg.IsSet() || rl.attachment != nil {
			continue
		}
		th := p.Theme()
		if !under.IsSet() {
			under = ed.backdrop(th, pv.key.style)
		}
		back := th.Resolve(rl.bg).Over(under)
		fg, chosen := rl.color, rl.own
		if !fg.IsSet() {
			fg, chosen = base, false
		}
		if got := th.Resolve(fg); legible(got, back, chosen) != got {
			colors[k] = legible(got, back, chosen)
		}
	}
	return colors
}

// backdrop returns the opaque color behind the text of a paragraph of style
// st.
func (ed *editor) backdrop(th *ui.Theme, st ParagraphStyle) style.Color {
	lk := &ed.look
	under := th.Resolve(style.Palette.Background)
	if st.Callout != "" {
		under = th.Resolve(lk.CalloutBackground).Over(under)
	}
	if st.CodeBlock {
		under = th.Resolve(lk.CodeBlockBackground).Over(under)
	}
	if st.headerRow() {
		under = th.Resolve(lk.TableHeaderBackground).Over(under)
	}
	return under
}

// paintKeyOf returns what paragraph i paints of the selection, the caret
// and the focus.
func (ed *editor) paintKeyOf(i int, pv *paraView) paintKey {
	k := paintKey{caret: -1, marks: ed.marksVer}
	a, z := ed.selection()
	ps := ed.text.paraStart(i)
	pe := ps + seqAt(ed.text.seq(), i).n
	if a != z && a <= pe && z >= ps {
		k.selA, k.selB = ed.display(i, max(a, ps)-ps), ed.display(i, min(z, pe)-ps)
		k.nl = z > pe && i < ed.text.ParagraphCount()-1
		// Without the focus, as a toolbar's button takes it, the
		// selection shows in gray.
		k.dim = !ed.focused
	}
	if ed.focused && !ed.opts.ReadOnly && a == z && ed.caretPara() == i && ed.blinkOn && (ed.active == nil || ed.active.Peek()) {
		k.caret = ed.caret - ps
		if ed.compose != "" {
			k.composeCaret = ed.composeCaret
		}
		k.affinity = ed.affinity
	}
	return k
}

// paintBlock paints what a paragraph shows behind its text: the
// background of a block of code, the bars of a quotation.
func (ed *editor) paintBlock(p *ui.Painter, pv *paraView, r ui.Rect) {
	lk := &ed.look
	st := pv.key.style
	ctx := &pv.key.ctx
	indent := float32(st.Indent) * lk.indent
	if st.Rule {
		w := max(lk.RuleWidth, 1/p.Scale())
		p.Fill(ui.Rect{X: r.X + indent, Y: r.Y + (r.H-w)/2, W: r.W - indent, H: w}, lk.RuleColor, w/2)
	}
	if st.Callout != "" {
		// One rounded card for the alert's paragraphs at one quote and
		// indent level, below the app's margin (Space).
		radius := lk.size * lk.CalloutRadius
		m := ctx.margin
		look := ed.calloutLook(st)
		back := lk.CalloutBackground
		if look.Color.IsSet() {
			back = look.Color.Alpha(0.09)
		}
		indent := float32(ctx.quoteBase) * lk.indent
		box := ui.Rect{X: r.X + indent, Y: r.Y + m, W: r.W - indent, H: r.H - m}
		fill := box
		if !ctx.calloutFirst {
			fill.Y, fill.H = fill.Y-2*radius, fill.H+2*radius
		}
		if !ctx.calloutLast {
			fill.H += 2 * radius
		}
		p.Clip(box, 0, func() { p.Fill(fill, back, radius) })
		if ctx.calloutTitle > 0 {
			ink := look.Color
			if !ink.IsSet() {
				ink = lk.Text
			}
			x := box.X + float32(st.quoteDepth())*lk.quoteIndent() + lk.size*lk.CalloutPadding[0]
			y := box.Y + lk.size*lk.CalloutPadding[1]
			title := ed.ts.Layout(text.Params{Text: look.Title, Style: text.Style{Family: lk.family, Size: lk.size, Weight: 600}})
			if look.Icon != nil {
				side := lk.size * 1.1
				p.Icon(look.Icon, ui.Rect{X: x, Y: y + (title.Height-side)/2, W: side, H: side}, ink)
				x += side + lk.size*0.45
			}
			p.Text(title, x, y, ink)
		}
	}
	if st.CodeBlock {
		// One block for the paragraphs of code next to each other, rounded
		// at its ends, below the app's margin (Space).
		radius := lk.size * lk.CodeBlockRadius
		m := ctx.margin
		box := ui.Rect{X: r.X + indent, Y: r.Y + m, W: r.W - indent, H: r.H - m}
		fill := box
		if !ctx.codeFirst {
			fill.Y, fill.H = fill.Y-2*radius, fill.H+2*radius
		}
		if !ctx.codeLast {
			fill.H += 2 * radius
		}
		p.Clip(box, 0, func() { p.Fill(fill, lk.CodeBlockBackground, radius) })
		if ctx.codeFirst && st.CodeLanguage() != "" && !ed.opts.HideCodeLanguageLabel {
			label := ed.ts.Layout(text.Params{Text: st.CodeLanguage(), Style: text.Style{Family: lk.CodeFont, Size: lk.size * 0.75}})
			x := box.X + box.W - label.Width - lk.size*lk.CodeBlockPadding[0]
			p.Text(label, max(x, box.X+4), box.Y+lk.size*0.25, lk.Muted)
		}
	}
	if depth := st.quoteDepth(); depth > 0 {
		top, h := r.Y, r.H
		if ctx.quoteAbove == 0 {
			top, h = top+ctx.barTop, h-ctx.barTop
		}
		w, ink := lk.QuoteBarWidth, lk.QuoteBar
		if look := ed.calloutLook(st); st.Callout != "" && look.Color.IsSet() {
			ink = look.Color
		}
		for level := range depth {
			bar := ui.Rect{X: r.X + float32(ctx.quoteBase)*lk.indent + float32(level)*lk.quoteIndent(), Y: top, W: w, H: h}
			// Rounded only at the ends of its quotation.
			radii := [4]float32{w / 2, w / 2, w / 2, w / 2}
			if ctx.quoteAbove > level {
				radii[0], radii[1] = 0, 0
			}
			if ctx.quoteBelow > level {
				radii[2], radii[3] = 0, 0
			}
			p.FillRadii(bar, radii, ink)
		}
	}
}

// paintMarker paints the marker of an item of a list: its bullet, its
// number, or its check box.
func (ed *editor) paintMarker(p *ui.Painter, pv *paraView, x, y float32) {
	st := pv.key.style
	if st.List == NoList || ed.opts.HideMarker != nil && ed.opts.HideMarker(st) {
		return
	}
	lk := &ed.look
	_, ly, lh := pv.t.caretAt(text.CaretPosition{})
	size := lk.paraStyle(st).Size
	if st.List == Tasks {
		box := size * 0.95
		bx := x - lk.indent + (lk.indent-box)/2 - lk.indent*0.1
		if in := lk.taskInset(); in > 0 {
			box = lk.size * 0.95
			bx = x - in + (lk.size-box)/2
		}
		by := y + ly + (lh-box)/2
		r := ui.Rect{X: bx, Y: by, W: box, H: box}
		if st.Checked {
			p.Fill(r, lk.Checkbox, box*0.25)
			p.Icon(checkmark, r, lk.Checkmark)
		} else {
			p.Border(r, lk.Muted, 1.25, box*0.25)
		}
		return
	}
	ml := pv.markerLay
	if ml == nil {
		return
	}
	mx := x - ml.Width - lk.indent*0.25
	if st.List == Bullets {
		mx = x - lk.indent*0.5 - ml.Width/2
	}
	p.Text(ml, mx, y+ly, lk.Marker)
}

// paintObjects draws the attachments of a layout at (x, y), whose first
// rune is the paragraph's r0: an image, the app's drawing, or a box with
// the attachment's name.
func (ed *editor) paintObjects(p *ui.Painter, pv *paraView, l *text.Layout, x, y float32, r0 int) {
	if pv.block {
		return
	}
	for li := range l.Lines {
		line := &l.Lines[li]
		for _, g := range line.Glyphs {
			if !g.Object {
				continue
			}
			rl := pv.runAt(r0 + g.Cluster)
			if rl == nil || rl.attachment == nil {
				continue
			}
			at := rl.attachment
			r := ui.Rect{X: x + g.X, Y: y + line.Baseline - rl.oh, W: rl.ow, H: rl.oh + rl.od}
			if box := rl.box; box != nil {
				if box.Draw == nil {
					continue
				}
				if box.Width > rl.ow+0.5 {
					// Wider than the line: what does not fit is clipped.
					p.Clip(r, 0, func() { box.Draw(p, r.X, r.Y+rl.oh, ed.look.Text) })
					continue
				}
				box.Draw(p, r.X, y+line.Baseline, ed.look.Text)
				continue
			}
			picture := at.Image
			if at.wantsPicture() && ed.opts.Picture != nil {
				var width float32
				if picture, width, _ = ed.opts.Picture(at); width < 0 {
					continue // hidden
				}
			}
			switch {
			case at.Draw != nil:
				at.Draw(p, r)
			case picture != nil:
				p.Image(picture, r, ui.Contain)
			default:
				// Not loaded: a box with its name.
				p.Fill(r, ed.look.CodeBlockBackground, 4)
				p.Border(r, style.Palette.Border, 1, 4)
				if at.Name != "" {
					nl := ed.ts.Layout(text.Params{Text: at.Name, Style: text.Style{Family: ed.look.family, Size: ed.look.size * 0.85}, Width: max(r.W-8, 1)})
					p.Clip(r, 4, func() { p.Text(nl, r.X+4, r.Y+(r.H-nl.Height)/2, ed.look.Muted) })
				}
			}
		}
	}
}

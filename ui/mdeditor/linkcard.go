package mdeditor

import (
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
)

const (
	// linkCardDelay is how long the pointer rests on a link before its card
	// shows, and linkCardLinger how long the card stays as the pointer goes,
	// time enough to reach it.
	linkCardDelay  = 400 * time.Millisecond
	linkCardLinger = 300 * time.Millisecond
	linkCardWidth  = 360
	// linkCardRunes is the most of an address a card shows. A longer one, as
	// of data, is cut, and says so.
	linkCardRunes = 1000
)

// linkTarget is a link of the document, or the mark of a footnote.
type linkTarget struct {
	start, end int
	url        string // empty for a footnote
	footnote   string
	// rect is the line of it under the pointer, in the text.
	rect ui.Rect
}

func (t linkTarget) valid() bool { return t.end > t.start }

func (t linkTarget) same(u linkTarget) bool {
	return t.start == u.start && t.end == u.end && t.url == u.url && t.footnote == u.footnote
}

// linkCard is the card beside the link the pointer rests on.
type linkCard struct {
	shown *ui.Signal[linkTarget]
	// over is the link under the pointer, at pointer, and dismissed the one
	// whose card was closed with the pointer on it: it opens none until the
	// pointer has left it.
	over, dismissed linkTarget
	pointer         ui.Point
	inCard          bool
	cancel          func() // stops the wait to open or to close
}

// linkTargetAt returns the link or the footnote's mark at p in the text.
func (state *editorState) linkTargetAt(p ui.Point) linkTarget {
	doc := state.doc
	at, ok := doc.RuneAt(p)
	if !ok {
		return linkTarget{}
	}
	text := doc.Text()
	attrs := text.AttributesAt(at)
	t := linkTarget{start: at, end: at + 1}
	if attrs.Link != "" {
		t.url = attrs.Link
		t.start, t.end = text.LinkRange(at)
	} else if a := attrs.Attachment; a != nil && a.Kind == richtext.FootnoteReference {
		t.footnote = a.Source
	} else {
		return linkTarget{}
	}
	rects, _ := doc.RangeRects(t.start, t.end)
	for _, r := range rects {
		if r.Contains(p) {
			t.rect = r
			return t
		}
	}
	return linkTarget{}
}

func (l *linkCard) stop() {
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
}

func (l *linkCard) hide() {
	l.stop()
	l.inCard = false
	l.shown.Set(linkTarget{})
}

// dismiss closes the card, and opens none for the link under the pointer until
// the pointer has left it. It reports whether a card showed.
func (l *linkCard) dismiss() bool {
	if l.shown == nil {
		return false
	}
	was := l.shown.Peek().valid()
	l.dismissed = l.over
	l.hide()
	return was
}

// leave has the card close once the pointer stayed away from it.
func (l *linkCard) leave(c *ui.Context) {
	if l.shown == nil {
		return
	}
	l.stop()
	l.over, l.dismissed = linkTarget{}, linkTarget{}
	if l.shown.Peek().valid() && !l.inCard {
		l.cancel = c.After(linkCardLinger, func() {
			l.cancel = nil
			if !l.inCard {
				l.hide()
			}
		})
	}
}

// linkCardMove follows the pointer over the text.
func (state *editorState) linkCardMove(x, y float32) {
	l := &state.linkCard
	if l.shown == nil || !ui.Untrack(state.c.Preferences).Hover() {
		return
	}
	l.pointer = ui.Point{X: x, Y: y}
	t := state.linkTargetAt(l.pointer)
	switch {
	case !t.valid():
		if l.over.valid() || l.dismissed.valid() {
			l.leave(state.c)
		}
		return
	case t.same(l.over):
		return
	}
	l.over = t
	if t.same(l.dismissed) {
		return
	}
	l.dismissed = linkTarget{}
	l.stop()
	if t.same(l.shown.Peek()) {
		return
	}
	// The card of another link stays meanwhile: the pointer may be on its way
	// to it over this one.
	l.cancel = state.c.After(linkCardDelay, func() {
		l.cancel = nil
		// The text may have moved since.
		if now := state.linkTargetAt(l.pointer); now.valid() && !ui.Untrack(state.linkCardBlocked) {
			l.shown.Set(now)
		} else {
			l.hide()
		}
	})
}

// listOpen reports whether a list of completions shows under the caret.
func (state *editorState) listOpen() bool {
	return state.completion.open || state.slashOpen || state.emoji.open
}

// linkCardBlocked reports whether something else has the place or the pointer.
func (state *editorState) linkCardBlocked() bool {
	state.follow()
	if state.geometry.pressed.Get() || state.linkOpen.Get() || state.listOpen() || state.dialogOpen() || state.c.PopoverMenuOpen() {
		return true
	}
	// The formats show over a selection.
	a, c := state.doc.Selection()
	return a != c && (state.opts.Bubble || state.opts.Preset == Notion) && !state.readOnly
}

// buildLinkCard shows the card, and closes it as anything else happens.
func buildLinkCard(doc *Document, state *editorState) {
	l := &state.linkCard
	*l = linkCard{shown: ui.NewSignalFunc(linkTarget{}, linkTarget.same).OwnedWrite()}
	ui.OnCleanup(l.stop)
	type now struct {
		version       uint64
		anchor, caret int
		blocked       bool
		// top is the first paragraph in view: scrolled, the text went from
		// under the pointer.
		top richtext.ParagraphBox
	}
	ui.Watch(func() now {
		a, c := doc.Selection()
		n := now{version: doc.Rich().Version(), anchor: a, caret: c, blocked: state.linkCardBlocked()}
		if boxes := state.geometry.boxes.Get(); len(boxes) > 0 {
			n.top = boxes[0]
		}
		return n
	}, func(now, now) { l.dismiss() })

	anchor := anchorAt(func() ui.Rect { return l.shown.Get().rect })
	ui.DynamicOn(l.shown.Get, func(t linkTarget) {
		if !t.valid() {
			return
		}
		// Where the text has not the keyboard, its keys do not hear Escape.
		ui.Shortcut(0, ui.KeyEscape, func() { l.dismiss() })
		ui.AttachTo(anchor, ui.Placement{Offset: 4}, func(panel ui.Element) {
			panel.KeepFocus().Label(state.m().LinkPreview).Style(popupLook, style.Padding(10, 12), style.Gap(6), style.MaxWidth(linkCardWidth), style.Align(style.Stretch),
				style.Shadow(style.BoxShadow{Y: 4, Blur: 16, Color: style.RGBA(0, 0, 0, 0.16)}))
			panel.OnHover(func(in bool) {
				if l.inCard = in; in {
					l.stop()
				} else {
					l.leave(state.c)
				}
			})
			linkCardContent(doc, state, t)
		})
	})
}

func linkCardContent(doc *Document, state *editorState, t linkTarget) {
	l, m := &state.linkCard, state.m()
	strong := func(s string) {
		ui.Text(s).Style(style.FontWeight(style.Weight(600)), style.TextColor(style.Palette.Text))
	}
	muted := func(s string, lines int) {
		ui.Text(s).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.MaxLines(lines))
	}
	button := func(label string, run func()) {
		toolButton(label, label, "").TabStop(false).OnClick(func() {
			l.dismiss()
			run()
		})
	}
	row := func(fn func()) {
		ui.Row().Style(style.Gap(2), style.Margin(2, 0, 0, -7)).Children(fn)
	}
	text := ui.Untrack(doc.Text)
	if t.footnote != "" {
		to, found := findObject(text, richtext.FootnoteDefinition, t.footnote)
		strong(t.footnote)
		if !found {
			return
		}
		if note := strings.TrimSpace(strings.ReplaceAll(blockTitle(text, to), string(richtext.ObjectReplacement), "")); note != "" {
			muted(note, 6)
		}
		row(func() {
			button(m.GoToFootnote, func() {
				state.rememberJump()
				doc.SetSelection(to+1, to+1)
			})
		})
		return
	}

	address, anchor := t.url, ""
	opens := ui.SafeToOpen(t.url) || state.canOpenLocal(t.url)
	if name, ok := richtext.WikiTarget(t.url); ok {
		address, opens = "[["+name+"]]", state.opts.OpenWikiLink != nil
		if heading, here := strings.CutPrefix(name, "#"); here {
			anchor = "#" + markdown.Slug(heading)
		}
	} else if strings.HasPrefix(t.url, "#") {
		anchor = t.url
	} else if host := linkHost(t.url); host != "" {
		strong(host)
	}
	if anchor != "" {
		p := findAnchor(doc, state, anchor)
		if opens = p >= 0; opens {
			if title := paragraphTitle(text, p); title != "" {
				strong(title)
			}
			if preview := sectionPreview(text, p); preview != "" {
				muted(preview, 3)
			}
		}
	}
	muted(shownAddress(address), 0)
	if anchor != "" && !opens {
		muted(m.NoSuchHeading, 0)
	}
	row(func() {
		if opens {
			button(m.Open, func() { openClicked(doc, state, t.url) })
		}
		button(m.CopyLink, func() {
			// The address of a page is the editor's own; [[name]] is what
			// another note can use.
			if _, page := richtext.WikiTarget(t.url); page {
				state.c.WriteClipboard(address)
			} else {
				state.c.WriteClipboard(t.url)
			}
		})
		if state.readOnly {
			return
		}
		button(m.EditLink, func() {
			// The caret inside the link has all of it edited, with no
			// selection for the formats to show over.
			if t.end-t.start > 1 {
				doc.SetSelection(t.start+1, t.start+1)
			} else {
				doc.SetSelection(t.start, t.end)
			}
			openLink(doc, state)
		})
		button(m.RemoveLink, func() {
			anchor, caret := doc.Selection()
			doc.Edit(func(e *richtext.Edit) {
				e.Format(t.start, t.end, func(a *richtext.Attributes) { a.Link = "" })
				e.Select(anchor, caret)
			})
		})
	})
}

// paragraphTitle returns the text of paragraph p as a line.
func paragraphTitle(text richtext.Text, p int) string {
	i := 0
	for start := range text.Paragraphs() {
		if i == p {
			return blockTitle(text, start)
		}
		i++
	}
	return ""
}

// linkHost returns the host a web address leads to, as the network looks it
// up: letters of other scripts, which can pass for Latin ones, in Punycode.
// What comes before an "@" is not the host. It is empty for other addresses.
func linkHost(link string) string {
	u, err := url.Parse(link)
	if err != nil || !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return ""
	}
	labels := strings.FieldsFunc(strings.ToLower(u.Hostname()), func(r rune) bool {
		return strings.ContainsRune(".。．｡", r) // which browsers take for dots
	})
	for i, label := range labels {
		if strings.IndexFunc(label, func(r rune) bool { return r >= 0x80 }) >= 0 {
			labels[i] = "xn--" + punycode(label)
		}
	}
	host := shownAddress(strings.Join(labels, "."))
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port := u.Port(); port != "" {
		host += ":" + port
	}
	return host
}

// shownAddress returns an address with what does not show, or turns the text
// around it, percent-encoded.
func shownAddress(link string) string {
	var b strings.Builder
	n := 0
	for _, r := range link {
		if n++; n > linkCardRunes {
			b.WriteString("…")
			break
		}
		if r == ' ' || unicode.IsGraphic(r) && !unicode.IsSpace(r) {
			b.WriteRune(r)
			continue
		}
		b.WriteString(url.PathEscape(string(r)))
	}
	return b.String()
}

// punycode encodes a label of a host, as RFC 3492 does.
func punycode(label string) string {
	const base, tMin, tMax, skew, damp = 36, 1, 26, 38, 700
	digit := func(d int) byte {
		if d < 26 {
			return byte('a' + d)
		}
		return byte('0' + d - 26)
	}
	runes := []rune(label)
	var out []byte
	for _, r := range runes {
		if r < 0x80 {
			out = append(out, byte(r))
		}
	}
	basic := len(out)
	done := basic
	if basic > 0 {
		out = append(out, '-')
	}
	n, delta, bias := rune(0x80), 0, 72
	for done < len(runes) {
		next := rune(unicode.MaxRune)
		for _, r := range runes {
			if r >= n {
				next = min(next, r)
			}
		}
		delta += int(next-n) * (done + 1)
		n = next
		for _, r := range runes {
			if r < n {
				delta++
			}
			if r != n {
				continue
			}
			q := delta
			for k := base; ; k += base {
				t := min(max(k-bias, tMin), tMax)
				if q < t {
					out = append(out, digit(q))
					break
				}
				out = append(out, digit(t+(q-t)%(base-t)))
				q = (q - t) / (base - t)
			}
			if done == basic {
				delta /= damp
			} else {
				delta /= 2
			}
			delta += delta / (done + 1)
			k := 0
			for delta > (base-tMin)*tMax/2 {
				delta /= base - tMin
				k += base
			}
			bias = k + (base-tMin+1)*delta/(delta+skew)
			delta = 0
			done++
		}
		delta++
		n++
	}
	return string(out)
}

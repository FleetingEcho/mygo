package mdeditor

import (
	"html"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mermaid"
	"github.com/egoist/mygo/ui/richtext"
)

// Some paragraphs show something else than their text (richtext.Stand): the
// source of a Mermaid diagram shows the diagram until the caret goes into it,
// a paragraph naming a video or a sound shows its player, the tags of a
// <details> show its summary, and a folded section or a closed <details>
// hides what is in it. The text, and so the Markdown, is as it was.

type standKind uint8

const (
	standDiagram standKind = iota
	standDetails
	standMedia
)

// standGroup is the paragraphs one thing stands for.
type standGroup struct {
	kind  standKind
	first int
	last  int // the last paragraph of its source, or of a <details>'s summary
	// close is the paragraph of a <details>'s closing tag.
	close  int
	source string // a diagram's source, a player's address
	title  string // a <details>'s summary
	video  bool
	open   bool // as a <details> says it opens
}

// fold is a heading whose section is folded, or a <details> opened or closed
// otherwise than it says, found again in the edited text by its title.
type fold struct {
	index, level int // level is 0 for a <details>
	title        string
}

type diagramKey struct {
	source string
	size   float32
	width  int
}

type standsState struct {
	text   richtext.Text
	built  bool
	starts []int
	ends   []int
	groups map[int]*standGroup
	// headings is the level of each paragraph that is one, and titles its
	// text.
	headings map[int]int
	titles   map[int]string
	details  []*standGroup
	// hidden are the paragraphs of folded sections and closed <details>.
	hidden []bool

	folded  []fold
	toggled []fold
	// opened are the diagrams whose source is being edited, and drawn those
	// shown as diagrams, both by source as folds are by title.
	opened, drawn []fold

	diagrams map[diagramKey]fitted
	views    map[string]*diagramView
	players  map[string]*ui.VideoPlayer
	settings map[*ui.VideoPlayer]mediaSettings
	// allowed are the remote addresses the reader asked to play.
	allowed map[string]bool
}

var (
	mediaSource = regexp.MustCompile(`(?i)\ssrc\s*=\s*["']([^"']+)["']`)
	summaryText = regexp.MustCompile(`(?is)<summary[^>]*>(.*?)</summary>`)
	htmlTags    = regexp.MustCompile(`(?s)<[^>]*>`)
	openDetails = regexp.MustCompile(`(?i)<details[^>]*\sopen[\s=>]`)
)

// mediaKind reports whether src names a video or a sound.
func mediaKind(src string) (media, video bool) {
	src, _, _ = strings.Cut(src, "?")
	src, _, _ = strings.Cut(src, "#")
	switch strings.ToLower(path.Ext(src)) {
	case ".mp4", ".m4v", ".mov", ".webm", ".mkv", ".m3u8":
		return true, true
	case ".mp3", ".m4a", ".aac", ".wav", ".flac", ".ogg", ".opus":
		return true, false
	}
	return false, false
}

// mediaOf returns the video or sound a paragraph is: an image of one, or the
// tags of HTML's <video> or <audio>.
func mediaOf(p richtext.Paragraph) (src string, video, ok bool) {
	if p.Style.CodeBlock || p.Style.Row != richtext.NoRow || p.Style.Heading > 0 || len(p.Runs) == 0 {
		return "", false, false
	}
	if a := p.Runs[0].Attributes.Attachment; a != nil && a.Kind == richtext.ImageObject {
		if len(p.Runs) != 1 || p.Runs[0].Text != string(richtext.ObjectReplacement) {
			return "", false, false
		}
		if a.URL == "" {
			// A <video> or <audio> of HTML's blocks, kept as its element.
			return mediaTag(a.HTML)
		}
		media, video := mediaKind(a.URL)
		return a.URL, video, media
	}
	var tags strings.Builder
	for _, r := range p.Runs {
		a := r.Attributes.Attachment
		if a == nil || a.Kind != richtext.HTMLObject {
			return "", false, false
		}
		tags.WriteString(a.Source)
	}
	return mediaTag(tags.String())
}

func mediaTag(source string) (src string, video, ok bool) {
	low := strings.ToLower(strings.TrimSpace(source))
	video = strings.HasPrefix(low, "<video")
	if !video && !strings.HasPrefix(low, "<audio") {
		return "", false, false
	}
	m := mediaSource.FindStringSubmatch(source)
	if m == nil {
		return "", false, false
	}
	return html.UnescapeString(m[1]), video, true
}

// index reads what stands where in the document's text, again once it
// changed.
func (state *editorState) indexStands() *standsState {
	s := &state.stands
	text := ui.Untrack(state.doc.Text)
	if s.built && s.text.Same(text) {
		return s
	}
	s.text, s.built = text, true
	s.starts, s.ends, s.details = s.starts[:0], s.ends[:0], s.details[:0]
	s.groups, s.headings, s.titles = map[int]*standGroup{}, map[int]int{}, map[int]string{}
	var paras []richtext.Paragraph
	for start, p := range text.Paragraphs() {
		_, end := text.ParagraphRange(start)
		s.starts, s.ends = append(s.starts, start), append(s.ends, end)
		paras = append(paras, p)
	}
	line := func(i int) string { return text.Slice(s.starts[i], s.ends[i]).String() }
	verbatim := func(i int) bool { return paras[i].Style.Verbatim != richtext.NoVerbatim }
	group := func(g *standGroup) {
		for i := g.first; i <= g.last; i++ {
			s.groups[i] = g
		}
	}
	for i := 0; i < len(paras); i++ {
		st := paras[i].Style
		if st.Heading > 0 && !st.Quote {
			s.headings[i], s.titles[i] = st.Heading, line(i)
			continue
		}
		if st.CodeBlock && !verbatim(i) && st.CodeLanguage() == "mermaid" {
			j := i
			for j+1 < len(paras) && sameCodeBlock(st, paras[j+1].Style) {
				j++
			}
			group(&standGroup{kind: standDiagram, first: i, last: j, source: text.Slice(s.starts[i], s.ends[j]).String()})
			i = j
			continue
		}
		if src, video, ok := mediaOf(paras[i]); ok {
			group(&standGroup{kind: standMedia, first: i, last: i, source: src, video: video})
			continue
		}
		if !verbatim(i) {
			continue
		}
		if first := strings.ToLower(strings.TrimSpace(line(i))); strings.HasPrefix(first, "<details") {
			if g := detailsAt(i, len(paras), line, verbatim); g != nil {
				group(g)
				s.details = append(s.details, g)
				s.groups[g.close] = g
				i = g.last
			}
		}
	}
	state.matchFolds()
	state.hideFolded()
	state.dropPlayers()
	return s
}

// detailsAt reads the <details> that paragraph i opens: its summary's
// paragraphs, and the one that closes it, which is not the same.
func detailsAt(i, n int, line func(int) string, verbatim func(int) bool) *standGroup {
	depth, end := 0, -1
	for j := i; j < n && end < 0; j++ {
		if !verbatim(j) {
			continue
		}
		low := strings.ToLower(line(j))
		depth += strings.Count(low, "<details") - strings.Count(low, "</details>")
		if depth <= 0 {
			end = j
		}
	}
	if end <= i {
		return nil
	}
	g := &standGroup{kind: standDetails, first: i, last: i, close: end, title: "Details", open: openDetails.MatchString(line(i))}
	var head strings.Builder
	head.WriteString(line(i))
	for j := i; j < end && verbatim(j); j++ {
		if j > i {
			head.WriteString("\n" + line(j))
		}
		if m := summaryText.FindStringSubmatch(head.String()); m != nil {
			g.last = j
			if t := strings.TrimSpace(html.UnescapeString(htmlTags.ReplaceAllString(m[1], ""))); t != "" {
				g.title = strings.Join(strings.Fields(t), " ")
			}
			break
		}
	}
	return g
}

// matchFolds finds the folded headings and toggled <details> again: by title,
// the nearest, else the one where it was.
func (state *editorState) matchFolds() {
	s := &state.stands
	match := func(list []fold, each func(yield func(index, level int, title string))) []fold {
		out := list[:0]
		for _, f := range list {
			best, same := -1, false
			title := f.title
			each(func(index, level int, t string) {
				if level != f.level {
					return
				}
				near := best < 0 || abs(index-f.index) < abs(best-f.index)
				switch {
				case t == f.title && (!same || near):
					best, same, title = index, true, t
				case !same && index == f.index:
					best, title = index, t
				}
			})
			if best >= 0 {
				out = append(out, fold{best, f.level, title})
			}
		}
		return out
	}
	s.folded = match(s.folded, func(yield func(int, int, string)) {
		for i, level := range s.headings {
			yield(i, level, s.titles[i])
		}
	})
	diagrams := func(yield func(int, int, string)) {
		var at []int
		for i, g := range s.groups {
			if g.kind == standDiagram && g.first == i {
				at = append(at, i)
			}
		}
		slices.Sort(at)
		for _, i := range at {
			yield(i, 0, s.groups[i].source)
		}
	}
	s.opened = match(s.opened, diagrams)
	s.drawn = match(s.drawn, diagrams)
	s.toggled = match(s.toggled, func(yield func(int, int, string)) {
		for _, g := range s.details {
			yield(g.first, 0, g.title)
		}
	})
}

func abs(v int) int { return max(v, -v) }

// paragraphAt returns the paragraph of rune i.
func (s *standsState) paragraphAt(i int) int {
	p, found := slices.BinarySearch(s.starts, i)
	if found {
		return p
	}
	return max(p-1, 0)
}

// sectionEnd returns the last paragraph of the section of the heading at i.
func (s *standsState) sectionEnd(i int) int {
	j := i
	for j+1 < len(s.starts) {
		if level, ok := s.headings[j+1]; ok && level <= s.headings[i] {
			break
		}
		j++
	}
	return j
}

func (s *standsState) isFolded(i int) bool {
	for _, f := range s.folded {
		if f.index == i && f.level > 0 {
			return true
		}
	}
	return false
}

func (s *standsState) isOpen(g *standGroup) bool {
	open := g.open
	for _, f := range s.toggled {
		if f.index == g.first {
			return !open
		}
	}
	return open
}

func (state *editorState) hideFolded() {
	s := &state.stands
	s.hidden = append(s.hidden[:0], make([]bool, len(s.starts))...)
	for _, f := range s.folded {
		for i := f.index + 1; i <= s.sectionEnd(f.index); i++ {
			s.hidden[i] = true
		}
	}
	for _, g := range s.details {
		if !s.isOpen(g) {
			for i := g.first + 1; i <= g.close; i++ {
				s.hidden[i] = true
			}
		}
	}
}

// foldable returns whether paragraph i opens something that folds: a heading
// with a section, or a <details>.
func (s *standsState) foldable(i int) bool {
	if _, ok := s.headings[i]; ok {
		return s.sectionEnd(i) > i
	}
	g := s.groups[i]
	return g != nil && g.kind == standDetails && g.first == i
}

// toggleFold folds or unfolds what paragraph i opens, taking a caret in it to
// the end of i.
func (state *editorState) toggleFold(i int) {
	s := state.indexStands()
	if !s.foldable(i) {
		return
	}
	flip := func(list []fold, f fold) []fold {
		for k := range list {
			if list[k].index == f.index {
				return append(list[:k], list[k+1:]...)
			}
		}
		return append(list, f)
	}
	last := i
	if level, ok := s.headings[i]; ok {
		s.folded = flip(s.folded, fold{i, level, s.titles[i]})
		last = s.sectionEnd(i)
	} else {
		g := s.groups[i]
		s.toggled = flip(s.toggled, fold{i, 0, g.title})
		last = g.close
	}
	state.hideFolded()
	anchor, caret := state.doc.Selection()
	if i+1 < len(s.hidden) && s.hidden[i+1] && max(anchor, caret) > s.ends[i] && min(anchor, caret) <= s.ends[last] {
		state.doc.SetSelection(s.ends[i], s.ends[i])
	}
	state.respan()
	state.invalidate()
}

// unfoldAt opens what hides the caret, as a search or the outline takes it
// into a folded section.
func (state *editorState) unfoldAt() {
	anchor, caret := state.doc.Selection()
	if anchor != caret {
		return
	}
	s := state.indexStands()
	p := s.paragraphAt(caret)
	if p >= len(s.hidden) || !s.hidden[p] {
		return
	}
	for _, f := range append([]fold(nil), s.folded...) {
		if p > f.index && p <= s.sectionEnd(f.index) {
			state.toggleFold(f.index)
		}
	}
	for _, g := range s.details {
		if p > g.first && p <= g.close && !s.isOpen(g) {
			state.toggleFold(g.first)
		}
	}
}

// editing reports whether the selection is within paragraphs first to last,
// in an editor that has the keyboard: their source shows.
func (state *editorState) editing(first, last int) bool {
	if state.readOnly || !state.text.Valid() || !ui.Untrack(state.text.Focused) {
		return false
	}
	anchor, caret := state.doc.Selection()
	s := &state.stands
	return min(anchor, caret) >= s.starts[first] && max(anchor, caret) <= s.ends[last]
}

// stand is the editor's EditorOptions.Stand.
func (state *editorState) stand(p int, width float32) (richtext.Stand, bool) {
	s := state.indexStands()
	if p >= len(s.hidden) {
		return richtext.Stand{}, false
	}
	if s.hidden[p] {
		return richtext.Stand{}, true
	}
	g := s.groups[p]
	if g == nil {
		return richtext.Stand{}, false
	}
	switch g.kind {
	case standDiagram:
		if state.opts.NoDiagrams || !state.readOnly && state.sourceOpen(g) {
			return richtext.Stand{}, false
		}
		// One that cannot be drawn stays source until it is asked to render,
		// and then says why where the drawing would be.
		if d, _ := state.diagram(g.source, width); d == nil && !hasFold(s.drawn, g.first) {
			return richtext.Stand{}, false
		}
		if !hasFold(s.drawn, g.first) {
			s.drawn = append(s.drawn, fold{g.first, 0, g.source})
		}
		if p != g.first {
			return richtext.Stand{Atomic: true}, true
		}
		return state.diagramStand(g.source, g.first), true
	case standDetails:
		if state.editing(g.first, g.last) || state.editing(g.close, g.close) {
			return richtext.Stand{}, false
		}
		if p != g.first {
			return richtext.Stand{}, true
		}
		return state.summaryStand(g, s.isOpen(g)), true
	default:
		if remoteMedia(g.source) && !s.allowed[g.source] {
			if !state.opts.RemoteMedia || state.opts.Media == nil {
				return richtext.Stand{}, false
			}
			if p != g.first {
				return richtext.Stand{}, true
			}
			return state.remoteStand(g.source, g.video), true
		}
		player := state.player(g.source)
		if player == nil {
			return richtext.Stand{}, false
		}
		if p != g.first {
			return richtext.Stand{}, true
		}
		return state.mediaStand(player, g.source, g.video), true
	}
}

func hasFold(list []fold, index int) bool {
	return slices.ContainsFunc(list, func(f fold) bool { return f.index == index })
}

// sourceOpen reports whether the source of the diagram g shows. A diagram and
// its source are modes of their own, which the buttons on them go between:
// the caret changes neither. A block the reader is writing, which has not yet
// shown as a diagram, stays source until it is asked to render.
func (state *editorState) sourceOpen(g *standGroup) bool {
	s := &state.stands
	if hasFold(s.opened, g.first) {
		return true
	}
	if hasFold(s.drawn, g.first) || !state.editing(g.first, g.last) {
		return false
	}
	s.opened = append(s.opened, fold{g.first, 0, g.source})
	return true
}

// showsDiagram reports whether paragraph p is of a diagram that shows in
// place of its source.
func (state *editorState) showsDiagram(p int) bool {
	s := state.indexStands()
	g := s.groups[p]
	return g != nil && g.kind == standDiagram && hasFold(s.drawn, g.first) &&
		(state.readOnly || !hasFold(s.opened, g.first))
}

// editDiagram shows the source of the diagram at paragraph first, the caret
// at its start.
func (state *editorState) editDiagram(first int) {
	s := state.indexStands()
	g := s.groups[first]
	if state.readOnly || g == nil || g.kind != standDiagram {
		return
	}
	if !hasFold(s.opened, first) {
		s.opened = append(s.opened, fold{first, 0, g.source})
	}
	state.respan()
	state.invalidate()
	state.doc.SetSelection(s.starts[first], s.starts[first])
	state.text.Focus()
}

// renderDiagram shows the diagram of the source at paragraph first, the caret
// taken out of it. A source that cannot be drawn says why there.
func (state *editorState) renderDiagram(first int) {
	s := state.indexStands()
	g := s.groups[first]
	if g == nil || g.kind != standDiagram {
		return
	}
	s.opened = slices.DeleteFunc(s.opened, func(f fold) bool { return f.index == first })
	if !hasFold(s.drawn, first) {
		s.drawn = append(s.drawn, fold{first, 0, g.source})
	}
	anchor, caret := state.doc.Selection()
	if max(anchor, caret) >= s.starts[first] && min(anchor, caret) <= s.ends[g.last] {
		at := s.starts[first]
		switch {
		case g.last+1 < len(s.starts):
			at = s.starts[g.last+1]
		case first > 0:
			at = s.ends[first-1]
		}
		state.doc.SetSelection(at, at)
	}
	state.respan()
	state.invalidate()
}

const diagramPad = 12

// fitted is a diagram and the size of text it was made with.
type fitted struct {
	d    *mermaid.Diagram
	size float32
}

// diagram returns the diagram of source that fits width, and its size of
// text, or nil when it is none this editor draws.
func (state *editorState) diagram(source string, width float32) (*mermaid.Diagram, float32) {
	s := &state.stands
	size := state.fontSize(state.doc)
	key := diagramKey{source, size, int(width)}
	if f, ok := s.diagrams[key]; ok {
		return f.d, f.size
	}
	d, err := mermaid.Compile(source, size)
	if err != nil {
		d = nil
	} else if w, _ := d.Size(); w > width-2*diagramPad && width > 0 {
		// A wide diagram takes smaller text, as far as it stays readable.
		small := max(size*(width-2*diagramPad)/w, 8)
		if smaller, err := mermaid.Compile(source, small); err == nil {
			d, size = smaller, small
		}
	}
	if s.diagrams == nil || len(s.diagrams) > 64 {
		s.diagrams = map[diagramKey]fitted{}
	}
	s.diagrams[key] = fitted{d, size}
	return d, size
}

// summaryStand is the row of a <details>: a triangle, which a press toggles,
// and its summary.
func (state *editorState) summaryStand(g *standGroup, open bool) richtext.Stand {
	size := state.fontSize(state.doc)
	title := ui.ShapeText(g.title, style.Of(style.FontSize(size), style.FontWeight(600)), 0)
	height := title.Height + size*0.6
	first := g.first
	return richtext.Stand{
		Height: height,
		Draw: func(p *ui.Painter, r ui.Rect) {
			t := p.Theme()
			drawTriangle(p, r.X+9, r.Y+r.H/2, open, t.TextMuted)
			p.Text(title, r.X+22, r.Y+(r.H-title.Height)/2, t.Text)
		},
		Press: func(x, y float32) bool {
			if x > 20 || y < 0 || y > height {
				return false
			}
			state.toggleFold(first)
			return true
		},
	}
}

// drawTriangle draws the mark of what folds, centered at (x, y): pointing
// down when open, right when closed.
func drawTriangle(p *ui.Painter, x, y float32, open bool, c style.Color) {
	path := new(ui.Path)
	if open {
		path.MoveTo(x-5, y-3).LineTo(x+5, y-3).LineTo(x, y+4).Close()
	} else {
		path.MoveTo(x-3, y-5).LineTo(x+4, y).LineTo(x-3, y+5).Close()
	}
	p.FillPath(path, c)
}

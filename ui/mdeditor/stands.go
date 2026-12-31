package mdeditor

import (
	"html"
	"path"
	"regexp"
	"slices"
	"sort"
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
	// standMarkup is HTML that shows nothing, and standPage HTML drawn
	// (markup.go).
	standMarkup
	standPage
)

// standGroup is the paragraphs one thing stands for.
type standGroup struct {
	kind  standKind
	first int
	last  int // the last paragraph of its source, or of a <details>'s summary
	// close is the paragraph of a <details>'s closing tag.
	close  int
	source string // a diagram's source, a player's address
	// pictures are those in the HTML, once pagePictures read them.
	pictures     []*richtext.Attachment
	picturesRead bool
	title        string // a <details>'s summary
	video        bool
	// bare says a player is of an address alone on its line, which shows as
	// text while it is edited.
	bare bool
	// tags are the containers the HTML opens and closes, and align how those
	// around it align it.
	tags  []alignTag
	align richtext.Alignment
	open  bool // as a <details> says it opens
}

// fold is a heading whose section is folded, or a <details> opened or closed
// otherwise than it says, found again in the edited text by its title.
type fold struct {
	index, level int // level is 0 for a <details>
	title        string
}

// detailsMark is a line of HTML with tags of <details>: how many more it opens
// than it closes, and whether it starts with one.
type detailsMark struct {
	index, depth int
	opens        bool
}

// paraSpan is paragraphs first to last.
type paraSpan struct{ first, last int }

type diagramKey struct {
	source string
	size   float32
	width  int
}

type standsState struct {
	// paras is the text what follows was read from, at version.
	paras
	built   bool
	version uint64
	// headings are those outside quotations, groups the diagrams and players,
	// and marks the lines with tags of <details>, in the text's order.
	headings []fold
	groups   []*standGroup
	marks    []detailsMark
	// details are the <details> marks make, by where they open, and closes
	// those by where they close.
	details []*standGroup
	closes  map[int]*standGroup
	// hidden are the paragraphs of folded sections and closed <details>, and
	// joined the folded sections with their headings and the <details>, open
	// or not, each of which is one block: apart, in order.
	hidden, joined []paraSpan
	// aligns are the paragraphs that containers of HTML align, and onlyMarkup
	// says the document is nothing but HTML that shows nothing, which then
	// shows as its source.
	aligns     []alignSpan
	onlyMarkup bool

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
	if bareVideo(p) {
		return p.Runs[0].Text, true, true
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

// bareVideo reports whether p is the address of a video attached on GitHub.
func bareVideo(p richtext.Paragraph) bool {
	return len(p.Runs) == 1 && p.Style.List == richtext.NoList && githubVideo.MatchString(p.Runs[0].Text) &&
		p.Runs[0].Attributes.Link == p.Runs[0].Text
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

// indexStands reads what stands where in the document's text. Once it changed,
// only the paragraphs that did are read again, and what is after them moves
// along: a keystroke costs the same in a long document as in a short one.
func (state *editorState) indexStands() *standsState {
	s := &state.stands
	text := ui.Untrack(state.doc.Text)
	if s.built && s.text.Same(text) {
		return s
	}
	old, last := s.text, text.ParagraphCount()-1
	first, oldEnd, end := 0, old.ParagraphCount()-1, last
	type region struct {
		start, oldEnd, newEnd int
		ok                    bool
	}
	change := ui.Untrack(func() (r region) {
		r.start, r.oldEnd, r.newEnd, r.ok = state.doc.Rich().ChangedSince(s.version)
		return r
	})
	incremental := false
	if s.built && change.ok {
		a, z, n := text.ParagraphAt(change.start), old.ParagraphAt(change.oldEnd), text.ParagraphAt(change.newEnd)
		if last-n == oldEnd-z {
			first, oldEnd, end, incremental = a, z, n, true
		}
	}
	s.text, s.built, s.version = text, true, ui.Untrack(state.doc.Version)
	if !incremental {
		s.headings, s.groups, s.marks, s.details = nil, nil, nil, nil
	}
	state.reindex(first, oldEnd, end, old, incremental)
	return s
}

// reindex reads paragraphs first to end again, which were first to oldEnd of
// the text old.
func (state *editorState) reindex(first, oldEnd, end int, old richtext.Text, incremental bool) {
	s := &state.stands
	delta := end - oldEnd
	// A diagram or HTML the change touches or is next to is read whole.
	lo, hi := first, oldEnd
	for k := s.groupFrom(first - 1); k < len(s.groups) && s.groups[k].first <= oldEnd+1; k++ {
		if g := s.groups[k]; g.kind == standDiagram || g.kind == standMarkup || g.kind == standPage {
			lo, hi = min(lo, g.first), max(hi, g.last)
		}
	}
	read := s.read(lo, hi+delta)

	headings := within(s.headings, lo, hi, func(h fold) int { return h.index })
	groups := within(s.groups, lo, hi, func(g *standGroup) int { return g.first })
	marks := within(s.marks, lo, hi, func(m detailsMark) int { return m.index })
	sections := delta != 0 || headings[0] < headings[1] || len(read.headings) > 0
	media := !incremental
	for _, g := range s.groups[groups[0]:groups[1]] {
		media = media || g.kind == standMedia
	}
	hadMarks := len(s.marks) > 0
	s.headings = slices.Replace(s.headings, headings[0], headings[1], read.headings...)
	s.groups = slices.Replace(s.groups, groups[0], groups[1], read.groups...)
	s.marks = slices.Replace(s.marks, marks[0], marks[1], read.marks...)
	if delta != 0 {
		for i := headings[0] + len(read.headings); i < len(s.headings); i++ {
			s.headings[i].index += delta
		}
		for _, g := range s.groups[groups[0]+len(read.groups):] {
			g.first += delta
			g.last += delta
		}
		for i := marks[0] + len(read.marks); i < len(s.marks); i++ {
			s.marks[i].index += delta
		}
		for _, list := range [][]fold{s.folded, s.toggled, s.opened, s.drawn} {
			for i := range list {
				if incremental && list[i].index > hi {
					list[i].index += delta
				}
			}
		}
	}
	// What a <details> holds follows from the lines of HTML alone.
	details := false
	switch {
	case !hadMarks && len(s.marks) == 0:
		s.details, s.closes = nil, nil
	case read.verbatim || marks[0] < marks[1] || !incremental || hasVerbatim(old, first, oldEnd):
		s.readDetails()
		details = true
	case delta != 0:
		// The change is outside the tags and the summaries, but may be within
		// what they hold.
		s.closes = map[int]*standGroup{}
		for _, g := range s.details {
			if g.first > oldEnd {
				g.first += delta
				g.last += delta
			}
			if g.close > oldEnd {
				g.close += delta
			}
			s.closes[g.close] = g
		}
	}
	if !incremental || delta != 0 || read.verbatim || len(read.groups) > 0 || groups[0] < groups[1] {
		if s.readAligns() && incremental {
			// Paragraphs the change is not in are aligned otherwise.
			state.post(state.respan)
		}
	}
	if folds := state.matchFolds(); folds || sections || details {
		state.hideFolded()
	}
	if media {
		state.dropPlayers()
	}
}

// within returns where the items of paragraphs first to last are in list, which
// is in the text's order.
func within[T any](list []T, first, last int, index func(T) int) [2]int {
	from := sort.Search(len(list), func(i int) bool { return index(list[i]) >= first })
	return [2]int{from, from + sort.Search(len(list)-from, func(i int) bool { return index(list[from+i]) > last })}
}

func hasVerbatim(text richtext.Text, first, last int) bool {
	for i := first; i <= last; i++ {
		paragraphsRead++
		if text.ParagraphStyleAt(text.ParagraphStart(i)).Verbatim != richtext.NoVerbatim {
			return true
		}
	}
	return false
}

// standsRead is what paragraphs hold that stands for something.
type standsRead struct {
	headings []fold
	groups   []*standGroup
	marks    []detailsMark
	verbatim bool
}

// read reads paragraphs first to last.
func (s *standsState) read(first, last int) (out standsRead) {
	i := first - 1
	// diagram is the one the lines read are of.
	var diagram *standGroup
	var of richtext.ParagraphStyle
	var lines []string
	// page is the HTML the lines read are of.
	var page *standGroup
	// summary is whether a <summary> goes on.
	summary := false
	finish := func() {
		if diagram != nil {
			diagram.source = strings.Join(lines, "\n")
		}
		if page != nil {
			page.source = strings.Join(lines, "\n")
			if kind, tags, ok := readMarkup(page.source); ok {
				page.kind, page.tags = kind, tags
				out.groups = append(out.groups, page)
			}
		}
		diagram, page, lines = nil, nil, nil
	}
	for _, p := range s.text.SliceParagraphs(first, last+1).Paragraphs() {
		i++
		paragraphsRead++
		st := p.Style
		if diagram != nil && sameCodeBlock(of, st) {
			diagram.last = i
			lines = append(lines, plainText(p))
			continue
		}
		if page == nil || !sameCodeBlock(of, st) {
			finish()
		}
		summary = summary && st.Verbatim != richtext.NoVerbatim
		switch {
		case st.Heading > 0 && !st.Quote:
			out.headings = append(out.headings, fold{i, st.Heading, plainText(p)})
		case st.Verbatim != richtext.NoVerbatim:
			out.verbatim = true
			line := strings.ToLower(plainText(p))
			opened, closed := strings.Count(line, "<details"), strings.Count(line, "</details>")
			// The tags of a <details> and its summary are its own, and the HTML
			// before, within and after them shows apart.
			own := opened+closed > 0 || summary || strings.Contains(line, "<summary")
			if k := strings.LastIndex(line, "<summary"); k >= 0 {
				summary = !strings.Contains(line[k:], "</summary>")
			} else if strings.Contains(line, "</summary>") {
				summary = false
			}
			if own {
				finish()
			} else if st.Verbatim == richtext.RawHTML {
				if page == nil {
					page, of = &standGroup{first: i}, st
				}
				page.last = i
				lines = append(lines, plainText(p))
			}
			if opened+closed > 0 {
				out.marks = append(out.marks, detailsMark{i, opened - closed, strings.HasPrefix(strings.TrimSpace(line), "<details")})
			}
		case st.CodeBlock && st.CodeLanguage() == "mermaid":
			diagram, of, lines = &standGroup{kind: standDiagram, first: i, last: i}, st, []string{plainText(p)}
			out.groups = append(out.groups, diagram)
		default:
			if onlyTags(p) {
				out.groups = append(out.groups, &standGroup{kind: standMarkup, first: i, last: i})
			} else if src, video, ok := mediaOf(p); ok {
				out.groups = append(out.groups, &standGroup{kind: standMedia, first: i, last: i, source: src, video: video, bare: bareVideo(p)})
			}
		}
	}
	finish()
	return out
}

func plainText(p richtext.Paragraph) string {
	if len(p.Runs) == 1 {
		return p.Runs[0].Text
	}
	var b strings.Builder
	for _, r := range p.Runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

// readDetails finds the <details> again from the lines with their tags.
func (s *standsState) readDetails() {
	s.details, s.closes = nil, map[int]*standGroup{}
	last := -1
	for k, m := range s.marks {
		if !m.opens || m.index <= last {
			continue
		}
		if g := s.detailsAt(k); g != nil {
			s.details = append(s.details, g)
			s.closes[g.close] = g
			last = g.last
		}
	}
}

// detailsAt reads the <details> that the line of mark k opens: its summary's
// paragraphs, and the one that closes it, which is not the same.
func (s *standsState) detailsAt(k int) *standGroup {
	i, depth, end := s.marks[k].index, 0, -1
	for _, m := range s.marks[k:] {
		if depth += m.depth; depth <= 0 {
			end = m.index
			break
		}
	}
	if end <= i {
		return nil
	}
	g := &standGroup{kind: standDetails, first: i, last: i, close: end, title: "Details", open: openDetails.MatchString(s.line(i))}
	var head strings.Builder
	head.WriteString(s.line(i))
	for j := i; j < end && s.style(j).Verbatim != richtext.NoVerbatim; j++ {
		if j > i {
			head.WriteString("\n" + s.line(j))
		}
		if m := summaryText.FindStringSubmatch(head.String()); m != nil {
			g.last = j
			if t := strings.TrimSpace(html.UnescapeString(htmlTags.ReplaceAllString(m[1], ""))); t != "" {
				g.title = richtext.ExpandEmoji(strings.Join(strings.Fields(t), " "), emojiNamed)
			}
			break
		}
	}
	return g
}

// matchFolds finds the folded headings and toggled <details> again, and
// reports whether some are others: one that is where it was, with its title,
// is the same, and else that with its title, the nearest, or the one where it
// was.
func (state *editorState) matchFolds() (changed bool) {
	s := &state.stands
	match := func(list []fold, at func(index int) (fold, bool), all func(yield func(fold))) []fold {
		out := list[:0]
		for _, f := range list {
			if now, ok := at(f.index); ok && now.level == f.level && now.title == f.title {
				if !hasFold(out, f.index) {
					out = append(out, f)
				}
				continue
			}
			changed = true
			best, same := fold{index: -1}, false
			all(func(now fold) {
				if now.level != f.level {
					return
				}
				near := best.index < 0 || abs(now.index-f.index) < abs(best.index-f.index)
				switch {
				case now.title == f.title && (!same || near):
					best, same = now, true
				case !same && now.index == f.index:
					best = now
				}
			})
			if best.index >= 0 && !hasFold(out, best.index) {
				out = append(out, best)
			}
		}
		return out
	}
	if len(s.folded) > 0 {
		s.folded = match(s.folded, s.heading, func(yield func(fold)) {
			for _, h := range s.headings {
				yield(h)
			}
		})
	}
	if len(s.opened)+len(s.drawn) > 0 {
		at := func(i int) (fold, bool) {
			g := s.group(i)
			if g == nil || g.kind != standDiagram || g.first != i {
				return fold{}, false
			}
			return fold{i, 0, g.source}, true
		}
		all := func(yield func(fold)) {
			for _, g := range s.groups {
				if g.kind == standDiagram {
					yield(fold{g.first, 0, g.source})
				}
			}
		}
		s.opened = match(s.opened, at, all)
		s.drawn = match(s.drawn, at, all)
	}
	if len(s.toggled) > 0 {
		s.toggled = match(s.toggled, func(i int) (fold, bool) {
			g := s.group(i)
			if g == nil || g.kind != standDetails || g.first != i {
				return fold{}, false
			}
			return fold{i, 0, g.title}, true
		}, func(yield func(fold)) {
			for _, g := range s.details {
				yield(fold{g.first, 0, g.title})
			}
		})
	}
	return changed
}

func abs(v int) int { return max(v, -v) }

// groupFrom returns the first of the diagrams and players that ends at
// paragraph i or after it.
func (s *standsState) groupFrom(i int) int {
	return sort.Search(len(s.groups), func(k int) bool { return s.groups[k].last >= i })
}

// group returns what paragraph i is of that stands for its text: a diagram, a
// player, or the summary or the closing tag of a <details>.
func (s *standsState) group(i int) *standGroup {
	if k := s.groupFrom(i); k < len(s.groups) && s.groups[k].first <= i {
		return s.groups[k]
	}
	if k := sort.Search(len(s.details), func(k int) bool { return s.details[k].first > i }) - 1; k >= 0 && i <= s.details[k].last {
		return s.details[k]
	}
	return s.closes[i]
}

// heading returns the heading paragraph i is.
func (s *standsState) heading(i int) (fold, bool) {
	k := s.headingFrom(i)
	if k < len(s.headings) && s.headings[k].index == i {
		return s.headings[k], true
	}
	return fold{}, false
}

func (s *standsState) headingFrom(i int) int {
	return sort.Search(len(s.headings), func(k int) bool { return s.headings[k].index >= i })
}

// sectionEnd returns the last paragraph of the section of the heading at i.
func (s *standsState) sectionEnd(i int) int {
	k := s.headingFrom(i)
	for j := k + 1; j < len(s.headings); j++ {
		if s.headings[j].level <= s.headings[k].level {
			return s.headings[j].index - 1
		}
	}
	return s.count() - 1
}

func (s *standsState) isFolded(i int) bool {
	return slices.ContainsFunc(s.folded, func(f fold) bool { return f.index == i && f.level > 0 })
}

func (s *standsState) isOpen(g *standGroup) bool {
	return g.open != hasFold(s.toggled, g.first)
}

// spanAt returns which of spans, in order, holds paragraph i.
func spanAt(spans []paraSpan, i int) (paraSpan, bool) {
	k := sort.Search(len(spans), func(k int) bool { return spans[k].last >= i })
	if k < len(spans) && spans[k].first <= i {
		return spans[k], true
	}
	return paraSpan{}, false
}

func (s *standsState) isHidden(i int) bool {
	_, ok := spanAt(s.hidden, i)
	return ok
}

func (state *editorState) hideFolded() {
	s := &state.stands
	s.hidden, s.joined = s.hidden[:0], s.joined[:0]
	for _, f := range s.folded {
		end := s.sectionEnd(f.index)
		s.joined = append(s.joined, paraSpan{f.index, end})
		if end > f.index {
			s.hidden = append(s.hidden, paraSpan{f.index + 1, end})
		}
	}
	for _, g := range s.details {
		s.joined = append(s.joined, paraSpan{g.first, g.close})
		if !s.isOpen(g) {
			s.hidden = append(s.hidden, paraSpan{g.first + 1, g.close})
		}
	}
	s.hidden, s.joined = mergeSpans(s.hidden), mergeSpans(s.joined)
}

// mergeSpans puts spans in order, those that overlap made one.
func mergeSpans(spans []paraSpan) []paraSpan {
	slices.SortFunc(spans, func(a, b paraSpan) int { return a.first - b.first })
	out := spans[:0]
	for _, v := range spans {
		if n := len(out); n > 0 && v.first <= out[n-1].last {
			out[n-1].last = max(out[n-1].last, v.last)
			continue
		}
		out = append(out, v)
	}
	return out
}

// foldable returns whether paragraph i opens something that folds: a heading
// with a section, or a <details>.
func (s *standsState) foldable(i int) bool {
	if h, ok := s.heading(i); ok {
		next, ok := s.heading(i + 1)
		return i+1 < s.count() && (!ok || next.level > h.level)
	}
	g := s.group(i)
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
	if h, ok := s.heading(i); ok {
		s.folded = flip(s.folded, h)
		last = s.sectionEnd(i)
	} else {
		g := s.group(i)
		s.toggled = flip(s.toggled, fold{i, 0, g.title})
		last = g.close
	}
	state.hideFolded()
	anchor, caret := state.doc.Selection()
	if s.isHidden(i+1) && max(anchor, caret) > s.end(i) && min(anchor, caret) <= s.end(last) {
		state.doc.SetSelection(s.end(i), s.end(i))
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
	p := s.at(caret)
	if !s.isHidden(p) {
		return
	}
	for _, f := range slices.Clone(s.folded) {
		if p > f.index && p <= s.sectionEnd(f.index) {
			state.toggleFold(f.index)
		}
	}
	for _, g := range slices.Clone(s.details) {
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
	return min(anchor, caret) >= s.start(first) && max(anchor, caret) <= s.end(last)
}

// stand is the editor's EditorOptions.Stand.
func (state *editorState) stand(p int, width float32) (richtext.Stand, bool) {
	s := state.indexStands()
	if p >= s.count() {
		return richtext.Stand{}, false
	}
	if s.isHidden(p) {
		return richtext.Stand{}, true
	}
	g := s.group(p)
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
	case standMarkup:
		return richtext.Stand{}, !s.onlyMarkup
	case standPage:
		if state.editing(g.first, g.last) {
			return richtext.Stand{}, false
		}
		if p != g.first {
			return richtext.Stand{}, true
		}
		return state.pageStand(g), true
	default:
		if g.bare && state.editing(g.first, g.last) {
			return richtext.Stand{}, false
		}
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
	g := s.group(p)
	return g != nil && g.kind == standDiagram && hasFold(s.drawn, g.first) &&
		(state.readOnly || !hasFold(s.opened, g.first))
}

// editDiagram shows the source of the diagram at paragraph first, the caret
// at its start.
func (state *editorState) editDiagram(first int) {
	s := state.indexStands()
	g := s.group(first)
	if state.readOnly || g == nil || g.kind != standDiagram {
		return
	}
	if !hasFold(s.opened, first) {
		s.opened = append(s.opened, fold{first, 0, g.source})
	}
	state.respan()
	state.invalidate()
	state.doc.SetSelection(s.start(first), s.start(first))
	state.text.Focus()
}

// renderDiagram shows the diagram of the source at paragraph first, the caret
// taken out of it. A source that cannot be drawn says why there.
func (state *editorState) renderDiagram(first int) {
	s := state.indexStands()
	g := s.group(first)
	if g == nil || g.kind != standDiagram {
		return
	}
	s.opened = slices.DeleteFunc(s.opened, func(f fold) bool { return f.index == first })
	if !hasFold(s.drawn, first) {
		s.drawn = append(s.drawn, fold{first, 0, g.source})
	}
	anchor, caret := state.doc.Selection()
	if max(anchor, caret) >= s.start(first) && min(anchor, caret) <= s.end(g.last) {
		at := s.start(first)
		switch {
		case g.last+1 < s.count():
			at = s.start(g.last + 1)
		case first > 0:
			at = s.end(first - 1)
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

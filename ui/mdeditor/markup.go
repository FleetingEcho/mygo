package mdeditor

import (
	"regexp"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// The HTML of a document that its text cannot show, kept as written, shows as
// GitHub shows it: what a page would not show, as a comment, an anchor or the
// tags of a container, takes no room; the rest is drawn, until its source is
// edited; and what a <div align="center"> is around is centered. The text, and
// so the Markdown, is as it was: the source mode shows all of it.

var (
	htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	htmlTag     = regexp.MustCompile(`(?s)<(/?)([a-zA-Z][a-zA-Z0-9-]*)([^>]*)>`)
	alignAttr   = regexp.MustCompile(`(?i)(?:\salign\s*=\s*["']?|text-align\s*:\s*)(left|start|center|right|end)`)
	// githubVideo is the address of a video attached on GitHub, which it
	// plays where one is alone on its line.
	githubVideo = regexp.MustCompile(`^https://github\.com/(?:user-attachments/assets|[\w.-]+/[\w.-]+/assets/\d+)/[0-9a-fA-F-]{36}$`)
)

// sourceTags are the elements whose HTML stays source: programs, forms,
// drawings and others the text would show wrong, or that show nothing of what
// they hold, and <details>, which has a look of its own.
var sourceTags = map[string]bool{
	"audio": true, "base": true, "body": true, "button": true, "canvas": true, "details": true, "embed": true,
	"form": true, "frameset": true, "head": true, "html": true, "iframe": true, "input": true, "link": true, "math": true,
	"meta": true, "noembed": true, "noframes": true, "noscript": true, "object": true, "plaintext": true, "script": true,
	"select": true, "style": true, "summary": true, "svg": true, "template": true, "textarea": true, "title": true,
	"video": true, "xmp": true,
}

// alignTag is a container's tag: one it opens, with the alignment it gives
// what it holds when it gives one, or closes.
type alignTag struct {
	open, aligns bool
	align        richtext.Alignment
}

// alignSpan is paragraphs that a container aligns.
type alignSpan struct {
	paraSpan
	align richtext.Alignment
}

// readMarkup returns how the HTML source shows, and the containers it opens
// and closes: ok is false for one that shows as its source.
func readMarkup(source string) (kind standKind, tags []alignTag, ok bool) {
	shown := htmlComment.ReplaceAllString(source, "")
	if strings.Contains(shown, "<!") || strings.Contains(shown, "<?") {
		return 0, nil, false
	}
	for _, m := range htmlTag.FindAllStringSubmatch(shown, -1) {
		name := strings.ToLower(m[2])
		if sourceTags[name] {
			return 0, nil, false
		}
		heading := len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6'
		if name != "div" && name != "center" && !heading {
			continue
		}
		tag := alignTag{open: m[1] == ""}
		if tag.open {
			if a := alignAttr.FindStringSubmatch(m[3]); a != nil {
				tag.aligns = true
				switch strings.ToLower(a[1]) {
				case "center":
					tag.align = richtext.AlignCenter
				case "right", "end":
					tag.align = richtext.AlignEnd
				}
			} else if name == "center" {
				tag.aligns, tag.align = true, richtext.AlignCenter
			}
		}
		tags = append(tags, tag)
	}
	for _, p := range richtext.ParseHTML(shown).Paragraphs() {
		if p.Style.Rule {
			return standPage, tags, true
		}
		for _, r := range p.Runs {
			if r.Attributes.Attachment != nil || strings.TrimSpace(r.Text) != "" {
				return standPage, tags, true
			}
		}
	}
	return standMarkup, tags, true
}

// readAligns finds what the containers of the document's HTML align, and
// whether its HTML is all there is. It reports whether what is aligned changed.
func (s *standsState) readAligns() bool {
	var spans []alignSpan
	var open []richtext.Alignment
	from, markup := 0, 0
	current := func() richtext.Alignment {
		if len(open) == 0 {
			return richtext.AlignStart
		}
		return open[len(open)-1]
	}
	add := func(last int) {
		if a := current(); a != richtext.AlignStart && last >= from {
			spans = append(spans, alignSpan{paraSpan{from, last}, a})
		}
	}
	for _, g := range s.groups {
		if g.kind == standMarkup {
			markup += g.last - g.first + 1
		}
		if g.kind != standMarkup && g.kind != standPage {
			continue
		}
		g.align = current()
		if len(g.tags) == 0 {
			continue
		}
		add(g.first - 1)
		for _, t := range g.tags {
			switch {
			case !t.open:
				open = open[:max(len(open)-1, 0)]
			case t.aligns:
				open = append(open, t.align)
			default:
				open = append(open, current())
			}
		}
		from = g.last + 1
	}
	add(s.count() - 1)
	s.onlyMarkup = markup > 0 && markup == s.count()
	changed := !slices.Equal(s.aligns, spans)
	s.aligns = spans
	return changed
}

// align is the editor's EditorOptions.Align.
func (state *editorState) align(p int) richtext.Alignment {
	s := state.indexStands()
	for _, a := range s.aligns {
		if a.first <= p && p <= a.last {
			return a.align
		}
	}
	return richtext.AlignStart
}

// showsPage reports whether paragraph p is of HTML that shows drawn, or not at
// all, in place of its source.
func (state *editorState) showsPage(p int) bool {
	s := state.indexStands()
	g := s.group(p)
	if g == nil || s.onlyMarkup {
		return false
	}
	return g.kind == standMarkup || g.kind == standPage && !state.editing(g.first, g.last)
}

// pageText is what the HTML of source shows.
func pageText(source string) richtext.Text {
	text := richtext.ParseHTML(htmlComment.ReplaceAllString(source, ""))
	if !strings.Contains(source, ":") {
		return text
	}
	var paras []richtext.Paragraph
	for _, p := range text.Paragraphs() {
		for i, r := range p.Runs {
			if !r.Attributes.Code && !p.Style.CodeBlock {
				p.Runs[i].Text = richtext.ExpandEmoji(r.Text, emojiNamed)
			}
		}
		paras = append(paras, p)
	}
	return richtext.TextOf(paras...)
}

// pageStand draws the HTML of g.
func (state *editorState) pageStand(g *standGroup) richtext.Stand {
	source, first, align := g.source, g.first, g.align
	return richtext.Stand{Key: string(rune('0'+align)) + source, Element: func(float32) ui.Element {
		doc := richtext.NewDocument(pageText(source))
		box := ui.Column().Style(style.Width(style.Fill), style.Padding(4, 0))
		over := ui.NewSignal(false)
		box.OnHover(over.Set)
		box.Children(func() {
			theme := defaultTextTheme(ui.Untrack(state.c.Theme))
			if state.opts.Theme != nil && state.opts.Theme.RichText != nil {
				theme = state.opts.Theme.RichText
			}
			richtext.EditorBase(doc, richtext.EditorOptions{
				Label:    "HTML",
				FontSize: state.fontSize(state.doc),
				ReadOnly: true, NoScrollbar: true,
				Theme:   theme,
				OnLink:  func(link string) { openClicked(state.doc, state, link) },
				Align:   func(int) richtext.Alignment { return align },
				Callout: state.callout,
				Picture: state.picture, PictureVersion: state.loader.version.Get,
			}).Style(style.Width(style.Fill), style.Grow(0), style.NoShrink(true), style.MinHeight(0)).FocusRing(false)
			if state.readOnly {
				return
			}
			ui.Show(over.Get, func() {
				ui.Row().Style(style.Position(style.Absolute), style.Right(8), style.Top(4)).Children(func() {
					diagramButton(state.m().EditDiagram, func() { state.editPage(first) })
				})
			})
		})
		return box
	}}
}

// editPage shows the source of the HTML at paragraph first, the caret at its
// start: it is drawn again as the caret leaves it.
func (state *editorState) editPage(first int) {
	s := state.indexStands()
	if g := s.group(first); state.readOnly || g == nil || g.kind != standPage {
		return
	}
	state.doc.SetSelection(s.start(first), s.start(first))
	state.text.Focus()
	state.respan()
	state.invalidate()
}

// pagePictures adds the addresses of the pictures in the HTML at paragraph p,
// which the text itself does not hold.
func (state *editorState) pagePictures(p int, add func(url string)) {
	g := state.stands.group(p)
	if g == nil || g.kind != standPage {
		return
	}
	if !g.picturesRead {
		g.picturesRead = true
		text := pageText(g.source)
		for _, run := range text.Runs(0, text.Len()) {
			if a := run.Attributes.Attachment; a != nil {
				g.pictures = append(g.pictures, a)
			}
		}
	}
	for _, a := range g.pictures {
		url, _ := state.schemePicture(a)
		add(url)
	}
}

// hiddenTag reports whether a tag or a comment within a line shows nothing, as
// on a page: only what it is around does.
func hiddenTag(source string) bool {
	if strings.HasPrefix(source, "<!--") {
		return true
	}
	m := htmlTag.FindStringSubmatch(source)
	return m != nil && !sourceTags[strings.ToLower(m[2])]
}

// onlyTags reports whether p is a line of tags that show nothing, as the
// <a name="x"></a> a link goes to.
func onlyTags(p richtext.Paragraph) bool {
	tags := false
	for _, r := range p.Runs {
		at := r.Attributes.Attachment
		if at == nil && strings.TrimSpace(r.Text) == "" {
			continue
		}
		if at == nil || at.Kind != richtext.HTMLObject || !hiddenTag(at.Source) {
			return false
		}
		tags = true
	}
	return tags && p.Style.List == richtext.NoList && p.Style.Row == richtext.NoRow && p.Style.Heading == 0
}

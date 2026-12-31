package richtext

import (
	"html"
	"math"
	"slices"
	"strconv"
	"strings"
)

// writtenAsHTML reports whether Markdown writes p as a block of HTML: a body
// paragraph or a heading aligned other than at the start, or justified, which
// Markdown cannot spell. Lists, code, tables and footnotes keep their Markdown,
// as does a paragraph with math or another object, which HTML would not read
// back.
func writtenAsHTML(p Paragraph) bool {
	st := p.Style
	if st.Align == AlignStart && !st.Justify || st.List != NoList || st.Row != NoRow || st.CodeBlock || st.Rule || st.Indent > 0 || startsNote(p) {
		return false
	}
	return !hasObjects(p.Runs)
}

// writeHTMLParagraph writes p, aligned, as a line of HTML, which reads back
// aligned: <p align="center">, which GitHub keeps where it drops styles.
func writeHTMLParagraph(b *strings.Builder, p Paragraph) {
	st := p.Style
	align := ` align="center"`
	switch {
	case st.Justify && st.Align == AlignCenter:
		align = ` style="text-align:justify;text-align-last:center"`
	case st.Justify && st.Align == AlignEnd:
		align = ` style="text-align:justify;text-align-last:right"`
	case st.Justify:
		align = ` align="justify"`
	case st.Align == AlignEnd:
		align = ` align="right"`
	}
	tag := blockTag(st)
	b.WriteString("<" + tag + align + ">")
	writeHTMLRuns(b, p.Runs)
	b.WriteString("</" + tag + ">")
}

// writeHTMLRuns writes runs as the HTML of a block of the Markdown.
func writeHTMLRuns(b *strings.Builder, in []Run) {
	runs := slices.Clone(in)
	for i := range runs {
		// A line's end in the block would read as a space: a break is <br>.
		runs[i].Attributes.SoftBreak = false
		runs[i].Text = strings.ReplaceAll(runs[i].Text, "\n", "")
	}
	for i := 0; i < len(runs); {
		// A picture keeps only the size the document gives it, not that of
		// whatever stands in for it before it loads.
		if at := runs[i].Attributes.Attachment; at != nil && at.Kind == EmojiObject {
			runs[i].Attributes.Attachment = nil
			runs[i].Text = strings.ReplaceAll(runs[i].Text, string(ObjectReplacement), at.markdown())
		} else if at != nil {
			for range strings.Count(runs[i].Text, string(ObjectReplacement)) {
				writeHTMLImage(b, at, runs[i].Attributes.Link)
			}
			i++
			continue
		}
		j := i + 1
		for j < len(runs) && runs[j].Attributes.Attachment == nil {
			j++
		}
		b.Write(appendHTMLRuns(nil, runs[i:j], false))
		i = j
	}
}

func writeHTMLImage(b *strings.Builder, at *Attachment, link string) {
	link = safeLink(link)
	if link != "" {
		b.WriteString(`<a href="` + html.EscapeString(link) + `">`)
	}
	if at.HTML != "" {
		b.WriteString(at.HTML)
		if link != "" {
			b.WriteString("</a>")
		}
		return
	}
	b.WriteString(`<img src="` + html.EscapeString(at.URL) + `" alt="` + html.EscapeString(at.Name) + `"`)
	if at.Title != "" {
		b.WriteString(` title="` + html.EscapeString(at.Title) + `"`)
	}
	switch {
	case at.Zoom > 0:
		b.WriteString(` style="zoom:` + strconv.FormatFloat(math.Round(float64(at.Zoom)*10000)/100, 'f', -1, 64) + `%;"`)
	case at.Percent > 0:
		b.WriteString(` width="` + percentOf(at.Percent) + `"`)
	case at.Sized:
		for _, side := range []struct {
			name string
			v    float32
		}{{"width", at.Width}, {"height", at.Height}} {
			if side.v > 0 {
				b.WriteString(" " + side.name + `="` + strconv.Itoa(max(int(side.v+0.5), 1)) + `"`)
			}
		}
	}
	b.WriteString(">")
	if link != "" {
		b.WriteString("</a>")
	}
}

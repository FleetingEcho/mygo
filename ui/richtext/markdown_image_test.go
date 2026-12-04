package richtext

import (
	"strings"
	"testing"
)

// TestImagesKeepWhatTheDocumentGivesThem reads images with titles, links,
// sizes and zooms, writes them, and reads the same again.
func TestImagesKeepWhatTheDocumentGivesThem(t *testing.T) {
	options := MarkdownOptions{Extensions: true, PreserveSoftBreaks: true}
	for _, test := range []struct{ in, want string }{
		{`![a](b.png "My \"title\" & more")`, `![a](b.png "My \"title\" \& more")`},
		{`[![a](b.png)](c.html)`, `[![a](b.png)](c.html)`},
		{`<img src="b.png" alt="a" width="300">`, `<img src="b.png" alt="a" width="300">`},
		{`<img src="b.png" alt="a" style="zoom:50%;" />`, `<img src="b.png" alt="a" style="zoom:50%;">`},
		{`<img src="b.png" style="width: 200px">`, `<img src="b.png" alt="" width="200">`},
		{`<img src="b.png" alt="a" title="t">`, `![a](b.png "t")`},
		{`x <img src="b.png" alt="a" width="3"> y`, `x <img src="b.png" alt="a" width="3"> y`},
		{`[<img src="b.png" alt="a" width="3">](c.html)`, `[<img src="b.png" alt="a" width="3">](c.html)`},
		{"<img src=\"b.png\" alt=\"a\" width=\"3\">\n**bold**", ""},
		{"text\n<img src=\"b.png\" alt=\"a\" width=\"3\">", ""},
		{"- <img src=\"b.png\" alt=\"a\" width=\"3\">\n- two", "- <img src=\"b.png\" alt=\"a\" width=\"3\">\n- two"},
		{"| a |\n| --- |\n| <img src=\"b.png\" alt=\"a\" width=\"3\"> |", "| a |\n| --- |\n| <img src=\"b.png\" alt=\"a\" width=\"3\"> |"},
		{`<p align="center"><a href="c.html"><img src="b.png" alt="a" title="t" width="3"></a></p>`, `<p align="center"><a href="c.html"><img src="b.png" alt="a" title="t" width="3"></a></p>`},
	} {
		first := ParseMarkdownWith(test.in, options)
		pictures := 0
		for _, r := range first.Runs(0, first.Len()) {
			if at := r.Attributes.Attachment; at != nil {
				pictures++
				if at.Kind != ImageObject || at.URL != "b.png" {
					t.Errorf("%q: attachment %+v", test.in, at)
				}
				if strings.Contains(test.in, "c.html") && r.Attributes.Link != "c.html" {
					t.Errorf("%q: link %q", test.in, r.Attributes.Link)
				}
				if strings.Contains(test.in, "width") && (!at.Sized || at.Width == 0) {
					t.Errorf("%q: size %v %v", test.in, at.Sized, at.Width)
				}
				if strings.Contains(test.in, "zoom") && at.Zoom != 0.5 {
					t.Errorf("%q: zoom %v", test.in, at.Zoom)
				}
			}
		}
		if pictures != 1 {
			t.Errorf("%q: %d pictures", test.in, pictures)
		}
		got := first.Markdown()
		if test.want != "" && got != test.want {
			t.Errorf("%q written %q, want %q", test.in, got, test.want)
		}
		again := ParseMarkdownWith(got, options)
		if twice := again.Markdown(); twice != got || again.String() != first.String() {
			t.Errorf("%q: written %q (%q), then %q (%q)", test.in, got, first.String(), twice, again.String())
		}
	}
}

// TestSizedImageKeepsTheTextUnderIt resizes a picture with a line of text
// under it, which as HTML would take that line into its block.
func TestSizedImageKeepsTheTextUnderIt(t *testing.T) {
	options := MarkdownOptions{Extensions: true, PreserveSoftBreaks: true}
	for _, in := range []string{"![a](b.png)\n**bold**", "- ![a](b.png)\n  **bold**", "> ![a](b.png)\n> **bold**"} {
		text := ParseMarkdownWith(in, options)
		d := NewDocument(text)
		for i, r := range text.Runs(0, text.Len()) {
			if old := r.Attributes.Attachment; old != nil {
				sized := *old
				sized.Width, sized.Sized = 30, true
				a := r.Attributes
				a.Attachment = &sized
				d.Edit(func(e *Edit) { e.ReplaceString(i, i+1, string(ObjectReplacement), a) })
			}
		}
		written := d.Text().Markdown()
		again := ParseMarkdownWith(written, options)
		bold := false
		for _, r := range again.Runs(0, again.Len()) {
			bold = bold || r.Text == "bold" && r.Attributes.Weight > 400
		}
		if !bold || !strings.Contains(written, `width="30"`) || again.Markdown() != written {
			t.Errorf("%q written %q, read %q", in, written, again.String())
		}
	}
}

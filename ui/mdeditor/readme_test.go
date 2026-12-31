package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestAlertTitles(t *testing.T) {
	for _, c := range []struct {
		messages   *Messages
		kind, want string
	}{
		{nil, "CAUTION", "Caution"},
		{&Messages{CalloutTip: "提示"}, "TIP", "提示"},
		{&Messages{CalloutTip: "提示"}, "CAUTION", "Caution"},
		{nil, "DANGER", "Danger"},
	} {
		e := newStandsEditor(t, "> [!"+c.kind+"]\n> text\n", Options{Messages: c.messages})
		look := e.view.state.callout(c.kind, ui.LightTheme())
		if look.Title != c.want || look.Icon == nil || !look.Color.IsSet() {
			t.Errorf("%s looks as %+v, want the title %q", c.kind, look, c.want)
		}
	}
}

// TestDetailsBesideHTML checks that a <details> folds with other HTML right
// before and after its tags.
func TestDetailsBesideHTML(t *testing.T) {
	const source = "<p align=\"center\">logo</p>\n<details>\n<summary>More :rocket:</summary>\n<br>\n\ninside\n\n</details>\n\nafter\n"
	e := newStandsEditor(t, source, Options{})
	e.frame()
	s := e.view.state.indexStands()
	if len(s.details) != 1 || s.details[0].title != "More 🚀" {
		t.Fatalf("the <details> are %+v", s.details)
	}
	page := s.group(e.paragraph("logo"))
	if page == nil || page.kind != standPage || page.last >= s.details[0].first {
		t.Errorf("the HTML before it is %+v", page)
	}
	if h := e.height("inside"); h != 0 {
		t.Errorf("closed, it shows what it holds, %v high", h)
	}
	if e.height("after") == 0 {
		t.Error("what follows does not show")
	}
}

func TestPictureOfTheColorScheme(t *testing.T) {
	const picture = `<picture><source media="(prefers-color-scheme: dark)" srcset="dark.png"><img src="light.png"></picture>`
	doc := NewDocument("")
	var view View
	tt := ui.NewTester(func() { view = Editor(doc, Options{}) }, 500, 300)
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		tt.Frame()
		for _, c := range []struct {
			at     richtext.Attachment
			url    string
			hidden bool
		}{
			{richtext.Attachment{URL: "light.png", HTML: picture}, map[bool]string{false: "light.png", true: "dark.png"}[dark], false},
			{richtext.Attachment{URL: "a.png#gh-dark-mode-only"}, "a.png#gh-dark-mode-only", !dark},
			{richtext.Attachment{URL: "a.png#gh-light-mode-only"}, "a.png#gh-light-mode-only", dark},
			{richtext.Attachment{URL: "a.png"}, "a.png", false},
		} {
			if url, hidden := view.state.schemePicture(&c.at); url != c.url || hidden != c.hidden {
				t.Errorf("dark %v: %q shows %q, hidden %v", dark, c.at.URL, url, hidden)
			}
		}
	}
}

func TestExportReadme(t *testing.T) {
	doc := NewDocument("## Fast :rocket:\n\n[up](#fast-rocket)\n\n3. a\n\n   ```\n   x\n   ```\n4. b\n\n- ### h\n\n> [!TIP]\n> - in\n\n<img src=\"https://example.com/a.png\" width=\"50%\">\n\n<table><tr><td align=\"center\">a</td></tr><tr><td align=\"right\">b</td></tr></table>\n")
	body := exportedBody(t, doc.ExportHTML(ExportOptions{Messages: &Messages{CalloutTip: "提示"}}))
	for _, want := range []string{"Fast 🚀", `id="fast-rocket"`, `<ol start="3">`, "<li><h3", "提示</p>", `width="50%"`, "text-align:center", "text-align:right"} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in\n%s", want, body)
		}
	}
	if n := strings.Count(body, "<ol"); n != 1 {
		t.Errorf("the numbered list is %d lists", n)
	}
}

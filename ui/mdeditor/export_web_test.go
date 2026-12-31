package mdeditor

import (
	"slices"
	"strings"
	"testing"
)

// Pictures of the web, in Markdown and in HTML, go into the page to print when
// the app has them, and show their name when it does not.
func TestExportPutsWebPicturesInThePage(t *testing.T) {
	const source = "![one](https://x.y/one.png)\n\n<p align=\"center\"><a href=\"https://x.y\"><img src=\"https://x.y/two?s=1&amp;v=4\" width=\"60\" alt=\"two\"></a></p>\n\n![gone](https://x.y/gone.png)\n"
	var asked []string
	page := NewDocument(source).ExportHTML(ExportOptions{Print: true, WebImage: func(address string) ([]byte, bool) {
		asked = append(asked, address)
		return []byte("\x89PNG\r\n\x1a\n"), !strings.Contains(address, "gone")
	}})
	if want := []string{"https://x.y/one.png", "https://x.y/two?s=1&v=4", "https://x.y/gone.png"}; !slices.Equal(asked, want) {
		t.Errorf("asked for %q, want %q", asked, want)
	}
	if n := strings.Count(page, `<img src="data:image/png;base64,`); n != 2 || !strings.Contains(page, `<span class="missing">gone</span>`) {
		t.Errorf("%d pictures in the page:\n%s", n, page[strings.Index(page, "<main>"):])
	}
}

func TestPrintableSVGKeepsTheOpacityOfAGradient(t *testing.T) {
	const badge = `<svg><linearGradient id="s" x2="0"><stop offset="0" stop-color="#bbb" stop-opacity=".1"/><stop offset="1" stop-opacity=".1"/></linearGradient><rect fill="#4b0"/><rect fill="url(#s)"/></svg>`
	const want = `<svg><linearGradient id="s" x2="0"><stop offset="0" stop-color="#bbb"/><stop offset="1"/></linearGradient><rect fill="#4b0"/><rect fill="url(#s)" fill-opacity=".1"/></svg>`
	if got := string(printableSVG([]byte(badge))); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	fading := strings.Replace(badge, `offset="1" stop-opacity=".1"`, `offset="1" stop-opacity="0"`, 1)
	if got := string(printableSVG([]byte(fading))); got != fading {
		t.Errorf("a fading gradient became %s", got)
	}
}

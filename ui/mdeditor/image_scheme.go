package mdeditor

import (
	"html"
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A document may have a picture for each color scheme, as GitHub shows them: a
// <picture> with a <source> for one, or an address ending in
// #gh-dark-mode-only or #gh-light-mode-only.

var (
	pictureSource = regexp.MustCompile(`(?is)<source\b[^>]*>`)
	sourceMedia   = regexp.MustCompile(`(?i)\smedia\s*=\s*["']\s*\(\s*prefers-color-scheme\s*:\s*(dark|light)\s*\)\s*["']`)
	sourceSet     = regexp.MustCompile(`(?i)\ssrcset\s*=\s*["']\s*([^"'\s,]+)`)
)

// schemePicture returns the address of the picture a shows in the window's
// color scheme, and whether it is one for the other, which does not show.
func (state *editorState) schemePicture(a *richtext.Attachment) (url string, hidden bool) {
	dark := ui.Untrack(state.c.Theme).Dark
	if _, fragment, ok := strings.Cut(a.URL, "#"); ok {
		switch fragment {
		case "gh-dark-mode-only":
			return a.URL, !dark
		case "gh-light-mode-only":
			return a.URL, dark
		}
	}
	if a.HTML == "" {
		return a.URL, false
	}
	key := schemeKey{a.HTML, dark}
	if url, ok := state.loader.schemes[key]; ok {
		return url, false
	}
	url = a.URL
	for _, tag := range pictureSource.FindAllString(a.HTML, -1) {
		media, set := sourceMedia.FindStringSubmatch(tag), sourceSet.FindStringSubmatch(tag)
		if media != nil && set != nil && strings.EqualFold(media[1], "dark") == dark {
			url = html.UnescapeString(set[1])
			break
		}
	}
	if state.loader.schemes == nil {
		state.loader.schemes = map[schemeKey]string{}
	}
	state.loader.schemes[key] = url
	return url, false
}

// schemeKey is a <picture> and whether the window is dark.
type schemeKey struct {
	html string
	dark bool
}

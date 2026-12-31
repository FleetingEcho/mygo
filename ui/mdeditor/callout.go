package mdeditor

import (
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// calloutIcons are the icons of alerts, by their kinds, parsed once.
var calloutIcons = sync.OnceValue(func() map[string]*ui.SVG {
	stroked := func(shapes string) *ui.SVG {
		return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
	}
	return map[string]*ui.SVG{
		"NOTE":      stroked(`<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>`),
		"TIP":       stroked(`<path d="M9 18h6M10 22h4"/><path d="M15 14c.2-1 .7-1.7 1.5-2.5A5.9 5.9 0 0 0 18 8 6 6 0 0 0 6 8c0 1.3.5 2.5 1.5 3.5.8.8 1.3 1.5 1.5 2.5z"/>`),
		"IMPORTANT": stroked(`<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/><path d="M12 7v3M12 13h.01"/>`),
		"WARNING":   stroked(`<path d="m21.7 18-8-14a2 2 0 0 0-3.4 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.7-3z"/><path d="M12 9v4M12 17h.01"/>`),
		"CAUTION":   stroked(`<path d="M7.9 2h8.2L22 7.9v8.2L16.1 22H7.9L2 16.1V7.9z"/><path d="M12 8v4M12 16h.01"/>`),
	}
})

// calloutColors are the colors of alerts, by their kinds, as GitHub's.
var calloutColors = map[string]style.Color{
	"NOTE":      style.LightDark(style.Hex("#0969da"), style.Hex("#4493f8")),
	"TIP":       style.LightDark(style.Hex("#1a7f37"), style.Hex("#3fb950")),
	"IMPORTANT": style.LightDark(style.Hex("#8250df"), style.Hex("#ab7df8")),
	"WARNING":   style.LightDark(style.Hex("#9a6700"), style.Hex("#d29922")),
	"CAUTION":   style.LightDark(style.Hex("#d1242f"), style.Hex("#f85149")),
}

// calloutTitle returns the title of the alerts of a kind: its own name for one
// that is not GitHub's.
func calloutTitle(m *Messages, kind string) string {
	switch kind {
	case "NOTE":
		return m.CalloutNote
	case "TIP":
		return m.CalloutTip
	case "IMPORTANT":
		return m.CalloutImportant
	case "WARNING":
		return m.CalloutWarning
	case "CAUTION":
		return m.CalloutCaution
	}
	return kind[:1] + strings.ToLower(kind[1:])
}

// callout is the editor's EditorOptions.Callout.
func (state *editorState) callout(kind string, t *ui.Theme) richtext.CalloutLook {
	look := richtext.CalloutLook{Title: calloutTitle(state.m(), kind), Icon: calloutIcons()[kind], Color: calloutColors[kind]}
	if !look.Color.IsSet() {
		look.Icon, look.Color = calloutIcons()["NOTE"], calloutColors["NOTE"]
	}
	look.Color = t.Resolve(look.Color)
	return look
}

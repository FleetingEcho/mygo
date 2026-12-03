package mdeditor

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

// toolbarIcons are the stroked icons of the toolbar and the image toolbar,
// parsed once.
var toolbarIcons = sync.OnceValue(func() (icons struct{ undo, redo, replace, download, copy, code, trash, up, down, close, expand *ui.SVG }) {
	stroked := func(shapes string) *ui.SVG {
		return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
	}
	icons.undo = stroked(`<path d="M9 14 4 9l5-5"/><path d="M4 9h10.5a5.5 5.5 0 0 1 0 11H11"/>`)
	icons.redo = stroked(`<path d="m15 14 5-5-5-5"/><path d="M20 9H9.5a5.5 5.5 0 0 0 0 11H13"/>`)
	icons.replace = stroked(`<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>`)
	icons.download = stroked(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>`)
	icons.copy = stroked(`<rect x="8" y="8" width="14" height="14" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
	icons.code = stroked(`<path d="m18 16 4-4-4-4"/><path d="m6 8-4 4 4 4"/><path d="m14.5 4-9 16"/>`)
	icons.trash = stroked(`<path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/><path d="M10 11v6M14 11v6"/>`)
	icons.up = stroked(`<path d="m18 15-6-6-6 6"/>`)
	icons.down = stroked(`<path d="m6 9 6 6 6-6"/>`)
	icons.close = stroked(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	icons.expand = stroked(`<path d="m9 18 6-6-6-6"/>`)
	return icons
})

// iconButton is a button of an icon alone, named and explained by label, which
// is its accessible name and its tooltip. A disabled one is gray.
func iconButton(c *ui.Context, icon *ui.SVG, label string, disabled bool) ui.Element {
	ink := c.Theme().Text
	if disabled {
		ink = c.Theme().TextMuted.Alpha(0.45)
	}
	return ui.Button(c, "").KeepFocus().Label(label).Tooltip(label).Padding(3, 7).MinWidth(28).Disabled(disabled).
		Children(func() { ui.Icon(c, icon).Size(16, 16).TextColor(ink) })
}

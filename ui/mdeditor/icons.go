package mdeditor

import (
	"sync"

	"github.com/egoist/mygo/style"

	"github.com/egoist/mygo/ui"
)

// toolbarIcons are the stroked icons of the toolbar and the image toolbar,
// parsed once.
var toolbarIcons = sync.OnceValue(func() (icons struct{ undo, redo, replace, download, copy, code, settings, locate, edit, trash, up, down, close, expand, image, table, check, volume, muted, fullscreen, play, pause, loop *ui.SVG }) {
	stroked := func(shapes string) *ui.SVG {
		return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
	}
	icons.undo = stroked(`<path d="M9 14 4 9l5-5"/><path d="M4 9h10.5a5.5 5.5 0 0 1 0 11H11"/>`)
	icons.redo = stroked(`<path d="m15 14 5-5-5-5"/><path d="M20 9H9.5a5.5 5.5 0 0 0 0 11H13"/>`)
	icons.replace = stroked(`<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>`)
	icons.download = stroked(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>`)
	icons.copy = stroked(`<rect x="8" y="8" width="14" height="14" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
	icons.check = stroked(`<path d="M20 6 9 17l-5-5"/>`)
	icons.code = stroked(`<path d="m18 16 4-4-4-4"/><path d="m6 8-4 4 4 4"/><path d="m14.5 4-9 16"/>`)
	icons.settings = stroked(`<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>`)
	icons.locate = stroked(`<circle cx="12" cy="12" r="7"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3"/><circle cx="12" cy="12" r="1"/>`)
	icons.edit = stroked(`<path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z"/>`)
	icons.trash = stroked(`<path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/><path d="M10 11v6M14 11v6"/>`)
	icons.up = stroked(`<path d="m18 15-6-6-6 6"/>`)
	icons.down = stroked(`<path d="m6 9 6 6 6-6"/>`)
	icons.close = stroked(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	icons.expand = stroked(`<path d="m9 18 6-6-6-6"/>`)
	icons.image = stroked(`<rect x="2" y="2" width="20" height="20" rx="3"/><circle cx="8.5" cy="8.5" r="1.5"/><path d="m3 19 6-6 4 4 5-5 3 3"/>`)
	icons.table = stroked(`<rect x="2" y="4" width="20" height="16" rx="2"/><path d="M2 10h20M10 4v16"/>`)
	icons.volume = stroked(`<path d="M11 5 6 9H2v6h4l5 4z"/><path d="M15.5 8.5a5 5 0 0 1 0 7M19 5a10 10 0 0 1 0 14"/>`)
	icons.muted = stroked(`<path d="M11 5 6 9H2v6h4l5 4z"/><path d="m22 9-6 6M16 9l6 6"/>`)
	icons.fullscreen = stroked(`<path d="M8 3H5a2 2 0 0 0-2 2v3M21 8V5a2 2 0 0 0-2-2h-3M3 16v3a2 2 0 0 0 2 2h3M16 21h3a2 2 0 0 0 2-2v-3"/>`)
	icons.play = stroked(`<path d="M7 4v16l13-8z" fill="currentColor"/>`)
	icons.pause = stroked(`<rect x="6" y="4" width="4" height="16" fill="currentColor"/><rect x="14" y="4" width="4" height="16" fill="currentColor"/>`)
	icons.loop = stroked(`<path d="m17 2 4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14M7 22l-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/>`)
	return icons
})

// iconButton is a button of an icon alone, named and explained by label, which
// is its accessible name and its tooltip.
func iconButton(icon *ui.SVG, label string) ui.Element {
	b := ui.ButtonBase().KeepFocus().Label(label).Tooltip(label).
		Style(style.Padding(3, 7), style.MinWidth(28), style.Align(style.Center), style.Justify(style.Center), style.Radius(6),
			style.Hover(style.Background(style.Palette.SurfaceHover)), style.Disabled(style.Opacity(0.45)))
	b.Children(func() { ui.Icon(icon).Style(style.Width(16), style.Height(16)) })
	return b
}

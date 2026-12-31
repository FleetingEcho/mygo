package richtext

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CalloutLook is how the alerts of a kind show (EditorOptions.Callout).
type CalloutLook struct {
	// Title is above the alert's text, with Icon before it; an alert with
	// none has only its background and its bar.
	Title string
	Icon  *ui.SVG
	// Color colors the title and the bar, and tints the background. Unset
	// is the theme's.
	Color style.Color
}

// calloutTitleHeight is the room of an alert's title, in ems.
const calloutTitleHeight = 1.8

// calloutLook returns how the alert of a paragraph of style st shows.
func (ed *editor) calloutLook(st ParagraphStyle) CalloutLook {
	if st.Callout == "" || ed.opts.Callout == nil {
		return CalloutLook{}
	}
	return ed.opts.Callout(st.Callout, ed.c.Theme())
}

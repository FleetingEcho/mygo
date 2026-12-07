package mdeditor

import "github.com/egoist/mygo/ui"

// trackBounds keeps out at where the text of view is, as of the last frame.
func trackBounds(out *ui.Rect, view View) View {
	ui.AfterFrame(func() {
		if text := view.Text(); text.Valid() {
			*out = text.Bounds()
		}
	})
	return view
}

// choose clicks the items of path in the menu showing, which the window draws.
func choose(tt *ui.Tester, path ...string) error {
	for _, item := range path {
		if err := tt.Click(item); err != nil {
			return err
		}
	}
	return nil
}

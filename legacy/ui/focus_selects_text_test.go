package ui_test

import (
	"testing"

	"github.com/egoist/mygo/legacy/ui"
)

func TestFocusSelectsText(t *testing.T) {
	var selects bool
	tt := ui.NewTester(func(c *ui.Context) {
		selects = c.FocusSelectsText()
		ui.Column(c).Gap(8).Children(func() {
			ui.Text(c, "words to select").Selectable()
			ui.Button(c, "A button")
			var s string
			ui.TextInput(c, &s).Label("A field")
		})
	}, 400, 200)
	for _, c := range []struct {
		label string
		want  bool
	}{{"words to select", true}, {"A button", false}, {"A field", false}} {
		if err := tt.Click(c.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if selects != c.want {
			t.Errorf("after a click on %q: FocusSelectsText = %v", c.label, selects)
		}
	}
}

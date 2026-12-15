package ui_test

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFocusSelectsText(t *testing.T) {
	var c *ui.Context
	tt := ui.NewTester(func() {
		c = ui.Current()
		ui.Column().Children(func() {
			ui.Text("words to select").Selectable()
			ui.Button("A button")
			ui.TextInput(ui.NewSignal("")).Label("A field")
		})
	}, 400, 200)
	for _, step := range []struct {
		label string
		want  bool
	}{{"words to select", true}, {"A button", false}, {"A field", false}} {
		if err := tt.Click(step.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if got := c.FocusSelectsText(); got != step.want {
			t.Errorf("after a click on %q: FocusSelectsText = %v", step.label, got)
		}
		if c.FocusInOverlay() {
			t.Errorf("after a click on %q: FocusInOverlay = true", step.label)
		}
	}
}

func TestFocusInOverlay(t *testing.T) {
	var c *ui.Context
	open := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		c = ui.Current()
		ui.Column().Children(func() {
			ui.Button("Open").OnClick(func() { open.Set(true) })
			ui.Dialog(open, func(ui.Element) { ui.Button("Inside") })
		})
	}, 400, 300)
	if err := tt.Click("Open"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Inside"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !c.FocusInOverlay() {
		t.Error("FocusInOverlay = false with the focus in a dialog")
	}
}

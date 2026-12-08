package ui

import (
	"testing"
	"time"
)

// A pointer can move where the next Tab goes without asking for keyboard
// rings or a focus tooltip. Silent focus preserves that distinction.
func TestSilentFocusDoesNotShowFocusTooltip(t *testing.T) {
	var action Element
	tt := NewTester(func() {
		Column().Children(func() {
			action = Button("Copy").Tooltip("Copy the full commit hash")
		})
	}, 400, 200)
	t.Cleanup(tt.Close)
	tt.Frame()
	action.Focus(FocusOptions{Silent: true})
	tt.Advance(time.Second)
	if tip, ok := tt.AccessByRole(RoleTooltip, ""); ok {
		t.Fatalf("silent focus showed a tooltip: %+v", tip.Bounds)
	}
}

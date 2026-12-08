package ui

import "testing"

// A Dynamic can put a plain focusable container where a widget used to
// be. Positional focus restoration must not mistake that container for the
// old control, or keyboard traversal can start from an implementation detail
// of the new layout rather than the user's widget.
func TestDynamicFocusRestoresWidgetsButNotContainers(t *testing.T) {
	for _, test := range []struct {
		name  string
		build func()
		want  bool
	}{
		{"container", func() {
			Box().Label("focus me").Focusable().Children(func() { Text("Body") })
		}, false},
		{"button", func() { Button("focus me") }, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			revision := NewSignal(0)
			tt := NewTester(func() {
				DynamicOn(revision.Get, func(int) { test.build() })
			}, 400, 200)
			t.Cleanup(tt.Close)
			tt.Frame()
			if err := tt.Focus("focus me"); err != nil {
				t.Fatal(err)
			}
			revision.Set(1)
			tt.Frame()
			if got := tt.Focused("focus me"); got != test.want {
				t.Fatalf("focus after Dynamic = %v, want %v", got, test.want)
			}
		})
	}
}
